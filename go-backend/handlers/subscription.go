package handlers

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"go-backend/database"
	"go-backend/internal/payment"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

// GetSubscription returns the subscription status of the authenticated user
func GetSubscription(c *fiber.Ctx) error {
	tokenString := c.Get("Authorization")
	if len(tokenString) > 7 && tokenString[:7] == "Bearer " {
		tokenString = tokenString[7:]
	}

	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		return []byte(os.Getenv("JWT_SECRET")), nil
	})

	if err != nil || !token.Valid {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"message": "Unauthenticated",
		})
	}

	claims := token.Claims.(jwt.MapClaims)
	var user models.User
	if err := database.DB.Where("id = ?", claims["sub"]).First(&user).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"message": "User not found",
		})
	}

	return c.JSON(fiber.Map{
		"subscription_status":      user.SubscriptionStatus,
		"subscription_plan":        user.SubscriptionPlan,
		"subscription_expires_at":  user.SubscriptionExpiresAt,
		"ad_free":                  user.AdFree,
		"ad_free_lifetime":         user.AdFreeLifetime,
		"subscription_canceled_at": user.SubscriptionCanceledAt,
		"renews":                   user.AsaasSubscriptionID != "" && user.SubscriptionCanceledAt == nil,
	})
}

// Subscribe: POST /api/subscription (auth) {tier, period, billingType, cpfCnpj?, name?, ...}.
// Creates the Asaas subscription and returns the first charge: PIX QR code, or the invoice page where
// the payer chooses card or boleto (billingType UNDEFINED). The webhook activates the plan when it is paid.
func Subscribe(c *fiber.Ctx) error {
	type SubscribeRequest struct {
		Tier          string              `json:"tier"`
		Period        string              `json:"period"`
		BillingType   string              `json:"billingType"`
		CpfCnpj       string              `json:"cpfCnpj"`
		Name          string              `json:"name"`
		MobilePhone   string              `json:"mobilePhone"`
		PostalCode    string              `json:"postalCode"`
		AddressNumber string              `json:"addressNumber"`
		CreditCard    *payment.CreditCard `json:"creditCard,omitempty"`
		CardHolder    *payment.CardHolder `json:"creditCardHolderInfo,omitempty"`
	}

	user, err := purchaseUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Faça login para continuar"})
	}

	var req SubscribeRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid request body"})
	}
	req.Tier = strings.ToLower(strings.TrimSpace(req.Tier))
	if req.Tier == "" {
		req.Tier = "silver"
	}
	if req.Period == "" {
		req.Period = "monthly"
	} else if req.Period != "monthly" && req.Period != "yearly" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid period"})
	}
	// The three storefront cloud plans (exclusive and custom tiers are only granted by the superadmin).
	if !IsShowcaseTier(req.Tier) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid tier"})
	}
	req.BillingType = strings.ToUpper(strings.TrimSpace(req.BillingType))
	switch req.BillingType {
	case "":
		req.BillingType = "UNDEFINED"
	case "UNDEFINED", "PIX", "BOLETO", "CREDIT_CARD":
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid billing type"})
	}

	var plan models.Plan
	if err := database.DB.Where("LOWER(tier) = ?", req.Tier).First(&plan).Error; err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid tier selected"})
	}
	// Same price the app and the site show: list price minus the plan's discount for the period.
	amount, cycle, discount := plan.MonthlyPrice, "MONTHLY", plan.MonthlyDiscount
	if req.Period == "yearly" {
		amount, cycle, discount = plan.YearlyPrice, "YEARLY", plan.YearlyDiscount
	}

	// Already paying for this same plan and period: nothing to buy.
	if user.AsaasSubscriptionID != "" && user.SubscriptionCanceledAt == nil && user.HasActiveCloudPlan(time.Now()) &&
		strings.EqualFold(user.SubscriptionPlan, req.Tier) && user.SubscriptionCycle == req.Period {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"code": "already_subscribed", "message": "Você já assina esse plano."})
	}

	promo := plan.IsPromoActive
	if promo && plan.PromoEndsAt != nil && *plan.PromoEndsAt != "" {
		if promoEnd, err := time.Parse("2006-01-02", *plan.PromoEndsAt); err == nil && time.Now().After(promoEnd) {
			promo = false
		}
	}

	// Promo prices are never discounted on top (the app hides the discount while the promo runs).
	if !promo && discount > 0 && discount < 100 {
		amount = math.Round(amount*float64(100-discount)) / 100
	}

	// Free promo month of Silver monthly: granted here, no charge, once per account (never had a plan).
	firstPlan := user.SubscriptionExpiresAt == nil && !user.HasActiveCloudPlan(time.Now())
	if firstPlan {
		var paid int64
		database.DB.Model(&models.PaymentEvent{}).Where("user_id = ?", user.ID).Count(&paid)
		firstPlan = paid == 0
	}
	if promo && !firstPlan {
		promo = false
	}
	if promo && strings.EqualFold(plan.Tier, "silver") && req.Period == "monthly" {
		expiration := time.Now().AddDate(0, 1, 0)
		user.SubscriptionStatus = "active"
		user.SubscriptionPlan = "silver"
		user.SubscriptionExpiresAt = &expiration
		user.StorageLimit = models.GetPlanStorageLimit("silver")
		database.DB.Save(user)
		BroadcastUpdate(user.ID)
		return c.JSON(fiber.Map{
			"message":         "Free monthly promo applied successfully!",
			"subscription_id": "promo_free_" + fmt.Sprintf("%d", time.Now().Unix()),
			"status":          "ACTIVE",
			"is_promo":        true,
		})
	}

	if amount <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Esse plano está sem preço configurado"})
	}

	asaas, ok := asaasClient()
	if !ok {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"message": "Pagamentos ainda não configurados"})
	}

	// Keep the profile up to date with what the payer typed.
	if req.Name != "" {
		user.Name = req.Name
	}
	if req.CpfCnpj != "" {
		user.CpfCnpj = req.CpfCnpj
	}
	if req.MobilePhone != "" {
		user.MobilePhone = req.MobilePhone
	}
	if req.PostalCode != "" {
		user.PostalCode = req.PostalCode
	}
	if req.AddressNumber != "" {
		user.AddressNumber = req.AddressNumber
	}
	// Asaas needs the CPF/CNPJ of the payer to issue charges.
	if strings.TrimSpace(user.CpfCnpj) == "" {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"code": "cpf_required", "message": "Informe seu CPF para gerar o pagamento."})
	}
	database.DB.Model(&models.User{}).Where("id = ?", user.ID).Updates(map[string]any{
		"name": user.Name, "cpf_cnpj": user.CpfCnpj, "mobile_phone": user.MobilePhone,
		"postal_code": user.PostalCode, "address_number": user.AddressNumber,
	})

	customerName := user.Name
	if customerName == "" {
		customerName = user.Email
	}
	customer := payment.CustomerRequest{
		Name: customerName, Email: user.Email, CpfCnpj: user.CpfCnpj, MobilePhone: user.MobilePhone,
		PostalCode: user.PostalCode, AddressNumber: user.AddressNumber,
	}
	if user.AsaasCustomerID == "" {
		customer.ExternalRef = fmt.Sprintf("user:%d", user.ID)
		customerID, err := asaas.CreateCustomer(customer)
		if err != nil {
			return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"message": "Não foi possível criar seu cadastro no Asaas: " + err.Error()})
		}
		user.AsaasCustomerID = customerID
		database.DB.Model(&models.User{}).Where("id = ?", user.ID).Update("asaas_customer_id", customerID)
	} else if err := asaas.UpdateCustomer(user.AsaasCustomerID, customer); err != nil {
		// Best effort: the charge works with the data Asaas already has.
		fmt.Printf("[asaas] could not update customer of user %d: %v\n", user.ID, err)
	}

	// First charge today; with the promo, the first payment adds a bonus month (see creditPlanPayment).
	nextDueDate := time.Now().Format("2006-01-02")
	description := fmt.Sprintf("Subscription %s %s - MemoryCard.cloud", req.Tier, req.Period)
	if promo {
		description += " " + promoBonusTag
	}

	subResp, err := asaas.CreateSubscription(payment.SubscriptionRequest{
		Customer:         user.AsaasCustomerID,
		BillingType:      req.BillingType,
		Value:            amount,
		NextDueDate:      nextDueDate,
		Cycle:            cycle,
		Description:      description,
		ExternalRef:      fmt.Sprintf("sub:%d:%s:%s", user.ID, req.Tier, req.Period),
		CreditCard:       req.CreditCard,
		CreditCardHolder: req.CardHolder,
	})
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"message": "Não foi possível criar a assinatura: " + err.Error()})
	}

	// The old subscription (plan change) stops renewing only now that the new one exists; its paid time
	// is converted when the new plan's first payment is confirmed.
	oldSub := user.AsaasSubscriptionID
	database.DB.Model(&models.User{}).Where("id = ?", user.ID).Updates(map[string]any{"asaas_subscription_id": subResp.ID, "subscription_canceled_at": nil})
	if oldSub != "" && oldSub != subResp.ID {
		if err := asaas.DeleteSubscription(oldSub); err != nil {
			fmt.Printf("[asaas] could not cancel old subscription %s of user %d: %v\n", oldSub, user.ID, err)
		}
	}

	// First charge of the subscription, to show the QR code / invoice.
	var firstPaymentID, invoiceURL, pixCode, pixImg string
	status := subResp.Status
	if payments, err := asaas.ListSubscriptionPayments(subResp.ID); err == nil && len(payments) > 0 {
		p := payments[0]
		firstPaymentID, invoiceURL, status = p.ID, p.InvoiceUrl, p.Status
		if req.BillingType == "PIX" {
			pixImg, pixCode, _ = asaas.GetPixQrCode(p.ID)
		}
	}

	return c.JSON(fiber.Map{
		"message":         "Subscription initiated",
		"subscription_id": subResp.ID,
		"payment_id":      firstPaymentID,
		"invoice_url":     invoiceURL,
		"pix_qrcode":      pixCode,
		"pix_image":       pixImg,
		"status":          status,
		"tier":            req.Tier,
		"period":          req.Period,
		"value":           amount,
	})
}

