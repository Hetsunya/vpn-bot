package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"vpn-bot/internal/model"
)

const defaultPaymentAsset = "USDT"

type PaymentRepository interface {
	Create(context.Context, *model.Payment) error
	GetByInvoiceID(context.Context, int64) (*model.Payment, error)
	Update(context.Context, *model.Payment) error
	GetByProviderInvoiceID(context.Context, string, int64) (*model.Payment, error)
	ClaimProcessing(context.Context, string, int64) (*model.Payment, bool, error)
	MarkPaid(context.Context, string) error
	ReleaseProcessing(context.Context, string) error
}

// AtomicPaymentRepository is implemented by the PostgreSQL repository. It is
// deliberately optional so small unit-test doubles need not emulate SQL.
type AtomicPaymentRepository interface {
	ApplyConfirmedPayment(context.Context, string, int64, int, time.Time, *model.Subscription) (*model.PaymentApplication, bool, error)
	MarkAccessSync(context.Context, string, error) error
}

type PaymentSubscriptionSyncer interface {
	PrepareSubscription(context.Context, int64, int) (*model.Subscription, error)
	SyncPaymentSubscription(context.Context, *model.Subscription, bool) error
}

type CryptoClient interface {
	CreateInvoiceContext(context.Context, string, string, string, string) (int64, string, error)
	GetPaymentConfirmationContext(context.Context, int64) (*model.PaymentConfirmation, error)
}

type SubscriptionCreator interface {
	CreateSubscription(context.Context, int64, int) (string, error)
}

type PaymentService struct {
	payments         PaymentRepository
	subscriptions    SubscriptionCreator
	crypto           CryptoClient
	now              func() time.Time
	onPaymentSuccess func(int64) error
}

func (s *PaymentService) SetPaymentSuccessHandler(
	handler func(int64) error,
) {
	s.onPaymentSuccess = handler
}

func NewPaymentService(payments PaymentRepository, subscriptions SubscriptionCreator, cryptoClient CryptoClient) *PaymentService {
	return &PaymentService{payments: payments, subscriptions: subscriptions, crypto: cryptoClient, now: time.Now}
}

func (s *PaymentService) CreateInvoice(ctx context.Context, userTgID int64, amount string, durationDays int) (string, error) {
	if durationDays <= 0 {
		return "", fmt.Errorf("create invoice: duration must be positive")
	}
	decimalAmount, err := decimal.NewFromString(amount)
	if err != nil || !decimalAmount.IsPositive() {
		if err != nil {
			return "", fmt.Errorf("create invoice: parse amount: %w", err)
		}
		return "", fmt.Errorf("create invoice: amount must be positive")
	}
	payload, err := json.Marshal(struct {
		TgID         int64 `json:"tg_id"`
		DurationDays int   `json:"duration_days"`
	}{userTgID, durationDays})
	if err != nil {
		return "", fmt.Errorf("create invoice: marshal payload: %w", err)
	}

	invoiceID, payURL, err := s.crypto.CreateInvoiceContext(ctx, defaultPaymentAsset, amount, "VPN Subscription", string(payload))
	if err != nil {
		return "", fmt.Errorf("create invoice: create crypto invoice: %w", err)
	}
	payment := &model.Payment{ID: uuid.NewString(), Provider: "cryptobot", UserTgID: userTgID, InvoiceID: invoiceID, Amount: decimalAmount, Asset: defaultPaymentAsset, Status: "active", CreatedAt: s.now().UTC()}
	if err := s.payments.Create(ctx, payment); err != nil {
		return "", fmt.Errorf("create invoice: save payment: %w", err)
	}
	return payURL, nil
}

// WebhookData is the normalized invoice data received from Crypto Pay.
// Its UnmarshalJSON accepts both a direct invoice object and Crypto Pay's envelope.
type WebhookData struct {
	InvoiceID int64  `json:"invoice_id"`
	Status    string `json:"status"`
	Payload   string `json:"payload"`
}

func ParseWebhookData(reader io.Reader) (WebhookData, error) {
	var data WebhookData
	if err := json.NewDecoder(reader).Decode(&data); err != nil {
		return WebhookData{}, fmt.Errorf("parse webhook data: %w", err)
	}
	return data, nil
}

