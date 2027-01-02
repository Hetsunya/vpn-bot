package panel

import (
	"bytes"
	"encoding/base64"
	"fmt"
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

func TestExpiredNativeSessionReauthenticates(t *testing.T) {
	for _, missing := range []bool{false, true} {
		var logins, reads int
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				w.Write([]byte(`<meta name="csrf-token" content="login">`))
			case "/login":
				logins++
				http.SetCookie(w, &http.Cookie{Name: "session", Value: "new", Path: "/"})
				w.Write([]byte(`{"success":true}`))
			case "/csrf-token":
				w.Write([]byte(`{"success":true,"obj":"fresh"}`))
			case "/panel/api/clients/get/fixture":
				reads++
				if missing || r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				cookie, err := r.Cookie("session")
				if err != nil || cookie.Value != "new" || r.Header.Get("X-CSRF-Token") != "fresh" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				w.Write([]byte(`{"success":true,"obj":{"client":{"email":"fixture","uuid":"same"}}}`))
			default:
				t.Error("unexpected panel request")
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		c := NewClient(h.URL, "fixture", "fixture")
		c.token = "expired"
		got, err := c.GetClientContext(t.Context(), "fixture")
		h.Close()
		if missing {
			if err == nil || logins != 0 || reads != 1 {
				t.Fatal("retried genuine 404")
			}
		} else if err != nil || got.Client["id"] != "same" || logins != 1 || reads != 2 {
			t.Fatal("session did not recover", err)
		}
	}
}

func TestRemoteCatalogRequiresRemoteOwnership(t *testing.T) {
	// Even when the address and public key match, the controller must never
	// publish a local inbound as an approved remote.
	for _, tc := range []struct {
		name       string
		node, port int
		ok         bool
	}{
		{"remote", 7, 443, true}, {"local", 0, 443, false}, {"wrong port", 7, 8443, false}, {"invalid node", -1, 443, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/panel/api/inbounds/list" {
					t.Error("unexpected panel call")
					w.WriteHeader(404)
					return
				}
				fmt.Fprintf(w, `{"success":true,"obj":[{"id":2,"nodeId":%d,"port":%d,"enable":true,"protocol":"vless","remark":"Remote","streamSettings":{"network":"tcp","security":"reality","realitySettings":{"serverNames":["example.org"],"shortIds":["01"],"settings":{"publicKey":"%s"}}}}]}`, tc.node, tc.port, base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
			}))
			defer h.Close()
			c := NewClientWithHTTPClient(h.URL, "", "", h.Client())
			c.token = "test"
			targets, err := c.Targets(t.Context(), nil, Publication{2: {Host: "ams.example", Port: 443}})
			if (err == nil) != tc.ok || tc.ok && len(targets) != 1 || !tc.ok && len(targets) > 0 {
				t.Fatal("unsafe or missing remote target")
			}
		})
	}
}
