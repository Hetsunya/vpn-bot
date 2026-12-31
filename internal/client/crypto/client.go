// Package crypto implements the Crypto Pay HTTP API client.
package crypto

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/shopspring/decimal"

	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
)

type Client struct {
	appID      int64
	verified   atomic.Bool
	baseURL    string
	apiToken   string
	httpClient *http.Client
}

func (c *Client) Method() payment.Method {
	return payment.Method{Account: c.account(), ID: "cryptobot", Name: "Crypto Bot", Currency: "USDT", ReturnButton: true, Instructions: "Оплатите счёт в Crypto Bot. Нажмите «Вернуться» или проверьте оплату здесь."}
}

func (c *Client) Lookup(ctx context.Context, id string) (*model.PaymentConfirmation, error) {
	numeric, err := strconv.ParseInt(id, 10, 64)
	if err != nil || numeric <= 0 {
		return nil, errors.New("invalid invoice ID")
	}
	inv, err := c.GetInvoiceContext(ctx, numeric)
	if err != nil {
		return nil, err
	}
	amount, err := decimal.NewFromString(inv.Amount)
	if err != nil {
		return nil, errors.New("invalid invoice amount")
	}
	out := &model.PaymentConfirmation{ProviderPaymentID: strconv.FormatInt(inv.InvoiceID, 10), Asset: inv.Asset, Amount: amount, Reference: inv.Payload}
	switch inv.Status {
	case "active":
		out.Status = model.Awaiting
	case "paid":
		out.Status = model.Confirmed
	case "expired":
		out.Status = model.Expired
	default:
		return nil, errors.New("unknown invoice status")
	}
	if strings.HasPrefix(inv.Payload, "{") {
		var legacy struct {
			User int64 `json:"tg_id"`
			Days int   `json:"duration_days"`
		}
		if err := json.Unmarshal([]byte(inv.Payload), &legacy); err != nil {
			return nil, errors.New("invalid legacy payload")
		}
		out.LegacyUser, out.LegacyDays = legacy.User, legacy.Days
	}
	return out, nil
}

func (c *Client) VerifyWebhook(h http.Header, body []byte) (string, error) {
	sig, err := hex.DecodeString(h.Get("Crypto-Pay-API-Signature"))
	key := sha256.Sum256([]byte(c.apiToken))
	mac := hmac.New(sha256.New, key[:])
	mac.Write(body)
	if err != nil || c.apiToken == "" || !hmac.Equal(sig, mac.Sum(nil)) {
		return "", errors.New("invalid webhook signature")
	}
	var event struct {
		Type    string  `json:"update_type"`
		Payload Invoice `json:"payload"`
	}
	if json.Unmarshal(body, &event) != nil || event.Type != "invoice_paid" || event.Payload.Status != "paid" || event.Payload.InvoiceID <= 0 {
		return "", errors.New("invalid webhook event")
	}
	return strconv.FormatInt(event.Payload.InvoiceID, 10), nil
}

// Invoice is the part of a Crypto Pay invoice needed by the application.
type Invoice struct {
	InvoiceID  int64      `json:"invoice_id"`
	Status     string     `json:"status"`
	Asset      string     `json:"asset"`
	Amount     string     `json:"amount"`
	Payload    string     `json:"payload"`
	Expiration *time.Time `json:"expiration_date"`
	PayURL     string     `json:"bot_invoice_url"`
}

