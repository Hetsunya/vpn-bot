package bot

import (
	"fmt"

	"gopkg.in/telebot.v3"

	"vpn-bot/internal/model"
)

func (b *Bot) admin(c telebot.Context, route string) error {
	user := c.Sender().ID
	if !b.isAdmin(user) {
		return b.show(c, notice("Доступ запрещён."))
	}
	switch route {
	case "add_server":
		b.mu.Lock()
		b.waitingForServer[user] = true
		b.mu.Unlock()
		return b.show(c, serverForm())
	case "stats":
		users, err := b.userRepo.GetTotal(botContext(c))
		active, subErr := b.subService.GetActiveCount(botContext(c))
		return b.show(c, statistics(users, active, err == nil && subErr == nil))
	}
	return b.show(c, adminMenu(route == "cancel"))
}

func serverForm() screen {
	return screen{Text: "<b>Новый сервер</b>\n\nПришлите параметры одним сообщением. Укажите ID входящих подключений через запятую.\n\n<pre>Name: Название\nURL: https://panel.example\nUsername: …\nPassword: …\nInbounds: 1,2</pre>\n<i>Для отмены отправьте /cancel.</i>", Rows: []row{{action("Отменить", "cancel"), home()}}}
}

func statistics(users, active int64, available bool) screen {
	text := "<b>Статистика временно недоступна</b>\nПопробуйте позже."
	if available {
		text = fmt.Sprintf("<b>Статистика сервиса</b>\n\n<blockquote>Пользователи  ·  <b>%d</b>\nАктивные подписки  ·  <b>%d</b></blockquote>", users, active)
	}
	return screen{Text: text, Rows: []row{{back("admin"), home()}}}
}

func adminMenu(cancelled bool) screen {
	text := "<b>Управление сервисом</b>\n<i>Панель администратора</i>"
	if cancelled {
		text += "\n\nДобавление отменено."
	}
	return screen{Text: text, Rows: []row{{primary(action("Добавить сервер", "add_server"))}, {action("Статистика", "stats")}, {home()}}}
}

func (b *Bot) handleServerInput(c telebot.Context) error {
	user := c.Sender().ID
	b.mu.Lock()
	waiting := b.waitingForServer[user]
	delete(b.waitingForServer, user)
	b.mu.Unlock()
	if !b.isAdmin(user) || !waiting {
		return nil
	}
	name, endpoint, login, password, ids, err := parseServerInput(c.Text())
	if err == nil {
		err = b.serverRepo.Create(botContext(c), &model.Server{Name: name, PanelURL: endpoint, APISecret: password, PanelUsername: login, PanelPassword: password, InboundIDs: ids, IsActive: true})
	}
	text := "<b>Сервер добавлен</b>\n\nКлиенты появятся после синхронизации."
	if err != nil {
		text = "<b>Сервер не добавлен</b>\n\nПроверьте URL, Username, Password и Inbounds. Отправьте параметры ещё раз."
		b.mu.Lock()
		b.waitingForServer[user] = true
		b.mu.Unlock()
	}
	return b.show(c, screen{Text: text, Rows: []row{{back("admin"), home()}}})
}
