package service

import (
	"testing"
	"vpn-bot/internal/model"
)

func TestMasterPolicy(t *testing.T) {
	v := model.Server{ID: 1, PanelURL: "https://master.example/private", PanelUsername: "bot", PanelPassword: "test", IsActive: true}
	feed := "https://master.example/sub"
	for _, tc := range []struct {
		mode, url, policy string
		local             []int
		ok                bool
	}{
		{"remote-only", feed, "2=ams.example:443", nil, true},
		{"remote-only", feed, "2=ams.example:443,3=par.example:443", []int{}, true},
		{"remote-only", feed, "2=127.0.0.1:8080", []int{}, false},
		{"remote-only", feed, "2=ams.example:443,3=ams.example:443", nil, false},
		{"combined", feed, "2=ams.example:443", []int{1}, false},
		{"combined", feed, "1=fra.example:443", []int{1, 1}, false},
		{"combined", feed, "1=fra.example:443,2=ams.example:443", []int{1}, true},
		{"combined", feed, "2=ams.example:443", nil, false},
		{"remote-only", feed, "1=fra.example:443", []int{1}, false},
		{"remote-only", "", "2=ams.example:443", nil, false},
		{"remote-only", feed, "", nil, false},
		{"remote-only", feed, "2=ams.example:443,2=other.example:443", nil, false},
		{"remote-only", "https://wrong.example/feed", "2=ams.example:443", nil, false},
	} {
		s := &SubscriptionService{}
		v.InboundIDs = tc.local
		if err := s.EnableMaster([]model.Server{v}, tc.url, tc.mode, tc.policy); (err == nil) != tc.ok {
			t.Errorf("%v: %v", tc, err)
		}
		if s.EnableMaster([]model.Server{v, v}, tc.url, tc.mode, tc.policy) == nil {
			t.Fatal("ambiguous controller")
		}
	}
}
