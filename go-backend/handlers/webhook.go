package handlers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go-backend/database"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm/clause"
)

func HandleAsaasWebhook(c *fiber.Ctx) error {
	if !validWebhookToken(c.Get("asaas-access-token")) {
		fmt.Println("[asaas] webhook rejected: invalid token")
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"message": "Unauthorized"})
	}

	type WebhookEvent struct {
		Event   string `json:"event"`
		Payment struct {
			ID           string  `json:"id"`
			Customer     string  `json:"customer"`
			Subscription string  `json:"subscription"`
			Value        float64 `json:"value"`
			Description  string  `json:"description"`
			ExternalRef  string  `json:"externalReference"`
		} `json:"payment"`
		Subscription struct {
			ID          string `json:"id"`
			Customer    string `json:"customer"`
			Description string `json:"description"`
			ExternalRef string `json:"externalReference"`
		} `json:"subscription"`
	}

	var payload WebhookEvent
	if err := c.BodyParser(&payload); err != nil {
		fmt.Println("[asaas] webhook: invalid payload", err)
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Invalid payload"})
	}
	fmt.Printf("[asaas] webhook %s payment=%s subscription=%s value=%.2f\n", payload.Event, payload.Payment.ID, payload.Payment.Subscription+payload.Subscription.ID, payload.Payment.Value)

	// Subscription events (renewal canceled in the Asaas dashboard, by the app or inactivated).
	if strings.HasPrefix(payload.Event, "SUBSCRIPTION_") {
		if payload.Event == "SUBSCRIPTION_DELETED" || payload.Event == "SUBSCRIPTION_INACTIVATED" {
			return handleSubscriptionEnded(c, payload.Subscription.ID)
		}
		return c.JSON(fiber.Map{"status": "ignored"})
	}

	// One-time "Sem anúncios para sempre" charge: never a cloud subscription (its R$ 10 value would
	// otherwise fall in the silver-monthly heuristic below).
	if payload.Payment.Subscription == "" && isAdFreeCharge(payload.Payment.ExternalRef, payload.Payment.Description) {
		return handleAdFreeWebhook(c, payload.Event, payload.Payment.ID, payload.Payment.Customer, payload.Payment.ExternalRef)
	}

	var user models.User
	if err := database.DB.Where("asaas_customer_id = ?", payload.Payment.Customer).First(&user).Error; err != nil {
		fmt.Println("[asaas] webhook ignored: user not found for customer", payload.Payment.Customer)
		return c.JSON(fiber.Map{"status": "ignored", "reason": "user not found"})
	}

	switch payload.Event {
	case "PAYMENT_CONFIRMED", "PAYMENT_RECEIVED":
		tier, months, ok := planOfPayment(payload.Payment.ExternalRef, payload.Payment.Description, payload.Payment.Value)
		if !ok {
			if user.SubscriptionPlan != "" && user.SubscriptionPlan != "none" {
				tier, months = user.SubscriptionPlan, 1
			} else {
				tier, months = "silver", 1
			}
		}
		bonus := strings.Contains(payload.Payment.Description, promoBonusTag)
		credited, err := creditPlanPayment(&user, payload.Payment.ID, payload.Payment.Subscription, tier, months, bonus, time.Now())
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Failed to credit"})
		}
		if credited {
			BroadcastUpdate(user.ID)
		}

	case "PAYMENT_REFUNDED", "PAYMENT_CHARGEBACK_REQUESTED":
		// Refund/chargeback of the payment that granted "Sem anúncios para sempre" takes it back.
		if revoked, err := RevokeAdFree(&user, payload.Payment.ID); err == nil && revoked {
			fmt.Printf("[asaas] user %d ad-free revoked (%s of %s)\n", user.ID, payload.Event, payload.Payment.ID)
		}
		if user.SubscriptionStatus == "active" {
			fmt.Printf("[asaas] user %d plan removed (%s)\n", user.ID, payload.Event)
			user.SubscriptionStatus = "inactive"
			user.SubscriptionPlan = "none"
			user.StorageLimit = models.GetPlanStorageLimit("free")
			database.DB.Save(&user)
		}
		BroadcastUpdate(user.ID)

	case "PAYMENT_OVERDUE":
		// No cut here: the plan lasts until its expiry date plus the grace period (ExpireOverduePlans),
		// so a PIX/boleto paid a bit late does not lose anything.
		fmt.Printf("[asaas] user %d payment %s overdue; plan kept until %v (+grace)\n", user.ID, payload.Payment.ID, user.SubscriptionExpiresAt)
	}

	return c.JSON(fiber.Map{"status": "ok"})
}

