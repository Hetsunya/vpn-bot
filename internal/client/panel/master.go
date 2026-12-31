package panel

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Target contains only public fields. Never retain the raw master inbound list
// (it can contain private keys and other clients).
type Target struct {
	ID, Port        int
	Host, Name, Key string
	Names, ShortIDs []string
}

func (c *Client) Targets(ctx context.Context, local []int, policy Publication) ([]Target, error) {
	var rows []struct {
		ID, NodeID, Port       int
		Enable, ExcludeFromSub bool
		ExpiryTime             int64
		Remark, Protocol       string
		StreamSettings         json.RawMessage
	}
	if err := c.request(ctx, "list master inbounds", "inbounds/list", nil, &rows); err != nil {
		return nil, err
	}
	var out []Target
	keys := map[string]bool{}
	seen := map[int]bool{}
	for _, v := range rows {
		if !v.Enable || v.ExcludeFromSub || v.Protocol != "vless" || (v.ExpiryTime > 0 && v.ExpiryTime <= time.Now().UnixMilli()) {
			continue
		}
		if v.NodeID == 0 && !slices.Contains(local, v.ID) {
			continue
		}
		endpoint, approved := policy[v.ID]
		if !approved || seen[v.ID] || v.NodeID < 0 || (v.NodeID != 0 && slices.Contains(local, v.ID)) || !publicLabel.MatchString(v.Remark) {
			return nil, fmt.Errorf("%w: unexpected inbound ID or unsafe location", ErrPermanent)
		}
		raw := v.StreamSettings
		var enc string
		if json.Unmarshal(raw, &enc) == nil {
			raw = []byte(enc)
		}
		var stream struct {
			Network, Security string
			RealitySettings   struct {
				Settings              struct{ PublicKey string }
				ServerNames, ShortIDs []string
			}
		}
		if json.Unmarshal(raw, &stream) != nil {
			return nil, ErrPermanent
		}
		if stream.Network != "tcp" || stream.Security != "reality" {
			continue
		}
		r := stream.RealitySettings
		if v.ID <= 0 || v.Port < 1 || v.Port > 65535 || strings.TrimSpace(v.Remark) == "" || r.Settings.PublicKey == "" || len(r.ServerNames) == 0 || len(r.ShortIDs) == 0 {
			return nil, ErrPermanent
		}
		if keys[r.Settings.PublicKey] || v.Port != endpoint.Port || !validReality(r.Settings.PublicKey, r.ServerNames, r.ShortIDs) {
			return nil, fmt.Errorf("%w: duplicate or invalid REALITY identity or port", ErrPermanent)
		}
		seen[v.ID] = true
		keys[r.Settings.PublicKey] = true
		out = append(out, Target{Host: endpoint.Host, ID: v.ID, Name: v.Remark, Port: v.Port, Key: r.Settings.PublicKey, Names: r.ServerNames, ShortIDs: r.ShortIDs})
	}
	if len(out) == 0 || len(out) != len(policy) {
		return nil, fmt.Errorf("%w: empty or incomplete approved catalog", ErrPermanent)
	}
	return out, nil
}

var feedID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,255}$")

// Feed uses a separate HTTPS origin without the administrative session cookie.
// Do not include request errors, URLs, or response bodies in diagnostics.
func (c *Client) Feed(ctx context.Context, base, subID, id string, targets []Target) (string, error) {
	if !feedID.MatchString(subID) || id == "" {
		return "", ErrPermanent
	}
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(base, "/")+"/"+subID, nil)
	if err != nil || req.URL.Scheme != "https" {
		return "", ErrPermanent
	}
	req.Header.Set("User-Agent", "v2rayNG")
	h := *c.http
	h.Jar = nil
	resp, err := h.Do(req)
	if err != nil {
		return "", errors.New("master subscription unavailable")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("master feed HTTP %d", resp.StatusCode)
	}
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(raw) > limit {
		return "", errors.New("unreadable master feed")
	}
	return parseFeed(strings.TrimSpace(string(raw)), id, targets)
}

func parseFeed(body, id string, targets []Target) (string, error) {
	if !strings.HasPrefix(body, "vless://") {
		decoded, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			return "", fmt.Errorf("%w: invalid master feed encoding", ErrPermanent)
		}
		body = strings.TrimSpace(string(decoded))
	}
	// Match each configured inbound once, independently of feed ordering.
	links := make([]string, len(targets))
	for line := range strings.SplitSeq(body, "\n") {
		u, err := url.Parse(strings.TrimSpace(line))
		if err != nil || u.Scheme != "vless" || u.User == nil || u.User.String() != id || u.Hostname() == "" || u.Path != "" {
			return "", ErrPermanent
		}
		q, err := url.ParseQuery(u.RawQuery)
		if err != nil || (q.Get("flow") != "" && q.Get("flow") != "xtls-rprx-vision") || (q.Get("fp") != "" && q.Get("fp") != "chrome") || q.Get("security") != "reality" || q.Get("type") != "tcp" || q.Get("encryption") != "none" || q.Get("sni") == "" || !q.Has("sid") {
			return "", ErrPermanent
		}
		for k, values := range q {
			if len(values) != 1 {
				return "", ErrPermanent
			}
			switch k {
			case "encryption", "fp", "pbk", "security", "sid", "sni", "spx", "support-x25519mlkem768", "type", "flow":
			default:
				return "", ErrPermanent
			}
		}
		index := slices.IndexFunc(targets, func(t Target) bool {
			return t.Host == u.Hostname() && t.Key == q.Get("pbk") && strconv.Itoa(t.Port) == u.Port() && slices.Contains(t.Names, q.Get("sni")) && slices.Contains(t.ShortIDs, q.Get("sid"))
		})
		if index < 0 || links[index] != "" {
			return "", ErrPermanent
		}
		// Native remarks can include an internal client email. Publish only the location.
		u.Fragment, u.RawFragment = targets[index].Name, ""
		links[index] = u.String()
	}
	if len(links) == 0 || slices.Contains(links, "") {
		return "", fmt.Errorf("%w: master feed incomplete", ErrPermanent)
	}
	return strings.Join(links, "\n"), nil
}
