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
	Text string    `json:"text"`
	Data string    `json:"callback_data,omitempty"`
	URL  string    `json:"url,omitempty"`
	Copy *copyText `json:"copy_text,omitempty"`
}
type copyText struct {
	Text string `json:"text"`
}
type row []button
type screen struct {
	Text string
	Rows []row
}

func (s *screen) add(btns ...button)   { s.Rows = append(s.Rows, btns) }
func action(label, data string) button { return button{Text: label, Data: data} }
func link(label, url string) button    { return button{Text: label, URL: url} }
func home() button                     { return action("🏠 Главное меню", "home") }
func back(to string) button            { return action("‹ Назад", to) }
func htmlText(v string) string         { return html.EscapeString(v) }
func date(d time.Time) string          { return d.UTC().Format("02.01.2006 · 15:04 UTC") }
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
		return "Без лимита трафика"
	}
	return fmt.Sprintf("Трафик · %d ГБ на сервер", gb)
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
func (b *Bot) mainScreen(a service.Access, recent string) screen {
	s := screen{Text: "<b>" + htmlText(b.brand) + "</b>\n\n" + status(a)}
	buy := "Выбрать тариф"
	if a.Active {
		buy = "Продлить подписку"
		s.Text += "\nДо " + date(a.Until)
	}
	if recent != "" {
		s.add(action("Проверить последний счёт", "check:"+recent))
	}
	s.add(action("💳 "+buy, "plans"))
	s.add(action("🔑 Моя подписка", "sub"), action("🌍 Серверы", "servers"))
	s.add(action("Как подключиться", "help:home"))
	if b.support != "" {
		s.add(link("Поддержка", b.support), action("О сервисе", "about"))
	} else {
		s.add(action("О сервисе", "about"))
	}
	return s
}
func paidInvoice() screen {
	return screen{Text: "<b>Счёт оплачен</b>", Rows: []row{{action("Моя подписка", "sub"), home()}}}
}

func receiptProgress(unavailable bool) screen {
	text := "Настраиваем доступ к серверам."
	if unavailable {
		text = "Не удалось загрузить статус подписки. Проверьте его позже."
	}
	return screen{Text: "✅ <b>Оплата получена</b>\n\n" + text + " Повторно оплачивать счёт не нужно.", Rows: []row{{action("Проверить статус", "sub"), home()}}}
}

