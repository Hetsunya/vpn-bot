//go:build integration

package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"vpn-bot/internal/client/panel"
	"vpn-bot/internal/model"
	"vpn-bot/internal/repository"
)

type fakeMaster struct {
	sync.Mutex
	client                        map[string]any
	remoteOnly, expireSession     bool
	logins                        int
	ids                           []int
	pause, resume                 chan struct{}
	lose, offline, partial, extra bool
	updatePause, updateResume     chan struct{}
}

func realityKey(id int) string {
	return base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{byte(id)}, 32))
}
func (m *fakeMaster) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.Lock()
	defer m.Unlock()
	path := strings.TrimPrefix(r.URL.Path, "/panel/api/")
	var obj any
	switch {
	case path == "/":
		fmt.Fprint(w, `<meta name="csrf-token" content="a">`)
		return
	case path == "/login", path == "/csrf-token":
		if path == "/login" {
			m.logins++
		}
		obj = "a"
	case path == "inbounds/list":
		if m.expireSession {
			m.expireSession = false
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var rows []any
		n := 2
		if m.extra {
			n++
		}
		for i := 1; i <= n; i++ {
			if (m.partial && i == 2) || (m.remoteOnly && i == 1) {
				continue
			}
			rows = append(rows, map[string]any{"enable": true, "id": i, "nodeId": i - 1, "port": 443, "protocol": "vless", "remark": fmt.Sprint("City", i), "streamSettings": map[string]any{"security": "reality", "network": "tcp", "realitySettings": map[string]any{"serverNames": []string{"s.example"}, "shortIds": []string{"01"}, "settings": map[string]any{"publicKey": realityKey(i)}}}})
		}
		obj = rows
	case strings.HasPrefix(path, "clients/get/"):
		if m.client == nil {
			fmt.Fprint(w, `{"success":false,"msg":"Missing (record not found)","obj":null}`)
			return
		}
		obj = map[string]any{"client": m.client, "inboundIds": m.ids}
	case path == "clients/add":
		var a struct {
			Client     map[string]any
			InboundIDs []int
		}
		if json.NewDecoder(r.Body).Decode(&a) != nil || m.client != nil {
			w.WriteHeader(400)
			return
		}
		m.client, m.ids = a.Client, a.InboundIDs
		if m.lose {
			m.lose = false
			w.WriteHeader(504)
			return
		}
	case strings.HasPrefix(path, "clients/update/"):
		if m.updatePause != nil {
			close(m.updatePause)
			m.updatePause = nil
			select {
			case <-m.updateResume:
			case <-r.Context().Done():
				return
			}
		}
		m.client = nil
		_ = json.NewDecoder(r.Body).Decode(&m.client)
	case strings.HasSuffix(path, "/attach"):
		var req struct{ InboundIDs []int }
		_ = json.NewDecoder(r.Body).Decode(&req)
		m.ids = append(m.ids, req.InboundIDs...)
	case strings.HasPrefix(path, "clients/del/"):
		if m.pause != nil {
			close(m.pause)
			m.pause = nil
			select {
			case <-m.resume:
			case <-r.Context().Done():
				return
			}
		}
		m.client = nil
	case strings.HasPrefix(path, "/feed/"):
		if m.offline || path != "/feed/"+fmt.Sprint(m.client["subId"]) {
			w.WriteHeader(500)
			return
		}
		for _, i := range m.ids {
			fmt.Fprintf(w, "vless://%v@host%d.example:443?pbk=%s&sid=01&sni=s.example&type=tcp&security=reality&encryption=none#private\n", m.client["id"], i, realityKey(i))
		}
		return
	default:
		w.WriteHeader(404)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "obj": obj})
}
func TestNativeLifecycle(t *testing.T) {
	for _, mode := range []string{"combined", "remote-only"} {
		t.Run(mode, func(t *testing.T) {
			db := sandbox(t)
			ctx := t.Context()
			m := &fakeMaster{lose: true, remoteOnly: mode == "remote-only"}
			h := httptest.NewTLSServer(m)
			defer h.Close()
			jobs := &repository.DeliveryStore{DB: db}
			s := NewSubscriptionService(repository.NewSubRepo(db), jobs, "https://example.org")
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(q string) { t.Helper(); _, err := db.Exec(ctx, q); check(err) }
			policy := "2=host2.example:443"
			var ids []int
			if mode == "combined" {
				ids = []int{1}
				policy = "1=host1.example:443," + policy
			}
			check(s.EnableMaster([]model.Server{{ID: 1, PanelURL: h.URL, PanelUsername: "fixture", PanelPassword: "test", IsActive: true, InboundIDs: ids}}, h.URL+"/feed", mode, policy))
			s.master.api = panel.NewClientWithHTTPClient(h.URL, "", "", h.Client())
			repo := repository.NewPaymentRepo(db)
			renew := func() model.Subscription {
				p := &model.Payment{ID: uuid.NewString(), UserTgID: 42, InvoiceID: uuid.NewString(), Provider: "test", DurationDays: 30, Amount: decimal.NewFromInt(1), Asset: "USD", CreatedAt: time.Now(), Status: "active"}
				check(repo.Create(ctx, p))
				draft, err := s.PrepareSubscription(ctx, 42, 30)
				check(err)
				a, _, err := repo.ApplyConfirmedPayment(ctx, p.Provider, p.InvoiceID, 30, time.Now().UTC(), draft)
				check(err)
				return a.Subscription
			}
			grant := renew()
			token := grant.SubscriptionToken
			action := func(op string) { t.Helper(); check(repository.Administer(ctx, db, grant.ID, 1, op, "fixture")) }
			access := func(expected error) {
				t.Helper()
				links, err := s.UnifiedConfigurations(ctx, token)
				if !errors.Is(err, expected) || err == nil && (len(links) != len(ids)+1 || strings.Contains(strings.Join(links, ""), "private")) {
					t.Fatalf("access got %v want %v", err, expected)
				}
			}
			pass := func(ok bool) {
				t.Helper()
				n, err := s.ReconcilePending(ctx, 1)
				if n != 1 || (err == nil) != ok {
					t.Fatalf("pass %d: %v", n, err)
				}
			}
			access(ErrUnavailable)
			pass(false)
			pass(true)
			access(nil)
			baseline, err := s.Access(ctx, 42)
			check(err)
			if baseline.URL != grant.SubscriptionURL || !baseline.Until.Equal(grant.ExpiresAt.Truncate(time.Microsecond)) {
				t.Fatal("stored grant differs from purchase")
			}
			original := grant.PanelClientID
			m.Lock()
			native := m.client["subId"]
			// Model a manual experimental binding. The worker must neither detach
			// it nor keep distributing an unverified snapshot. Only the operator
			// removes it, then the original grant should recover without recreation.
			expectedIDs := append([]int(nil), m.ids...)
			m.ids = append(m.ids, 99)
			m.Unlock()
			exec("UPDATE node_clients SET next_sync_at=now()")
			pass(false)
			access(ErrUnavailable)
			m.Lock()
			if !slices.Equal(m.ids, append(slices.Clone(expectedIDs), 99)) || m.client["id"] != original {
				t.Fatal("unexpected binding mutated")
			}
			m.ids = expectedIDs
			m.expireSession = true
			logins := m.logins
			m.Unlock()
			s.master.refreshed = time.Time{}
			pass(true)
			access(nil)
			view, err := s.Access(ctx, 42)
			check(err)
			if view.URL != baseline.URL || !view.Until.Equal(baseline.Until) || view.Ready != len(ids)+1 {
				t.Fatal("grant changed after recovery")
			}
			m.Lock()
			if m.logins != logins+1 || m.client["subId"] != native || m.client["id"] != original || !slices.Equal(m.ids, append(slices.Clone(ids), 2)) {
				t.Fatal("reauthentication or approved membership failed")
			}
			m.Unlock()
			exec("UPDATE subscriptions SET expires_at=now()-interval '1 day'")
			_, err = s.DisableExpiredSubscriptions(ctx)
			check(err)
			access(repository.ErrNotFound)
			pause, resume := make(chan struct{}), make(chan struct{})
			m.Lock()
			m.pause, m.resume = pause, resume
			m.Unlock()
			var once sync.Once
			release := func() { once.Do(func() { close(resume) }) }
			defer release()
			done := make(chan error, 1)
			go func() { _, e := s.ReconcilePending(context.Background(), 1); done <- e }()
			select {
			case <-pause:
			case e := <-done:
				t.Fatalf("delete did not pause %v", e)
			case <-time.After(5 * time.Second):
				t.Fatal("delete timeout")
			}
			renewed := renew()
			if j, e := jobs.Claim(ctx, false); j != nil || e != nil {
				t.Fatal("lease lost", e)
			}
			release()
			check(<-done)
			pass(true)
			access(nil)
			m.Lock()
			valid := m.client["id"] == original && m.client["subId"] == native && int64(m.client["expiryTime"].(float64)) == renewed.ExpiresAt.UnixMilli()
			m.Unlock()
			if !valid {
				t.Fatal("late delete won")
			}
			updatePause, updateResume := make(chan struct{}), make(chan struct{})
			m.Lock()
			m.updatePause, m.updateResume = updatePause, updateResume
			m.Unlock()
			renewed = renew()
			go func() { _, e := s.ReconcilePending(ctx, 1); done <- e }()
			select {
			case <-updatePause:
			case <-time.After(5 * time.Second):
				close(updateResume)
				t.Fatal("missing update")
			}
			action("suspend")
			close(updateResume)
			check(<-done)
			access(repository.ErrNotFound)
			next := renew()
			if next.ExpiresAt.Unix() != renewed.ExpiresAt.AddDate(0, 0, 30).Unix() {
				t.Fatal("suspended renewal lost")
			}
			pass(true)
			access(repository.ErrNotFound)
			m.Lock()
			absent := m.client == nil
			m.Unlock()
			if !absent {
				t.Fatal("suspended client recreated")
			}
			action("restore")
			access(ErrUnavailable)
			pass(true)
			access(nil)
			action("rotate-url")
			access(repository.ErrNotFound)
			readToken := func() { check(db.QueryRow(ctx, "SELECT subscription_token FROM subscriptions").Scan(&token)) }
			readToken()
			access(nil)
			action("replace-credentials")
			access(repository.ErrNotFound)
			readToken()
			access(ErrUnavailable)
			pass(true)
			pass(true)
			access(nil)
			m.Lock()
			changed := m.client["id"] != original && m.client["subId"] != native
			m.offline = true
			m.Unlock()
			if !changed {
				t.Fatal("replacement reused credential")
			}
			renew()
			pass(false)
			access(nil)
			exec("UPDATE node_clients SET validated_at=now()-interval '4 hours'")
			access(ErrUnavailable)
			lost, err := jobs.Claim(ctx, false)
			check(err)
			if lost == nil {
				t.Fatal("missing claim")
			}
			exec("UPDATE node_clients SET lease_until=now()-interval '1 second'")
			m.Lock()
			m.offline = false
			m.Unlock()
			pass(true)
			check(jobs.Finish(ctx, lost, "transient", "", "", 0))
			pass(true)
			access(nil)
			m.Lock()
			m.extra = true
			m.Unlock()
			check(s.EnableMaster([]model.Server{{ID: 1, PanelURL: h.URL, PanelUsername: "fixture", PanelPassword: "test", IsActive: true, InboundIDs: ids}}, h.URL+"/feed", mode, policy+",3=host3.example:443"))
			s.master.api = panel.NewClientWithHTTPClient(h.URL, "", "", h.Client())
			check(s.SchedulePolicy(ctx))
			access(ErrUnavailable)
			pass(true)
			if links, err := s.UnifiedConfigurations(ctx, token); err != nil || len(links) != len(ids)+2 {
				t.Fatal("new approval not propagated", err)
			}
			m.Lock()
			m.partial = true
			m.Unlock()
			s.master.refreshed = time.Time{}
			renew()
			pass(false)
			access(ErrUnavailable)
			m.Lock()
			defer m.Unlock()
			if len(m.ids) != len(ids)+2 || m.client == nil {
				t.Fatal("partial catalog removed binding")
			}
		})
	}
}
