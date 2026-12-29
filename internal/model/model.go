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
	ID       int    `db:"id"`
	Name     string `db:"name"`
	PanelURL string `db:"panel_url"`

	PanelUsername string `db:"panel_username"`
	PanelPassword string `db:"panel_password"`
	InboundIDs    []int  `db:"inbound_ids"`
	IsActive      bool   `db:"is_active"`
}

type Subscription struct {
	ID                string    `db:"id"`
	UserTgID          int64     `db:"user_tg_id"`
	ServerID          int       `db:"server_id"`
	ClientEmail       string    `db:"client_email"`
	PanelClientID     string    `db:"panel_client_id"`
	SubID             string    `db:"sub_id"`
	SubscriptionURL   string    `db:"subscription_url"`
	ExpiresAt         time.Time `db:"expires_at"`
	IsActive          bool      `db:"is_active"`
	SubscriptionToken string    `db:"subscription_token"`
	Status            string    `db:"status"`
	TariffDays        int       `db:"tariff_days"`
}

// NodeClient is the independently provisioned 3x-ui identity for one
// subscription on one server. Its status is the durable retry/revocation state.
type NodeClient struct {
	ID             string     `db:"id"`
	SubscriptionID string     `db:"subscription_id"`
	ServerID       int        `db:"server_id"`
	ClientEmail    string     `db:"client_email"`
	PanelClientID  string     `db:"panel_client_id"`
	Status         string     `db:"status"`
	SyncAttempts   int        `db:"sync_attempts"`
	LastSyncError  string     `db:"last_sync_error"`
	ConfigURI      string     `db:"config_uri"`
	ProvisionedAt  *time.Time `db:"provisioned_at"`
	RevokedAt      *time.Time `db:"revoked_at"`
}

type Payment struct {
	ID           string          `db:"id"`
	Provider     string          `db:"provider"`
	UserTgID     int64           `db:"user_tg_id"`
	InvoiceID    string          `db:"invoice_id"`
	DurationDays int             `db:"duration_days"`
	PayURL       string          `db:"pay_url"`
	ExpiresAt    *time.Time      `db:"expires_at"`
	MessageID    int             `db:"invoice_message_id"`
	Amount       decimal.Decimal `db:"amount"`
	Asset        string          `db:"asset"`
	Status       string          `db:"status"`
	CreatedAt    time.Time       `db:"created_at"`
	PaidAt       *time.Time      `db:"paid_at"`
}

// InvoiceStatus is the provider-independent result of an invoice lookup.
type InvoiceStatus string

const (
	Awaiting  InvoiceStatus = "awaiting"
	Confirmed InvoiceStatus = "paid"
	Expired   InvoiceStatus = "expired"
)

type PaymentConfirmation struct {
	ProviderPaymentID string
	Status            InvoiceStatus
	Amount            decimal.Decimal
	Asset             string
	Reference         string
	LegacyUser        int64
	LegacyDays        int
}

// PaymentApplication is the durable boundary between a confirmed payment and
// eventual access provisioning. A payment has at most one application.
type PaymentApplication struct {
	PaymentID        string
	InvoiceMessageID int
	Subscription     Subscription
	CreateClient     bool
	SyncStatus       string
	SyncAttempts     int
	LastSyncError    string
}

func (s *Subscription) Renew(now time.Time, days int) {
	base := s.ExpiresAt
	if !base.After(now) {
		base = now
	}
	s.ExpiresAt = base.AddDate(0, 0, days)
	s.IsActive, s.Status, s.TariffDays = true, "active", days
}
