package bot

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"vpn-bot/internal/payment"
	"vpn-bot/internal/repository"
)

type download struct {
	links []string
	err   error
}

func (d download) UnifiedConfigurations(context.Context, string) ([]string, error) {
	return d.links, d.err
}
func TestSubscriptionFailures(t *testing.T) {
	r, _ := payment.NewRegistry()
	s := NewWebhookServer(":0", nil, r)
	token := "b46ae304-51f7-4613-b9a2-3340bf6aecde"
	for _, tc := range []struct {
		d      download
		status int
	}{
		{download{}, 503}, {download{nil, repository.ErrNotFound}, 404}, {download{nil, errors.New("database " + token)}, 503}, {download{[]string{"fixture"}, nil}, 200},
	} {
		s.subService = tc.d
		w := httptest.NewRecorder()
		s.server.Handler.ServeHTTP(w, httptest.NewRequest("GET", "/subscription/"+token, nil))
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), token) || tc.status == 503 && w.Header().Get("Retry-After") != "30" {
			t.Fatal(w.Code)
		}
	}

	for len(s.slots) < cap(s.slots) {
		s.slots <- struct{}{}
	}
	w := httptest.NewRecorder()
	s.server.Handler.ServeHTTP(w, httptest.NewRequest("GET", "/subscription/"+token, nil))
	if w.Code != 429 {
		t.Fatal("download limit")
	}
}
