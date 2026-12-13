package handlers

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/database"
	"go-backend/internal/payment"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
)

func subscriptionEvent(t *testing.T, app *fiber.App, event, subID string) {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"event": event, "subscription": map[string]any{"id": subID, "customer": "x"}})
	if code, out := call(t, app, "", "POST", "/api/webhooks/asaas", string(body)); code != 200 {
		t.Fatalf("%s: %d %v", event, code, out)
	}
}

func setupPaymentsApp(t *testing.T) (*fiber.App, *fakeAsaas) {
	t.Helper()
	app := setupPurchasesApp(t)
	app.Post("/api/subscription", AuthMiddleware(), Subscribe)
	app.Delete("/api/subscription", AuthMiddleware(), CancelSubscription)
	admin := app.Group("/api/admin", AuthMiddleware(), AdminMiddleware)
	admin.Get("/payments", AdminGetPayments)
	admin.Put("/payments", AdminUpdatePayments)
	admin.Post("/payments/test", AdminTestPayments)
	admin.Post("/payments/webhook", AdminSetupPaymentsWebhook)
	fake := &fakeAsaas{}
	srv := fake.serve(t)
	old := payment.AsaasURL
	payment.AsaasURL = srv.URL
	t.Cleanup(func() { payment.AsaasURL = old })
	t.Setenv("ASAAS_API_KEY", "test-key")
	t.Setenv("ASAAS_API_URL", "")
	return app, fake
}

func TestCardPaymentConfirmedThenReceivedCreditsOnce(t *testing.T) {
	app := setupPurchasesApp(t)
	u := models.User{Email: "card@example.com", AsaasCustomerID: "cus_c", SubscriptionPlan: "none", SubscriptionStatus: "inactive"}
	database.DB.Create(&u)
	desc := "Subscription gold monthly - MemoryCard.cloud"
	webhook(t, app, "PAYMENT_CONFIRMED", "pay_c1", "cus_c", "sub_c", "", desc, 30)
	first := *reload(t, u.ID).SubscriptionExpiresAt
	webhook(t, app, "PAYMENT_RECEIVED", "pay_c1", "cus_c", "sub_c", "", desc, 30)
	webhook(t, app, "PAYMENT_CONFIRMED", "pay_c1", "cus_c", "sub_c", "", desc, 30) // Asaas retry
	got := reload(t, u.ID)
	if !got.SubscriptionExpiresAt.Equal(first) {
		t.Fatalf("same payment extended twice: %v → %v", first, got.SubscriptionExpiresAt)
	}
	if got.SubscriptionCycle != "monthly" || got.SubscriptionPlan != "gold" {
		t.Fatalf("plan: %+v", got)
	}
	// The next month's payment does extend.
	webhook(t, app, "PAYMENT_CONFIRMED", "pay_c2", "cus_c", "sub_c", "", desc, 30)
	if got := reload(t, u.ID); !got.SubscriptionExpiresAt.Equal(first.AddDate(0, 1, 0)) {
		t.Fatalf("renewal: %v, want %v", got.SubscriptionExpiresAt, first.AddDate(0, 1, 0))
	}
}

func TestOverdueKeepsPlanUntilExpiryAndGrace(t *testing.T) {
	app := setupPurchasesApp(t)
	exp := time.Now().Add(24 * time.Hour)
	u := models.User{Email: "late@example.com", AsaasCustomerID: "cus_l", SubscriptionPlan: "silver", SubscriptionStatus: "active", SubscriptionExpiresAt: &exp}
	database.DB.Create(&u)
	webhook(t, app, "PAYMENT_OVERDUE", "pay_l", "cus_l", "sub_l", "", "Subscription silver monthly - MemoryCard.cloud", 15)
	if got := reload(t, u.ID); got.SubscriptionStatus != "active" {
		t.Fatal("overdue must not cut the plan before the expiry")
	}
	if n := ExpireOverduePlans(exp.Add(time.Hour)); n != 0 {
		t.Fatal("grace period not respected")
	}
	if n := ExpireOverduePlans(exp.Add(models.AdFreeGracePeriod + time.Hour)); n != 1 {
		t.Fatal("plan should expire after the grace period")
	}
	// Admin-granted plans (no Asaas customer) are not touched.
	adminExp := time.Now().Add(-30 * 24 * time.Hour)
	g := models.User{Email: "gift@example.com", SubscriptionPlan: "gold", SubscriptionStatus: "active", SubscriptionExpiresAt: &adminExp}
	database.DB.Create(&g)
	ExpireOverduePlans(time.Now())
	if reload(t, g.ID).SubscriptionStatus != "active" {
		t.Fatal("admin-granted plan was expired")
	}
}

