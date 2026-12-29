// Package bot contains Telegram delivery handlers.
package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gopkg.in/telebot.v3"
	"vpn-bot/internal/config"
	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
	"vpn-bot/internal/service"
)

type messageKey struct {
	user int64
	id   int
}

type subscriptionReader interface {
	Access(context.Context, int64) (service.Access, error)
	GetActiveCount(context.Context) (int64, error)
}

type Bot struct {
	refreshing               map[messageKey]bool
	tb                       *telebot.Bot
	subService               subscriptionReader
	payService               *service.PaymentService
	userRepo                 repository.UserRepo
	serverRepo               repository.ServerRepo
	adminIDs                 []int64
	username, brand, support string
	defaultPrice             decimal.Decimal
	defaultDurationDays      int
	traffic                  int64
	mu                       sync.Mutex
	waitingForServer         map[int64]bool
}

func (b *Bot) getTariff(months int) (payment.Plan, bool) {
	for _, plan := range payment.Plans(b.defaultDurationDays, b.defaultPrice) {
		if plan.Months == months {
			return plan, true
		}
	}
	return payment.Plan{}, false
}

func NewBot(cfg *config.Config, subs subscriptionReader, pay *service.PaymentService, users repository.UserRepo, servers repository.ServerRepo) (*Bot, error) {
	tb, err := telebot.NewBot(telebot.Settings{Token: cfg.BOTtoken, Poller: &telebot.LongPoller{Timeout: 10 * time.Second}, OnError: func(error, telebot.Context) { log.Print("Telegram request or handler failed") }})
	if err != nil {
		return nil, err
	}
	username := tb.Me.Username
	if cfg.BotUsername != "" && !strings.EqualFold(cfg.BotUsername, username) {
		return nil, errors.New("BOT_USERNAME does not match Telegram")
	}
	price, err := decimal.NewFromString(cfg.DefaultSubPrice)
	if err != nil {
		return nil, err
	}
	return &Bot{refreshing: map[messageKey]bool{}, tb: tb, subService: subs, payService: pay, userRepo: users, serverRepo: servers, adminIDs: cfg.AdminIDs,
		username: username, brand: tb.Me.FirstName, support: cfg.SupportURL, defaultPrice: price, defaultDurationDays: cfg.DefaultSubDurationDays, traffic: cfg.DefaultSubTrafficGB, waitingForServer: map[int64]bool{}}, nil
}

func (b *Bot) Start() {
	b.registerHandlers()
	b.tb.Start()
}

func (b *Bot) registerHandlers() {
	b.tb.Use(b.registerUser)
	b.tb.Handle("/start", b.start)
	b.tb.Handle("/admin", func(c telebot.Context) error { return b.navigate(c, "admin") })
	b.tb.Handle("/cancel", func(c telebot.Context) error { return b.navigate(c, "cancel") })
	b.tb.Handle(telebot.OnCallback, func(c telebot.Context) error { return b.navigate(c, c.Data()) })
	b.tb.Handle(telebot.OnText, b.handleServerInput)
}
func (b *Bot) Stop() { b.tb.Stop() }

func (b *Bot) registerUser(next telebot.HandlerFunc) telebot.HandlerFunc {
	return func(c telebot.Context) error {
		// Reject stale callbacks before they can create invoices. Never deliver
		// a private subscription or admin prompt in a group.
		if c.Callback() != nil {
			answer := &telebot.CallbackResponse{}
			if strings.HasPrefix(c.Data(), "check:") {
				answer.Text = "Проверяем оплату…"
			}
			if err := c.Respond(answer); err != nil {
				return nil
			}
			if c.Message() == nil || c.Message().ID == 0 {
				return nil
			}
		}
		if c.Sender() == nil || c.Chat() == nil || c.Chat().ID != c.Sender().ID {
			return nil
		}
		ctx := context.Background()
		c.Set("context", ctx)
		user := c.Sender()
		_, err := b.userRepo.GetByTgID(ctx, user.ID)
		if errors.Is(err, repository.ErrNotFound) {
			err = b.userRepo.Create(ctx, &model.User{TgID: user.ID, Username: user.Username, CreatedAt: time.Now().UTC()})
		}
		if err != nil {
			return b.show(c, notice("Не удалось загрузить профиль. Попробуйте позже."))
		}
		return next(c)
	}
}

