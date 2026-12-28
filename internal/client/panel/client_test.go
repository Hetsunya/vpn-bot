package panel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
)

func testHTTPClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar}
}

func TestAddClientAuthenticatesSendsCookieAndRequest(t *testing.T) {
	var addCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			if r.Method != http.MethodGet {
				t.Errorf("root method=%s", r.Method)
			}
			w.Write([]byte(`<meta name="csrf-token" content="csrf">`))
		case "/login":
			if r.Method != http.MethodPost || r.Header.Get("X-CSRF-Token") != "csrf" {
				t.Error("bad login")
			}
			if !strings.Contains(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
				t.Error("missing form content type")
			}
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok"})
			w.Write([]byte(`{"success":true}`))
		case "/panel/api/clients/add":
			addCalls++
			if r.Method != http.MethodPost || r.Header.Get("X-CSRF-Token") != "csrf" {
				t.Error("missing authenticated request data")
			}
			if _, err := r.Cookie("session"); err != nil {
				t.Error("missing session cookie")
			}
			var body struct {
				Client     map[string]any `json:"client"`
				InboundIDs []int          `json:"inboundIds"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.Client["email"] != "u@example" || len(body.InboundIDs) != 2 {
				t.Errorf("unexpected body %#v", body)
			}
			w.Write([]byte(`{"success":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := NewClientWithHTTPClient(server.URL, "user", "pass", testHTTPClient(t))
	if err := c.AddClientContext(context.Background(), []int{1, 2}, "u@example", "uuid", "sub", 123, 456); err != nil {
		t.Fatal(err)
	}
	if addCalls != 1 {
		t.Fatalf("add calls=%d", addCalls)
	}
}

func TestGetClientReauthenticatesAndRejectsMalformedJSON(t *testing.T) {
	logins := 0
	gets := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Write([]byte(`<meta name="csrf-token" content="csrf">`))
		case "/login":
			logins++
			http.SetCookie(w, &http.Cookie{Name: "session", Value: "ok"})
			w.Write([]byte(`{"success":true}`))
		case "/panel/api/clients/get/a":
			gets++
			if gets == 1 {
				http.Error(w, "expired", http.StatusUnauthorized)
				return
			}
			w.Write([]byte(`not-json`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c := NewClientWithHTTPClient(server.URL, "u", "p", testHTTPClient(t))
	_, err := c.GetClientContext(context.Background(), "a")
	if err == nil || !strings.Contains(err.Error(), "decode get client response") {
		t.Fatalf("err=%v", err)
	}
	if logins != 2 || gets != 2 {
		t.Fatalf("logins=%d gets=%d", logins, gets)
	}
}

func TestGetAllInboundsReportsHTTPFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Write([]byte(`<meta name="csrf-token" content="csrf">`))
		case "/login":
			w.Write([]byte(`{"success":true}`))
		case "/panel/api/inbounds/list":
			http.Error(w, "panel unavailable", http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()
	c := NewClientWithHTTPClient(server.URL, "u", "p", testHTTPClient(t))
	_, err := c.GetAllInboundsContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err=%v", err)
	}
}