func TestPlanChangeKeepsValueOfTimeLeft(t *testing.T) {
	app := setupPurchasesApp(t)
	var silver, gold models.Plan
	database.DB.Where("tier = ?", "silver").First(&silver)
	database.DB.Where("tier = ?", "gold").First(&gold)
	exp := time.Now().Add(20 * 24 * time.Hour)
	u := models.User{Email: "up@example.com", AsaasCustomerID: "cus_u", SubscriptionPlan: "silver", SubscriptionStatus: "active", SubscriptionExpiresAt: &exp}
	database.DB.Create(&u)
	before := time.Now()
	webhook(t, app, "PAYMENT_CONFIRMED", "pay_u", "cus_u", "sub_u2", "sub:1:gold:monthly", "Subscription gold monthly - MemoryCard.cloud", gold.MonthlyPrice)
	got := reload(t, u.ID)
	credit := time.Duration(float64(20*24*time.Hour) * silver.MonthlyPrice / gold.MonthlyPrice)
	want := before.AddDate(0, 1, 0).Add(credit)
	if got.SubscriptionPlan != "gold" || got.SubscriptionExpiresAt.Sub(want).Abs() > time.Minute {
		t.Fatalf("upgrade: plan=%s exp=%v want≈%v", got.SubscriptionPlan, got.SubscriptionExpiresAt, want)
	}
}

