package bot

import (
	"fmt"
	"gopkg.in/telebot.v3"
)

func (b *Bot) admin(c telebot.Context, route string) error {
	if !b.isAdmin(c.Sender().ID) {
		return b.show(c, notice("Доступ запрещён."))
	}
	if route == "stats" {
		users, err := b.userRepo.GetTotal(botContext(c))
		active, subErr := b.subService.GetActiveCount(botContext(c))
		return b.show(c, statistics(users, active, err == nil && subErr == nil))
	}
	return b.show(c, adminMenu())
}
func adminMenu() screen {
	return screen{Text: "<b>Управление сервисом</b>\n<i>Локации управляются через панель.</i>", Rows: []row{{action("Статистика", "stats")}, {home()}}}
}
func statistics(users, active int64, available bool) screen {
	text := "<b>Статистика временно недоступна</b>\nПопробуйте позже."
	if available {
		text = fmt.Sprintf("<b>Статистика сервиса</b>\n\n<blockquote>Пользователи  ·  <b>%d</b>\nАктивные подписки  ·  <b>%d</b></blockquote>", users, active)
	}
	return screen{Text: text, Rows: []row{{back("admin"), home()}}}
}
