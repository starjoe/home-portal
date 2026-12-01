package store

import (
	"context"
	"testing"
	"time"

	"homelab-portal/internal/config"
	"homelab-portal/internal/models"
)

func TestAccessLogsStoreQueryAnalyticsRankingsAndCleanup(t *testing.T) {
	cfg := config.Load()
	st, err := Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	now := time.Now().UTC()

	entries := []models.AccessLog{
		{
			Source:      models.AccessLogSourceNginx,
			ServiceID:   1,
			ServiceName: "NAS",
			Host:        "nas.home.example.com",
			Method:      "GET",
			Path:        "/api/files",
			StatusCode:  200,
			BytesSent:   2048,
			LatencyMs:   15,
			ClientIP:    "203.0.113.10",
			IsLAN:       false,
			CreatedAt:   now.Add(-20 * time.Minute),
		},
		{
			Source:      models.AccessLogSourceNginx,
			ServiceID:   1,
			ServiceName: "NAS",
			Host:        "nas.home.example.com",
			Method:      "POST",
			Path:        "/api/upload",
			StatusCode:  502,
			BytesSent:   512,
			LatencyMs:   85,
			ClientIP:    "203.0.113.10",
			IsLAN:       false,
			CreatedAt:   now.Add(-15 * time.Minute),
		},
		{
			Source:      models.AccessLogSourcePortal,
			ServiceName: "Portal",
			Host:        "home.example.com",
			Method:      "GET",
			Path:        "/",
			StatusCode:  200,
			BytesSent:   4096,
			LatencyMs:   5,
			ClientIP:    "192.168.1.50",
			IsLAN:       true,
			Username:    "admin",
			CreatedAt:   now.Add(-10 * time.Minute),
		},
		{
			Source:      models.AccessLogSourcePortal,
			ServiceName: "Portal",
			Host:        "home.example.com",
			Method:      "GET",
			Path:        "/admin/dashboard",
			StatusCode:  403,
			BytesSent:   256,
			LatencyMs:   2,
			ClientIP:    "198.51.100.77",
			IsLAN:       false,
			CreatedAt:   now.Add(-5 * time.Minute),
		},
		{
			Source:     models.AccessLogSourceNginx,
			Host:       "old.home.example.com",
			Method:     "GET",
			Path:       "/old",
			StatusCode: 200,
			BytesSent:  128,
			LatencyMs:  4,
			ClientIP:   "192.168.1.60",
			IsLAN:      true,
			CreatedAt:  now.Add(-40 * 24 * time.Hour),
		},
	}

	if err := st.BatchInsertAccessLogs(ctx, entries); err != nil {
		t.Fatalf("BatchInsertAccessLogs failed: %v", err)
	}

	// 1. 分页 & 筛选查询
	since24h := now.Add(-24 * time.Hour)
	list, total, err := st.QueryAccessLogs(ctx, AccessLogQueryFilter{
		Since:    &since24h,
		Page:     1,
		PageSize: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != 4 || len(list) != 2 {
		t.Fatalf("expected total=4 len=2, got total=%d len=%d", total, len(list))
	}

	errLogs, errTotal, err := st.QueryAccessLogs(ctx, AccessLogQueryFilter{
		StatusClass: "error",
		Since:       &since24h,
		Page:        1,
		PageSize:    10,
	})
	if err != nil || errTotal != 2 || len(errLogs) != 2 {
		t.Fatalf("expected 2 error logs, got total=%d len=%d err=%v", errTotal, len(errLogs), err)
	}

	// 2. 分析统计
	analytics, err := st.GetAccessLogAnalytics(ctx, AccessLogAnalyticsFilter{
		Range: "24h",
		Now:   now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if analytics.Summary.TotalRequests != 4 || analytics.Summary.ErrorRequests != 2 || analytics.Summary.UniqueIPs != 3 {
		t.Fatalf("unexpected summary: %+v", analytics.Summary)
	}
	if len(analytics.Timeline) != 24 {
		t.Fatalf("expected 24 hourly buckets, got %d", len(analytics.Timeline))
	}

	// 3. 排行榜分页
	hostRanks, hostTotal, err := st.QueryAccessLogRankings(ctx, AccessLogAnalyticsFilter{Range: "24h", Now: now}, "hosts", 1, 1)
	if err != nil || hostTotal != 2 || len(hostRanks) != 1 {
		t.Fatalf("expected hostTotal=2 len=1, got total=%d len=%d err=%v", hostTotal, len(hostRanks), err)
	}
	errRanks, errRankTotal, err := st.QueryAccessLogRankings(ctx, AccessLogAnalyticsFilter{Range: "24h", Now: now}, "errors", 1, 10)
	if err != nil || errRankTotal != 2 || len(errRanks) != 2 {
		t.Fatalf("expected 2 error rankings, got total=%d len=%d err=%v", errRankTotal, len(errRanks), err)
	}

	// 4. 游标持久化
	if err := st.SaveAccessLogCursor(ctx, "/var/log/nginx/homelab-access.log", 1024, 2048); err != nil {
		t.Fatal(err)
	}
	off, size, err := st.GetAccessLogCursor(ctx, "/var/log/nginx/homelab-access.log")
	if err != nil || off != 1024 || size != 2048 {
		t.Fatalf("unexpected cursor: off=%d size=%d err=%v", off, size, err)
	}

	// 5. 过期清理
	deleted, err := st.CleanupAccessLogs(ctx, 30, 1000)
	if err != nil || deleted != 1 {
		t.Fatalf("expected 1 old log cleaned, got deleted=%d err=%v", deleted, err)
	}
}
