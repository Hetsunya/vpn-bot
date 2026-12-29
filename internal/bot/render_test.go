package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gopkg.in/telebot.v3"

	"vpn-bot/assets/bot"
	"vpn-bot/internal/config"
	"vpn-bot/internal/model"
	"vpn-bot/internal/service"
)

func TestEmbeddedBanners(t *testing.T) {
	for _, name := range []string{"main", "plans", "payment", "subscription", "servers", "instructions"} {
		data, err := banners.Read(name)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || img.Width != 1200 || img.Height != 440 || len(data) > 10<<20 {
			t.Fatalf("invalid banner %s: %v", name, err)
		}
	}
}

func mediaBot(t *testing.T, handler http.HandlerFunc) *Bot {
	t.Helper()
	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)
	tb, err := telebot.NewBot(telebot.Settings{Offline: true, Synchronous: true, Token: "test", URL: api.URL})
	if err != nil {
		t.Fatal(err)
	}
	return &Bot{tb: tb, media: newBannerStore()}
}

func photoResponse(w http.ResponseWriter, id string) {
	fmt.Fprintf(w, `{"ok":true,"result":{"message_id":37,"photo":[{"file_id":"thumb"},{"file_id":%q,"file_unique_id":"unique-%s"}]}}`, id, id)
}

func TestMediaNavigationAndCache(t *testing.T) {
	var calls atomic.Int32
	b := mediaBot(t, func(w http.ResponseWriter, r *http.Request) {
		step := calls.Add(1)
		path := strings.TrimPrefix(r.URL.Path, "/bottest/")
		switch step {
		case 1, 2:
			name, part := "main", "photo"
			if step == 2 {
				name, part = "subscription", "banner"
			}
			if err := r.ParseMultipartForm(2 << 20); err != nil {
				t.Error(err)
				return
			}
			file, h, err := r.FormFile(part)
			if err != nil {
				t.Error(err)
				return
			}
			defer file.Close()
			data, err := png.DecodeConfig(file)
			if err != nil || data.Width != 1200 || h.Filename != name+".png" || r.FormValue("chat_id") != "42" {
				t.Error("wrong photo upload")
			}
			if step == 1 {
				if path != "sendPhoto" || r.FormValue("parse_mode") != "HTML" || !strings.Contains(r.FormValue("caption"), "Нет активной") || !strings.Contains(r.FormValue("reply_markup"), "primary") {
					t.Error("invalid photo or keyboard")
				}
			} else {
				var m map[string]string
				if err := json.Unmarshal([]byte(r.FormValue("media")), &m); err != nil || path != "editMessageMedia" || r.FormValue("message_id") != "37" || m["media"] != "attach://banner" || m["parse_mode"] != "HTML" || !strings.Contains(m["caption"], "&amp;") || !strings.Contains(r.FormValue("reply_markup"), "copy_text") {
					t.Error("invalid media edit")
				}
			}
			photoResponse(w, name)
		case 3, 4, 5:
			var req struct {
				ID             int `json:"message_id"`
				Photo, Caption string
				Media          map[string]string
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
				return
			}
			switch step {
			case 3:
				if path != "editMessageCaption" || req.ID != 37 || !strings.Contains(req.Caption, "активна") {
					t.Error("expected caption edit")
				}
				fmt.Fprint(w, `{"ok":false,"error_code":400,"description":"Bad Request: message is not modified"}`)
				return
			case 4:
				if path != "editMessageMedia" || req.Media["media"] != "main" || req.ID != 37 {
					t.Error("missing cached media")
				}
			case 5:
				if path != "sendPhoto" || req.Photo != "main" || req.ID != 0 {
					t.Error("missing cached send")
				}
			}
			photoResponse(w, "main")
		default:
			t.Error("extra message")
		}
	})
	main := b.mainScreen(service.Access{}, "")
	sub := subscription(service.Access{Active: true, Until: time.Now().Add(time.Hour), URL: "https://example.org/a?x=a&y=b", Locations: []service.Location{{Ready: true}}, Ready: 1}, time.Now(), false)
	current := func(id string) *telebot.Photo { return &telebot.Photo{File: telebot.File{FileID: id}} }
	for _, tc := range []struct {
		id       int
		existing *telebot.Photo
		dest     screen
	}{
		{0, nil, main}, {37, current("main"), sub}, {37, current("subscription"), sub}, {37, nil, main}, {0, nil, main},
	} {
		id, err := b.present(42, tc.id, tc.existing, tc.dest, true)
		if err != nil || id != 37 {
			t.Fatalf("id=%d: %v", id, err)
		}
	}
	if calls.Load() != 5 {
		t.Fatal("missing screen")
	}
}