func TestWebhookRejectsWrongToken(t *testing.T) {
	app := setupPurchasesApp(t)
	t.Setenv("ASAAS_WEBHOOK_AccessToken", "segredo-certo")
	req := httptest.NewRequest("POST", "/api/webhooks/asaas", bytes.NewBufferString(`{"event":"PAYMENT_CONFIRMED"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("asaas-access-token", "errado")
	resp, _ := app.Test(req)
	if resp.StatusCode != 401 {
		t.Fatalf("wrong token: %d", resp.StatusCode)
	}
}

func TestSubscribeCheckoutAndCancel(t *testing.T) {
	app, fake := setupPaymentsApp(t)
	u := models.User{Email: "plano@example.com", Name: "Pessoa"}
	database.DB.Create(&u)
	tok := createRomTestToken(u.ID)

	if code, _ := call(t, app, "", "POST", "/api/subscription", `{"tier":"gold"}`); code != 401 {
		t.Fatalf("no token: %d", code)
	}
	if code, out := call(t, app, tok, "POST", "/api/subscription", `{"tier":"gold","period":"monthly","billingType":"PIX"}`); code != 422 || out["code"] != "cpf_required" {
		t.Fatalf("cpf: %d %v", code, out)
	}
	if code, _ := call(t, app, tok, "POST", "/api/subscription", `{"tier":"exclusive","cpfCnpj":"52998224725"}`); code != 400 {
		t.Fatalf("exclusive tier must not be sold: %d", code)
	}
	code, out := call(t, app, tok, "POST", "/api/subscription", `{"tier":"gold","period":"monthly","billingType":"PIX","cpfCnpj":"52998224725"}`)
	if code != 200 || out["pix_qrcode"] != "PIXCODE" || out["subscription_id"] != "sub_1" || out["payment_id"] != "pay_sub_1" {
		t.Fatalf("subscribe: %d %v", code, out)
	}
	s := fake.subscriptions[0]
	if s["cycle"] != "MONTHLY" || s["billingType"] != "PIX" || !strings.HasPrefix(s["externalReference"].(string), "sub:") || s["customer"] != "cus_new" {
		t.Fatalf("subscription sent: %v", s)
	}
	if _, ok := s["installmentCount"]; ok {
		t.Fatal("subscriptions do not take installments")
	}

	// Paid: plan active. Same plan again is refused; a plan change creates a new one and cancels the old.
	webhook(t, app, "PAYMENT_CONFIRMED", "pay_sub_1", "cus_new", "sub_1", "", "Subscription gold monthly - MemoryCard.cloud", 30)
	if code, out := call(t, app, tok, "POST", "/api/subscription", `{"tier":"gold","period":"monthly"}`); code != 409 {
		t.Fatalf("same plan: %d %v", code, out)
	}
	code, out = call(t, app, tok, "POST", "/api/subscription", `{"tier":"diamond","period":"yearly"}`)
	if code != 200 || out["invoice_url"] != "https://asaas.test/i/sub_2" {
		t.Fatalf("change: %d %v", code, out)
	}
	if fake.subscriptions[1]["billingType"] != "UNDEFINED" || len(fake.deleted) != 1 || fake.deleted[0] != "sub_1" {
		t.Fatalf("change: billing=%v deleted=%v", fake.subscriptions[1]["billingType"], fake.deleted)
	}
	// The old subscription's deletion event does not touch the new one.
	subscriptionEvent(t, app, "SUBSCRIPTION_DELETED", "sub_1")
	if got := reload(t, u.ID); got.AsaasSubscriptionID != "sub_2" || got.SubscriptionCanceledAt != nil {
		t.Fatalf("old subscription event: %+v", got)
	}

	// Cancel: renewal stops in Asaas, plan kept.
	code, out = call(t, app, tok, "DELETE", "/api/subscription", "")
	if code != 200 || fake.deleted[len(fake.deleted)-1] != "sub_2" {
		t.Fatalf("cancel: %d %v %v", code, out, fake.deleted)
	}
	got := reload(t, u.ID)
	if got.AsaasSubscriptionID != "" || got.SubscriptionCanceledAt == nil || got.SubscriptionStatus != "active" {
		t.Fatalf("after cancel: %+v", got)
	}
	if code, _ := call(t, app, tok, "DELETE", "/api/subscription", ""); code != 400 {
		t.Fatalf("second cancel: %d", code)
	}
}

func TestAdminPaymentsSettings(t *testing.T) {
	app, fake := setupPaymentsApp(t)
	admin := models.User{Email: "dono@example.com", IsAdmin: true}
	user := models.User{Email: "comum@example.com"}
	database.DB.Create(&admin)
	database.DB.Create(&user)
	tok := createRomTestToken(admin.ID)

	if code, _ := call(t, app, createRomTestToken(user.ID), "GET", "/api/admin/payments", ""); code != 403 && code != 401 {
		t.Fatalf("non-admin: %d", code)
	}
	// .env key, environment unknown → sandbox.
	code, out := call(t, app, tok, "GET", "/api/admin/payments", "")
	if code != 200 || out["key_source"] != "env" || out["env"] != "sandbox" || out["configured"] != true {
		t.Fatalf("status: %d %v", code, out)
	}

	// A production key in sandbox is refused before saving.
	prodKey := "$aact_prod_000MzkwODA2MWY2OGM3MWRlMDU2NWM3MzJlNzZmNGZhZGY6OjAwMDAwMDAwMDAwMDAwMDAwMDA6OiRhYWNoX2FiY2RlZmdo"
	if code, out := call(t, app, tok, "PUT", "/api/admin/payments", `{"env":"sandbox","api_key":"`+prodKey+`"}`); code != 400 || !strings.Contains(out["message"].(string), "produção") {
		t.Fatalf("mismatch: %d %v", code, out)
	}
	// Asaas refuses the key: not saved.
	fake.rejectKey = true
	if code, _ := call(t, app, tok, "PUT", "/api/admin/payments", `{"env":"production","api_key":"`+prodKey+`"}`); code != 400 {
		t.Fatalf("rejected key saved: %d", code)
	}
	fake.rejectKey = false
	code, out = call(t, app, tok, "PUT", "/api/admin/payments", `{"env":"production","api_key":"`+prodKey+`"}`)
	if code != 200 || out["env"] != "production" || out["key_source"] != "admin" || out["key_hint"] != "…Zmdo" {
		t.Fatalf("save: %d %v", code, out)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "aact_prod") {
		t.Fatal("the key leaked in the response")
	}
	if cfg := CurrentAsaas(); cfg.APIKey != prodKey || cfg.Env != "production" {
		t.Fatalf("config in use: %+v", cfg.Env)
	}

	code, out = call(t, app, tok, "POST", "/api/admin/payments/test", "")
	if code != 200 || out["balance"] != 12.5 || out["account_name"] != "Loja Teste" {
		t.Fatalf("test: %d %v", code, out)
	}

	// Webhook: created with a 32+ token (the short .env one is replaced) and our events; again = update.
	t.Setenv("ASAAS_WEBHOOK_AccessToken", "curto")
	code, out = call(t, app, tok, "POST", "/api/admin/payments/webhook", "")
	if code != 200 || len(fake.webhooks) != 1 {
		t.Fatalf("webhook: %d %v", code, out)
	}
	wh := fake.webhooks[0]
	token, _ := wh["authToken"].(string)
	if len(token) < 32 || token != CurrentAsaas().WebhookToken || !strings.HasSuffix(wh["url"].(string), "/api/webhooks/asaas") {
		t.Fatalf("webhook sent: %v", wh)
	}
	if code, _ := call(t, app, tok, "POST", "/api/admin/payments/webhook", ""); code != 200 || len(fake.webhooks) != 1 {
		t.Fatalf("second setup must update, not duplicate: %d", len(fake.webhooks))
	}
	raw, _ = json.Marshal(out)
	if strings.Contains(string(raw), token) {
		t.Fatal("the webhook token leaked")
	}

	// Reset goes back to the .env.
	if code, out := call(t, app, tok, "PUT", "/api/admin/payments", `{"reset":true}`); code != 200 || out["key_source"] != "env" {
		t.Fatalf("reset: %d %v", code, out)
	}
}

func TestSubscribeChargesDiscountedPriceAndPromoOnce(t *testing.T) {
	app, fake := setupPaymentsApp(t)
	database.DB.Model(&models.Plan{}).Where("tier = ?", "gold").Updates(map[string]any{"monthly_price": 30, "monthly_discount": 10})
	u := models.User{Email: "desc@example.com", CpfCnpj: "52998224725"}
	database.DB.Create(&u)
	tok := createRomTestToken(u.ID)
	if code, out := call(t, app, tok, "POST", "/api/subscription", `{"tier":"gold","period":"monthly"}`); code != 200 || out["value"] != 27.0 {
		t.Fatalf("discounted: %d %v", code, out)
	}
	if fake.subscriptions[0]["value"] != 27.0 {
		t.Fatalf("value sent: %v", fake.subscriptions[0]["value"])
	}

	// Silver monthly promo: free month once; a second time it is a normal paid subscription.
	database.DB.Model(&models.Plan{}).Where("tier = ?", "silver").Updates(map[string]any{"is_promo_active": true, "promo_ends_at": nil})
	v := models.User{Email: "promo@example.com", CpfCnpj: "52998224725"}
	database.DB.Create(&v)
	vt := createRomTestToken(v.ID)
	if code, out := call(t, app, vt, "POST", "/api/subscription", `{"tier":"silver","period":"monthly"}`); code != 200 || out["is_promo"] != true {
		t.Fatalf("promo: %d %v", code, out)
	}
	n := len(fake.subscriptions)
	if code, out := call(t, app, vt, "POST", "/api/subscription", `{"tier":"silver","period":"monthly"}`); code != 200 || out["is_promo"] == true || len(fake.subscriptions) != n+1 {
		t.Fatalf("second promo must be paid: %d %v", code, out)
	}
}

func TestPromoBonusMonthOnlyOnFirstPayment(t *testing.T) {
	app := setupPurchasesApp(t)
	u := models.User{Email: "bonus@example.com", AsaasCustomerID: "cus_bo", SubscriptionPlan: "none"}
	database.DB.Create(&u)
	desc := "Subscription silver yearly - MemoryCard.cloud (+1 Month Free)"
	before := time.Now()
	webhook(t, app, "PAYMENT_CONFIRMED", "pay_bo1", "cus_bo", "sub_bo", "", desc, 150)
	first := *reload(t, u.ID).SubscriptionExpiresAt
	if want := before.AddDate(0, 13, 0); first.Sub(want).Abs() > time.Minute {
		t.Fatalf("first payment: %v want %v", first, want)
	}
	webhook(t, app, "PAYMENT_CONFIRMED", "pay_bo2", "cus_bo", "sub_bo", "", desc, 150)
	if got := *reload(t, u.ID).SubscriptionExpiresAt; !got.Equal(first.AddDate(0, 12, 0)) {
		t.Fatalf("renewal must not get the bonus: %v", got)
	}
}
