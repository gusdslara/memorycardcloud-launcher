package payment

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// AsaasURL overrides the Asaas API base (tests point it at a fake server). When empty, the client's
// BaseURL is used (the environment chosen in /admin → Pagamentos), then ASAAS_API_URL, then the sandbox.
var AsaasURL = ""

// API bases of the two Asaas environments.
const (
	SandboxURL    = "https://sandbox.asaas.com/api/v3"
	ProductionURL = "https://api.asaas.com/v3"
)

func apiBase() string {
	if u := strings.TrimSpace(os.Getenv("ASAAS_API_URL")); u != "" {
		return strings.TrimRight(u, "/")
	}
	return SandboxURL
}

type AsaasClient struct {
	APIKey string
	// BaseURL of the API; empty = ASAAS_API_URL, else the sandbox. AsaasURL (tests) wins over both.
	BaseURL string
}

func NewAsaasClient(apiKey string) *AsaasClient {
	return &AsaasClient{APIKey: apiKey}
}

// NewAsaasClientFor talks to the given environment ("production" or "sandbox").
func NewAsaasClientFor(apiKey, env string) *AsaasClient {
	return &AsaasClient{APIKey: apiKey, BaseURL: EnvURL(env)}
}

// EnvURL is the API base of an environment ("production" or anything else = sandbox).
func EnvURL(env string) string {
	if strings.EqualFold(strings.TrimSpace(env), "production") {
		return ProductionURL
	}
	return SandboxURL
}

// KeyEnv tells the environment of an Asaas API key by its prefix ($aact_prod_ / $aact_hmlg_), "" when unknown.
func KeyEnv(key string) string {
	k := strings.TrimSpace(key)
	switch {
	case strings.HasPrefix(k, "$aact_prod_"):
		return "production"
	case strings.HasPrefix(k, "$aact_hmlg_"):
		return "sandbox"
	}
	return ""
}

func (c *AsaasClient) base() string {
	if AsaasURL != "" {
		return strings.TrimRight(AsaasURL, "/")
	}
	if c.BaseURL != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return apiBase()
}

var httpClient = &http.Client{Timeout: 30 * time.Second}

// do sends a JSON request and decodes a 2xx answer into out (when not nil).
func (c *AsaasClient) do(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base()+path, body)
	if err != nil {
		return err
	}
	c.setHeaders(req)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &APIError{Status: resp.StatusCode, Body: asaasErrorText(respBody)}
	}
	if out != nil && len(respBody) > 0 {
		return json.Unmarshal(respBody, out)
	}
	return nil
}

// APIError is a non-2xx answer of Asaas.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string { return fmt.Sprintf("Asaas %d: %s", e.Status, e.Body) }

// asaasErrorText keeps the readable part of an Asaas error ({"errors":[{"description":...}]}).
func asaasErrorText(b []byte) string {
	var e struct {
		Errors []struct {
			Description string `json:"description"`
		} `json:"errors"`
	}
	if json.Unmarshal(b, &e) == nil && len(e.Errors) > 0 {
		parts := make([]string, 0, len(e.Errors))
		for _, x := range e.Errors {
			parts = append(parts, x.Description)
		}
		return strings.Join(parts, "; ")
	}
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300]
	}
	if s == "" {
		return "sem resposta"
	}
	return s
}

// Balance returns the account balance (GET /finance/balance): the cheapest call to check a key.
func (c *AsaasClient) Balance() (float64, error) {
	var out struct {
		Balance float64 `json:"balance"`
	}
	err := c.do("GET", "/finance/balance", nil, &out)
	return out.Balance, err
}

// AccountName returns the commercial name of the account (best effort, "" when not available).
func (c *AsaasClient) AccountName() string {
	var out struct {
		CompanyName string `json:"companyName"`
		Name        string `json:"name"`
	}
	if c.do("GET", "/myAccount/commercialInfo", nil, &out) != nil {
		return ""
	}
	if out.CompanyName != "" {
		return out.CompanyName
	}
	return out.Name
}

