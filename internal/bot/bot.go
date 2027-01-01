// Package bot contains Telegram delivery handlers.
package bot

import (
	"context"
	"errors"
	"log"
	"net/http"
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
	media      *bannerStore
	refreshing map[messageKey]bool
	navigating map[messageKey]bool
	tb         *telebot.Bot
	subService subscriptionReader
	payService *service.PaymentService
	userRepo   repository.UserRepo

	adminIDs                 []int64
	username, brand, support string
	defaultPrice             decimal.Decimal
	defaultDurationDays      int

	mu       sync.Mutex
	handlers sync.WaitGroup
	stopping bool
}

func (b *Bot) getTariff(months int) (payment.Plan, bool) {
	for _, plan := range payment.Plans(b.defaultDurationDays, b.defaultPrice) {
		if plan.Months == months {
			return plan, true
		}
	}
	return payment.Plan{}, false
}

func NewBot(cfg *config.Config, subs subscriptionReader, pay *service.PaymentService, users repository.UserRepo) (*Bot, error) {
	tb, err := telebot.NewBot(telebot.Settings{Client: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, Token: cfg.BotToken, Poller: &telebot.LongPoller{Timeout: 10 * time.Second}, OnError: func(error, telebot.Context) { log.Print("Telegram request or handler failed") }})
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
	return &Bot{media: newBannerStore(), refreshing: map[messageKey]bool{}, tb: tb, subService: subs, payService: pay, userRepo: users, adminIDs: cfg.AdminIDs,
		username: username, brand: tb.Me.FirstName, support: cfg.SupportURL, defaultPrice: price, defaultDurationDays: cfg.DefaultSubDurationDays}, nil
}

func (b *Bot) Start() {
	b.registerHandlers()
	b.tb.Start()
}

func (b *Bot) registerHandlers() {
	b.tb.Use(b.registerUser)
	b.tb.Handle("/start", b.start)
	b.tb.Handle("/admin", func(c telebot.Context) error { return b.navigate(c, "admin") })

	b.tb.Handle(telebot.OnCallback, func(c telebot.Context) error { return b.navigate(c, c.Data()) })

}
func (b *Bot) Stop() {
	b.mu.Lock()
	b.stopping = true
	b.mu.Unlock()
	b.tb.Stop()
	b.handlers.Wait()
}

// Coalesce simultaneous taps on one menu, including double checkout clicks.
// Payment idempotency and ownership checks still belong to PaymentService.
func (b *Bot) beginNavigation(key messageKey) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.navigating[key] {
		return false
	}
	if b.navigating == nil {
		b.navigating = make(map[messageKey]bool)
	}
	b.navigating[key] = true
	delete(b.refreshing, key)
	return true
}

func (b *Bot) endNavigation(key messageKey) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.navigating, key)
}

