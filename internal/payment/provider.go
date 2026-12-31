// Package payment describes the contract between checkout and provider adapters.
package payment

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"

	"github.com/shopspring/decimal"
	"vpn-bot/internal/model"
)

type Method struct {
	Account                          string
	ID, Name, Currency, Instructions string
	ReturnButton                     bool
	UnitPrice                        decimal.Decimal // Optional currency-specific override of the default tariff.
}
type Request struct {
	Reference           string
	Amount              decimal.Decimal
	Currency, ReturnURL string
}
type Invoice struct {
	ID, URL   string
	ExpiresAt *time.Time
}

type PaymentProvider interface {
	Method() Method
	Create(context.Context, Request) (Invoice, error)
	Lookup(context.Context, string) (*model.PaymentConfirmation, error)
}

// Webhooks are optional. The adapter authenticates the exact request bytes
// before returning an invoice identifier. The service still queries the provider.
type WebhookVerifier interface {
	VerifyWebhook(http.Header, []byte) (string, error)
}

type Registry struct {
	providers map[string]PaymentProvider
	methods   []Method
}

func NewRegistry(enabled ...PaymentProvider) (*Registry, error) {
	r := &Registry{providers: make(map[string]PaymentProvider)}
	valid := regexp.MustCompile("^[a-z0-9_-]{1,24}$")
	for _, provider := range enabled {
		m := provider.Method()
		if !valid.MatchString(m.ID) || m.UnitPrice.IsNegative() || m.Currency == "" || m.Name == "" || r.providers[m.ID] != nil {
			return nil, errors.New("invalid or duplicate payment method")
		}
		r.providers[m.ID] = provider
		r.methods = append(r.methods, m)
	}
	return r, nil
}

func (r *Registry) Methods() []Method             { return append([]Method(nil), r.methods...) }
func (r *Registry) Get(id string) PaymentProvider { return r.providers[id] }

// PaidHistory is optional. Returned IDs are discovery hints, never proof of payment.
type PaidHistory interface {
	PaidPage(context.Context, int, int) ([]string, error)
}