func TestPhotoFailureAndLongURLFallback(t *testing.T) {
	for _, tc := range []struct {
		name  string
		id    int
		photo *telebot.Photo
		long  bool
		want  string
	}{
		{"send", 0, nil, false, "sendMessage"},
		{"text to photo", 37, nil, false, "editMessageText"},
		{"photo to text", 37, &telebot.Photo{}, false, "sendMessage"},
		{"long caption", 37, &telebot.Photo{}, true, "sendMessage"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts, texts atomic.Int32
			url := "https://example.org/private"
			if tc.long {
				url += strings.Repeat("x", 1100)
			}
			a := service.Access{Active: true, URL: url, Until: time.Now().Add(time.Hour), Ready: 1, Locations: []service.Location{{Ready: true}}}
			view := subscription(a, time.Now(), false)
			b := mediaBot(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.Header.Get("Content-Type"), "multipart") {
					attempts.Add(1)
					http.Error(w, `{"ok":false,"description":"Bad Request: invalid media"}`, 400)
					return
				}
				texts.Add(1)
				var msg struct {
					Text   string
					Mode   string `json:"parse_mode"`
					Markup struct {
						Keys [][]button `json:"inline_keyboard"`
					} `json:"reply_markup"`
				}
				if err := json.NewDecoder(r.Body).Decode(&msg); err != nil || !strings.HasSuffix(r.URL.Path, tc.want) || msg.Mode != "HTML" || msg.Text != view.textFallback() || !strings.Contains(msg.Text, url) || len(msg.Markup.Keys) == 0 {
					t.Error("missing complete formatted fallback")
				}
				fmt.Fprint(w, `{"ok":true,"result":{"message_id":39}}`)
			})
			id, err := b.present(42, tc.id, tc.photo, view, true)
			if err != nil || id == 0 || texts.Load() != 1 || (tc.long && attempts.Load() != 0) || (!tc.long && attempts.Load() != 1) {
				t.Fatalf("fallback: %v", err)
			}
			if tc.long {
				receipt := subscription(a, time.Now(), true)
				if !fitsCaption(receipt.Text) || receipt.Rows[0][0].Data != "sub" || view.Rows[0][0].Copy != nil {
					t.Error("need a short receipt and a full link on demand")
				}
			}
		})
	}
}

func TestConcurrentUploadsAndStaleFileID(t *testing.T) {
	var uploads, requests atomic.Int32
	var stale atomic.Bool
	b := mediaBot(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if strings.Contains(r.Header.Get("Content-Type"), "multipart") {
			uploads.Add(1)
		} else if stale.Swap(false) {
			fmt.Fprint(w, `{"ok":false,"error_code":400,"description":"Bad Request: wrong file identifier/HTTP URL specified"}`)
			return
		}
		photoResponse(w, "cached")
	})
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := b.deliver(int64(i+1), 0, instructions("sub"), true); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if uploads.Load() != 1 || requests.Load() != 8 {
		t.Fatal("duplicate initial uploads")
	}
	stale.Store(true)
	if _, err := b.deliver(42, 0, instructions("sub"), true); err != nil || uploads.Load() != 2 || requests.Load() != 10 {
		t.Fatal("stale file not replaced", err)
	}
}

