package bot

import (
	"fmt"
	"html"
	"strings"
	"time"

	"vpn-bot/internal/client/panel"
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
func home() button                     { return action("Главное меню", "home") }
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
	return fmt.Sprintf("%d дн. %d ч", int(d.Hours())/24, int(d.Hours())%24)
}
func limit(gb int64) string {
	if gb == 0 {
		return "Трафик без ограничений"
	}
	return fmt.Sprintf("%d ГБ на каждом сервере", gb)
}
func status(a service.Access) string {
	switch {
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
	return screen{Banner: "payment", Text: "<b>Не удалось создать счёт</b>\n\nПовторите попытку или выберите другой способ оплаты.", Rows: []row{{primary(action("К способам оплаты", "plan:"+term))}, {home()}}}
}
func availability(a service.Access) string {
	return fmt.Sprintf("Серверы  ·  <b>%d из %d</b>", a.Ready, len(a.Locations))
}
func (b *Bot) mainScreen(a service.Access, recent string) screen {
	s := screen{Banner: "main"}
	if b.brand != "" && !strings.EqualFold(b.brand, "OBHOD VPN") {
		s.Text = "<b>" + htmlText(b.brand) + "</b>\n\n"
	}
	buy := "Выбрать тариф"
	if a.Active {
		s.Text += "<blockquote><b>" + status(a) + "</b>\nДо " + date(a.Until) + "\n" + availability(a) + "</blockquote>"
		buy = "Продлить"
	} else {
		s.Text += "<b>" + status(a) + "</b>\n\nВыберите тариф и получите одну ссылку для всех локаций."
	}
	if recent != "" {
		s.add(action("Проверить последний счёт", "check:"+recent))
	}
	if a.Active {
		s.add(primary(action("Моя подписка", "sub")))
		s.add(action(buy, "plans"), action("Серверы", "servers"))
	} else {
		s.add(primary(action(buy, "plans")))
		s.add(action("Моя подписка", "sub"), action("Серверы", "servers"))
	}
	s.add(action("Как подключиться", "help:home"))
	if b.support != "" {
		s.add(link("Поддержка", b.support), action("О сервисе", "about"))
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
	s := screen{Banner: "subscription", Text: "<b>" + status(a) + "</b>"}
	if paid {
		s.Text = "<b>Оплата получена</b>\n" + status(a)
	}
	if a.Active {
		s.Text += "\n\n<blockquote>До  <b>" + date(a.Until) + "</b>\nОсталось  ·  " + duration(a.Until.Sub(now)) + "\n" + availability(a) + "\n" + limit(a.TrafficGB) + "</blockquote>"
		if a.Retry {
			if a.Ready == 0 {
				s.Text += "\n\nПовторим настройку автоматически. Платить ещё раз не нужно."
			} else {
				s.Text += "\n\n<i>Остальные серверы подключим автоматически.</i>"
			}
		} else if a.Ready < len(a.Locations) {
			s.Text += "\n\n<i>Обновите статус чуть позже.</i>"
		}
		if a.URL != "" {
			linkText := "<code>" + htmlText(a.URL) + "</code>"
			canCopy := len([]rune(a.URL)) <= 256
			if !canCopy {
				linkText = "<blockquote expandable>" + htmlText(a.URL) + "</blockquote>"
			}
			full := s.Text + "\n\n<b>Личная ссылка</b>\n" + linkText + "\n<i>Не передавайте её другим.</i>"
			// A receipt edit cannot replace the photo with text. Keep its confirmation
			// and let the owner request the unabridged URL in a text message.
			if paid && !fitsCaption(full) {
				s.add(primary(action("Открыть ссылку", "sub")))
			} else {
				s.Text = full
				if canCopy {
					s.add(primary(button{Text: "Скопировать ссылку", Copy: &copyText{a.URL}}))
				}
			}
		}
		if a.Ready == 0 {
			s.add(primary(action("Обновить статус", "sub")))
			s.add(action("Как подключиться", "help:sub"))
		} else {
			s.add(action("Инструкция", "help:sub"), action("Обновить", "sub"))
		}
		s.add(action("Продлить подписку", "plans:sub"))
	} else {
		if a.Expired {
			s.Text += "\n" + date(a.Until) + "\n\nПродлите подписку, чтобы снова подключиться."
		} else {
			s.Text += "\n\nВыберите тариф. После оплаты здесь появится ссылка для подключения ко всем серверам."
		}
		s.add(primary(action("Выбрать тариф", "plans:sub")))
	}
	s.add(home())
	return s
}
func servers(a service.Access, page int) screen {
	s := screen{Banner: "servers", Text: "<b>Доступные локации</b>"}
	const size = 7
	total := len(a.Locations)
	if total == 0 {
		s.Text = "<b>Сейчас нет активных серверов</b>\n\nПроверьте список позже."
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
		label := "Пока недоступен"
		if loc.Ready {
			label = "Доступен"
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
	s := screen{Banner: "instructions", Text: "<b>Как подключить VPN</b>\n\n<b>1. Скопируйте ссылку</b>\nОткройте «Моя подписка» и скопируйте личную ссылку.\n\n<b>2. Добавьте подписку</b>\nВ приложении с поддержкой VLESS / Reality и текстовых подписок, например v2rayNG, выберите импорт по URL. Вставьте ссылку.\n\n<b>3. Подключитесь</b>\nОбновите подписку, выберите сервер и включите VPN."}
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
	s := screen{Banner: "plans", Text: "<b>Выберите срок подписки</b>\nВсе локации по одной ссылке\n" + limit(b.traffic)}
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
	if origin == "sub" {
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
	s := screen{Banner: "payment", Text: fmt.Sprintf("<b>Выберите способ оплаты</b>\n\n<blockquote>%s  ·  %d дн.\nВсе локации\n%s</blockquote>", term(t.Months), t.Days, limit(b.traffic))}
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
		s.Text += "\n\nДля оплаты создайте новый счёт."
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

func formatTraffic(t *panel.ClientTraffic) string {
	if t == nil {
		return "0 MB / ∞"
	}

	return formatBytes(t.Up+t.Down) + " / " + func() string {
		if t.Total <= 0 {
			return "∞"
		}

		return formatBytes(t.Total)
	}()
}

func formatBytes(v int64) string {
	const gb = int64(1024 * 1024 * 1024)
	const mb = int64(1024 * 1024)

	if v < gb {
		return fmt.Sprintf("%.0f MB", float64(v)/float64(mb))
	}

	return fmt.Sprintf("%.2f GB", float64(v)/float64(gb))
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