func subscription(a service.Access, now time.Time, paid bool) screen {
	title := "🔑 Моя подписка"
	if paid {
		title = "✅ Оплата получена"
	}
	s := screen{Text: "<b>" + title + "</b>\n\n" + status(a)}
	if !a.Until.IsZero() {
		s.Text += "\nДо " + date(a.Until)
	}
	if a.Active {
		s.Text += "\nОсталось · " + duration(a.Until.Sub(now)) + "\n" + limit(a.TrafficGB) + fmt.Sprintf("\nСерверы · %d из %d", a.Ready, len(a.Locations))
		if a.Retry {
			s.Text += "\n\nПовторим настройку автоматически. Платить ещё раз не нужно."
		} else if a.Ready < len(a.Locations) {
			s.Text += "\n\nОбновите статус через минуту."
		}
		if a.URL != "" {
			s.Text += "\n\n<b>Ссылка для подключения</b>\n<code>" + htmlText(a.URL) + "</code>\nНе передавайте её другим."
			if len([]rune(a.URL)) <= 256 {
				s.add(button{Text: "Скопировать ссылку", Copy: &copyText{a.URL}})
			}
		}
		s.add(action("Как подключиться", "help:sub"), action("Обновить", "sub"))
		s.add(action("Продлить подписку", "plans:sub"))
	} else {
		s.add(action("Выбрать тариф", "plans:sub"))
	}
	s.add(home())
	return s
}
func servers(a service.Access, page int) screen {
	s := screen{Text: "🌍 <b>Серверы</b>\n\n"}
	if len(a.Locations) == 0 {
		s.Text += "Сейчас нет активных серверов."
	}
	if !a.Active && len(a.Locations) > 0 {
		s.Text += "В подписку входят все локации.\n\n"
	}
	const size = 10
	if page < 0 || page > (len(a.Locations)-1)/size {
		page = 0
	}
	start := page * size
	end := min(start+size, len(a.Locations))
	for _, loc := range a.Locations[start:end] {
		label := "В тарифе"
		if loc.Ready {
			label = "🟢 Доступен"
		} else if a.Active {
			label = "Пока недоступен"
		}
		name := []rune(loc.Name)
		s.Text += fmt.Sprintf("<b>%s</b> · %s\n", htmlText(string(name[:min(60, len(name))])), label)
	}
	var nav row
	if start > 0 {
		nav = append(nav, action("‹ Ранее", fmt.Sprintf("servers:%d", page-1)))
	}
	if end < len(a.Locations) {
		nav = append(nav, action("Далее ›", fmt.Sprintf("servers:%d", page+1)))
	}
	if len(nav) > 0 {
		s.add(nav...)
	}
	s.add(action("Моя подписка", "sub"), home())
	return s
}
func instructions(origin string) screen {
	s := screen{Text: "📱 <b>Как подключиться</b>\n\n1. В «Моей подписке» скопируйте ссылку.\n\n2. Откройте клиент с поддержкой VLESS / Reality и текстовых подписок, например v2rayNG. Добавьте подписку по URL и вставьте ссылку.\n\n3. Обновите список, выберите сервер и подключитесь.\n\nПосле добавления серверов достаточно обновить подписку."}
	if origin == "sub" {
		s.add(back("sub"), home())
	} else {
		s.add(action("Моя подписка", "sub"), home())
	}
	return s
}
func (b *Bot) plans(methods []payment.Method, origin string) screen {
	s := screen{Text: "💳 <b>Выберите тариф</b>\n\nВсе доступные серверы · одна ссылка\n" + limit(b.traffic)}
	if len(methods) == 0 {
		s.Text += "\n\nОплата временно недоступна."
	} else {
		for _, t := range payment.Plans(b.defaultDurationDays, b.defaultPrice) {
			months := t.Months
			label := fmt.Sprintf("%d %s · %d дн.", months, monthsWord(months), t.Days)
			if t.Discount > 0 {
				label += fmt.Sprintf(" · −%d%%", t.Discount)
			}
			s.Text += "\n\n<b>" + label + "</b>\n" + htmlText(prices(t, methods))
			s.add(action(label, fmt.Sprintf("plan:%d", months)))
		}
	}
	if origin == "sub" {
		s.add(back("sub"), home())
	} else {
		s.add(action("‹ Назад в главное меню", "home"))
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
	s := screen{Text: fmt.Sprintf("💳 <b>Способ оплаты</b>\n\n%d %s · %d дн.\nВсе доступные серверы\n%s", t.Months, monthsWord(t.Months), t.Days, limit(b.traffic))}
	for _, m := range methods {
		s.add(action(m.Name+" · "+prices(t, []payment.Method{m}), fmt.Sprintf("pay:%d:%s", t.Months, m.ID)))
	}
	if len(methods) == 0 {
		s.Text += "\n\nОплата временно недоступна."
	}
	s.add(back("plans"), home())
	return s
}
func invoice(p *model.Payment, m payment.Method, state model.InvoiceStatus, months int) screen {
	heading := "🕓 Ожидаем оплату"
	switch state {
	case model.Expired:
		heading = "Срок действия счёта истёк"
	case model.Awaiting:
	default:
		heading = "Не удалось проверить оплату. Повторите проверку позже."
	}
	plan := fmt.Sprintf("%d дн.", p.DurationDays)
	if months > 0 {
		plan = fmt.Sprintf("%d %s · %s", months, monthsWord(months), plan)
	}
	s := screen{Text: fmt.Sprintf("💳 <b>Счёт · %s</b>\n\n%s\n\nТариф · %s\nК оплате · <b>%s %s</b>", htmlText(m.Name), heading, plan, p.Amount.StringFixed(2), htmlText(p.Asset))}
	if state == model.Awaiting {
		if p.ExpiresAt != nil {
			s.Text += "\nДействует до " + date(*p.ExpiresAt)
		}
		s.Text += "\n\n" + htmlText(m.Instructions)
		s.add(link("Оплатить · "+m.Name, p.PayURL))
		s.add(link("Конфиденциальность", "https://telegra.ph/Politika-konfidencialnosti-11-23-30"), link("Соглашение", "https://telegra.ph/Polzovatelskoe-soglashenie-02-11-46"))
	}
	if state != model.Expired {
		s.add(action("Проверить оплату", "check:"+p.ID))
	} else {
		s.add(action("Новый счёт", "plans"))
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
	return screen{Text: "ℹ️ <b>" + htmlText(brand) + "</b>\n\nОдна подписка открывает доступ ко всем доступным серверам. Используйте сервис в соответствии с местным законодательством. Доступность отдельных сайтов зависит от сети.",
		Rows: []row{{link("Политика конфиденциальности", "https://telegra.ph/Politika-konfidencialnosti-09-11-54")}, {link("Пользовательское соглашение", "https://telegra.ph/Polzovatelskoe-soglashenie-09-11-25")}, {home()}}}
}