func (b *Bot) returnLink(ref string) string {
	return "https://t.me/" + b.username + "?start=pay_" + ref
}
func paymentReference(payload string) (string, bool) {
	raw, ok := strings.CutPrefix(payload, "pay_")
	id, err := uuid.Parse(raw)
	return raw, ok && err == nil && id.Version() == 4 && raw == id.String()
}

func (b *Bot) start(c telebot.Context) error {
	if strings.HasPrefix(c.Data(), "pay_") {
		ref, ok := paymentReference(c.Data())
		if !ok {
			return b.show(c, notice("Ссылка на счёт недействительна."))
		}
		return b.check(c, ref)
	}
	return b.navigate(c, "home")
}

func notice(text string) screen { return screen{Text: text, Rows: []row{{home()}}} }
func (b *Bot) navigate(c telebot.Context, data string) error {
	ctx, user := botContext(c), c.Sender().ID
	if c.Callback() != nil && !strings.HasPrefix(data, "check:") {
		if err := b.payService.LeaveInvoice(ctx, user, c.Message().ID); err != nil {
			return err
		}
	}
	b.mu.Lock()
	delete(b.waitingForServer, user)
	if c.Callback() != nil {
		delete(b.refreshing, messageKey{user, c.Message().ID})
	}
	b.mu.Unlock()
	route, arg, _ := strings.Cut(data, ":")
	switch route {
	case "home", "sub", "servers":
		a, err := b.subService.Access(ctx, user)
		if err != nil {
			return b.show(c, notice("Не удалось загрузить данные подписки. Попробуйте позже."))
		}
		switch route {
		case "home":
			ref, err := b.payService.RecentReference(ctx, user)
			if err != nil {
				log.Print("Recent invoice unavailable")
			}
			return b.show(c, b.mainScreen(a, ref))
		case "sub":
			return b.show(c, subscription(a, time.Now(), false))
		default:
			page, _ := strconv.Atoi(arg)
			return b.show(c, servers(a, page))
		}
	case "plans":
		return b.show(c, b.plans(b.payService.Methods(), arg))
	case "plan", "pay":
		raw, provider, _ := strings.Cut(arg, ":")
		months, _ := strconv.Atoi(raw)
		t, ok := b.getTariff(months)
		if !ok {
			break
		}
		if route == "plan" {
			return b.show(c, b.methods(t, b.payService.Methods()))
		}
		p, err := b.payService.CheckoutPlan(ctx, user, provider, t, b.returnLink)
		if err != nil {
			return b.show(c, screen{Text: "Не удалось создать счёт. Выберите способ оплаты ещё раз.", Rows: []row{{back("plan:" + raw), home()}}})
		}
		return b.displayInvoice(c, p, model.Awaiting)
	case "check":
		if ref, ok := paymentReference("pay_" + arg); ok {
			return b.check(c, ref)
		}
	case "help":
		return b.show(c, instructions(arg))
	case "about":
		return b.show(c, about(b.brand))
	case "admin", "add_server", "stats", "cancel":
		return b.admin(c, route)
	}
	return b.show(c, notice("Это меню устарело. Откройте главное меню."))
}

func (b *Bot) displayInvoice(c telebot.Context, p *model.Payment, state model.InvoiceStatus) error {
	var method payment.Method
	for _, m := range b.payService.Methods() {
		if m.ID == p.Provider {
			method = m
		}
	}
	if method.ID == "" {
		return b.show(c, notice("Способ оплаты временно недоступен."))
	}
	months := p.DurationDays / b.defaultDurationDays
	if t, ok := b.getTariff(months); !ok || t.Days != p.DurationDays {
		months = 0
	}
	id, err := b.render(c, invoice(p, method, state, months))
	if err != nil {
		return err
	}
	if state != model.Expired {
		return b.payService.TrackInvoice(botContext(c), p, id)
	}
	return nil
}