func (w *WebhookData) UnmarshalJSON(data []byte) error {
	var direct struct {
		InvoiceID int64  `json:"invoice_id"`
		Status    string `json:"status"`
		Payload   string `json:"payload"`
	}
	if err := json.Unmarshal(data, &direct); err == nil && direct.InvoiceID != 0 {
		w.InvoiceID, w.Status, w.Payload = direct.InvoiceID, direct.Status, direct.Payload
		return nil
	}
	var envelope struct {
		Payload struct {
			InvoiceID int64  `json:"invoice_id"`
			Status    string `json:"status"`
			Payload   string `json:"payload"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return err
	}
	w.InvoiceID, w.Status, w.Payload = envelope.Payload.InvoiceID, envelope.Payload.Status, envelope.Payload.Payload
	return nil
}

func (s *PaymentService) ProcessWebhook(ctx context.Context, webhookPayload WebhookData) error {
	if webhookPayload.Status != "paid" {
		return fmt.Errorf("process webhook: unsupported invoice status %q", webhookPayload.Status)
	}
	confirmation, err := s.crypto.GetPaymentConfirmationContext(ctx, webhookPayload.InvoiceID)
	if err != nil {
		return fmt.Errorf("process webhook: verify Crypto Pay invoice: %w", err)
	}
	if confirmation.ProviderPaymentID != webhookPayload.InvoiceID || confirmation.Status != "paid" {
		return fmt.Errorf("process webhook: invoice is not confirmed paid")
	}
	payment, err := s.payments.GetByProviderInvoiceID(ctx, "cryptobot", webhookPayload.InvoiceID)
	if err != nil {
		return fmt.Errorf("process webhook: get payment: %w", err)
	}
	if payment.Status == "paid" {
		return nil
	}
	if confirmation.Amount.Cmp(payment.Amount) != 0 || confirmation.Asset != payment.Asset {
		return fmt.Errorf("process webhook: confirmed amount or asset does not match invoice")
	}
	if confirmation.Payload != webhookPayload.Payload {
		return fmt.Errorf("process webhook: webhook payload does not match provider invoice")
	}

	var payload struct {
		TgID         int64 `json:"tg_id"`
		DurationDays int   `json:"duration_days"`
	}
	if err := json.Unmarshal([]byte(webhookPayload.Payload), &payload); err != nil {
		return fmt.Errorf("process webhook: parse invoice payload: %w", err)
	}
	if payload.TgID == 0 || payload.DurationDays <= 0 {
		return fmt.Errorf("process webhook: invalid invoice payload")
	}
	if payload.TgID != payment.UserTgID {
		return fmt.Errorf("process webhook: invoice user does not match payment")
	}
	if applier, ok := s.payments.(AtomicPaymentRepository); ok {
		syncer, ok := s.subscriptions.(PaymentSubscriptionSyncer)
		if !ok {
			return fmt.Errorf("process webhook: subscription service does not support transactional payment application")
		}
		draft, err := syncer.PrepareSubscription(ctx, payload.TgID, payload.DurationDays)
		if err != nil {
			return fmt.Errorf("process webhook: prepare subscription: %w", err)
		}
		application, _, err := applier.ApplyConfirmedPayment(ctx, "cryptobot", webhookPayload.InvoiceID, payload.DurationDays, s.now().UTC(), draft)
		if err != nil {
			return fmt.Errorf("process webhook: apply payment: %w", err)
		}
		if application.SyncStatus != "synced" {
			syncErr := syncer.SyncPaymentSubscription(ctx, &application.Subscription, application.CreateClient)
			if err := applier.MarkAccessSync(ctx, application.PaymentID, syncErr); err != nil {
				return fmt.Errorf("process webhook: record access sync: %w", err)
			}
			if syncErr != nil {
				log.Printf("crypto webhook: payment applied but access sync pending for payment=%s: %v", application.PaymentID, syncErr)
			}
		}
		if s.onPaymentSuccess != nil {
			if err := s.onPaymentSuccess(payload.TgID); err != nil {
				log.Printf("crypto webhook: payment success notification for user=%d: %v", payload.TgID, err)
			}
		}
		return nil
	}
	claimed, ok, err := s.payments.ClaimProcessing(ctx, "cryptobot", webhookPayload.InvoiceID)
	if err != nil {
		return fmt.Errorf("process webhook: claim payment: %w", err)
	}
	if !ok {
		// A concurrent delivery is either completing the same payment or it was
		// already paid. The durable state prevents a second subscription change.
		return nil
	}
	if _, err := s.subscriptions.CreateSubscription(ctx, payload.TgID, payload.DurationDays); err != nil {
		if releaseErr := s.payments.ReleaseProcessing(ctx, claimed.ID); releaseErr != nil {
			return fmt.Errorf("process webhook: create subscription: %w (release payment: %v)", err, releaseErr)
		}
		log.Printf(
			"crypto webhook: subscription activation failed: %v",
			err,
		)
		return fmt.Errorf("process webhook: create subscription: %w", err)
	}
	log.Printf(
		"crypto webhook: subscription activated for user=%d",
		payload.TgID,
	)
	if err := s.payments.MarkPaid(ctx, claimed.ID); err != nil {
		return fmt.Errorf("process webhook: mark payment paid: %w", err)
	}

	if s.onPaymentSuccess != nil {
		if err := s.onPaymentSuccess(payload.TgID); err != nil {
			log.Printf(
				"crypto webhook: payment success notification for user=%d: %v",
				payload.TgID,
				err,
			)
		}
	}

	return nil
}