func (b *Bot) registerUser(next telebot.HandlerFunc) telebot.HandlerFunc {
	return func(c telebot.Context) error {
		b.mu.Lock()
		if b.stopping {
			b.mu.Unlock()
			return nil
		}
		b.handlers.Add(1)
		b.mu.Unlock()
		defer b.handlers.Done()
		// Reject stale callbacks before they can create invoices. Never deliver
		// a private subscription or admin prompt in a group.
		if c.Callback() != nil {
			answer := &telebot.CallbackResponse{}
			if c.Message() == nil || c.Message().ID == 0 || c.Message().Unixtime == 0 {
				_ = c.Respond(&telebot.CallbackResponse{Text: "Меню устарело. Откройте /start."})
				return nil
			}
			if c.Sender() == nil || c.Chat() == nil || c.Chat().ID != c.Sender().ID {
				return nil
			}
			key := messageKey{c.Sender().ID, c.Message().ID}
			if !b.beginNavigation(key) {
				_ = c.Respond(&telebot.CallbackResponse{Text: "Уже обрабатываем запрос…"})
				return nil
			}
			defer b.endNavigation(key)
			if strings.HasPrefix(c.Data(), "pay:") {
				answer.Text = "Создаём счёт…"
			} else if strings.HasPrefix(c.Data(), "check:") {
				answer.Text = "Проверяем оплату…"
			}
			if err := c.Respond(answer); err != nil {
				return nil
			}
		}
		if c.Sender() == nil || c.Chat() == nil || c.Chat().ID != c.Sender().ID {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		c.Set("context", ctx)
		user := c.Sender()
		err := b.userRepo.Create(ctx, &model.User{TgID: user.ID, Username: user.Username, CreatedAt: time.Now().UTC()})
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

func (b *Bot) navigate(c telebot.Context, data string) error {
	ctx, user := botContext(c), c.Sender().ID
	if c.Callback() != nil && !strings.HasPrefix(data, "check:") {
		if err := b.payService.LeaveInvoice(ctx, user, c.Message().ID); err != nil {
			return b.show(c, notice("Не удалось обновить меню. Попробуйте ещё раз."))
		}
	}
	route, arg, _ := strings.Cut(data, ":")
	switch route {
	case "home", "sub", "servers":
		a, err := b.subService.Access(ctx, user)
		if err != nil {
			return b.show(c, notice("Не удалось загрузить данные подписки. Попробуйте позже."))
		}
		if route == "home" {
			ref, err := b.payService.RecentReference(ctx, user)
			if err != nil {
				log.Print("Recent invoice unavailable")
			}
			return b.show(c, b.mainScreen(a, ref, c.Sender().FirstName, time.Now()))
		}
		// Old location buttons reopen current access without listing infrastructure.
		return b.show(c, subscription(a, time.Now(), false))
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
			return b.show(c, checkoutError(raw))
		}
		return b.displayInvoice(c, p, model.Awaiting)
	case "check":
		if ref, ok := paymentReference("pay_" + arg); ok {
			return b.check(c, ref)
		}
	case "help":
		a, err := b.subService.Access(ctx, user)
		if err != nil {
			return b.show(c, notice("Не удалось проверить подписку. Попробуйте позже."))
		}
		if a.Active || a.Suspended {
			return b.show(c, subscription(a, time.Now(), false))
		}
		return b.show(c, instructions(arg))
	case "about":
		return b.show(c, about(b.brand))
	case "admin", "stats":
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
	a, err := b.subService.Access(botContext(c), c.Sender().ID)
	if err != nil {
		return b.show(c, receiptProgress(true))
	}
	return b.show(c, subscription(a, time.Now(), true))
}

// PaymentReceived is called only after claiming a committed receipt. A successful
// send returns a function that edits that message after provisioning.
func (b *Bot) PaymentReceived(ctx context.Context, p model.Payment) (func(), string, int) {
	if p.MessageID > 0 {
		if _, err := b.deliver(p.UserTgID, p.MessageID, paidInvoice(), false); err != nil {
			log.Print("Could not edit original invoice")
		}
	}
	if ctx.Err() != nil {
		return nil, "pending", 60
	}
	id, err := b.deliver(p.UserTgID, 0, receiptProgress(false), false)
	if err != nil {
		var delay retryAfter
		if errors.As(err, &delay) {
			return nil, "pending", int(delay)
		}
		var flood telebot.FloodError
		if errors.As(err, &flood) {
			return nil, "pending", flood.RetryAfter
		}
		var rejection *telebot.Error
		if errors.As(err, &rejection) && rejection.Code >= 400 && rejection.Code < 500 {
			if rejection.Code == 429 {
				return nil, "pending", 60
			}
			return nil, "failed", 0
		}
		return nil, "uncertain", 0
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
	}, "sent", 0
}

func (b *Bot) show(c telebot.Context, s screen) error { _, err := b.render(c, s); return err }
func botContext(c telebot.Context) context.Context {
	if ctx, ok := c.Get("context").(context.Context); ok && ctx != nil {
		return ctx
	}

	return context.Background()
}
