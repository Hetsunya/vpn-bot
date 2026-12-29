package panel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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
func TestPanelLookupClassifiesOnlyExplicitMiss(t *testing.T) {
	for _, tc := range []struct {
		name               string
		code               int
		body               string
		missing, permanent bool
	}{
		{"miss", 200, `{"success":false,"msg":"lookup (record not found)","obj":null}`, true, false},
		{"auth", 403, "private", false, true},
		{"route", 404, "private", false, true},
		{"overloaded", 503, "private", false, false},
		{"invalid", 200, `{"success":false,"msg":"private","obj":null}`, false, false},
		{"null", 200, `{"success":true,"obj":null}`, false, false},
		{"other user", 200, `{"success":true,"obj":{"client":{"email":"wrong"}}}`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/":
					io.WriteString(w, `<meta name="csrf-token" content="csrf">`)
				case "/login":
					if r.FormValue("password") != "a+b&c=d" {
						t.Error("form corrupted")
					}
					io.WriteString(w, `{"success":true}`)
				default:
					w.WriteHeader(tc.code)
					io.WriteString(w, tc.body)
				}
			}))
			defer server.Close()
			_, err := NewClient(server.URL, "ops", "a+b&c=d").GetClientContext(t.Context(), "test")
			if err == nil || errors.Is(err, ErrClientNotFound) != tc.missing || errors.Is(err, ErrPermanent) != tc.permanent || strings.Contains(err.Error(), "private") {
				t.Fatal("incorrect or unsafe failure", err)
			}
		})
	}
}

func TestUpdateAndInboundContract(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			io.WriteString(w, `<meta name="csrf-token" content="csrf">`)
			return
		case "/panel/api/clients/get/u":
			io.WriteString(w, `{"success":true,"obj":{"client":{"email":"u","id":9007199254740993,"allowedIPs":"[]"},"inboundIds":[1,2]}}`)
			return
		case "/panel/api/clients/update/u":
			var fields map[string]any
			if json.NewDecoder(r.Body).Decode(&fields) != nil || fields["id"] != "9007199254740993" || fields["enable"] != true {
				t.Error("invalid update")
			}
			if _, ok := fields["allowedIPs"].([]any); !ok {
				t.Error("allowedIPs not normalized")
			}
		case "/panel/api/inbounds/get/3":
			io.WriteString(w, `{"success":true,"obj":{"port":443,"streamSettings":{"realitySettings":{"publicKey":"pk","serverNames":["sni"],"shortIds":["sid"]}}}}`)
			return
		case "/login":
		default:
			paths = append(paths, r.URL.Path)
		}
		io.WriteString(w, `{"success":true}`)
	}))
	defer server.Close()
	p := NewClient(server.URL, "u", "p")
	info, err := p.GetClientContext(t.Context(), "u")
	if err != nil {
		t.Fatal(err)
	}
	if err = p.UpdateClientContext(t.Context(), "u", info, 42, 128); err != nil {
		t.Fatal(err)
	}
	if err = p.SyncClientInboundsContext(t.Context(), "u", info.InboundIDs, []int{2, 3}); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || !strings.HasSuffix(paths[0], "/attach") || !strings.HasSuffix(paths[1], "/detach") {
		t.Fatal(paths)
	}
	settings, err := p.GetInboundSettingsContext(t.Context(), 3)
	if err != nil || settings.PublicKey != "pk" || settings.ServerIP != "127.0.0.1" || settings.ServerPort != 443 {
		t.Fatal("invalid inbound", err)
	}
}
