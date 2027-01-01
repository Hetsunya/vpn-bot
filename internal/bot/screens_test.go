package bot

import (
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
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/service"
)

func TestPaymentReference(t *testing.T) {
	b := Bot{username: "ExampleBot"}
	id := uuid.NewString()
	payload := strings.TrimPrefix(b.returnLink(id), "https://t.me/ExampleBot?start=")
	if ref, ok := paymentReference(payload); !ok || ref != id || len(payload) > 64 {
		t.Fatal("bad payment return")
	}
	for _, bad := range []string{"", "pay_", "pay_123", id, payload + "x", payload + " " + id} {
		if _, ok := paymentReference(bad); ok {
			t.Fatal("invalid reference accepted")
		}
	}
}
func TestNavigationAndHTML(t *testing.T) {
	b := Bot{defaultPrice: decimal.NewFromInt(10), defaultDurationDays: 30, brand: "<News & VPN>"}
	a := service.Access{Active: true, Until: time.Now().Add(time.Hour), Locations: []service.Location{{Name: "Paris <1> &", Ready: true}, {Name: "Berlin"}}, Ready: 1, URL: "https://example.org/a?x=a&y=b"}
	if !strings.Contains(b.mainScreen(a, "", "<News & VPN>", time.Now()).Text, "&lt;News &amp; VPN&gt;") {
		t.Fatal("unsafe HTML")
	}
	now := time.Now()
	s := subscription(a, now, true)
	if strings.Contains(s.Text, "1 из 2") || !strings.Contains(s.Text, "<code>https://example.org/a?x=a&amp;y=b</code>") {
		t.Fatal("escaped unified key")
	}
	for _, tc := range []struct {
		a    service.Access
		want string
	}{
		{service.Access{}, "Нет активной"}, {service.Access{Expired: true}, "истёк"}, {service.Access{Active: true, Retry: true}, "пока не настроен"}, {service.Access{Active: true}, "Настраиваем"}, {service.Access{Active: true, Ready: 1, Locations: a.Locations[:1]}, "активна"},
	} {
		if !strings.Contains(status(tc.a), tc.want) {
			t.Errorf("status: %s", status(tc.a))
		}
	}
	methods := []payment.Method{{ID: "one", Name: "A & B", Currency: "EUR", Instructions: "<test>"}, {ID: "two", Name: "Second", Currency: "USD", UnitPrice: decimal.NewFromInt(20)}}
	plan, _ := b.getTariff(3)
	m := b.methods(plan, methods)
	if m.Rows[0][0].Data != "pay:3:one" || m.Rows[1][0].Data != "pay:3:two" || !strings.Contains(m.Rows[0][0].Text, "27.00 EUR") || !strings.Contains(m.Rows[1][0].Text, "54.00 USD") {
		t.Fatal("payment choices")
	}
	p := &model.Payment{ID: uuid.NewString(), Asset: "EUR", DurationDays: 90, Amount: plan.Price(methods[0]), PayURL: "https://example.org"}
	bill := invoice(p, methods[0], model.Awaiting, 3)
	if !strings.Contains(bill.Text, "&lt;test&gt;") || !strings.Contains(bill.Text, "A &amp; B") || bill.Rows[1][0].Data != "check:"+p.ID {
		t.Fatal("invoice")
	}
	expired := invoice(p, methods[0], model.Expired, 3)
	if expired.Rows[0][0].URL != "" || !strings.Contains(expired.Text, "истёк") {
		t.Fatal("expired pay button")
	}
	if b.mainScreen(a, p.ID, "", now).Rows[0][0].Data != "check:"+p.ID {
		t.Fatal("missing invoice shortcut")
	}
	main := b.mainScreen(a, "", "", now)
	if main.Rows[0][0].Data != "sub" || main.Rows[1][0].Data != "plans:extend" || b.mainScreen(service.Access{}, "", "", now).Rows[0][0].Data != "plans" {
		t.Fatal("wrong primary action")
	}
	for _, screen := range []screen{main, b.plans(methods, "sub"), instructions("sub"), m, bill, s, expired} {
		for _, line := range screen.Rows {
			for _, btn := range line {
				if len(btn.Data) > 64 {
					t.Error("callback too long")
				}
			}
		}
		if screen.Banner != "main" && screen.Rows[len(screen.Rows)-1][len(screen.Rows[len(screen.Rows)-1])-1].Data != "home" {
			t.Fatal("missing home")
		}
	}
}
func TestEditFallback(t *testing.T) {
	for _, test := range []struct {
		reason string
		want   int32
	}{{"message is not modified", 0}, {"message can't be edited", 1}} {
		var sends atomic.Int32
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Mode   string `json:"parse_mode"`
				Markup struct {
					Keys [][]button `json:"inline_keyboard"`
				} `json:"reply_markup"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Mode != "HTML" || len(body.Markup.Keys) == 0 {
				t.Error("invalid Telegram payload")
			}
			if strings.HasSuffix(r.URL.Path, "/editMessageText") {
				fmt.Fprintf(w, `{"ok":false,"error_code":400,"description":"Bad Request: %s"}`, test.reason)
				return
			}
			sends.Add(1)
			fmt.Fprint(w, `{"ok":true,"result":{"message_id":12}}`)
		}))
		defer api.Close()
		tb, err := telebot.NewBot(telebot.Settings{Offline: true, Token: "test", URL: api.URL})
		if err != nil {
			t.Fatal(err)
		}
		b := Bot{tb: tb}
		if _, err := b.deliver(42, 1, notice("test"), true); err != nil || sends.Load() != test.want {
			t.Fatalf("fallback: %v sends=%d", err, sends.Load())
		}
	}
}

func TestSubscriptionPeriodAndKey(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 60)
	origin := "https://vpn.example:8443/base/"
	token := uuid.NewString()
	a := service.Access{Active: true, Ready: 2, Locations: make([]service.Location, 2), URL: origin + "subscription/" + token, PeriodStart: &start, Until: end, TariffDays: 30}
	for _, tc := range []struct {
		now    time.Time
		filled int
	}{{start, 10}, {start.AddDate(0, 0, 30), 5}, {end.Add(-time.Hour), 1}, {end.Add(-time.Second), 1}, {end, 0}, {start.Add(-time.Second), 0}} {
		bar := progress(a, tc.now)
		if strings.Count(bar, "▰") != tc.filled || tc.filled > 0 && len([]rune(bar)) != 10 || tc.filled == 0 && bar != "" {
			t.Error(tc, bar)
		}
	}
	view := subscription(a, end.Add(-time.Hour), false)
	if !strings.Contains(view.Text, "менее суток") || !strings.Contains(view.Text, "<code>"+a.URL+"</code>") || view.Rows[0][0].URL != origin+"connect/"+token || len(view.Rows) != 3 || view.Rows[1][0].Data != "plans:renew" || view.Rows[2][0].Data != "home" {
		t.Fatal("subscription mismatch")
	}
	for _, invalid := range []service.Access{{Active: true, Until: end}, {Active: true, PeriodStart: &end, Until: start}, {Active: true, Suspended: true, Until: end, PeriodStart: &start}, {Expired: true, PeriodStart: &start, Until: end}} {
		if progress(invalid, start) != "" {
			t.Fatal("unreliable period")
		}
	}
	a.Suspended = true
	hidden, _ := json.Marshal(subscription(a, start, false))
	if strings.Contains(string(hidden), token) {
		t.Fatal("suspended credentials")
	}
	if days(11) != "11 дней" || days(21) != "21 день" || days(22) != "22 дня" {
		t.Fatal("plural")
	}
}

func TestCheckoutRecoveryAndRenewal(t *testing.T) {
	b := Bot{defaultDurationDays: 30, defaultPrice: decimal.NewFromInt(5)}
	method := payment.Method{ID: "test", Name: "Pay <demo>", Currency: "EUR"}
	plans := b.plans([]payment.Method{method}, "renew")
	if !strings.Contains(plans.Text, "продлить") || plans.Rows[len(plans.Rows)-1][0].Data != "sub" {
		t.Fatal("renewal path")
	}
	p := &model.Payment{ID: uuid.NewString(), PayURL: "https://invoice.example/pay", DurationDays: 30, Asset: "EUR", Amount: b.defaultPrice}
	for _, state := range []model.InvoiceStatus{model.Expired, ""} {
		s := invoice(p, method, state, 1)
		if !strings.Contains(s.Text, "Pay &lt;demo&gt;") || strings.Contains(s.Text, "Crypto") || s.Rows[0][0].Data != "check:"+p.ID {
			t.Error("missing provider-independent recheck")
		}
		for _, buttons := range s.Rows {
			for _, btn := range buttons {
				if btn.URL != "" {
					t.Error("unsafe payment link")
				}
			}
		}
	}
	if !strings.Contains(checkoutError("1").Text, "не платите повторно") {
		t.Error("ambiguous creation guidance")
	}
}

func TestUnifiedPresentation(t *testing.T) {
	for n, word := range map[int]string{1: "день", 2: "дня", 3: "дня", 4: "дня", 5: "дней", 11: "дней", 12: "дней", 14: "дней", 21: "день", 22: "дня", 25: "дней", 101: "день", 111: "дней"} {
		if days(n) != fmt.Sprintf("%d %s", n, word) {
			t.Error(days(n))
		}
	}
	if remaining(24*time.Hour-time.Second) != "менее суток" || remaining(47*time.Hour) != "1 день" || remaining(48*time.Hour) != "2 дня" {
		t.Error("duration rounding")
	}
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	a := service.Access{Active: true, Until: now.Add(28 * 24 * time.Hour), Ready: 2, Locations: []service.Location{{Name: "Paris"}, {Name: "Berlin"}}, URL: "https://example.org/subscription/" + uuid.NewString()}
	b := Bot{defaultDurationDays: 30, support: "https://example.org"}
	main := b.mainScreen(a, "", "  Анна & <Я> ", now)
	welcome := b.mainScreen(service.Access{}, "", "  ", now)
	if !strings.Contains(main.Text, "Привет, Анна &amp; &lt;Я&gt;! 👋") || !strings.Contains(main.Text, "Рады видеть тебя снова.") || !strings.Contains(main.Text, "До 29.01.2027 — осталось 28 дней.") || !strings.Contains(welcome.Text, "Привет! 👋") || strings.Contains(welcome.Text, "снова") {
		t.Fatal("greeting or period")
	}
	methods := []payment.Method{{ID: "test", Name: "demo", Currency: "EUR"}}
	plan, _ := b.getTariff(1)
	for _, view := range []screen{main, welcome, subscription(a, now, false), subscription(a, now, true), b.methods(plan, methods), b.plans(methods, "home"), instructions("sub"), about("VPN"), receiptProgress(false)} {
		data, _ := json.Marshal(view)
		for _, ban := range []string{"локаци", "сервер", "paris", "berlin", "copy_text", "копировать ключ", "обновить", "servers", "utc", "2 из 2"} {
			if strings.Contains(strings.ToLower(string(data)), ban) {
				t.Errorf("unexpected %q on %s", ban, view.Banner)
			}
		}
	}
	for _, v := range []screen{b.mainScreen(a, "", "", a.Until), subscription(a, a.Until, false)} {
		if !strings.Contains(v.Text, "истёк") || strings.Contains(v.Text, "🟢") || strings.Contains(v.Text, a.URL) {
			t.Error("stale active grant")
		}
	}
	if invoice(&model.Payment{}, methods[0], model.Awaiting, 1).Rows[0][0].Style != "success" {
		t.Error("pay button")
	}
}
