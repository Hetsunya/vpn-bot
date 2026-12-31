package panel

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNativeFeed(t *testing.T) {
	targets := []Target{{Port: 443, Host: "one", Name: "First location", Key: "a", Names: []string{"s"}, ShortIDs: []string{"01"}}, {Port: 443, Host: "two", Name: "Second", Key: "b", Names: []string{"s"}, ShortIDs: []string{"02"}}}
	first := "vless://id@one:443?security=reality&type=tcp&pbk=a&sid=01&sni=s&encryption=none#private-email"
	second := "vless://id@two:443?security=reality&type=tcp&pbk=b&sid=02&sni=s&encryption=none#private-email"
	feed := second + "\n" + first
	for _, body := range []string{feed, base64.StdEncoding.EncodeToString([]byte(feed))} {
		got, err := parseFeed(body, "id", targets)
		if err != nil || strings.Contains(got, "private-email") || !strings.HasPrefix(got, "vless://id@one") || !strings.Contains(got, "#First%20location\nvless://id@two") || !strings.HasSuffix(got, "#Second") {
			t.Fatal("invalid sanitized output", err)
		}
	}
	for _, bad := range []string{strings.Replace(feed, "@one", "@bad", 1), strings.Replace(feed, "type=tcp", "type=tcp&flow=wrong", 1), first, first + "\n" + first, "<html>", strings.Replace(feed, "id@", "other@", 1), strings.Replace(feed, "sid=02", "sid=01", 1), strings.Replace(feed, "pbk=b", "pbk=z", 1), strings.Replace(feed, "sni=s", "sni=x", 1), strings.Replace(feed, "443", "444", 1), feed + "\nhttps://admin", strings.Replace(feed, "pbk=b", "pbk=b&pbk=a", 1), strings.Replace(feed, "pbk=b", "pbk=b&secret=hidden", 1)} {
		if got, err := parseFeed(bad, "id", targets); err == nil || got != "" {
			t.Error("unsafe or incomplete feed accepted")
		}
	}
}

func TestPrivateFeedRejectsRedirectsAndUnsafeIDs(t *testing.T) {
	h := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sub/opaque" {
			t.Error("unexpected request")
		}
		http.Redirect(w, r, "/other", http.StatusFound)
	}))
	defer h.Close()
	c := NewClientWithHTTPClient(h.URL, "", "", h.Client())
	for _, id := range []string{"opaque", "../admin", "x?y", ""} {
		_, err := c.Feed(t.Context(), h.URL+"/sub/", id, "id", nil)
		if err == nil || strings.Contains(err.Error(), "opaque") || strings.Contains(err.Error(), h.URL) {
			t.Fatal("unsafe failure")
		}
	}
}

func TestMasterSessionRecovery(t *testing.T) {
	for _, code := range []int{http.StatusFound, http.StatusOK} {
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(code)
			w.Write([]byte("session expired"))
		}))
		c := NewClient(h.URL, "", "")
		c.token = "expired"
		if _, err := c.Targets(t.Context(), nil, nil); err == nil || c.token != "" {
			t.Fatal("next attempt must reauthenticate")
		}
		h.Close()
	}
}
