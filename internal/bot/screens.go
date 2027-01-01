package bot

import (
	"fmt"
	"html"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"vpn-bot/internal/model"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/service"
)

// telebot v3.3.8 lacks InlineButton.Style. Both send and edit use this
// narrow Bot API representation via messageFields.
type button struct {
	Text  string `json:"text"`
	Style string `json:"style,omitempty"`
	Data  string `json:"callback_data,omitempty"`
	URL   string `json:"url,omitempty"`
}
type row []button
type screen struct {
	Banner string
	Text   string
	Rows   []row
}

func (s screen) textFallback() string {
	if s.Banner == "main" && !strings.Contains(strings.ToUpper(s.Text), "OBHOD VPN") {
		return "<b>OBHOD VPN</b>\n\n" + s.Text
	}
	return s.Text
}
func (s *screen) add(btns ...button)   { s.Rows = append(s.Rows, btns) }
func action(label, data string) button { return button{Text: label, Data: data} }
func link(label, url string) button    { return button{Text: label, URL: url} }
func home() button                     { return action("‹ Главное меню", "home") }
func back(to string) button            { return action("‹ Назад", to) }
func primary(btn button) button        { btn.Style = "primary"; return btn }
func success(btn button) button        { btn.Style = "success"; return btn }
func compact(raw string, limit int) string {
	name := []rune(strings.Join(strings.Fields(raw), " "))
	if len(name) <= limit {
		return string(name)
	}
	return string(name[:limit-1]) + "…"
}
func htmlText(v string) string { return html.EscapeString(v) }
func date(d time.Time) string  { return d.UTC().Format("02.01.2006") }

// Show completed 24-hour units of remaining time, never calendar-day differences.
func remaining(d time.Duration) string {
	if d <= 0 {
		return days(0)
	}
	if d < 24*time.Hour {
		return "менее суток"
	}
	return days(int(d / (24 * time.Hour)))
}

func displayAccess(a service.Access, now time.Time) service.Access {
	if !a.Until.IsZero() && !a.Until.After(now) {
		a.Expired = true
	}
	if a.Expired || a.Suspended || a.Until.IsZero() {
		a.Active = false
	}
	return a
}

func days(n int) string {
	word := "дней"
	if n%100 < 11 || n%100 > 14 {
		switch n % 10 {
		case 1:
			word = "день"
		case 2, 3, 4:
			word = "дня"
		}
	}
	return fmt.Sprintf("%d %s", n, word)
}

// Round positive fractions up to keep the last segment until the deadline.
func progress(a service.Access, now time.Time) string {
	if !a.Active || a.Expired || a.Suspended || a.PeriodStart == nil || a.PeriodStart.IsZero() || a.PeriodStart.After(now) || !a.Until.After(now) {
		return ""
	}
	span := a.Until.Sub(*a.PeriodStart)
	if span <= 0 || span == time.Duration(math.MaxInt64) {
		return ""
	}
	n := min(10, max(1, int(math.Ceil(10*float64(a.Until.Sub(now))/float64(span)))))
	return strings.Repeat("▰", n) + strings.Repeat("▱", 10-n)
}

func connectButton(a service.Access) (button, bool) {
	if !a.Active || a.Suspended || a.Expired || a.Ready < 1 {
		return button{}, false
	}
	u, err := url.Parse(a.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return button{}, false
	}
	prefix, token, ok := strings.Cut(a.URL, "/subscription/")
	id, err := uuid.Parse(token)
	if !ok || err != nil || id.String() != token {
		return button{}, false
	}
	return success(link("📲 Подключить устройство", prefix+"/connect/"+token)), true
}

const unlimited = "Трафик без ограничений"

