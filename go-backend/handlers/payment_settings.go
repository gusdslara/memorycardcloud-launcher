package handlers

// Asaas connection of the superadmin (/admin → Pagamentos): environment (sandbox or production), API key and
// webhook token. Stored in bot_settings ("asaas") and never returned by the API: the panel only sees a hint
// of the key. Without anything saved there, the .env values are used (ASAAS_API_KEY, ASAAS_API_URL,
// ASAAS_WEBHOOK_AccessToken).

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"strings"
	"time"

	"go-backend/database"
	"go-backend/internal/payment"
	"go-backend/models"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm/clause"
)

const asaasSettingsKey = "asaas"

type asaasStored struct {
	Env          string `json:"env,omitempty"`
	APIKey       string `json:"apiKey,omitempty"`
	WebhookToken string `json:"webhookToken,omitempty"`
}

// AsaasConfig is the connection in use.
type AsaasConfig struct {
	Env          string // "production" | "sandbox"
	APIKey       string
	WebhookToken string
	KeySource    string // "admin" | "env" | ""
	TokenSource  string // "admin" | "env" | ""
	UpdatedAt    *time.Time
}

// AsaasWebhookEvents are the events the backend handles.
var AsaasWebhookEvents = []string{
	"PAYMENT_CONFIRMED", "PAYMENT_RECEIVED", "PAYMENT_OVERDUE", "PAYMENT_REFUNDED",
	"PAYMENT_CHARGEBACK_REQUESTED", "SUBSCRIPTION_DELETED", "SUBSCRIPTION_INACTIVATED",
}

var asaasPaymentOnlyEvents = AsaasWebhookEvents[:5]

func loadAsaasStored() (asaasStored, *time.Time) {
	var st asaasStored
	if database.DB == nil {
		return st, nil
	}
	var row models.BotSetting
	if database.DB.Where("key = ?", asaasSettingsKey).Limit(1).Find(&row).RowsAffected == 0 {
		return st, nil
	}
	json.Unmarshal([]byte(row.Value), &st)
	t := row.UpdatedAt
	return st, &t
}

func saveAsaasStored(st asaasStored) error {
	b, _ := json.Marshal(st)
	return database.DB.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "key"}}, DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"})}).
		Create(&models.BotSetting{Key: asaasSettingsKey, Value: string(b), UpdatedAt: time.Now()}).Error
}

func envFromAsaasURL(u string) string {
	u = strings.ToLower(strings.TrimSpace(u))
	switch {
	case u == "":
		return ""
	case strings.Contains(u, "sandbox"):
		return "sandbox"
	case strings.Contains(u, "api.asaas.com"):
		return "production"
	}
	return ""
}

// CurrentAsaas returns the connection in use: what the superadmin saved, else the .env.
func CurrentAsaas() AsaasConfig {
	st, at := loadAsaasStored()
	cfg := AsaasConfig{UpdatedAt: at}
	if st.APIKey != "" {
		cfg.APIKey, cfg.KeySource = st.APIKey, "admin"
	} else if k := strings.TrimSpace(os.Getenv("ASAAS_API_KEY")); k != "" {
		cfg.APIKey, cfg.KeySource = k, "env"
	}
	if st.WebhookToken != "" {
		cfg.WebhookToken, cfg.TokenSource = st.WebhookToken, "admin"
	} else if tk := strings.TrimSpace(os.Getenv("ASAAS_WEBHOOK_AccessToken")); tk != "" {
		cfg.WebhookToken, cfg.TokenSource = tk, "env"
	}
	switch {
	case st.Env == "production" || st.Env == "sandbox":
		cfg.Env = st.Env
	case envFromAsaasURL(os.Getenv("ASAAS_API_URL")) != "":
		cfg.Env = envFromAsaasURL(os.Getenv("ASAAS_API_URL"))
	case payment.KeyEnv(cfg.APIKey) != "":
		cfg.Env = payment.KeyEnv(cfg.APIKey)
	default:
		cfg.Env = "sandbox"
	}
	return cfg
}

