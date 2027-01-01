package bot

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"html/template"
	"net/http"
	"net/url"
	"strings"
)

//go:embed connect.html
var connectionHTML string
var connectionPage = template.Must(template.New("connect").Parse(connectionHTML))

func privacyHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
}
func renderConnection(w http.ResponseWriter, raw string) {
	// Only the configured public origin may supply a key. Never use Host or forwarded headers.
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#\\\r\n") {
		w.Header().Set("Retry-After", "30")
		http.Error(w, "Не удалось получить ключ. Попробуйте позже.", http.StatusServiceUnavailable)
		return
	}
	nonce := rand.Text()
	var buf bytes.Buffer
	if err := connectionPage.Execute(&buf, struct{ Key, Nonce string }{raw, nonce}); err != nil {
		http.Error(w, "Не удалось открыть страницу.", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", h.Get("Content-Security-Policy")+"; script-src 'nonce-"+nonce+"'; style-src 'nonce-"+nonce+"'")
	h.Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(buf.Bytes())
}
