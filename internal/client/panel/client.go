package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var (
	ErrClientNotFound = errors.New("panel reports missing client")
	ErrPermanent      = errors.New("panel configuration or authorization requires attention")
	csrfMeta          = regexp.MustCompile(`<meta\s+name="csrf-token"\s+content="([^"]+)"`)
)

type Client struct {
	base, username, password string
	http                     *http.Client
	mu                       sync.Mutex
	token                    string
}

type Inbound struct {
	ID     int
	Remark string
	Enable bool
}
type ClientInfo struct {
	Client     map[string]any
	InboundIDs []int
}
type InboundSettings struct {
	ServerIP                string
	ServerPort              int
	PublicKey, SNI, ShortID string
}
type ClientTraffic struct{ Up, Down, Total, ExpiryTime int64 }

func NewClient(base, username, password string) *Client {
	jar, _ := cookiejar.New(nil)
	return NewClientWithHTTPClient(base, username, password, &http.Client{Timeout: 15 * time.Second, Jar: jar})
}
func NewClientWithHTTPClient(base, username, password string, h *http.Client) *Client {
	client := *h
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{base: strings.TrimRight(base, "/"), username: username, password: password, http: &client}
}

// Do not propagate URLs (which can include private paths), response bodies or credentials.
func (c *Client) send(ctx context.Context, method, path, contentType, csrf string, body []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, 0, ErrPermanent
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return nil, 0, errors.New("panel request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	code := resp.StatusCode
	if code != http.StatusOK {
		if code >= 300 && code < 500 && code != 408 && code != 429 {
			return nil, code, fmt.Errorf("%w: HTTP %d", ErrPermanent, code)
		}
		return nil, code, fmt.Errorf("panel HTTP %d", code)
	}
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		return nil, code, errors.New("unreadable or oversized panel response")
	}
	return raw, code, nil
}

func (c *Client) login(ctx context.Context) error {
	c.token = ""
	html, _, err := c.send(ctx, "GET", "/", "", "", nil)
	if err != nil {
		return err
	}
	matches := csrfMeta.FindSubmatch(html)
	if matches == nil {
		return fmt.Errorf("%w: CSRF token unavailable", ErrPermanent)
	}
	token := string(matches[1])
	form := url.Values{"username": {c.username}, "password": {c.password}}.Encode()
	raw, _, err := c.send(ctx, "POST", "/login", "application/x-www-form-urlencoded", token, []byte(form))
	if err != nil {
		return err
	}
	var result struct{ Success bool }
	if json.Unmarshal(raw, &result) != nil || !result.Success {
		return fmt.Errorf("%w: login rejected", ErrPermanent)
	}
	// 3x-ui rotates the session and invalidates the login page token on
	// authentication. Fetch the replacement using the authenticated cookie.
	raw, _, err = c.send(ctx, "GET", "/csrf-token", "", "", nil)
	if err != nil {
		return fmt.Errorf("refresh session CSRF: %w", err)
	}
	var session struct {
		Success bool
		Obj     string
	}
	if json.Unmarshal(raw, &session) != nil || !session.Success || strings.TrimSpace(session.Obj) == "" {
		return fmt.Errorf("%w: session CSRF token unavailable", ErrPermanent)
	}
	c.token = session.Obj
	return nil
}

