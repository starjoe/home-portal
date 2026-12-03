package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

func TestAccessLogRecorderExtendedFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := config.Load()
	cfg.TrustedProxies = []string{"127.0.0.1"}

	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	rec := NewAccessLogRecorder(st, cfg)
	r := gin.New()
	_ = r.SetTrustedProxies(cfg.TrustedProxies)
	r.Use(rec.Middleware())
	r.GET("/search", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/search?q=1%20union%20select%201&password=secret", nil)
	req.Host = "portal.example.com:8443"
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("X-Forwarded-For", "203.0.113.99")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("X-Forwarded-Port", "8443")
	req.Header.Set("Referer", "https://Google.com/search?q=homelab")
	req.Header.Set("Origin", "https://portal.example.com:8443")
	req.Header.Set("Authorization", "Bearer top-secret-token")
	req.Header.Set("X-Request-ID", "req-portal-1")
	req.Header.Set("User-Agent", "Mozilla/5.0")

	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("unexpected status %d", w.Code)
	}

	// 关闭 recorder 触发立即刷盘
	rec.Close()

	logs, total, err := st.QueryAccessLogs(context.Background(), store.AccessLogQueryFilter{Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(logs) != 1 {
		t.Fatalf("expected 1 logged entry, got total=%d len=%d err=%v", total, len(logs), err)
	}

	got := logs[0]
	if got.ClientIP != "203.0.113.99" || got.RemoteAddr != "127.0.0.1" || got.IPVersion != "IPv4" || got.NetworkScope != "wan" {
		t.Fatalf("unexpected IP metadata: %+v", got)
	}
	if got.Scheme != "https" || got.ServerPort != 8443 || got.AuthType != "bearer" || got.RefererHost != "google.com" || got.RequestID != "req-portal-1" {
		t.Fatalf("unexpected request metadata: %+v", got)
	}
	if got.QueryString != "q=1%20union%20select%201&password=[REDACTED]" {
		t.Fatalf("expected sanitized query string, got %q", got.QueryString)
	}
	if got.RiskLevel != models.RiskLevelHigh || got.SecurityFlags != "sqli" {
		t.Fatalf("expected high/sqli risk, got %s/%s", got.RiskLevel, got.SecurityFlags)
	}
}
