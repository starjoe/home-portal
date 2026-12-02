package store

import (
	"context"
	"testing"
	"time"

	"homelab-portal/internal/config"
	"homelab-portal/internal/models"
)

func TestAutoBanPolicyAndBlacklistStore(t *testing.T) {
	st, err := Open(":memory:", config.Load())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	ctx := context.Background()

	// 1. 默认策略已初始化
	policy, err := st.GetAutoBanPolicy(ctx)
	if err != nil {
		t.Fatalf("GetAutoBanPolicy failed: %v", err)
	}
	if !policy.Enabled || !policy.EnforcePortal || !policy.EnforceNginx || policy.EnforceRouter {
		t.Fatalf("unexpected default policy: %+v", policy)
	}
	if policy.RouterAliasName != "HomePortal_Blacklist" || !policy.ProtectLAN {
		t.Fatalf("unexpected default alias/protect_lan: %+v", policy)
	}

	// 2. 保存并回读策略
	policy.EnforceRouter = true
	policy.RouterID = 3
	policy.RouterAliasName = "MyBlacklist"
	policy.AuthBruteThreshold = 12
	if err := st.SaveAutoBanPolicy(ctx, policy); err != nil {
		t.Fatalf("SaveAutoBanPolicy failed: %v", err)
	}
	gotPolicy, err := st.GetAutoBanPolicy(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !gotPolicy.EnforceRouter || gotPolicy.RouterID != 3 || gotPolicy.RouterAliasName != "MyBlacklist" || gotPolicy.AuthBruteThreshold != 12 {
		t.Fatalf("unexpected saved policy: %+v", gotPolicy)
	}

	// 3. Upsert 封禁、查询、到期自动解封与手动解封
	future := time.Now().UTC().Add(2 * time.Hour)
	past := time.Now().UTC().Add(-5 * time.Minute)

	b1 := &models.BannedIP{
		IP:           "203.0.113.10",
		Status:       models.BanStatusActive,
		ReasonType:   models.BanReasonVulnScan,
		ReasonDetail: "命中扫描",
		Source:       "nginx",
		TriggerCount: 5,
		OffenseCount: 1,
		SamplePath:   "/.env",
		ExpiresAt:    &future,
		BannedBy:     "auto-ban",
	}
	if err := st.UpsertBannedIP(ctx, b1); err != nil {
		t.Fatalf("UpsertBannedIP b1 failed: %v", err)
	}

	b2 := &models.BannedIP{
		IP:         "198.51.100.22",
		Status:     models.BanStatusActive,
		ReasonType: models.BanReasonManual,
		Source:     "manual",
		ExpiresAt:  &past,
		BannedBy:   "admin",
	}
	if err := st.UpsertBannedIP(ctx, b2); err != nil {
		t.Fatalf("UpsertBannedIP b2 failed: %v", err)
	}

	active, err := st.ListActiveBannedIPs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 1 || active[0].IP != "203.0.113.10" {
		t.Fatalf("expected only 203.0.113.10 active, got %+v", active)
	}

	expired, err := st.ExpireDueBans(ctx, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(expired) != 1 || expired[0].IP != "198.51.100.22" {
		t.Fatalf("expected 198.51.100.22 expired, got %+v", expired)
	}

	items, total, err := st.QueryBannedIPs(ctx, BannedIPQueryFilter{Status: models.BanStatusActive, Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("QueryBannedIPs failed: total=%d len=%d err=%v", total, len(items), err)
	}

	if _, err := st.UnbanIP(ctx, b1.ID, "admin"); err != nil {
		t.Fatalf("UnbanIP failed: %v", err)
	}
	activeAfter, err := st.ListActiveBannedIPs(ctx)
	if err != nil || len(activeAfter) != 0 {
		t.Fatalf("expected 0 active bans after unban, got %d err=%v", len(activeAfter), err)
	}

	stats, err := st.GetBlacklistStats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TotalCount != 2 || stats.ActiveCount != 0 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
}