func status(a service.Access) string {
	switch {
	case a.Suspended:
		return "Подписка приостановлена"
	case a.Expired:
		return "Срок подписки истёк"
	case !a.Active && !a.Until.IsZero():
		return "Подписка отключена"
	case !a.Active:
		return "Нет активной подписки"
	case a.Ready == 0 && a.Retry:
		return "🟠 Доступ пока не настроен"
	case a.Ready == 0:
		return "⏳ Настраиваем доступ"
	default:
		return "🟢 Подписка активна"
	}
}
func notice(text string) screen {
	return screen{Text: "<b>Обратите внимание</b>\n\n" + htmlText(text), Rows: []row{{home()}}}
}
func checkoutError(term string) screen {
	return screen{Banner: "payment", Text: "<b>Не удалось подтвердить создание счёта</b>\n\nЕсли вы уже оплатили счёт, не платите повторно. Проверьте подписку в главном меню.", Rows: []row{{action("К способам оплаты", "plan:"+term)}, {home()}}}
}
func (b *Bot) mainScreen(a service.Access, recent, firstName string, now time.Time) screen {
	a = displayAccess(a, now)
	greeting := "Привет"
	if name := compact(firstName, 48); name != "" {
		greeting += ", " + htmlText(name)
	}
	welcome := "Добро пожаловать!"
	// A prior entitlement is positive evidence of a returning subscriber.
	if !a.Until.IsZero() {
		welcome = "Рады видеть тебя снова."
	}
	s := screen{Banner: "main", Text: "<b>" + greeting + "! 👋</b>\n" + welcome + "\n\n<b>" + status(a) + "</b>"}
	if recent != "" {
		s.add(action("Проверить последний счёт", "check:"+recent))
	}
	switch {
	case a.Suspended:
		s.Text += "\n\nОбратись в поддержку. Оплата не снимает приостановку."
		s.add(action("📊 Моя подписка", "sub"))
	case a.Active:
		s.Text += "\nДо " + date(a.Until) + " — осталось " + remaining(a.Until.Sub(now)) + "."
		if a.Ready == 0 {
			s.Text += "\n\nДоступ обновится автоматически. Повторно платить не нужно."
		}
		s.add(action("📊 Моя подписка", "sub"))
		if btn, ok := connectButton(a); ok {
			s.add(btn)
		}
		s.add(primary(action("💳 Продлить подписку", "plans:extend")))
	default:
		if a.Expired {
			s.add(primary(action("💳 Продлить подписку", "plans:extend")))
		} else {
			s.add(success(action("💳 Купить подписку", "plans")))
		}
		s.add(action("📲 Как подключиться", "help:home"))
		s.add(action("Моя подписка", "sub"))
	}
	if b.support != "" {
		s.add(link("💬 Поддержка", b.support), action("О сервисе", "about"))
	} else {
		s.add(action("О сервисе", "about"))
	}
	return s
}
func paidInvoice() screen {
	return screen{Banner: "payment", Text: "<b>Счёт оплачен</b>\nСрок подписки обновлён.", Rows: []row{{action("Моя подписка", "sub"), home()}}}
}
func receiptProgress(unavailable bool) screen {
	text := "Настраиваем доступ.\nЗдесь появится ссылка для подключения."
	if unavailable {
		text = "Пока не удалось получить данные подписки. Проверьте статус позже."
	}
	return screen{Banner: "subscription", Text: "<b>Оплата получена</b>\n\n" + text + "\n\n<i>Повторно платить не нужно.</i>", Rows: []row{{action("Проверить статус", "sub")}, {home()}}}
}

