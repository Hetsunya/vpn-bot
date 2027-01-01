package bot

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
	"vpn-bot/internal/service"
)

const demoToken = "00000000-0000-4000-8000-000000000042"

func demoServer(base string) *WebhookServer {
	reg, _ := payment.NewRegistry()
	s := NewWebhookServer(":0", nil, reg)
	s.publicURL = service.NewSubscriptionService(nil, nil, base).PublicSubscriptionURL
	s.subService = download{links: []string{"vless://private-id@example.invalid"}}
	return s
}
func TestConnectionPage(t *testing.T) {
	base := "https://vpn.example:8443/path%20part/a&b"
	s := demoServer(base)
	get := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/connect/"+path, nil)
		r.Host = "attacker.invalid"
		w := httptest.NewRecorder()
		s.server.Handler.ServeHTTP(w, r)
		if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal("missing protection")
		}
		return w
	}
	w := get(demoToken)
	body := w.Body.String()
	csp := w.Header().Get("Content-Security-Policy")
	if w.Code != 200 || !strings.Contains(csp, "script-src 'nonce-") || csp == get(demoToken).Header().Get("Content-Security-Policy") {
		t.Fatal("page or nonce")
	}
	for _, expected := range []string{"<noscript>", "Добавить вручную", "Android", "iOS", "Windows", "macOS", "Linux", "https://vpn.example:8443/path%20part/a&amp;b/subscription/" + demoToken, `"incy://import/" + url`, `"happ://add/" + url`, `["android","ios","windows","mac"].includes(os)`, `window.location.href = target`} {
		if !strings.Contains(body, expected) {
			t.Errorf("missing %s", expected)
		}
	}
	for _, bad := range []string{"private-id", "vless://", "attacker.invalid", "encodeURIComponent(", "history.replaceState", "history.pushState", "location.replace", "<script src=", "<iframe", "<form"} {
		if strings.Contains(body, bad) {
			t.Error("unexpected page content", bad)
		}
	}
	if strings.Count(body, demoToken) != 1 || regexp.MustCompile(`(href|src)="[^"]*`+demoToken).MatchString(body) {
		t.Fatal("token outside manual key")
	}
	for _, bad := range []string{"invalid", demoToken + "?app=javascript:alert(1)", demoToken + "/extra"} {
		if get(bad).Code != 404 {
			t.Error("unexpected input")
		}
	}
	for _, tc := range []struct {
		d    download
		code int
	}{{download{err: repository.ErrNotFound}, 404}, {download{err: errors.New("backend " + demoToken)}, 503}, {download{}, 503}} {
		s.subService = tc.d
		w := get(demoToken)
		if w.Code != tc.code || strings.Contains(w.Body.String(), demoToken) || tc.code == 503 && w.Header().Get("Retry-After") != "30" {
			t.Error("unsafe failure", w.Code)
		}
	}
	for _, base := range []string{"javascript:alert(1)", "http://vpn.example", "https://user@vpn.example", "https://bad.example?x=1"} {
		w := httptest.NewRecorder()
		renderConnection(w, base)
		if w.Code != 503 || strings.Contains(w.Body.String(), base) {
			t.Fatal("unsafe scheme")
		}
	}
}
func TestRepeatGuideAndFeed(t *testing.T) {
	s := demoServer("https://vpn.example:8443/base")
	path := "/connect/" + demoToken
	for _, agent := range []string{"Telegram Android", "iPhone", "Windows", "Macintosh", "Linux"} {
		for _, action := range []string{"open", "reload", "new tab"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("User-Agent", agent)
			if action == "reload" {
				req.Header.Set("Cache-Control", "max-age=0")
			}
			w := httptest.NewRecorder()
			s.server.Handler.ServeHTTP(w, req)
			if w.Code != 200 || w.Header().Get("Location") != "" || !strings.Contains(w.Body.String(), "https://vpn.example:8443/base/subscription/"+demoToken) || w.Header().Get("Referrer-Policy") != "no-referrer" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(agent, action, w.Code)
			}
		}
	}
	w := httptest.NewRecorder()
	s.server.Handler.ServeHTTP(w, httptest.NewRequest("GET", "/subscription/"+demoToken, nil))
	if w.Code != 200 || w.Body.String() != "vless://private-id@example.invalid\n" {
		t.Fatal("feed changed")
	}
	s.subService = download{err: service.ErrUnavailable}
	w = httptest.NewRecorder()
	s.server.Handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != 503 || w.Header().Get("Retry-After") != "30" || strings.Contains(w.Body.String(), demoToken) {
		t.Fatal("temporary snapshot error")
	}
}

func TestConnectionPreview(t *testing.T) {
	if os.Getenv("VPN_CONNECT_PREVIEW") != "1" {
		t.Skip("opt-in loopback preview")
	}
	base := "https://vpn.example:8443"
	s := demoServer(base)
	mux := http.NewServeMux()
	mux.Handle("/connect/", s.server.Handler)
	mux.Handle("/long/", http.StripPrefix("/long", demoServer(base+strings.Repeat("/long-path", 45)).server.Handler))
	for _, path := range []string{"docs/telegram.html", "docs/telegram-screens.js", "assets/bot/main.png", "assets/bot/plans.png", "assets/bot/subscription.png", "assets/bot/payment.png", "assets/bot/instructions.png", "assets/bot/servers.png"} {
		mux.HandleFunc("/"+path, func(w http.ResponseWriter, r *http.Request) { http.ServeFile(w, r, "../../"+path) })
	}
	h := &http.Server{Addr: "127.0.0.1:18442", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	timer := time.AfterFunc(12*time.Minute, func() { _ = h.Close() })
	defer timer.Stop()
	t.Log("Synthetic preview at http://127.0.0.1:18442/connect/" + demoToken)
	if err := h.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		t.Fatal(err)
	}
}

type readFixture struct {
	repository.SubRepo
	row repository.AccessRow
}

func (f readFixture) ReadAccess(context.Context, int64, string) (*repository.AccessRow, error) {
	return &f.row, nil
}
func TestSharedDenial(t *testing.T) {
	for label, grant := range map[string]repository.AccessRow{"expired": {Until: time.Now().Add(-time.Hour)}, "suspended": {Active: true, Suspended: true}, "revoked": {Active: false, Safe: true}, "pending": {Active: true}} {
		s := demoServer("https://example.org")
		s.subService = service.NewSubscriptionService(readFixture{row: grant}, nil, "https://example.org")
		for _, prefix := range []string{"/connect/", "/subscription/"} {
			w := httptest.NewRecorder()
			s.server.Handler.ServeHTTP(w, httptest.NewRequest("GET", prefix+demoToken, nil))
			want := 404
			if label == "pending" {
				want = 503
			}
			if w.Code != want || strings.Contains(w.Body.String(), demoToken) {
				t.Error(label, prefix, w.Code)
			}
		}
	}
}
