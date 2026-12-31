package crypto

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
)

func TestInvoiceReturnAndLookup(t *testing.T) {
	const dest = "https://t.me/ExampleBot?start=pay_ref"
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Crypto-Pay-API-Token") != "test" {
			t.Error("wrong token")
		}
		switch r.URL.Path {
		case "/getMe":
			fmt.Fprint(w, `{"ok":true,"result":{"app_id":9}}`)
		case "/createInvoice":
			var fields map[string]any
			if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
				t.Error(err)
			}
			if r.Method != "POST" || fields["paid_btn_name"] != "callback" || fields["paid_btn_url"] != dest || fields["payload"] != "ref" || fields["amount"] != "1.50" || fields["asset"] != "USDT" {
				t.Error("invalid create request")
			}
			fmt.Fprint(w, `{"ok":true,"result":{"invoice_id":7,"status":"active","payload":"ref","asset":"USDT","amount":"1.50","bot_invoice_url":"https://pay.example/7","expiration_date":"2030-01-01T12:00:00Z"}}`)
		case "/getInvoices":
			if r.URL.Query().Get("status") == "paid" && r.URL.Query().Get("count") == "50" && r.URL.Query().Get("offset") == "45" {
				fmt.Fprint(w, `{"ok":true,"result":{"items":[{"invoice_id":7,"status":"paid"}]}}`)
				return
			}
			if r.URL.Query().Get("invoice_ids") != "7" {
				t.Error("wrong invoice")
			}
			fmt.Fprint(w, `{"ok":true,"result":{"items":[{"invoice_id":7,"status":"paid","amount":"1.50","asset":"USDT","payload":"ref"}]}}`)
		default:
			t.Error("wrong route")
		}
	}))
	defer api.Close()
	if NewAccountClient(api.URL, "test", 10).CheckAccount(t.Context()) == nil {
		t.Fatal("wrong account")
	}
	c := NewAccountClient(api.URL, "test", 9)
	if ids, err := c.PaidPage(t.Context(), 45, 50); err != nil || len(ids) != 1 || ids[0] != "7" {
		t.Fatal("history", err)
	}
	invoice, err := c.Create(context.Background(), payment.Request{Reference: "ref", ReturnURL: dest, Currency: "USDT", Amount: decimal.RequireFromString("1.50")})
	if err != nil || invoice.ID != "7" || invoice.ExpiresAt == nil || invoice.URL != "https://pay.example/7" {
		t.Fatalf("invoice: %v", err)
	}
	result, err := c.Lookup(context.Background(), invoice.ID)
	if err != nil || result.Reference != "ref" || result.Status != model.Confirmed || result.Asset != "USDT" {
		t.Fatalf("status: %v", err)
	}
}
func TestSignedWebhook(t *testing.T) {
	c := NewClient("", "test")
	raw := []byte(`{"update_type":"invoice_paid","payload":{"invoice_id":7,"status":"paid"}}`)
	h := http.Header{}
	if _, err := c.VerifyWebhook(h, raw); err == nil {
		t.Fatal("missing signature")
	}
	key := sha256.Sum256([]byte("test"))
	mac := hmac.New(sha256.New, key[:])
	mac.Write(raw)
	h.Set("crypto-pay-api-signature", hex.EncodeToString(mac.Sum(nil)))
	if id, err := c.VerifyWebhook(h, raw); err != nil || id != "7" {
		t.Fatal("rejected valid signature")
	}
	if _, err := c.VerifyWebhook(h, append(raw, ' ')); err == nil {
		t.Fatal("accepted modified body")
	}
}