// asaasClient is the client of the connection in use (false when no key is configured).
func asaasClient() (*payment.AsaasClient, bool) {
	cfg := CurrentAsaas()
	if cfg.APIKey == "" {
		return nil, false
	}
	return payment.NewAsaasClientFor(cfg.APIKey, cfg.Env), true
}

// validWebhookToken checks the asaas-access-token header (no token configured = open, as before).
func validWebhookToken(got string) bool {
	want := CurrentAsaas().WebhookToken
	if want == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func asaasWebhookURL() string {
	site := strings.TrimRight(strings.TrimSpace(os.Getenv("SITE_URL")), "/")
	if site == "" {
		site = "https://memorycard.cloud"
	}
	return site + "/api/webhooks/asaas"
}

func keyHint(k string) string {
	k = strings.TrimSpace(k)
	if len(k) < 8 {
		return ""
	}
	return "…" + k[len(k)-4:]
}

func randomToken(n int) string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	b := make([]byte, n)
	for i := range b {
		x, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		b[i] = chars[x.Int64()]
	}
	return string(b)
}

func envLabel(env string) string {
	if env == "production" {
		return "produção"
	}
	return "sandbox (testes)"
}

func asaasStatus() fiber.Map {
	cfg := CurrentAsaas()
	return fiber.Map{
		"env":               cfg.Env,
		"configured":        cfg.APIKey != "",
		"key_source":        cfg.KeySource,
		"key_hint":          keyHint(cfg.APIKey),
		"key_env":           payment.KeyEnv(cfg.APIKey),
		"webhook_token_set": cfg.WebhookToken != "",
		"token_source":      cfg.TokenSource,
		"webhook_url":       asaasWebhookURL(),
		"webhook_events":    AsaasWebhookEvents,
		"updated_at":        cfg.UpdatedAt,
	}
}

// AdminGetPayments: GET /api/admin/payments. Never returns the key or the token.
func AdminGetPayments(c *fiber.Ctx) error {
	return c.JSON(asaasStatus())
}

// AdminUpdatePayments: PUT /api/admin/payments {env, api_key?, webhook_token?, generate_webhook_token?, reset?}.
// A new key is tested against the chosen environment before it is saved.
func AdminUpdatePayments(c *fiber.Ctx) error {
	var req struct {
		Env                  string `json:"env"`
		APIKey               string `json:"api_key"`
		WebhookToken         string `json:"webhook_token"`
		GenerateWebhookToken bool   `json:"generate_webhook_token"`
		Reset                bool   `json:"reset"`
	}
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Pedido inválido"})
	}
	if req.Reset {
		if err := database.DB.Where("key = ?", asaasSettingsKey).Delete(&models.BotSetting{}).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Não foi possível apagar"})
		}
		return c.JSON(asaasStatus())
	}

	st, _ := loadAsaasStored()
	cur := CurrentAsaas()
	env := strings.ToLower(strings.TrimSpace(req.Env))
	if env == "" {
		env = cur.Env
	}
	if env != "production" && env != "sandbox" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Ambiente inválido (production ou sandbox)"})
	}
	key := strings.TrimSpace(req.APIKey)
	if strings.ContainsAny(key, " \t\r\n") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "A chave não pode ter espaços"})
	}
	testKey := key
	if testKey == "" {
		testKey = cur.APIKey
	}
	if ke := payment.KeyEnv(testKey); ke != "" && ke != env {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": fmt.Sprintf("Essa chave é do ambiente %s, mas você escolheu %s.", envLabel(ke), envLabel(env))})
	}
	// Test whenever the key or the environment changes.
	if testKey != "" && (key != "" || env != cur.Env) {
		if _, err := payment.NewAsaasClientFor(testKey, env).Balance(); err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "O Asaas recusou a chave nesse ambiente: " + err.Error()})
		}
	}

	st.Env = env
	if key != "" {
		st.APIKey = key
	}
	if tk := strings.TrimSpace(req.WebhookToken); tk != "" {
		if len(tk) < 32 || strings.ContainsAny(tk, " \t\r\n") {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "O token do webhook precisa de 32 caracteres ou mais, sem espaços"})
		}
		st.WebhookToken = tk
	} else if req.GenerateWebhookToken {
		st.WebhookToken = randomToken(40)
	}
	if err := saveAsaasStored(st); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Não foi possível salvar"})
	}
	return c.JSON(asaasStatus())
}