func subscription(a service.Access, now time.Time, paid bool) screen {
	a = displayAccess(a, now)
	s := screen{Banner: "subscription", Text: "<b>📊 Моя подписка</b>"}
	if paid {
		s.Text = "<b>Оплата получена</b>"
	}
	state := status(a)
	if a.Active && a.Ready > 0 {
		state = "🟢 Активна"
	}
	s.Text += "\n\n" + state
	switch {
	case a.Suspended:
		if !a.Until.IsZero() {
			s.Text += "\nОплачено до " + date(a.Until)
		}
		s.Text += "\n\nОбратись в поддержку через главное меню. Оплата не возобновит доступ."
	case a.Expired:
		if !a.Until.IsZero() {
			s.Text += "\nСрок истёк " + date(a.Until)
		}
		s.add(primary(action("💳 Продлить подписку", "plans:renew")))
	case !a.Active:
		s.Text += "\n\nПосле оплаты здесь появится ключ для подключения."
		s.add(success(action("💳 Купить подписку", "plans:sub")))
	default:
		s.Text += "\n\nДействует до: <b>" + date(a.Until) + "</b>\nОсталось: <b>" + remaining(a.Until.Sub(now)) + "</b>"
		if bar := progress(a, now); bar != "" {
			s.Text += "\n<code>" + bar + "</code>"
		}
		if a.Ready == 0 || a.URL == "" {
			s.Text += "\n\nПовторим настройку автоматически. Платить ещё раз не нужно."
			s.add(action("Проверить статус", "sub"))
			break
		}
		if a.Retry {
			s.Text += "\n\n<i>Обновляем доступ. Изменения ещё не подтверждены.</i>"
		}
		full := s.Text + "\n\n<b>🔑 Ключ подписки</b>\n<code>" + htmlText(a.URL) + "</code>\n<i>Нажми на ключ, чтобы скопировать.</i>"
		if paid && !fitsCaption(full) {
			s.add(action("Открыть ключ", "sub"))
		} else {
			s.Text = full
			if btn, ok := connectButton(a); ok {
				s.add(btn)
			}
		}
		s.add(primary(action("💳 Продлить подписку", "plans:renew")))
	}
	s.add(home())
	return s
}

