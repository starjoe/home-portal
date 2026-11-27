package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type fakeOPNsense struct {
	mu          sync.Mutex
	failFilter  bool
	applied     int
	dnatRules   map[string]map[string]any
	filterRules map[string]map[string]any
}

func newFakeOPNsense() *fakeOPNsense {
	return &fakeOPNsense{
		dnatRules: map[string]map[string]any{
			"manual-rule-uuid": {
				"uuid":             "manual-rule-uuid",
				"disabled":         "0",
				"interface":        "wan",
				"protocol":         "tcp",
				"destination.port": "21115",
				"target":           "192.168.10.186",
				"local-port":       "21115",
				"descr":            "rustdesk-21115",
			},
		},
		filterRules: map[string]map[string]any{},
	}
}

func (f *fakeOPNsense) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, pass, ok := r.BasicAuth()
	if !ok || user != "test-key" || pass != "test-secret" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	p := r.URL.Path
	switch {
	case p == "/api/firewall/d_nat/add_rule":
		var body struct {
			Rule map[string]any `json:"rule"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		uuid := "dnat-100"
		body.Rule["uuid"] = uuid
		f.dnatRules[uuid] = body.Rule
		_ = json.NewEncoder(w).Encode(map[string]any{"result": "saved", "uuid": uuid})

	case p == "/api/firewall/filter/add_rule":
		if f.failFilter {
			http.Error(w, `{"error":"filter validation failed"}`, http.StatusBadRequest)
			return
		}
		var body struct {
			Rule map[string]any `json:"rule"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		uuid := "filter-200"
		body.Rule["uuid"] = uuid
		f.filterRules[uuid] = body.Rule
		_ = json.NewEncoder(w).Encode(map[string]any{"result": "saved", "uuid": uuid})

	case strings.HasPrefix(p, "/api/firewall/d_nat/get_rule/"):
		uuid := strings.TrimPrefix(p, "/api/firewall/d_nat/get_rule/")
		rule, exists := f.dnatRules[uuid]
		if !exists {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"rule": rule})

	case strings.HasPrefix(p, "/api/firewall/filter/get_rule/"):
		uuid := strings.TrimPrefix(p, "/api/firewall/filter/get_rule/")
		rule, exists := f.filterRules[uuid]
		if !exists {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"rule": rule})

	case strings.HasPrefix(p, "/api/firewall/d_nat/del_rule/"):
		uuid := strings.TrimPrefix(p, "/api/firewall/d_nat/del_rule/")
		delete(f.dnatRules, uuid)
		_ = json.NewEncoder(w).Encode(map[string]any{"result": "deleted"})

	case strings.HasPrefix(p, "/api/firewall/filter/del_rule/"):
		uuid := strings.TrimPrefix(p, "/api/firewall/filter/del_rule/")
		delete(f.filterRules, uuid)
		_ = json.NewEncoder(w).Encode(map[string]any{"result": "deleted"})

	case p == "/api/firewall/d_nat/search_rule":
		var rows []map[string]any
		for _, rule := range f.dnatRules {
			rows = append(rows, rule)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"rows": rows})

	case p == "/api/firewall/filter/search_rule":
		var rows []map[string]any
		for _, rule := range f.filterRules {
			rows = append(rows, rule)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"rows": rows})

	case p == "/api/firewall/filter/apply":
		f.applied++
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})

	default:
		http.NotFound(w, r)
	}
}