func findOurWebhook(cl *payment.AsaasClient) (*payment.Webhook, error) {
	hooks, err := cl.ListWebhooks()
	if err != nil {
		return nil, err
	}
	url := asaasWebhookURL()
	for i := range hooks {
		if strings.TrimRight(hooks[i].URL, "/") == url {
			return &hooks[i], nil
		}
	}
	return nil, nil
}

func webhookView(w *payment.Webhook) fiber.Map {
	if w == nil {
		return fiber.Map{"found": false}
	}
	return fiber.Map{"found": true, "enabled": w.Enabled, "interrupted": w.Interrupted, "events": w.Events, "url": w.URL}
}

// AdminTestPayments: POST /api/admin/payments/test. Balance, account name and the state of our webhook.
func AdminTestPayments(c *fiber.Ctx) error {
	cfg := CurrentAsaas()
	cl, ok := asaasClient()
	if !ok {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Nenhuma chave do Asaas configurada"})
	}
	bal, err := cl.Balance()
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"ok": false, "message": "O Asaas recusou a conexão: " + err.Error()})
	}
	out := fiber.Map{"ok": true, "env": cfg.Env, "balance": bal, "account_name": cl.AccountName()}
	if w, err := findOurWebhook(cl); err != nil {
		out["webhook"] = fiber.Map{"error": err.Error()}
	} else {
		out["webhook"] = webhookView(w)
	}
	return c.JSON(out)
}

// AdminSetupPaymentsWebhook: POST /api/admin/payments/webhook. Creates (or fixes) the webhook of this site
// in the Asaas account, with the events the backend handles and the token it checks.
func AdminSetupPaymentsWebhook(c *fiber.Ctx) error {
	cl, ok := asaasClient()
	if !ok {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"message": "Nenhuma chave do Asaas configurada"})
	}
	st, _ := loadAsaasStored()
	token := CurrentAsaas().WebhookToken
	if len(token) < 32 {
		// Asaas asks for 32+ characters: a shorter .env token is replaced by a new one, saved here.
		token = randomToken(40)
		st.WebhookToken = token
		if st.Env == "" {
			st.Env = CurrentAsaas().Env
		}
		if err := saveAsaasStored(st); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "Não foi possível salvar o token"})
		}
	}
	email := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	if email == "" {
		var me models.User
		if database.DB.Select("email").First(&me, callerID(c)).Error == nil {
			email = me.Email
		}
	}
	existing, err := findOurWebhook(cl)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"message": "Não foi possível ler os webhooks do Asaas: " + err.Error()})
	}
	w := payment.Webhook{
		Name: "MemoryCard.cloud", URL: asaasWebhookURL(), Email: email, Enabled: true, Interrupted: false,
		APIVersion: 3, AuthToken: token, SendType: "SEQUENTIALLY", Events: AsaasWebhookEvents,
	}
	if existing != nil {
		w.ID = existing.ID
	}
	note := ""
	saved, err := cl.SaveWebhook(w)
	if err != nil {
		// Accounts without the subscription events: keep the payment ones (cancelations still work from the app).
		w.Events = asaasPaymentOnlyEvents
		var err2 error
		if saved, err2 = cl.SaveWebhook(w); err2 != nil {
			return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"message": "O Asaas recusou o webhook: " + err.Error()})
		}
		note = "Os eventos de assinatura não foram aceitos pela conta; ficaram só os de pagamento."
	}
	return c.JSON(fiber.Map{"ok": true, "webhook": webhookView(saved), "note": note, "status": asaasStatus()})
}