// planOfPayment finds (tier, months) of a subscription charge: our reference ("sub:<user>:<tier>:<period>"),
// then the description ("Subscription gold yearly - MemoryCard.cloud"), then the value.
func planOfPayment(ref, desc string, value float64) (string, int, bool) {
	if parts := strings.Split(strings.TrimSpace(ref), ":"); len(parts) == 4 && parts[0] == "sub" && IsShowcaseTier(parts[2]) {
		months := 1
		if parts[3] == "yearly" {
			months = 12
		}
		return strings.ToLower(parts[2]), months, true
	}
	months := 1
	if contains(desc, "yearly") || contains(desc, "anual") {
		months = 12
	}
	for _, t := range []string{"silver", "gold", "diamond"} {
		if contains(desc, t) {
			return t, months, true
		}
	}
	return PlanFromPaymentValue(value)
}

// creditPlanPayment applies a confirmed subscription payment once (the payment ID is recorded, so
// PAYMENT_CONFIRMED + PAYMENT_RECEIVED of a card payment and Asaas retries do not add time twice).
// Same plan: extends from the current expiry. Plan change: starts now and keeps the value of the time
// left on the old plan, converted by the monthly prices.
func creditPlanPayment(user *models.User, paymentID, subscriptionID, tier string, months int, promoBonus bool, now time.Time) (bool, error) {
	// Promo: the first payment of the subscription gets one extra month.
	extra := 0
	if promoBonus && subscriptionID != "" {
		var earlier int64
		database.DB.Model(&models.PaymentEvent{}).Where("subscription_id = ?", subscriptionID).Count(&earlier)
		if earlier == 0 {
			extra = 1
		}
	}
	if paymentID != "" {
		ev := models.PaymentEvent{PaymentID: paymentID, SubscriptionID: subscriptionID, UserID: user.ID, Kind: "plan", Plan: tier, Months: months, CreatedAt: now}
		res := database.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&ev)
		if res.Error != nil {
			return false, res.Error
		}
		if res.RowsAffected == 0 {
			fmt.Printf("[asaas] payment %s already credited, skipping\n", paymentID)
			return false, nil
		}
	}

	oldPlan := strings.ToLower(user.SubscriptionPlan)
	oldActive := user.SubscriptionStatus == "active" && oldPlan != "" && oldPlan != "none" &&
		user.SubscriptionExpiresAt != nil && user.SubscriptionExpiresAt.After(now)

	var newExpire time.Time
	switch {
	case oldActive && oldPlan == tier:
		newExpire = user.SubscriptionExpiresAt.AddDate(0, months, 0)
	case oldActive:
		newExpire = now.AddDate(0, months, 0).Add(convertRemaining(oldPlan, tier, user.SubscriptionExpiresAt.Sub(now)))
	default:
		newExpire = now.AddDate(0, months, 0)
	}

	newExpire = newExpire.AddDate(0, extra, 0)
	user.SubscriptionStatus = "active"
	user.SubscriptionPlan = tier
	user.StorageLimit = models.GetPlanStorageLimit(tier)
	user.SubscriptionExpiresAt = &newExpire
	user.SubscriptionCycle = "monthly"
	if months >= 12 {
		user.SubscriptionCycle = "yearly"
	}
	if subscriptionID != "" && subscriptionID == user.AsaasSubscriptionID {
		user.SubscriptionCanceledAt = nil
	}
	// Every cloud plan includes "Sem anúncios para sempre": the first confirmed payment of a
	// subscription grants it for good (it stays after a cancel; a refund of that payment revokes).
	if !user.AdFreeLifetime && paymentID != "" {
		user.AdFreeLifetime, user.AdFreeSince, user.AdFreePaymentID = true, &now, paymentID
	}
	fmt.Printf("[asaas] user %d plan %s active until %s (payment %s)\n", user.ID, tier, newExpire.Format(time.RFC3339), paymentID)
	return true, database.DB.Save(user).Error
}