// Webhook of the Asaas account (API v3 /webhooks).
type Webhook struct {
	ID          string   `json:"id,omitempty"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	Email       string   `json:"email"`
	Enabled     bool     `json:"enabled"`
	Interrupted bool     `json:"interrupted"`
	APIVersion  int      `json:"apiVersion,omitempty"`
	AuthToken   string   `json:"authToken,omitempty"`
	SendType    string   `json:"sendType"`
	Events      []string `json:"events"`
}

func (c *AsaasClient) ListWebhooks() ([]Webhook, error) {
	var out struct {
		Data []Webhook `json:"data"`
	}
	err := c.do("GET", "/webhooks", nil, &out)
	return out.Data, err
}

// SaveWebhook creates the webhook, or updates it when w.ID is set.
func (c *AsaasClient) SaveWebhook(w Webhook) (*Webhook, error) {
	id := w.ID
	w.ID = ""
	var out Webhook
	var err error
	if id == "" {
		err = c.do("POST", "/webhooks", w, &out)
	} else {
		err = c.do("PUT", "/webhooks/"+id, w, &out)
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

type CustomerRequest struct {
	Name          string `json:"name,omitempty"`
	CpfCnpj       string `json:"cpfCnpj,omitempty"`
	Email         string `json:"email,omitempty"`
	MobilePhone   string `json:"mobilePhone,omitempty"`
	PostalCode    string `json:"postalCode,omitempty"`
	Address       string `json:"address,omitempty"`
	AddressNumber string `json:"addressNumber,omitempty"`
	Complement    string `json:"complement,omitempty"`
	Province      string `json:"province,omitempty"`
	ExternalRef   string `json:"externalReference,omitempty"`
	Notification  bool   `json:"notificationDisabled"`
}

type CustomerResponse struct {
	ID string `json:"id"`
}

type PaymentRequest struct {
	Customer         string      `json:"customer"`
	BillingType      string      `json:"billingType"` // "PIX", "CREDIT_CARD", "BOLETO"
	Value            float64     `json:"value"`
	DueDate          string      `json:"dueDate"`
	InstallmentCount int         `json:"installmentCount,omitempty"`
	InstallmentValue float64     `json:"installmentValue,omitempty"`
	Description      string      `json:"description,omitempty"`
	ExternalRef      string      `json:"externalReference,omitempty"`
	CreditCard       *CreditCard `json:"creditCard,omitempty"`
	CreditCardHolder *CardHolder `json:"creditCardHolderInfo,omitempty"`
}

type CreditCard struct {
	HolderName  string `json:"holderName"`
	Number      string `json:"number"`
	ExpiryMonth string `json:"expiryMonth"`
	ExpiryYear  string `json:"expiryYear"`
	CCV         string `json:"ccv"`
}

type CardHolder struct {
	Name          string `json:"name"`
	Email         string `json:"email"`
	CpfCnpj       string `json:"cpfCnpj"`
	PostalCode    string `json:"postalCode"`
	AddressNumber string `json:"addressNumber"`
	Phone         string `json:"phone,omitempty"`
	MobilePhone   string `json:"mobilePhone,omitempty"`
}

type PaymentResponse struct {
	ID          string  `json:"id"`
	Status      string  `json:"status"`
	InvoiceUrl  string  `json:"invoiceUrl,omitempty"`
	BankSlipUrl string  `json:"bankSlipUrl,omitempty"`
	PixQrCode   string  `json:"pixQrCode,omitempty"` // Sometimes delivered differently for PIX
	Value       float64 `json:"value"`
}

func (c *AsaasClient) CreateCustomer(req CustomerRequest) (string, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return "", err
	}

	reqHttp, err := http.NewRequest("POST", fmt.Sprintf("%s/customers", c.base()), bytes.NewBuffer(body))
	if err != nil {
		return "", err
	}

	c.setHeaders(reqHttp)

	client := httpClient
	resp, err := client.Do(reqHttp)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("failed to create customer: %s", string(respBody))
	}

	var result CustomerResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", err
	}

	return result.ID, nil
}

func (c *AsaasClient) UpdateCustomer(customerID string, req CustomerRequest) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}

	reqHttp, err := http.NewRequest("POST", fmt.Sprintf("%s/customers/%s", c.base(), customerID), bytes.NewBuffer(body))
	if err != nil {
		return err
	}

	c.setHeaders(reqHttp)

	client := httpClient
	resp, err := client.Do(reqHttp)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to update customer: %s", string(respBody))
	}

	return nil
}

func (c *AsaasClient) CreatePayment(req PaymentRequest) (*PaymentResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	reqHttp, err := http.NewRequest("POST", fmt.Sprintf("%s/payments", c.base()), bytes.NewBuffer(body))
	if err != nil {
		return nil, err
	}

	c.setHeaders(reqHttp)

	client := httpClient
	resp, err := client.Do(reqHttp)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("failed to create payment: %s", string(respBody))
	}

	var result PaymentResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, err
	}

	// If it's PIX, we might need extra call to get QR Code, but typically 'status' and 'invoiceUrl' are returned.
	// For direct PIX data, Asaas has a separate endpoint: GET /payments/{id}/pixQrCode

	return &result, nil
}

// SubscriptionRequest defines the payload for creating a subscription
type SubscriptionRequest struct {
	Customer         string      `json:"customer"`
	BillingType      string      `json:"billingType"` // "PIX", "CREDIT_CARD", "BOLETO"
	Value            float64     `json:"value"`
	NextDueDate      string      `json:"nextDueDate"`
	Cycle            string      `json:"cycle"` // "MONTHLY", "YEARLY"
	InstallmentCount int         `json:"installmentCount,omitempty"`
	InstallmentValue float64     `json:"installmentValue,omitempty"`
	Description      string      `json:"description,omitempty"`
	ExternalRef      string      `json:"externalReference,omitempty"`
	CreditCard       *CreditCard `json:"creditCard,omitempty"`
	CreditCardHolder *CardHolder `json:"creditCardHolderInfo,omitempty"`
}

// SubscriptionResponse defines the response after creating a subscription
type SubscriptionResponse struct {
	ID          string  `json:"id"`
	Status      string  `json:"status"` // "ACTIVE", "EXPIRED"
	Value       float64 `json:"value"`
	Description string  `json:"description"`
	Cycle       string  `json:"cycle"`
	BillingType string  `json:"billingType"`
	DateCreated string  `json:"dateCreated"`
	NextDueDate string  `json:"nextDueDate"`
}

func (c *AsaasClient) CreateSubscription(req SubscriptionRequest) (*SubscriptionResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	reqHttp, err := http.NewRequest("POST", fmt.Sprintf("%s/subscriptions", c.base()), bytes.NewBuffer(body))
	if err != nil {
		return nil, err
	}

	c.setHeaders(reqHttp)

	client := httpClient
	resp, err := client.Do(reqHttp)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("failed to create subscription: %s", string(respBody))
	}

	var result SubscriptionResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AsaasClient) GetSubscription(id string) (*SubscriptionResponse, error) {
	reqHttp, err := http.NewRequest("GET", fmt.Sprintf("%s/subscriptions/%s", c.base(), id), nil)
	if err != nil {
		return nil, err
	}

	c.setHeaders(reqHttp)

	client := httpClient
	resp, err := client.Do(reqHttp)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get subscription: %s", string(respBody))
	}

	var result SubscriptionResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

func (c *AsaasClient) DeleteSubscription(id string) error {
	return c.do("DELETE", "/subscriptions/"+id, nil, nil)
}

func (c *AsaasClient) ListSubscriptionPayments(subscriptionId string) ([]PaymentResponse, error) {
	reqHttp, err := http.NewRequest("GET", fmt.Sprintf("%s/subscriptions/%s/payments", c.base(), subscriptionId), nil)
	if err != nil {
		return nil, err
	}

	c.setHeaders(reqHttp)

	client := httpClient
	resp, err := client.Do(reqHttp)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to list subscription payments: %s", string(respBody))
	}

	type ListPaymentResponse struct {
		Data []PaymentResponse `json:"data"`
	}

	var result ListPaymentResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, err
	}

	return result.Data, nil
}

func (c *AsaasClient) GetPixQrCode(paymentId string) (string, string, error) {
	reqHttp, err := http.NewRequest("GET", fmt.Sprintf("%s/payments/%s/pixQrCode", c.base(), paymentId), nil)
	if err != nil {
		return "", "", err
	}

	c.setHeaders(reqHttp)

	client := httpClient
	resp, err := client.Do(reqHttp)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("failed to get pix qrcode: %s", string(respBody))
	}

	type PixResponse struct {
		EncodedImage string `json:"encodedImage"`
		Payload      string `json:"payload"`
	}

	var result PixResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", "", err
	}

	return result.EncodedImage, result.Payload, nil
}

func (c *AsaasClient) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("access_token", c.APIKey)
}
