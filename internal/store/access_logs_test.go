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
			Source:        models.AccessLogSourceNginx,
			ServiceID:     1,
			ServiceName:   "NAS",
			Host:          "nas.home.example.com",
			Scheme:        "https",
			ServerPort:    8443,
			Method:        "GET",
			Path:          "/api/files",
			QueryString:   "dir=/photos",
			Protocol:      "HTTP/2.0",
			TLSVersion:    "TLSv1.3",
			StatusCode:    200,
			RequestLength: 420,
			BytesSent:     2048,
			LatencyMs:     15,
			ClientIP:      "203.0.113.10",
			RemoteAddr:    "173.245.48.10",
			IPCountryCode: "JP",
			IsLAN:         false,
			Referer:       "https://search.example.com/q?k=nas",
			RefererHost:   "search.example.com",
			AuthType:      "cookie",
			RequestID:     "req-1001",
			RiskLevel:     models.RiskLevelNone,
			CreatedAt:     now.Add(-20 * time.Minute),
		},
		{
			Source:        models.AccessLogSourceNginx,
			ServiceID:     1,
			ServiceName:   "NAS",
			Host:          "nas.home.example.com",
			Scheme:        "https",
			ServerPort:    8443,
			Method:        "POST",
			Path:          "/.env",
			QueryString:   "id=1%20union%20select%201",
			Protocol:      "HTTP/1.1",
			StatusCode:    502,
			BytesSent:     512,
			LatencyMs:     85,
			ClientIP:      "203.0.113.10",
			IPCountryCode: "JP",
			IsLAN:         false,
			Referer:       "https://scanner.bad.example/run",
			RefererHost:   "scanner.bad.example",
			RiskLevel:     models.RiskLevelHigh,
			SecurityFlags: "sqli,vuln_scan",
			CreatedAt:     now.Add(-15 * time.Minute),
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
			RiskLevel:   models.RiskLevelNone,
			CreatedAt:   now.Add(-10 * time.Minute),
		},
		{
			Source:        models.AccessLogSourcePortal,
			ServiceName:   "Portal",
			Host:          "home.example.com",
			Method:        "GET",
			Path:          "/admin/dashboard",
			StatusCode:    403,
			BytesSent:     256,
			LatencyMs:     2,
			ClientIP:      "198.51.100.77",
			IPCountry:     "United States",
			IPCountryCode: "US",
			IsLAN:         false,
			RiskLevel:     models.RiskLevelMedium,
			SecurityFlags: "admin_probe",
			CreatedAt:     now.Add(-5 * time.Minute),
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

	// 1. 分页 & 多维度安全/Ref/地区筛选查询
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

	riskList, riskTotal, err := st.QueryAccessLogs(ctx, AccessLogQueryFilter{
		RiskLevel:    "high",
		SecurityFlag: "sqli",
		Referer:      "scanner.bad.example",
		Country:      "JP",
		Since:        &since24h,
		Page:         1,
		PageSize:     10,
	})
	if err != nil || riskTotal != 1 || len(riskList) != 1 || riskList[0].RequestID != "" && riskList[0].Path != "/.env" {
		t.Fatalf("expected 1 high-risk filtered log, got total=%d len=%d err=%v", riskTotal, len(riskList), err)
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

	// 2. 分析统计（含安全风险统计与 Ref 计数）
	analytics, err := st.GetAccessLogAnalytics(ctx, AccessLogAnalyticsFilter{
		Range: "24h",
		Now:   now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if analytics.Summary.TotalRequests != 4 || analytics.Summary.ErrorRequests != 2 || analytics.Summary.UniqueIPs != 3 ||
		analytics.Summary.RiskRequests != 2 || analytics.Summary.HighRiskRequests != 1 || analytics.Summary.RefererRequests != 2 {
		t.Fatalf("unexpected summary: %+v", analytics.Summary)
	}
	if len(analytics.Timeline) != 24 || len(analytics.RiskBreakdown) != 4 {
		t.Fatalf("expected 24 hourly buckets and 4 risk buckets, got %d / %d", len(analytics.Timeline), len(analytics.RiskBreakdown))
	}

	// 3. 排行榜分页（含 referers / countries / risks 新维度）
	hostRanks, hostTotal, err := st.QueryAccessLogRankings(ctx, AccessLogAnalyticsFilter{Range: "24h", Now: now}, "hosts", 1, 1)
	if err != nil || hostTotal != 2 || len(hostRanks) != 1 {
		t.Fatalf("expected hostTotal=2 len=1, got total=%d len=%d err=%v", hostTotal, len(hostRanks), err)
	}
	errRanks, errRankTotal, err := st.QueryAccessLogRankings(ctx, AccessLogAnalyticsFilter{Range: "24h", Now: now}, "errors", 1, 10)
	if err != nil || errRankTotal != 2 || len(errRanks) != 2 {
		t.Fatalf("expected 2 error rankings, got total=%d len=%d err=%v", errRankTotal, len(errRanks), err)
	}
	refRanks, refTotal, err := st.QueryAccessLogRankings(ctx, AccessLogAnalyticsFilter{Range: "24h", Now: now}, "referers", 1, 10)
	if err != nil || refTotal != 2 || len(refRanks) != 2 {
		t.Fatalf("expected 2 referer rankings, got total=%d len=%d err=%v", refTotal, len(refRanks), err)
	}
	countryRanks, countryTotal, err := st.QueryAccessLogRankings(ctx, AccessLogAnalyticsFilter{Range: "24h", Now: now}, "countries", 1, 10)
	if err != nil || countryTotal != 3 || len(countryRanks) != 3 {
		t.Fatalf("expected 3 country rankings (JP, US, LAN), got total=%d len=%d err=%v", countryTotal, len(countryRanks), err)
	}
	riskRanks, riskRankTotal, err := st.QueryAccessLogRankings(ctx, AccessLogAnalyticsFilter{Range: "24h", Now: now}, "risks", 1, 10)
	if err != nil || riskRankTotal != 2 || len(riskRanks) != 2 {
		t.Fatalf("expected 2 risk rankings, got total=%d len=%d err=%v", riskRankTotal, len(riskRanks), err)
	}

	// 4. GeoIP 缓存持久化与回填
	geoRec := models.IPGeoCache{
		IP:          "203.0.113.10",
		Country:     "日本",
		CountryCode: "JP",
		Region:      "Tokyo",
		City:        "Tokyo",
		ISP:         "Example ISP",
		ASN:         "AS64500",
		Source:      "ip-api.com",
		LookupOK:    true,
		ExpiresAt:   now.Add(24 * time.Hour),
	}
	if err := st.UpsertIPGeoCache(ctx, geoRec); err != nil {
		t.Fatal(err)
	}
	gotGeo, err := st.GetIPGeoCache(ctx, "203.0.113.10")
	if err != nil || gotGeo == nil || gotGeo.City != "Tokyo" {
		t.Fatalf("unexpected geo cache: %+v err=%v", gotGeo, err)
	}
	if err := st.BackfillAccessLogGeo(ctx, geoRec); err != nil {
		t.Fatal(err)
	}
	backfilled, _, err := st.QueryAccessLogs(ctx, AccessLogQueryFilter{ClientIP: "203.0.113.10", Page: 1, PageSize: 5})
	if err != nil || len(backfilled) == 0 || backfilled[0].IPCountry != "日本" || backfilled[0].IPISP != "Example ISP" {
		t.Fatalf("expected backfilled geo on access_logs, got %+v err=%v", backfilled, err)
	}

	// 5. 游标持久化
	if err := st.SaveAccessLogCursor(ctx, "/var/log/nginx/homelab-access.log", 1024, 2048); err != nil {
		t.Fatal(err)
	}
	off, size, err := st.GetAccessLogCursor(ctx, "/var/log/nginx/homelab-access.log")
	if err != nil || off != 1024 || size != 2048 {
		t.Fatalf("unexpected cursor: off=%d size=%d err=%v", off, size, err)
	}

	// 6. 过期清理
	deleted, err := st.CleanupAccessLogs(ctx, 30, 1000)
	if err != nil || deleted != 1 {
		t.Fatalf("expected 1 old log cleaned, got deleted=%d err=%v", deleted, err)
	}
}
