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
		return b.show(c, screen{Text: "<b>Добавление сервера</b>\n\nПришлите параметры одним сообщением. Укажите номера входящих подключений через запятую.\n\n<pre>Name: Название\nURL: https://panel.example\nUsername: …\nPassword: …\nInbounds: 1,2</pre>\nДля отмены нажмите кнопку ниже или отправьте /cancel.", Rows: []row{{action("Отменить", "cancel"), home()}}})
	case "stats":
		users, err := b.userRepo.GetTotal(botContext(c))
		active, subErr := b.subService.GetActiveCount(botContext(c))
		text := "Статистика временно недоступна."
		if err == nil && subErr == nil {
			text = fmt.Sprintf("📊 <b>Статистика</b>\n\nПользователи · %d\nАктивные подписки · %d", users, active)
		}
		return b.show(c, screen{Text: text, Rows: []row{{back("admin"), home()}}})
	}
	text := "⚙️ <b>Управление сервисом</b>"
	if route == "cancel" {
		text += "\n\nДобавление отменено."
	}
	return b.show(c, screen{Text: text, Rows: []row{{action("Добавить сервер", "add_server")}, {action("Статистика", "stats")}, {home()}}})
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
	text := "✅ <b>Сервер добавлен</b>\n\nКлиенты появятся после синхронизации."
	if err != nil {
		text = "Не удалось добавить сервер. Проверьте URL, Username, Password и Inbounds и отправьте параметры ещё раз."
		b.mu.Lock()
		b.waitingForServer[user] = true
		b.mu.Unlock()
	}
	return b.show(c, screen{Text: text, Rows: []row{{back("admin"), home()}}})
}
