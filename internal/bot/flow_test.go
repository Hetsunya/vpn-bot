package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gopkg.in/telebot.v3"

	"vpn-bot/internal/client/crypto"
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
	"vpn-bot/internal/service"
)

type testUsers struct{ repository.UserRepo }

func (testUsers) Create(context.Context, *model.User) error { return nil }

type testInvoices struct {
	service.PaymentRepository
	p model.Payment
}

func (r *testInvoices) GetByID(_ context.Context, id string) (*model.Payment, error) {
	if id != r.p.ID {
		return nil, repository.ErrNotFound
	}
	p := r.p
	return &p, nil
}
func (r *testInvoices) SetInvoiceMessage(_ context.Context, _ string, _ int64, id int) error {
	r.p.MessageID = id
	return nil
}
func (r *testInvoices) LeaveInvoice(context.Context, int64, int) error { return nil }

func TestTelegramPaymentRouting(t *testing.T) {
	ref := uuid.NewString()
	repo := &testInvoices{p: model.Payment{ID: ref, Provider: "cryptobot", InvoiceID: "123", Status: "active", UserTgID: 42, DurationDays: 30, Amount: decimal.NewFromInt(1), Asset: "USDT", PayURL: "https://invoice.example/pay"}}
	var queries, acks, edits, sends atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/getMe":
			fmt.Fprint(w, `{"ok":true,"result":{"app_id":9}}`)
		case "/getInvoices":
			queries.Add(1)
			fmt.Fprintf(w, `{"ok":true,"result":{"items":[{"invoice_id":123,"asset":"USDT","amount":"1","status":"active","payload":"%s"}]}}`, ref)
		case "/bottest/answerCallbackQuery":
			if acks.Add(1) == 2 {
				fmt.Fprint(w, `{"ok":false,"error_code":400,"description":"Bad Request: query is too old"}`)
				return
			}
			fmt.Fprint(w, `{"ok":true,"result":true}`)
		case "/bottest/sendMessage", "/bottest/editMessageText":
			var body struct {
				Text string `json:"text"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			want := "Ожидаем оплату"
			if r.URL.Path == "/bottest/editMessageText" {
				if acks.Load() == 0 {
					t.Error("missing callback acknowledgement")
				}
				edits.Add(1)
			} else {
				switch sends.Add(1) {
				case 2:
					want = "Счёт не найден"
				case 3:
					want = "Доступ запрещён"
				case 4:
					want = "Локации управляются через панель"
					if strings.Contains(body.Text, "Добавить сервер") {
						t.Error("infrastructure form exposed")
					}
				}
			}
			if !strings.Contains(body.Text, want) {
				t.Errorf("missing %q", want)
			}
			fmt.Fprint(w, `{"ok":true,"result":{"message_id":77}}`)
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
		}
	}))
	defer api.Close()
	tb, err := telebot.NewBot(telebot.Settings{Offline: true, Synchronous: true, Token: "test", URL: api.URL, OnError: func(err error, _ telebot.Context) { t.Error(err) }})
	if err != nil {
		t.Fatal(err)
	}
	provider := crypto.NewAccountClient(api.URL, "test", 9)
	repo.p.Account = provider.Method().Account
	reg, err := payment.NewRegistry(provider)
	if err != nil {
		t.Fatal(err)
	}
	b := Bot{tb: tb, userRepo: testUsers{}, payService: service.NewPaymentService(repo, nil, reg), defaultDurationDays: 30}
	b.registerHandlers()
	command := func(id int64, raw string) {
		tb.ProcessUpdate(telebot.Update{Message: &telebot.Message{Text: raw, Sender: &telebot.User{ID: id}, Chat: &telebot.Chat{ID: id}}})
	}
	command(42, "/start pay_"+ref)
	command(43, "/start pay_"+ref)
	command(43, "/admin")

	b.adminIDs = []int64{42}
	command(42, "/admin")
	for range 2 {
		tb.ProcessUpdate(telebot.Update{Callback: &telebot.Callback{ID: "test", Sender: &telebot.User{ID: 42}, Message: &telebot.Message{ID: 77, Unixtime: 1, Chat: &telebot.Chat{ID: 42}}, Data: "check:" + ref}})
	}
	// Inaccessible messages and duplicate taps must not initiate checkout.
	for _, date := range []int64{0, 1} {
		key := messageKey{42, 77}
		if date != 0 {
			if !b.beginNavigation(key) {
				t.Fatal("previous callback never released")
			}
			defer b.endNavigation(key)
		}
		tb.ProcessUpdate(telebot.Update{Callback: &telebot.Callback{ID: "tap", Sender: &telebot.User{ID: 42}, Message: &telebot.Message{ID: 77, Unixtime: date, Chat: &telebot.Chat{ID: 42}}, Data: "pay:1:cryptobot"}})
	}
	if queries.Load() != 2 || acks.Load() != 4 || edits.Load() != 1 || sends.Load() != 4 || repo.p.MessageID != 77 {
		t.Fatalf("lookups=%d acknowledgements=%d edits=%d sends=%d", queries.Load(), acks.Load(), edits.Load(), sends.Load())
	}
}

func TestWebhookGuard(t *testing.T) {
	reg, err := payment.NewRegistry(crypto.NewClient("https://example.invalid", "test"))
	if err != nil {
		t.Fatal(err)
	}
	h := NewWebhookServer(":0", nil, reg).server.Handler
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"POST", "/webhook/cryptobot", 401}, {"GET", "/webhook/cryptobot", 405}, {"POST", "/webhook/disabled", 404},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s %s: %d", tc.method, tc.path, w.Code)
		}
	}
}

type receiptAccess struct{ subscriptionReader }

func (receiptAccess) Access(context.Context, int64) (service.Access, error) {
	return service.Access{Active: true, Until: time.Now().Add(24 * time.Hour), Retry: true, Locations: []service.Location{{Name: "Node"}}}, nil
}

func TestReceiptEditsInvoiceAndOneNotification(t *testing.T) {
	var count atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Message int    `json:"message_id"`
			Text    string `json:"text"`
			Chat    int64  `json:"chat_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Chat != 42 {
			t.Error("wrong recipient")
		}
		switch count.Add(1) {
		case 1:
			if body.Message != 17 || !strings.Contains(body.Text, "Счёт оплачен") {
				t.Error("original invoice not updated")
			}
		case 2:
			if r.URL.Path != "/bottest/sendMessage" || !strings.Contains(body.Text, "Настраиваем") {
				t.Error("missing receipt")
			}
		case 3:
			if r.URL.Path != "/bottest/editMessageText" || body.Message != 23 || !strings.Contains(body.Text, "Повторим настройку") || !strings.Contains(body.Text, "0 из 1") {
				t.Error("missing retry status")
			}
		default:
			t.Error("extra notification")
		}
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":23}}`)
	}))
	defer api.Close()
	tb, err := telebot.NewBot(telebot.Settings{Offline: true, Token: "test", URL: api.URL})
	if err != nil {
		t.Fatal(err)
	}
	b := Bot{tb: tb, subService: receiptAccess{}, refreshing: map[messageKey]bool{}}
	refresh, _, _ := b.PaymentReceived(context.Background(), model.Payment{UserTgID: 42, MessageID: 17})
	if refresh == nil {
		t.Fatal("failed delivery")
	}
	refresh()
	if count.Load() != 3 || len(b.refreshing) != 0 {
		t.Fatal("receipt did not complete")
	}
}
func TestReadinessAndSubscriptionGuard(t *testing.T) {
	reg, err := payment.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	ws := NewWebhookServer(":0", nil, reg, &service.SubscriptionService{})
	get := func(path string) *httptest.ResponseRecorder {
		out := httptest.NewRecorder()
		ws.server.Handler.ServeHTTP(out, httptest.NewRequest(http.MethodGet, path, nil))
		return out
	}
	if get("/healthz").Code != 503 {
		t.Fatal("ready without probe")
	}
	ws.Ready = func(ctx context.Context) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("unbounded database ping")
		}
		return nil
	}
	if get("/healthz").Code != 204 {
		t.Fatal("unhealthy")
	}
	if out := get("/subscription/invalid"); out.Code != 404 || out.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("unguarded token")
	}
	for range cap(ws.slots) {
		ws.slots <- struct{}{}
	}
	if get("/subscription/"+uuid.NewString()).Code != 429 {
		t.Fatal("ignored concurrency bound")
	}
}
