package bot

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/telebot.v3"

	"vpn-bot/internal/model"
)

func (b *Bot) admin(c telebot.Context, route string) error {
	user := c.Sender().ID
	if !b.isAdmin(user) {
		return b.show(c, notice("Доступ запрещён."))
	}
	if b.nativeMaster && route != "stats" {
		return b.show(c, screen{Text: "<b>Управление сервисом</b>\n<i>Локации управляются через панель.</i>", Rows: []row{{action("Статистика", "stats")}, {home()}}})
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
	return screen{Text: "<b>Новый сервер</b>\n\nУкажите имя и профиль из файла на сервере. Пароль и адрес панели в чат не отправляйте.\n\n<pre>Name: Название\nProfile: node_1\nInbounds: 1,2</pre>\n<i>Для отмены отправьте /cancel.</i>", Rows: []row{{action("Отменить", "cancel"), home()}}}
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
	if b.nativeMaster || !b.isAdmin(user) || !waiting {
		return nil
	}
	server, err := b.serverInput(c.Text())
	if err == nil {
		err = b.serverRepo.Create(botContext(c), server)
	}
	text := "<b>Сервер добавлен</b>\n\nКлиенты появятся после синхронизации."
	if err != nil {
		text = "<b>Сервер не добавлен</b>\n\nПроверьте Name, Profile и Inbounds. Отправьте параметры ещё раз."
		b.mu.Lock()
		b.waitingForServer[user] = true
		b.mu.Unlock()
	}
	return b.show(c, screen{Text: text, Rows: []row{{back("admin"), home()}}})
}

func (b *Bot) serverInput(text string) (*model.Server, error) {
	fields := map[string]string{}
	invalid := errors.New("invalid server form")
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		name, value, ok := strings.Cut(line, ":")
		name = strings.ToLower(strings.TrimSpace(name))
		if !ok || (name != "name" && name != "profile" && name != "inbounds") {
			return nil, invalid
		}
		fields[name] = strings.TrimSpace(value)
	}
	p, ok := b.profiles[fields["profile"]]
	if !ok || fields["name"] == "" || strings.Contains(fields["name"], "://") {
		return nil, invalid
	}
	server := &model.Server{Name: fields["name"], PanelURL: p.URL, PanelUsername: p.Username, PanelPassword: p.Password, IsActive: true}
	if list := fields["inbounds"]; list != "" {
		for _, part := range strings.Split(list, ",") {
			id, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || id <= 0 {
				return nil, invalid
			}
			server.InboundIDs = append(server.InboundIDs, id)
		}
	}
	return server, nil
}