func (b *Bot) check(c telebot.Context, ref string) error {
	result, err := b.payService.CheckPayment(botContext(c), c.Sender().ID, ref)
	if errors.Is(err, repository.ErrNotFound) {
		return b.show(c, notice("Счёт не найден или недоступен."))
	}
	if err != nil {
		if result.Payment != nil {
			return b.displayInvoice(c, result.Payment, "")
		}
		return b.show(c, notice("Проверка оплаты временно недоступна. Попробуйте позже."))
	}
	if result.Status != model.Confirmed {
		return b.displayInvoice(c, result.Payment, result.Status)
	}
	if result.Notified {
		return nil
	}
	return b.navigate(c, "sub")
}

// PaymentReceived runs once, after commit. Clear the original payment controls
// and send a single proactive receipt, editing that receipt after provisioning.
func (b *Bot) PaymentReceived(ctx context.Context, p model.Payment) func() {
	if p.MessageID > 0 {
		if _, err := b.deliver(p.UserTgID, p.MessageID, paidInvoice(), false); err != nil {
			log.Print("Could not edit original invoice")
		}
	}
	id, err := b.deliver(p.UserTgID, 0, receiptProgress(false), false)
	if err != nil {
		log.Print("Payment receipt delivery failed")
		return nil
	}
	b.mu.Lock()
	key := messageKey{p.UserTgID, id}
	b.refreshing[key] = true
	b.mu.Unlock()
	return func() {
		a, err := b.subService.Access(ctx, p.UserTgID)
		b.mu.Lock()
		pending := b.refreshing[key]
		delete(b.refreshing, key)
		b.mu.Unlock()
		if !pending {
			return
		}
		receipt := subscription(a, time.Now(), true)
		if err != nil {
			receipt = receiptProgress(true)
		}
		if _, err := b.deliver(p.UserTgID, id, receipt, false); err != nil {
			log.Print("Receipt refresh failed")
		}
	}
}

func (b *Bot) show(c telebot.Context, s screen) error { _, err := b.render(c, s); return err }
func (b *Bot) render(c telebot.Context, s screen) (int, error) {
	id := 0
	if c.Callback() != nil && c.Message() != nil {
		id = c.Message().ID
	}
	return b.deliver(c.Sender().ID, id, s, true)
}

func (b *Bot) deliver(user int64, id int, s screen, fallback bool) (int, error) {
	method := "sendMessage"
	req := map[string]any{"chat_id": user, "text": s.Text, "parse_mode": "HTML", "disable_web_page_preview": true, "reply_markup": map[string]any{"inline_keyboard": s.Rows}}
	if id > 0 {
		method = "editMessageText"
		req["message_id"] = id
	}
	data, err := b.tb.Raw(method, req)
	if err != nil {
		if errors.Is(err, telebot.ErrMessageNotModified) || errors.Is(err, telebot.ErrSameMessageContent) || strings.Contains(err.Error(), "message is not modified") {
			return id, nil
		}
		if id > 0 && fallback {
			return b.deliver(user, 0, s, false)
		}
		return 0, err
	}
	if id > 0 {
		return id, nil
	}
	var response struct {
		Result struct {
			ID int `json:"message_id"`
		} `json:"result"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return 0, err
	}
	return response.Result.ID, nil
}

func botContext(c telebot.Context) context.Context {
	if ctx, ok := c.Get("context").(context.Context); ok && ctx != nil {
		return ctx
	}

	return context.Background()
}

func parseServerInput(text string) (
	name,
	panelURL,
	username,
	password string,
	inboundIDs []int,
	err error,
) {
	values := make(map[string]string)

	for _, line := range strings.Split(text, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok {
			values[strings.ToLower(strings.TrimSpace(key))] =
				strings.TrimSpace(value)
		}
	}

	panelURL = values["url"]
	username = values["username"]
	password = values["password"]

	if panelURL == "" || username == "" || password == "" {
		return "", "", "", "", nil, fmt.Errorf(
			"URL, Username and Password are required",
		)
	}
	if raw := values["inbounds"]; raw != "" {
		for _, part := range strings.Split(raw, ",") {
			id, e := strconv.Atoi(strings.TrimSpace(part))
			if e != nil || id <= 0 {
				return "", "", "", "", nil, fmt.Errorf("invalid Inbounds")
			}
			inboundIDs = append(inboundIDs, id)
		}
	}

	name = values["name"]

	if name == "" {
		name = "Server " + time.Now().Format("20060102150405")
	}

	return name, panelURL, username, password, inboundIDs, nil
}
