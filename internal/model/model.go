package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type User struct {
	TgID      int64     `db:"tg_id"`
	Username  string    `db:"username"`
	CreatedAt time.Time `db:"created_at"`
}

type Server struct {
	ID        int    `db:"id"`
	Name      string `db:"name"`
	PanelURL  string `db:"panel_url"`
	APISecret string `db:"api_secret"`
	IsActive  bool   `db:"is_active"`
}

type Subscription struct {
	ID              string    `db:"id"`
	UserTgID        int64     `db:"user_tg_id"`
	ServerID        int       `db:"server_id"`
	ClientEmail     string    `db:"client_email"`
	PanelClientID   string    `db:"panel_client_id"`
	SubID           string    `db:"sub_id"`
	SubscriptionURL string    `db:"subscription_url"`
	ExpiresAt       time.Time `db:"expires_at"`
	IsActive        bool      `db:"is_active"`
}

type Payment struct {
	ID        string          `db:"id"`
	Provider  string          `db:"provider"`
	UserTgID  int64           `db:"user_tg_id"`
	InvoiceID int64           `db:"invoice_id"`
	Amount    decimal.Decimal `db:"amount"`
	Asset     string          `db:"asset"`
	Status    string          `db:"status"`
	CreatedAt time.Time       `db:"created_at"`
	PaidAt    *time.Time      `db:"paid_at"`
}

// PaymentConfirmation is the provider-neutral result of looking up a payment
// with the provider, rather than trusting a webhook body.
type PaymentConfirmation struct {
	ProviderPaymentID int64
	Status            string
	Amount            decimal.Decimal
	Asset             string
	Payload           string
}

// PaymentApplication is the durable boundary between a confirmed payment and
// eventual access provisioning. A payment has at most one application.
type PaymentApplication struct {
	PaymentID     string
	Subscription  Subscription
	CreateClient  bool
	SyncStatus    string
	SyncAttempts  int
	LastSyncError string
}