func instructions(origin string) screen {
	s := screen{Banner: "instructions", Text: "<b>📲 Подключение устройства</b>\n\nВыберите тариф. После оплаты откройте «Моя подписка» → «Подключить устройство». Там можно выбрать приложение и добавить ключ."}
	if origin == "sub" {
		s.add(back("sub"), home())
	} else {
		s.add(action("Моя подписка", "sub"))
		s.add(home())
	}
	return s
}
func term(months int) string { return fmt.Sprintf("%d %s", months, monthsWord(months)) }
func (b *Bot) plans(methods []payment.Method, origin string) screen {
	title := "Выберите срок подписки"
	if origin == "renew" || origin == "extend" {
		title = "На сколько продлить подписку?"
	}
	s := screen{Banner: "plans", Text: "<b>" + title + "</b>\n" + unlimited}
	if len(methods) == 0 {
		s.Text = "<b>Оплата временно недоступна</b>\n\nСейчас нет доступных способов оплаты. Попробуйте позже."
	} else {
		var options []string
		for _, t := range payment.Plans(b.defaultDurationDays, b.defaultPrice) {
			title := term(t.Months)
			details := fmt.Sprintf("%d дн.", t.Days)
			if t.Discount > 0 {
				details += fmt.Sprintf("  ·  −%d%%", t.Discount)
			}
			amount := prices(t, methods)
			label := title + "  ·  " + amount
			if len([]rune(label)) > 29 {
				details += "\n" + htmlText(amount)
				label = title
			}
			options = append(options, "<b>"+title+"</b>  ·  "+details)
			s.add(action(label, fmt.Sprintf("plan:%d", t.Months)))
		}
		s.Text += "\n\n<blockquote>" + strings.Join(options, "\n") + "</blockquote>"
	}
	if origin == "sub" || origin == "renew" {
		s.add(back("sub"), home())
	} else {
		s.add(action("‹ Главное меню", "home"))
	}
	return s
}
func prices(t payment.Plan, methods []payment.Method) string {
	var labels []string
	seen := map[string]bool{}
	for _, m := range methods {
		label := t.Price(m).StringFixed(2) + " " + m.Currency
		if !seen[label] {
			labels = append(labels, label)
			seen[label] = true
		}
	}
	return strings.Join(labels, " / ")
}
func (b *Bot) methods(t payment.Plan, methods []payment.Method) screen {
	s := screen{Banner: "payment", Text: fmt.Sprintf("<b>Выберите способ оплаты</b>\n\n<blockquote>%s  ·  %d дн.\n%s</blockquote>", term(t.Months), t.Days, unlimited)}
	for i, m := range methods {
		amount := prices(t, []payment.Method{m})
		width := max(8, 27-len([]rune(amount)))
		name := compact(m.Name, width)
		if name != m.Name {
			// Keep similar long names distinguishable even at the same price.
			prefix := fmt.Sprintf("%d. ", i+1)
			name = compact(prefix+m.Name, width)
			s.Text += "\n\n" + prefix + htmlText(m.Name) + "\n<b>" + htmlText(amount) + "</b>"
		}
		btn := action(name+"  ·  "+amount, fmt.Sprintf("pay:%d:%s", t.Months, m.ID))
		if len(methods) == 1 {
			btn = primary(btn)
		}
		s.add(btn)
	}
	if len(methods) == 0 {
		s.Text = "<b>Оплата временно недоступна</b>\n\nСейчас нет доступных способов оплаты. Попробуйте позже."
	}
	s.add(back("plans"), home())
	return s
}
func invoice(p *model.Payment, m payment.Method, state model.InvoiceStatus, months int) screen {
	heading := "Ожидаем оплату"
	switch state {
	case model.Expired:
		heading = "Срок действия счёта истёк"
	case model.Awaiting:
	default:
		heading = "Проверка временно недоступна"
	}
	plan := fmt.Sprintf("%d дн.", p.DurationDays)
	if months > 0 {
		plan = term(months) + "  ·  " + plan
	}
	amount := p.Amount.StringFixed(2) + " " + p.Asset
	s := screen{Banner: "payment", Text: "<b>" + heading + "</b>\n\n<blockquote>" + htmlText(m.Name) + "\n" + plan + "\nСумма  ·  <b>" + htmlText(amount) + "</b></blockquote>"}
	switch state {
	case model.Awaiting:
		if p.ExpiresAt != nil {
			s.Text += "\n\nОплатите до " + p.ExpiresAt.UTC().Format("02.01.2006 · 15:04 UTC")
		}
		if m.Instructions != "" {
			s.Text += "\n\n" + htmlText(m.Instructions)
		}
		s.add(success(link("Оплатить "+amount, p.PayURL)))
		s.add(action("Проверить оплату", "check:"+p.ID))
		s.add(link("О данных", "https://telegra.ph/Politika-konfidencialnosti-11-23-30"), link("Соглашение", "https://telegra.ph/Polzovatelskoe-soglashenie-02-11-46"))
	case model.Expired:
		s.Text += "\n\nЕсли вы уже оплатили счёт, проверьте статус. Если нет, создайте новый."
		s.add(action("Проверить оплату", "check:"+p.ID))
		s.add(action("Новый счёт", "plans"))
	default:
		s.Text += "\n\nЕсли деньги списаны, не платите повторно. Проверьте статус чуть позже."
		s.add(action("Проверить оплату", "check:"+p.ID))
	}
	parent := "plans"
	if months > 0 {
		parent = fmt.Sprintf("plan:%d", months)
	}
	s.add(back(parent), home())
	return s
}

func monthsWord(months int) string {
	switch {
	case months%10 == 1 && months%100 != 11:
		return "месяц"

	case months%10 >= 2 &&
		months%10 <= 4 &&
		(months%100 < 10 || months%100 >= 20):
		return "месяца"

	default:
		return "месяцев"
	}
}

func (b *Bot) isAdmin(tgID int64) bool {
	for _, id := range b.adminIDs {
		if id == tgID {
			return true
		}
	}

	return false
}

func about(brand string) screen {
	return screen{Banner: "main", Text: "<b>О сервисе " + htmlText(brand) + "</b>\n\nКлюч подписки и инструкции по подключению доступны в разделе «Моя подписка».\n\n<i>Соблюдайте местное законодательство. Доступность сайтов зависит от сети.</i>",
		Rows: []row{{link("Политика конфиденциальности", "https://telegra.ph/Politika-konfidencialnosti-09-11-54")}, {link("Пользовательское соглашение", "https://telegra.ph/Polzovatelskoe-soglashenie-09-11-25")}, {home()}}}
}
