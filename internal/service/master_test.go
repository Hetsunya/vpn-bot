package service

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vpn-bot/internal/client/panel"
	"vpn-bot/internal/model"
)

func TestMasterDelivery(t *testing.T) {
	// Start with a paid local client and let the next catalog refresh discover
	// the adopted inbound. No remote server row or direct remote API exists.
	var mu sync.Mutex
	ids := []int{1}
	expiry := time.Now().UTC().Add(time.Hour).Truncate(time.Millisecond)
	deadline := expiry.UnixMilli()
	remote, missing := false, false
	subID := "native"
	writes := []string{}
	h := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		success := func(v any) { json.NewEncoder(w).Encode(map[string]any{"success": true, "obj": v}) }
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<meta name="csrf-token" content="a">`)
		case "/login":
			http.SetCookie(w, &http.Cookie{Name: "admin", Value: "private"})
			success(nil)
		case "/csrf-token":
			success("csrf")
		case "/panel/api/inbounds/list":
			rows := []map[string]any{}
			for i := 1; i <= 4; i++ {
				if i == 2 && !remote {
					continue
				}
				stream := fmt.Sprintf(`{"network":"tcp","security":"reality","realitySettings":{"settings":{"publicKey":"key%d"},"shortIds":["01"],"serverNames":["s"]}}`, i)
				rows = append(rows, map[string]any{"id": i, "remark": fmt.Sprintf("city%d", i), "port": 443, "enable": true, "protocol": "vless", "streamSettings": stream, "nodeId": map[int]int{2: 1, 4: 2}[i], "excludeFromSub": i == 4})
			}
			success(rows)
		case "/panel/api/clients/get/user":
			if missing {
				fmt.Fprint(w, `{"success":false,"msg":"Missing (record not found)","obj":null}`)
				return
			}
			success(map[string]any{"client": map[string]any{"id": 1, "email": "user", "uuid": "uid", "subId": subID, "enable": true, "expiryTime": deadline, "totalGB": 0}, "inboundIds": ids})
		case "/panel/api/clients/user/attach":
			var b struct{ InboundIDs []int }
			json.NewDecoder(r.Body).Decode(&b)
			ids = append(ids, b.InboundIDs...)
			writes = append(writes, "attach")
			success(nil)
		case "/panel/api/clients/update/user":
			var b struct{ ExpiryTime int64 }
			json.NewDecoder(r.Body).Decode(&b)
			deadline = b.ExpiryTime
			writes = append(writes, "update")
			success(nil)
		case "/panel/api/clients/del/user":
			missing = true
			writes = append(writes, "delete")
			success(nil)
		case "/panel/api/clients/add":
			var b struct {
				Client struct {
					SubID, ID  string
					ExpiryTime int64
				}
				InboundIDs []int
			}
			json.NewDecoder(r.Body).Decode(&b)
			if b.Client.ID != "uid" || b.Client.SubID == "" || !slices.Equal(b.InboundIDs, []int{1, 2}) {
				t.Error("new grant missing identity or locations")
			}
			subID, ids, deadline, missing = b.Client.SubID, b.InboundIDs, b.Client.ExpiryTime, false
			writes = append(writes, "add")
			success(nil)
		default:
			if r.URL.Path != "/feed/"+subID || r.Header.Get("Cookie") != "" {
				t.Error("unexpected request or leaked admin cookie")
				http.Error(w, "", 400)
				return
			}
			for _, i := range ids {
				fmt.Fprintf(w, "vless://uid@host%d:443?pbk=key%d&sid=01&sni=s&type=tcp&security=reality&encryption=none#user\n", i, i)
			}
		}
	}))
	defer h.Close()
	ctx := t.Context()
	v := model.Server{ID: 1, IsActive: true, PanelURL: h.URL, InboundIDs: []int{1}}
	servers := multiServers{items: []model.Server{v}}
	n := model.NodeClient{ClientEmail: "user", PanelClientID: "uid", Status: "provisioned", ServerID: 1}
	nodes := unifiedNodes{nodes: []model.NodeClient{n}}
	sub := &model.Subscription{IsActive: true, Status: "active", SubscriptionToken: "secret", ExpiresAt: expiry}
	s := NewSubscriptionService(unifiedSubs{sub: sub}, servers, 0, nodes)
	s.SetPublicURL("https://public.example")
	if s.EnableMaster([]model.Server{v, v}, h.URL) == nil || s.EnableMaster(servers.items, "https://other.example") == nil {
		t.Fatal("ambiguous master")
	}
	if err := s.EnableMaster(servers.items, h.URL+"/feed"); err != nil {
		t.Fatal(err)
	}
	hc := h.Client()
	hc.Jar, _ = cookiejar.New(nil)
	s.master.api = panel.NewClientWithHTTPClient(h.URL, "", "", hc)
	syncOne := func(want int) {
		t.Helper()
		raw, err := s.provision(ctx, s.master.api, v, expiry, &n)
		if err != nil {
			t.Fatal(err)
		}
		if want == 0 {
			return
		}
		nodes.nodes[0].ConfigURI = raw
		got, err := s.UnifiedConfigurations(ctx, "secret")
		if err != nil || len(got) != want || strings.Contains(raw, "#user") {
			t.Fatal("public snapshot", err)
		}
		a, err := s.Access(ctx, 42)
		if err != nil || a.Ready != want || len(a.Locations) != want || a.URL != "https://public.example/subscription/secret" {
			t.Fatal("incorrect access")
		}
	}
	syncOne(1)
	mu.Lock()
	remote = true
	mu.Unlock()
	s.master.refreshed = time.Time{}
	if _, err := s.SyncActiveSubscriptions(ctx); err != nil {
		t.Fatal(err)
	}
	syncOne(2)
	syncOne(2)
	expiry = expiry.Add(time.Hour)
	syncOne(2)
	n.Status = "revoking"
	syncOne(0)
	syncOne(0)
	n.Status = "pending"
	syncOne(2)
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(writes, []string{"attach", "update", "delete", "add"}) {
		t.Fatal(writes)
	}
}

func TestMasterOutageCache(t *testing.T) {
	now := time.Now()
	s := SubscriptionService{master: &masterPanel{id: 1}}
	n := model.NodeClient{ServerID: 1, Status: "retry", PanelClientID: "id", ProvisionedAt: &now, LastSyncError: "transient", ConfigURI: "vless://id@host:443#Location"}
	if len(s.links(n)) != 1 {
		t.Fatal("lost previously delivered snapshot")
	}
	n.LastSyncError = "configuration"
	if len(s.links(n)) != 0 {
		t.Fatal("allowed configuration failure")
	}
	n.Status = "provisioned"
	n.PanelClientID = "other"
	if len(s.links(n)) != 0 {
		t.Fatal("wrong identity")
	}
}
