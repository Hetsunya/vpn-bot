package bot

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"gopkg.in/telebot.v3"

	"vpn-bot/assets/bot"
)

// Telegram file IDs are scoped to a bot. Keep only the six reusable banners,
// never a caption, keyboard, recipient or subscription URL.
type bannerStore struct {
	entries sync.Map // banner name -> *bannerEntry
	client  http.Client
}
type bannerEntry struct {
	mu   sync.Mutex
	file telebot.File
}

func newBannerStore() *bannerStore {
	return &bannerStore{client: http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (b *Bot) render(c telebot.Context, s screen) (int, error) {
	if c.Callback() != nil && c.Message() != nil {
		m := c.Message()
		return b.present(c.Sender().ID, m.ID, m.Photo, s, true)
	}
	return b.deliver(c.Sender().ID, 0, s, true)
}

// Invoice and receipt updates keep the original banner. A webhook only has
// the message ID, so try a caption edit, then an in-place text edit for a
// legacy or fallback message. Never send another payment notification.
func (b *Bot) deliver(user int64, id int, s screen, fallback bool) (int, error) {
	if id > 0 && !fallback && b.media != nil && s.Banner != "" {
		if fitsCaption(s.Text) {
			err := b.editCaption(messageFields(user, id, s), s.Text)
			if err == nil || unchanged(err) {
				return id, nil
			}
		}
		s.Banner = ""
	}
	return b.present(user, id, nil, s, fallback)
}

func fitsCaption(text string) bool {
	// Count markup too. The conservative bound keeps the full escaped HTML intact.
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
		if n > 1024 {
			return false
		}
	}
	return true
}

func (b *Bot) present(user int64, id int, photo *telebot.Photo, s screen, fallback bool) (int, error) {
	if b.media != nil && fitsCaption(s.Text) && (s.Banner != "" || photo != nil) {
		result, err := b.photo(user, id, photo, s)
		if err == nil {
			return result, nil
		}
		if unchanged(err) && id > 0 {
			return id, nil
		}
		// A transport failure may follow a successful send. Never send a second receipt.
		if id == 0 && !fallback {
			return 0, err
		}
	}
	// Telegram can add media to a text message but can't remove an existing
	// photo via editMessageText. Preserve long URLs by sending the full text.
	if photo != nil {
		if !fallback {
			return 0, errors.New("cannot replace photo with text")
		}
		id = 0
	}

	method := "sendMessage"
	req := messageFields(user, id, s)
	req["text"] = s.textFallback()
	req["parse_mode"] = "HTML"
	req["disable_web_page_preview"] = true
	if id > 0 {
		method = "editMessageText"
	}
	data, err := b.tb.Raw(method, req)
	if unchanged(err) {
		return id, nil
	}
	if err != nil {
		if id > 0 && fallback {
			s.Banner = ""
			return b.present(user, 0, nil, s, false)
		}
		return 0, err
	}
	if id > 0 {
		return id, nil
	}
	msg, err := telegramMessage(data)
	return msg.ID, err
}

func messageFields(user int64, id int, s screen) map[string]any {
	fields := map[string]any{"chat_id": user, "reply_markup": map[string]any{"inline_keyboard": s.Rows}}
	if id > 0 {
		fields["message_id"] = id
	}
	return fields
}

func unchanged(err error) bool {
	return err != nil && (errors.Is(err, telebot.ErrMessageNotModified) || errors.Is(err, telebot.ErrSameMessageContent) || strings.Contains(err.Error(), "message is not modified"))
}

type retryAfter int

func (retryAfter) Error() string { return "Telegram rate limit" }

func telegramMessage(data []byte) (telebot.Message, error) {
	var response struct {
		OK         bool `json:"ok"`
		ErrorCode  int  `json:"error_code"`
		Parameters struct {
			Retry int `json:"retry_after"`
		} `json:"parameters"`
		Description string          `json:"description"`
		Result      telebot.Message `json:"result"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return telebot.Message{}, err
	}
	if !response.OK {
		if response.ErrorCode == 429 {
			return telebot.Message{}, retryAfter(response.Parameters.Retry)
		}
		return telebot.Message{}, telebot.NewError(response.ErrorCode, response.Description)
	}
	if response.Result.ID == 0 {
		return telebot.Message{}, errors.New("missing Telegram message ID")
	}
	return response.Result, nil
}

func (b *Bot) editCaption(fields map[string]any, text string) error {
	fields["caption"], fields["parse_mode"] = text, "HTML"
	_, err := b.tb.Raw("editMessageCaption", fields)
	return err
}
func (b *Bot) photo(user int64, id int, current *telebot.Photo, s screen) (int, error) {
	fields := messageFields(user, id, s)
	if s.Banner == "" {
		return id, b.editCaption(fields, s.Text)
	}

	v, _ := b.media.entries.LoadOrStore(s.Banner, &bannerEntry{})
	entry := v.(*bannerEntry)
	entry.mu.Lock()
	cached := entry.file
	if cached.FileID != "" {
		entry.mu.Unlock()
		if current != nil && (current.FileID == cached.FileID || (cached.UniqueID != "" && current.UniqueID == cached.UniqueID)) {
			return id, b.editCaption(fields, s.Text)
		}
		method := photoRequest(fields, id, cached.FileID, s.Text)
		data, err := b.tb.Raw(method, fields)
		if err == nil {
			if id > 0 {
				return id, nil
			}
			msg, err := telegramMessage(data)
			return msg.ID, err
		}
		// Retry only an explicit stale reference, never an ambiguous send.
		reason := strings.ToLower(err.Error())
		if !strings.Contains(reason, "file identifier") && !strings.Contains(reason, "file_reference") && !strings.Contains(reason, "file id") {
			return 0, err
		}
		entry.mu.Lock()
		if entry.file.FileID != cached.FileID {
			entry.mu.Unlock()
			return b.photo(user, id, current, s)
		}
		entry.file = telebot.File{}
	}
	// Only the first upload of each asset is serialized.
	defer entry.mu.Unlock()
	method := photoRequest(fields, id, "attach://banner", s.Text)
	msg, err := b.upload(method, fields, s.Banner)
	if err != nil {
		return 0, err
	}
	if msg.Photo != nil {
		entry.file = msg.Photo.File
	}
	return msg.ID, nil
}

func photoRequest(fields map[string]any, id int, file, caption string) string {
	if id == 0 {
		fields["photo"], fields["caption"], fields["parse_mode"] = file, caption, "HTML"
		return "sendPhoto"
	}
	fields["media"] = map[string]string{"type": "photo", "media": file, "caption": caption, "parse_mode": "HTML"}
	return "editMessageMedia"
}

// telebot v3's multipart helper is private and its keyboard type loses
// copy_text and button styles. Use the same Bot API URL with multipart for
// cold uploads only. All cached sends and edits go through telebot.Raw.
func (b *Bot) upload(method string, fields map[string]any, name string) (telebot.Message, error) {
	var empty telebot.Message
	image, err := banners.Read(name)
	if err != nil {
		return empty, err
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	field := "banner"
	if method == "sendPhoto" {
		field = "photo"
		delete(fields, "photo")
	}
	for k, v := range fields {
		value, ok := v.(string)
		if !ok {
			raw, err := json.Marshal(v)
			if err != nil {
				return empty, err
			}
			value = string(raw)
		}
		if err := writer.WriteField(k, value); err != nil {
			return empty, err
		}
	}
	part, err := writer.CreateFormFile(field, name+".png")
	if err != nil {
		return empty, err
	}
	if _, err := part.Write(image); err != nil {
		return empty, err
	}
	if err := writer.Close(); err != nil {
		return empty, err
	}
	endpoint := fmt.Sprintf("%s/bot%s/%s", b.tb.URL, b.tb.Token, method)
	resp, err := b.media.client.Post(endpoint, writer.FormDataContentType(), &buf)
	if err != nil {
		return empty, errors.New("cannot upload Telegram media")
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return empty, err
	}
	return telegramMessage(data)
}