func TestPhotoReceiptEditsStayInPlace(t *testing.T) {
	var calls atomic.Int32
	b := mediaBot(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1, 3:
			var req struct {
				ID      int `json:"message_id"`
				Caption string
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !strings.HasSuffix(r.URL.Path, "/editMessageCaption") {
				t.Error("expected caption edit")
			}
			if req.ID == 16 && !strings.Contains(req.Caption, "Счёт оплачен") {
				t.Error("invoice not edited")
			}
			if req.ID == 37 && !strings.Contains(req.Caption, "Повторим настройку") {
				t.Error("no retry information")
			}
		case 2:
			if !strings.HasSuffix(r.URL.Path, "/sendPhoto") || r.ParseMultipartForm(2<<20) != nil || !strings.Contains(r.FormValue("caption"), "Оплата получена") {
				t.Error("receipt missing")
			}
		default:
			t.Error("duplicate receipt")
		}
		photoResponse(w, "receipt")
	})
	b.subService = receiptAccess{}
	b.refreshing = map[messageKey]bool{}
	refresh, _, _ := b.PaymentReceived(context.Background(), model.Payment{UserTgID: 42, MessageID: 16})
	if refresh == nil {
		t.Fatal("no refresh")
	}
	refresh()
	if calls.Load() != 3 {
		t.Fatal("incomplete receipt flow")
	}
}
func TestPhotoCallbacks(t *testing.T) {
	var sequence []string
	var mu sync.Mutex
	b := mediaBot(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		sequence = append(sequence, strings.TrimPrefix(r.URL.Path, "/bottest/"))
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/answerCallbackQuery") {
			fmt.Fprint(w, `{"ok":true,"result":true}`)
			return
		}
		photoResponse(w, "instructions")
	})
	b.userRepo = testUsers{}
	b.payService = service.NewPaymentService(&testInvoices{}, nil, nil)
	b.registerHandlers()
	for _, id := range []string{"main", "instructions"} {
		b.tb.ProcessUpdate(telebot.Update{Callback: &telebot.Callback{ID: id, Sender: &telebot.User{ID: 42}, Message: &telebot.Message{ID: 37, Chat: &telebot.Chat{ID: 42}, Photo: &telebot.Photo{File: telebot.File{FileID: id}}}, Data: "help:sub"}})
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(sequence, ",") != "answerCallbackQuery,editMessageMedia,answerCallbackQuery,editMessageCaption" {
		t.Fatal(sequence)
	}
}
func TestNoDuplicateSendOnAmbiguousReceipt(t *testing.T) {
	for _, tc := range []struct {
		body, state string
		delay       int
	}{
		{"invalid", "uncertain", 0},
		{`{"ok":false,"error_code":429,"parameters":{"retry_after":90}}`, "pending", 90},
		{`{"ok":false,"error_code":403,"description":"Forbidden"}`, "failed", 0},
	} {
		var sends atomic.Int32
		b := mediaBot(t, func(w http.ResponseWriter, r *http.Request) { sends.Add(1); fmt.Fprint(w, tc.body) })
		refresh, state, delay := b.PaymentReceived(t.Context(), model.Payment{UserTgID: 42})
		if refresh != nil || state != tc.state || delay != tc.delay || sends.Load() != 1 {
			t.Fatal("unsafe receipt fallback", state, delay, sends.Load())
		}
	}
}

func TestAdminServerFormUsesOnlyProfile(t *testing.T) {
	b := Bot{profiles: map[string]config.PanelProfile{"east": {URL: "https://private.example", Username: "test", Password: "private"}}}
	srv, err := b.serverInput("Name: East\nProfile: east\nInbounds: 1, 2")
	if err != nil || len(srv.InboundIDs) != 2 || srv.PanelPassword != "private" {
		t.Fatal("profile unavailable", err)
	}
	for _, entry := range []string{"Name: East\nProfile: missing", "Name: East\nProfile: east\nPassword: private", "Name: East\nProfile: east\nInbounds: -1"} {
		if _, err := b.serverInput(entry); err == nil {
			t.Fatal("unsafe profile accepted")
		}
	}
}