func NewClient(baseURL, apiToken string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), apiToken: apiToken, httpClient: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Client) Create(ctx context.Context, r payment.Request) (payment.Invoice, error) {
	if err := c.CheckAccount(ctx); err != nil {
		return payment.Invoice{}, err
	}
	fields := map[string]any{"asset": r.Currency, "amount": r.Amount.StringFixed(2), "description": "VPN Subscription", "payload": r.Reference, "expires_in": 3600}
	if r.ReturnURL != "" {
		fields["paid_btn_name"] = "callback"
		fields["paid_btn_url"] = r.ReturnURL
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return payment.Invoice{}, err
	}
	var response struct {
		OK     bool    `json:"ok"`
		Result Invoice `json:"result"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/createInvoice", body, &response); err != nil {
		return payment.Invoice{}, err
	}
	inv := response.Result
	value, parseErr := decimal.NewFromString(inv.Amount)
	if !response.OK || inv.InvoiceID <= 0 || inv.Payload != r.Reference || inv.Asset != r.Currency || parseErr != nil || !value.Equal(r.Amount) || inv.Status != "active" {
		return payment.Invoice{}, errors.New("invoice creation rejected")
	}
	return payment.Invoice{ID: strconv.FormatInt(inv.InvoiceID, 10), URL: inv.PayURL, ExpiresAt: inv.Expiration}, nil
}

func (c *Client) GetInvoiceContext(ctx context.Context, invoiceID int64) (*Invoice, error) {
	if err := c.CheckAccount(ctx); err != nil {
		return nil, err
	}
	path := "/getInvoices?invoice_ids=" + url.QueryEscape(strconv.FormatInt(invoiceID, 10))
	var response struct {
		OK        bool            `json:"ok"`
		Result    json.RawMessage `json:"result"`
		Error     string          `json:"error"`
		ErrorCode int             `json:"error_code"`
	}
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &response); err != nil {
		return nil, fmt.Errorf("get invoice: %w", err)
	}
	if !response.OK {
		return nil, fmt.Errorf("get invoice: API error %d", response.ErrorCode)
	}

	items, err := decodeInvoiceItems(response.Result)
	if err != nil {
		return nil, fmt.Errorf("decode invoices: %w", err)
	}
	if len(items) != 1 || items[0].InvoiceID != invoiceID {
		return nil, errors.New("ambiguous invoice response")
	}
	return &items[0], nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body []byte, destination any) error {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Crypto-Pay-API-Token", c.apiToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return errors.New("provider request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("provider HTTP status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(destination); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func decodeInvoiceItems(raw json.RawMessage) ([]Invoice, error) {
	var items []Invoice
	if err := json.Unmarshal(raw, &items); err == nil {
		return items, nil
	}
	var result struct {
		Items []Invoice `json:"items"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result.Items, nil
}

func NewAccountClient(url, token string, id int64) *Client {
	c := NewClient(url, token)
	c.appID = id
	return c
}
func (c *Client) account() string { return c.baseURL + "#" + strconv.FormatInt(c.appID, 10) }
func (c *Client) CheckAccount(ctx context.Context) error {
	if c.verified.Load() {
		return nil
	}
	var res struct {
		OK     bool
		Result struct {
			ID int64 `json:"app_id"`
		}
	}
	if c.appID <= 0 || c.doJSON(ctx, "GET", "/getMe", nil, &res) != nil || !res.OK || res.Result.ID != c.appID {
		return errors.New("provider account verification failed")
	}
	c.verified.Store(true)
	return nil
}
func (c *Client) PaidPage(ctx context.Context, offset, count int) ([]string, error) {
	if err := c.CheckAccount(ctx); err != nil {
		return nil, err
	}
	var res struct {
		OK     bool
		Result json.RawMessage
	}
	path := fmt.Sprintf("/getInvoices?status=paid&offset=%d&count=%d", offset, count)
	if err := c.doJSON(ctx, "GET", path, nil, &res); err != nil {
		return nil, err
	}
	items, err := decodeInvoiceItems(res.Result)
	if !res.OK || err != nil || items == nil || len(items) > count {
		return nil, errors.New("invalid invoice history")
	}
	ids := make([]string, len(items))
	for i, v := range items {
		if v.Status != "paid" || v.InvoiceID <= 0 {
			return nil, errors.New("invalid history entry")
		}
		ids[i] = strconv.FormatInt(v.InvoiceID, 10)
	}
	return ids, nil
}