// promoBonusTag in a subscription description: its first confirmed payment adds one free month.
const promoBonusTag = "(+1 Month Free)"

// CancelSubscription: DELETE /api/subscription (auth). Stops the renewal in Asaas; the plan stays until
// the date already paid.
func CancelSubscription(c *fiber.Ctx) error {
	user, err := purchaseUser(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Faça login para continuar"})
	}
	if user.AsaasSubscriptionID == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"code": "no_subscription", "message": "Você não tem uma assinatura com renovação ativa."})
	}
	asaas, ok := asaasClient()
	if !ok {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"message": "Pagamentos ainda não configurados"})
	}
	if err := asaas.DeleteSubscription(user.AsaasSubscriptionID); err != nil {
		var apiErr *payment.APIError
		// 404: already gone in Asaas, just clear it here.
		if !errors.As(err, &apiErr) || apiErr.Status != 404 {
			return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"message": "Não foi possível cancelar no Asaas: " + err.Error()})
		}
	}
	now := time.Now()
	database.DB.Model(&models.User{}).Where("id = ?", user.ID).Updates(map[string]any{"asaas_subscription_id": "", "subscription_canceled_at": now})
	BroadcastUpdate(user.ID)
	return c.JSON(fiber.Map{
		"message":                  "Assinatura cancelada",
		"subscription_plan":        user.SubscriptionPlan,
		"subscription_expires_at":  user.SubscriptionExpiresAt,
		"subscription_canceled_at": now,
	})
}