func TestOPNsenseCreateListDeleteAndIsolation(t *testing.T) {
	fake := newFakeOPNsense()
	srv := httptest.NewTLSServer(fake)
	defer srv.Close()

	provider := NewOPNsenseProvider(srv.URL, "test-key", "test-secret", "wan", true)
	ctx := context.Background()

	if err := provider.TestConnection(ctx); err != nil {
		t.Fatalf("TestConnection failed: %v", err)
	}

	// 1. 测试 Filter 失败时自动回滚刚创建的 DNAT
	fake.failFilter = true
	_, err := provider.CreatePortForward(ctx, PortForwardSpec{
		Proto:      "tcp",
		WANPort:    8443,
		TargetIP:   "192.168.1.50",
		TargetPort: 8443,
	})
	if err == nil {
		t.Fatalf("expected error when filter creation fails")
	}
	if _, exists := fake.dnatRules["dnat-100"]; exists {
		t.Fatalf("expected DNAT rule to be rolled back on filter failure")
	}

	// 2. 正常创建 DNAT + Filter 并 Apply
	fake.failFilter = false
	res, err := provider.CreatePortForward(ctx, PortForwardSpec{
		Proto:      "tcp",
		WANPort:    8443,
		TargetIP:   "192.168.1.50",
		TargetPort: 8443,
	})
	if err != nil {
		t.Fatalf("CreatePortForward failed: %v", err)
	}
	if err := provider.ApplyChanges(ctx); err != nil || fake.applied != 1 {
		t.Fatalf("ApplyChanges failed: err=%v applied=%d", err, fake.applied)
	}

	// 3. ListAllPortForwards 应同时返回手工规则(Managed=false)与托管规则(Managed=true)，ListManagedRules 仅返回托管规则
	allRules, err := provider.ListAllPortForwards(ctx)
	if err != nil {
		t.Fatalf("ListAllPortForwards failed: %v", err)
	}
	if len(allRules) != 2 {
		t.Fatalf("expected 2 total port forwards, got %d", len(allRules))
	}
	var sawManual, sawManaged bool
	for _, r := range allRules {
		if r.UUID == "manual-rule-uuid" && !r.Managed {
			if !r.Enabled || r.WANPort != 21115 || r.TargetPort != 21115 || r.Description != "rustdesk-21115" {
				t.Fatalf("expected OPNsense DNat fields to parse cleanly, got %+v", r)
			}
			sawManual = true
		}
		if r.UUID == res.DNATRuleID && r.Managed {
			if !r.Enabled || r.WANPort != 8443 || r.TargetPort != 8443 {
				t.Fatalf("expected created managed rule fields to parse cleanly, got %+v", r)
			}
			sawManaged = true
		}
	}
	if !sawManual || !sawManaged {
		t.Fatalf("expected both manual (Managed=false) and managed (Managed=true) rules, got %+v", allRules)
	}

	managed, err := provider.ListManagedRules(ctx)
	if err != nil {
		t.Fatalf("ListManagedRules failed: %v", err)
	}
	if len(managed) != 2 {
		t.Fatalf("expected 2 managed rules (dnat+filter), got %d", len(managed))
	}
	for _, r := range managed {
		if r.UUID == "manual-rule-uuid" {
			t.Fatalf("manual rule should not be included in ListManagedRules")
		}
	}

	// 4. 严禁删除无标识的手工规则
	err = provider.DeletePortForward(ctx, ManagedRuleRef{DNATRuleID: "manual-rule-uuid"})
	if !errors.Is(err, ErrUnmanagedRule) {
		t.Fatalf("expected ErrUnmanagedRule when deleting manual rule, got %v", err)
	}

	// 5. 正常删除托管规则
	if err := provider.DeletePortForward(ctx, ManagedRuleRef{
		DNATRuleID:   res.DNATRuleID,
		FilterRuleID: res.FilterRuleID,
	}); err != nil {
		t.Fatalf("DeletePortForward failed: %v", err)
	}
}

func TestParsePortNamedAndFormatted(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{in: "443", want: 443},
		{in: "https", want: 443},
		{in: "HTTPS", want: 443},
		{in: "http", want: 80},
		{in: "443 (HTTPS)", want: 443},
		{in: "8443-8445", want: 8443},
		{in: "", want: 0},
	}
	for _, tc := range cases {
		if got := parsePort(tc.in); got != tc.want {
			t.Fatalf("parsePort(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
