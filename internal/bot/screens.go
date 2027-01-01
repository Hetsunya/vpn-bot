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

// The pinned telebot version predates copy_text. Send native Bot API markup
// through telebot.Raw for this button and the other buttons in its keyboard.
type button struct {
	Text  string    `json:"text"`
	Style string    `json:"style,omitempty"`
	Data  string    `json:"callback_data,omitempty"`
	URL   string    `json:"url,omitempty"`
	Copy  *copyText `json:"copy_text,omitempty"`
}
type copyText struct {
	Text string `json:"text"`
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
func compact(raw string, limit int) string {
	name := []rune(strings.Join(strings.Fields(raw), " "))
	if len(name) <= limit {
		return string(name)
	}
	return string(name[:limit-1]) + "…"
}
func htmlText(v string) string { return html.EscapeString(v) }
func date(d time.Time) string  { return d.UTC().Format("02.01.2006 · 15:04 UTC") }
func duration(d time.Duration) string {
	if d <= 0 {
		return "0 мин"
	}
	if d < time.Minute {
		return "меньше минуты"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d мин", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d ч", int(d.Hours()))
	}
	return days(int(d / (24 * time.Hour)))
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
	return primary(link("📲 Подключить устройство", prefix+"/connect/"+token)), true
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
	case a.Ready < len(a.Locations):
		return "🟡 Доступна часть серверов"
	default:
		return "🟢 Подписка активна"
	}
}
func notice(text string) screen {
	return screen{Text: "<b>Обратите внимание</b>\n\n" + htmlText(text), Rows: []row{{home()}}}
}
func checkoutError(term string) screen {
	return screen{Banner: "payment", Text: "<b>Не удалось подтвердить создание счёта</b>\n\nЕсли вы уже оплатили счёт, не платите повторно. Проверьте подписку в главном меню.", Rows: []row{{primary(action("К способам оплаты", "plan:"+term))}, {home()}}}
}
func availability(a service.Access) string {
	if a.Ready < len(a.Locations) {
		return fmt.Sprintf("Локации в ключе  ·  <b>%d из %d</b>", a.Ready, len(a.Locations))
	}
	return fmt.Sprintf("🌍 Локаций в ключе  ·  <b>%d</b>", a.Ready)
}
func (b *Bot) mainScreen(a service.Access, recent string) screen {
	s := screen{Banner: "main"}
	if b.brand != "" && !strings.EqualFold(b.brand, "OBHOD VPN") {
		s.Text = "<b>" + htmlText(b.brand) + "</b>\n\n"
	}
	s.Text += "<b>" + status(a) + "</b>"
	if recent != "" {
		s.add(action("Проверить последний счёт", "check:"+recent))
	}
	switch {
	case a.Suspended:
		s.Text += "\n\nОбратитесь в поддержку. Оплата не снимает приостановку."
		s.add(action("📊 Моя подписка", "sub"))
	case a.Active && !a.Expired:
		s.Text += "\nДо " + date(a.Until)
		if a.Ready > 0 {
			s.Text += "\n" + availability(a)
		} else {
			s.Text += "\n\nДоступ обновится автоматически. Повторно платить не нужно."
		}
		s.add(action("📊 Моя подписка", "sub"))
		if btn, ok := connectButton(a); ok {
			s.add(btn)
		}
		s.add(action("💳 Продлить подписку", "plans:extend"))
	default:
		s.Text += "\n\nОдна подписка для всех локаций. Выберите срок, затем добавьте ключ в приложение VPN."
		buy := "💳 Выбрать тариф"
		if a.Expired {
			buy = "💳 Продлить подписку"
		}
		s.add(primary(action(buy, "plans")))
		s.add(action("📲 Как подключиться", "help:home"), action("Моя подписка", "sub"))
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
	text := "Настраиваем доступ к серверам.\nЗдесь появится ссылка для подключения."
	if unavailable {
		text = "Пока не удалось получить данные подписки. Проверьте статус позже."
	}
	return screen{Banner: "subscription", Text: "<b>Оплата получена</b>\n\n" + text + "\n\n<i>Повторно платить не нужно.</i>", Rows: []row{{primary(action("Проверить статус", "sub"))}, {home()}}}
}

func subscription(a service.Access, now time.Time, paid bool) screen {
	if !a.Until.IsZero() && !a.Until.After(now) {
		a.Expired = true
	}
	s := screen{Banner: "subscription", Text: "<b>📊 Моя подписка</b>"}
	if paid {
		s.Text = "<b>Оплата получена</b>"
	}
	s.Text += "\n\n" + status(a)
	switch {
	case a.Suspended:
		if !a.Until.IsZero() {
			s.Text += "\nОплачено до " + date(a.Until)
		}
		s.Text += "\n\nОбратитесь в поддержку через главное меню. Оплата не возобновит доступ."
	case a.Expired:
		if !a.Until.IsZero() {
			s.Text += "\nСрок истёк " + date(a.Until)
		}
		s.Text += "\n\nПродлите подписку, чтобы снова подключиться."
		s.add(primary(action("💳 Продлить подписку", "plans:renew")))
	case !a.Active:
		s.Text += "\n\nПосле оплаты здесь появится ключ для подключения."
		s.add(primary(action("💳 Выбрать тариф", "plans:sub")))
	default:
		s.Text += "\n\n<blockquote>"
		if a.TariffDays > 0 {
			s.Text += "Последний тариф  ·  <b>" + days(a.TariffDays) + "</b>\n"
		}
		s.Text += "До  ·  <b>" + date(a.Until) + "</b>\nОсталось  ·  <b>" + duration(a.Until.Sub(now)) + "</b>"
		if bar := progress(a, now); bar != "" {
			s.Text += "\n<code>" + bar + "</code>"
		}
		s.Text += "</blockquote>"
		if a.Ready > 0 || len(a.Locations) > 0 {
			s.Text += "\n\n" + availability(a)
		}
		if a.Ready == 0 {
			s.Text += "\n\nПовторим настройку автоматически. Платить ещё раз не нужно."
		} else if a.Retry {
			s.Text += "\n\n<i>Обновляем доступ. Изменения ещё не подтверждены.</i>"
		}
		if a.URL != "" && a.Ready > 0 {
			full := s.Text + "\n\n<b>🔑 Ключ подписки</b>\n<code>" + htmlText(a.URL) + "</code>\n<i>Не передавайте ключ другим.</i>"
			if paid && !fitsCaption(full) {
				s.add(primary(action("Открыть ключ", "sub")))
			} else {
				s.Text = full
				if btn, ok := connectButton(a); ok {
					s.add(btn)
				}
				var tools row
				if len([]rune(a.URL)) <= 256 {
					tools = append(tools, button{Text: "Копировать ключ", Copy: &copyText{a.URL}})
				}
				tools = append(tools, action("Локации", "servers"))
				s.add(tools...)
			}
		}
		if a.Ready > 0 {
			s.add(action("💳 Продлить подписку", "plans:renew"))
		}
	}
	if a.Active || a.Suspended {
		s.add(action("🔄 Обновить", "sub"))
	}
	s.add(home())
	return s
}
func servers(a service.Access, page int) screen {
	s := screen{Banner: "servers", Text: "<b>Локации в подписке</b>"}
	const size = 7
	total := len(a.Locations)
	if total == 0 {
		s.Text = "<b>Список локаций пока недоступен</b>\n\nПроверьте список позже."
	} else if !a.Active {
		s.Text += "\nВсе локации входят в подписку."
	} else {
		s.Text += fmt.Sprintf("\nДоступно  ·  <b>%d из %d</b>", a.Ready, total)
	}
	if page < 0 || page > (total-1)/size {
		page = 0
	}
	start := page * size
	end := min(start+size, total)
	var names []string
	for _, loc := range a.Locations[start:end] {
		name := htmlText(compact(loc.Name, 45))
		if !a.Active {
			names = append(names, name)
			continue
		}
		label := "Обновляется"
		if loc.Ready {
			label = "В ключе"
		}
		names = append(names, "<b>"+name+"</b>  ·  "+label)
	}
	if len(names) > 0 {
		s.Text += "\n\n<blockquote>" + strings.Join(names, "\n") + "</blockquote>"
	}
	if a.Active && a.Ready > 0 {
		s.Text += "\n\n<i>Выберите сервер в приложении VPN.</i>"
	}
	var nav row
	if start > 0 {
		nav = append(nav, action("‹ Ранее", fmt.Sprintf("servers:%d", page-1)))
	}
	if end < total {
		nav = append(nav, action("Далее ›", fmt.Sprintf("servers:%d", page+1)))
	}
	if len(nav) > 0 {
		s.add(nav...)
	}
	s.add(action("Моя подписка", "sub"), home())
	return s
}
func instructions(origin string) screen {
	s := screen{Banner: "instructions", Text: "<b>📲 Подключение устройства</b>\n\nВыберите тариф. После оплаты откройте «Моя подписка» → «Подключить устройство». Там можно выбрать приложение и добавить ключ."}
	if origin == "sub" {
		s.add(back("sub"), home())
	} else {
		s.add(primary(action("Моя подписка", "sub")))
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
	s := screen{Banner: "plans", Text: "<b>" + title + "</b>\nВсе локации по одной ссылке\n" + unlimited}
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
	s := screen{Banner: "payment", Text: fmt.Sprintf("<b>Выберите способ оплаты</b>\n\n<blockquote>%s  ·  %d дн.\nВсе локации\n%s</blockquote>", term(t.Months), t.Days, unlimited)}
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
			s.Text += "\n\nОплатите до " + date(*p.ExpiresAt)
		}
		if m.Instructions != "" {
			s.Text += "\n\n" + htmlText(m.Instructions)
		}
		s.add(primary(link("Оплатить "+amount, p.PayURL)))
		s.add(action("Проверить оплату", "check:"+p.ID))
		s.add(link("О данных", "https://telegra.ph/Politika-konfidencialnosti-11-23-30"), link("Соглашение", "https://telegra.ph/Polzovatelskoe-soglashenie-02-11-46"))
	case model.Expired:
		s.Text += "\n\nЕсли вы уже оплатили счёт, проверьте статус. Если нет, создайте новый."
		s.add(action("Проверить оплату", "check:"+p.ID))
		s.add(primary(action("Новый счёт", "plans")))
	default:
		s.Text += "\n\nЕсли деньги списаны, не платите повторно. Проверьте статус чуть позже."
		s.add(primary(action("Проверить оплату", "check:"+p.ID)))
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
	return screen{Banner: "main", Text: "<b>О сервисе " + htmlText(brand) + "</b>\n\nОдна подписка для всех локаций. Если появится новый сервер, обновите список в приложении VPN.\n\n<i>Соблюдайте местное законодательство. Доступность сайтов зависит от сети.</i>",
		Rows: []row{{link("Политика конфиденциальности", "https://telegra.ph/Politika-konfidencialnosti-09-11-54")}, {link("Пользовательское соглашение", "https://telegra.ph/Polzovatelskoe-soglashenie-09-11-25")}, {home()}}}
}