func (c *Client) request(ctx context.Context, op, path string, payload, out any) error {
	var body []byte
	method := "GET"
	if out == nil {
		method = "POST"
		if payload != nil {
			var err error
			body, err = json.Marshal(payload)
			if err != nil {
				return fmt.Errorf("encode %s: %w", op, err)
			}
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for attempt := 0; ; attempt++ {
		if c.token == "" {
			if err := c.login(ctx); err != nil {
				return fmt.Errorf("authenticate: %w", err)
			}
		}
		raw, code, err := c.send(ctx, method, "/panel/api/"+path, "application/json", c.token, body)
		if attempt == 0 && (code == 401 || code == 403) {
			c.token = ""
			continue
		}
		if err != nil {
			if code >= 300 && code < 400 {
				c.token = ""
			}
			return fmt.Errorf("%s: %w", op, err)
		}
		var e struct {
			Success *bool
			Msg     string
			Obj     json.RawMessage
		}
		if json.Unmarshal(raw, &e) != nil || e.Success == nil {
			c.token = "" // A timed-out session can return the login page with HTTP 200.
			return fmt.Errorf("decode %s response", op)
		}
		if !*e.Success {
			// 3x-ui GetRecordByEmail: localized prefix plus GORM's explicit miss.
			if op == "get client" && string(e.Obj) == "null" && strings.HasSuffix(e.Msg, " (record not found)") {
				return ErrClientNotFound
			}
			return fmt.Errorf("panel rejected %s", op)
		}
		if out != nil {
			d := json.NewDecoder(bytes.NewReader(e.Obj))
			d.UseNumber()
			if string(e.Obj) == "null" || d.Decode(out) != nil {
				return fmt.Errorf("decode %s response object", op)
			}
		}
		return nil
	}
}

func (c *Client) GetClientContext(ctx context.Context, email string) (*ClientInfo, error) {
	var info ClientInfo
	if err := c.request(ctx, "get client", "clients/get/"+url.PathEscape(email), nil, &info); err != nil {
		return nil, err
	}
	if info.Client["email"] != email {
		return nil, fmt.Errorf("%w: unexpected client record", ErrPermanent)
	}
	// 3x-ui 3.13.5 returns a numeric row id and the VLESS identity in
	// uuid. Both the ownership check and the update API need the latter.
	if value, present := info.Client["uuid"]; present {
		uuid, ok := value.(string)
		if !ok || uuid == "" {
			return nil, fmt.Errorf("%w: missing client UUID", ErrPermanent)
		}
		info.Client["id"] = uuid
		delete(info.Client, "uuid")
	}
	return &info, nil
}
func (c *Client) AddClientContext(ctx context.Context, ids []int, email, id, subID string, expiry, total int64) error {
	if len(ids) == 0 {
		return ErrPermanent
	}
	client := map[string]any{"email": email, "id": id, "subId": subID, "expiryTime": expiry, "totalGB": total, "enable": true}
	return c.request(ctx, "add client", "clients/add", map[string]any{"client": client, "inboundIds": ids}, nil)
}

// The GET and update contracts differ for numeric IDs and JSON-encoded IP lists.
func (c *Client) UpdateClientContext(ctx context.Context, email string, info *ClientInfo, expiry, total int64) error {
	fields := info.Client
	if n, ok := fields["id"].(json.Number); ok {
		fields["id"] = n.String()
	}
	if value, ok := fields["allowedIPs"]; ok {
		switch v := value.(type) {
		case nil:
			fields["allowedIPs"] = []string{}
		case string:
			ips := []string{}
			if v != "" && json.Unmarshal([]byte(v), &ips) != nil {
				return ErrPermanent
			}
			fields["allowedIPs"] = ips
		case []any:
			for _, ip := range v {
				if _, ok := ip.(string); !ok {
					return ErrPermanent
				}
			}
		default:
			return ErrPermanent
		}
	}
	fields["expiryTime"], fields["totalGB"], fields["enable"] = expiry, total, true
	return c.request(ctx, "update client", "clients/update/"+url.PathEscape(email), fields, nil)
}
func (c *Client) SyncClientInboundsContext(ctx context.Context, email string, current, target []int) error {
	for _, change := range []struct {
		action      string
		from, minus []int
	}{{"attach", target, current}, {"detach", current, target}} {
		var ids []int
		for _, id := range change.from {
			if !slices.Contains(change.minus, id) {
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			if err := c.request(ctx, change.action, "clients/"+url.PathEscape(email)+"/"+change.action, map[string]any{"inboundIds": ids}, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
func (c *Client) DeleteClientContext(ctx context.Context, email string) error {
	return c.request(ctx, "delete client", "clients/del/"+url.PathEscape(email), nil, nil)
}
func (c *Client) GetAllInboundsContext(ctx context.Context) ([]Inbound, error) {
	var inbounds []Inbound
	err := c.request(ctx, "list inbounds", "inbounds/list", nil, &inbounds)
	return inbounds, err
}
func (c *Client) GetInboundSettingsContext(ctx context.Context, id int) (*InboundSettings, error) {
	var data struct {
		Port           int
		StreamSettings json.RawMessage
	}
	if err := c.request(ctx, "get inbound", fmt.Sprintf("inbounds/get/%d", id), nil, &data); err != nil {
		return nil, err
	}
	raw := data.StreamSettings
	var encoded string
	if json.Unmarshal(raw, &encoded) == nil {
		raw = []byte(encoded)
	}
	var stream struct {
		RealitySettings struct {
			PublicKey             string
			Settings              struct{ PublicKey string }
			ServerNames, ShortIDs []string
		}
	}
	if json.Unmarshal(raw, &stream) != nil {
		return nil, ErrPermanent
	}
	r := stream.RealitySettings
	if r.Settings.PublicKey != "" {
		r.PublicKey = r.Settings.PublicKey
	}
	u, err := url.Parse(c.base)
	if err != nil || u.Hostname() == "" || data.Port <= 0 || data.Port > 65535 || r.PublicKey == "" || len(r.ServerNames) == 0 || r.ServerNames[0] == "" || len(r.ShortIDs) == 0 {
		return nil, fmt.Errorf("%w: incomplete REALITY settings", ErrPermanent)
	}
	return &InboundSettings{u.Hostname(), data.Port, r.PublicKey, r.ServerNames[0], r.ShortIDs[0]}, nil
}