// convertRemaining turns time left on one plan into time on another, by their monthly prices
// (gold → diamond keeps less time, diamond → gold more). Unknown prices (tiers granted by the admin) give 0.
func convertRemaining(fromTier, toTier string, left time.Duration) time.Duration {
	if left <= 0 {
		return 0
	}
	var from, to models.Plan
	if database.DB.Where("LOWER(tier) = ?", strings.ToLower(fromTier)).First(&from).Error != nil ||
		database.DB.Where("LOWER(tier) = ?", strings.ToLower(toTier)).First(&to).Error != nil ||
		from.MonthlyPrice <= 0 || to.MonthlyPrice <= 0 {
		return 0
	}
	return time.Duration(float64(left) * from.MonthlyPrice / to.MonthlyPrice)
}

// handleSubscriptionEnded: the Asaas subscription of the user was deleted/inactivated. The renewal stops;
// the paid time stays until the expiry date. Old subscriptions (replaced by a plan change) are ignored.
func handleSubscriptionEnded(c *fiber.Ctx, subscriptionID string) error {
	if subscriptionID == "" {
		return c.JSON(fiber.Map{"status": "ignored"})
	}
	var user models.User
	if database.DB.Where("asaas_subscription_id = ?", subscriptionID).First(&user).Error != nil {
		return c.JSON(fiber.Map{"status": "ignored", "reason": "not the current subscription"})
	}
	now := time.Now()
	database.DB.Model(&models.User{}).Where("id = ?", user.ID).Updates(map[string]any{"asaas_subscription_id": "", "subscription_canceled_at": now})
	fmt.Printf("[asaas] user %d subscription %s ended; plan kept until %v\n", user.ID, subscriptionID, user.SubscriptionExpiresAt)
	BroadcastUpdate(user.ID)
	return c.JSON(fiber.Map{"status": "ok"})
}

// ExpireOverduePlans removes the paid plans (users with an Asaas customer) whose expiry plus the grace
// period passed: unpaid renewals, canceled subscriptions. Plans granted by the admin are not touched.
func ExpireOverduePlans(now time.Time) int {
	var users []models.User
	database.DB.Where("subscription_status = ? AND subscription_plan NOT IN ? AND subscription_expires_at IS NOT NULL AND subscription_expires_at < ? AND asaas_customer_id <> '' AND asaas_customer_id IS NOT NULL",
		"active", []string{"", "none", "free"}, now.Add(-models.AdFreeGracePeriod)).Find(&users)
	for _, u := range users {
		database.DB.Model(&models.User{}).Where("id = ?", u.ID).Updates(map[string]any{
			"subscription_status": "inactive", "subscription_plan": "none", "storage_limit": models.GetPlanStorageLimit("free"),
		})
		fmt.Printf("[asaas] user %d plan %s expired (%s)\n", u.ID, u.SubscriptionPlan, u.SubscriptionExpiresAt.Format(time.RFC3339))
		BroadcastUpdate(u.ID)
	}
	return len(users)
}

// StartPlanExpiry checks expired paid plans every hour.
func StartPlanExpiry(ctx context.Context) {
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		ExpireOverduePlans(time.Now())
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				ExpireOverduePlans(time.Now())
			}
		}
	}()
}

// PlanFromPaymentValue maps a subscription charge value to (tier, months). It matches the current
// storefront prices in the database first (monthly or yearly, so admin price changes keep working),
// then known price ranges, which also cover the previous prices (9.99/29.90/49.90 and 10x yearly).
func PlanFromPaymentValue(val float64) (string, int, bool) {
	if database.DB != nil {
		var plans []models.Plan
		database.DB.Find(&plans)
		for _, p := range plans {
			if !IsShowcaseTier(p.Tier) {
				continue
			}
			if p.MonthlyPrice > 0 && samePrice(val, p.MonthlyPrice) {
				return strings.ToLower(p.Tier), 1, true
			}
			if p.YearlyPrice > 0 && samePrice(val, p.YearlyPrice) {
				return strings.ToLower(p.Tier), 12, true
			}
		}
	}
	switch {
	case val > 8 && val < 20: // 9.99 (old) / 15
		return "silver", 1, true
	case val >= 20 && val < 40: // 29.90 (old) / 30
		return "gold", 1, true
	case val >= 40 && val < 60: // 49.90 (old) / 50
		return "diamond", 1, true
	case val > 90 && val < 160: // 99.90 (old) / 150
		return "silver", 12, true
	case val > 290 && val < 310: // 299.90 (old) / 300
		return "gold", 12, true
	case val > 490 && val < 510: // 499.90 (old) / 500
		return "diamond", 12, true
	}
	return "", 0, false
}

// Helper
func contains(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}
