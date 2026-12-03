package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/store"
)

// AccessLogHandler 提供访问日志检索、多维度分析与清理接口
type AccessLogHandler struct {
	store    *store.Store
	ingestor *nginx.AccessLogIngestor
}

func NewAccessLogHandler(st *store.Store, ingestor *nginx.AccessLogIngestor) *AccessLogHandler {
	return &AccessLogHandler{store: st, ingestor: ingestor}
}

func resolveRangeSince(rangeParam string) (string, *time.Time) {
	now := time.Now().UTC()
	switch strings.ToLower(strings.TrimSpace(rangeParam)) {
	case "1h":
		t := now.Add(-1 * time.Hour)
		return "1h", &t
	case "24h":
		t := now.Add(-24 * time.Hour)
		return "24h", &t
	case "7d":
		t := now.Add(-7 * 24 * time.Hour)
		return "7d", &t
	case "30d":
		t := now.Add(-30 * 24 * time.Hour)
		return "30d", &t
	default:
		return "all", nil
	}
}

func (h *AccessLogHandler) List(c *gin.Context) {
	ctx := c.Request.Context()
	if h.ingestor != nil {
		_, _ = h.ingestor.IngestIfStale(ctx, 3*time.Second)
	}

	page, _ := strconv.Atoi(c.Query("page"))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	_, since := resolveRangeSince(c.Query("range"))

	refererFilter := strings.TrimSpace(c.Query("referer"))
	if refererFilter == "" {
		refererFilter = strings.TrimSpace(c.Query("reff"))
	}

	filter := store.AccessLogQueryFilter{
		Source:       c.Query("source"),
		StatusClass:  c.Query("status_class"),
		Method:       c.Query("method"),
		Network:      c.Query("network"),
		Host:         c.Query("host"),
		ClientIP:     c.Query("client_ip"),
		RiskLevel:    c.Query("risk_level"),
		Referer:      refererFilter,
		Country:      c.Query("country"),
		SecurityFlag: c.Query("security_flag"),
		Keyword:      c.Query("keyword"),
		Since:        since,
		Page:         page,
		PageSize:     pageSize,
	}

	logs, total, err := h.store.QueryAccessLogs(ctx, filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	hosts, _ := h.store.ListRecentAccessHosts(ctx, since, 50)
	if hosts == nil {
		hosts = []string{}
	}

	c.JSON(http.StatusOK, gin.H{
		"logs":      logs,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
		"hosts":     hosts,
	})
}

func (h *AccessLogHandler) Analytics(c *gin.Context) {
	ctx := c.Request.Context()
	if h.ingestor != nil {
		_, _ = h.ingestor.IngestIfStale(ctx, 3*time.Second)
	}

	rangeParam := strings.TrimSpace(c.Query("range"))
	if rangeParam == "" {
		rangeParam = "24h"
	}

	res, err := h.store.GetAccessLogAnalytics(ctx, store.AccessLogAnalyticsFilter{
		Source:  c.Query("source"),
		Network: c.Query("network"),
		Range:   rangeParam,
		Now:     time.Now().UTC(),
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	nginxActive := false
	if h.ingestor != nil {
		nginxActive = h.ingestor.LogFileExists()
	}

	c.JSON(http.StatusOK, gin.H{
		"range":            res.Range,
		"summary":          res.Summary,
		"status_breakdown": res.StatusBreakdown,
		"risk_breakdown":   res.RiskBreakdown,
		"method_breakdown": res.MethodBreakdown,
		"timeline":         res.Timeline,
		"nginx_log_active": nginxActive,
	})
}

func (h *AccessLogHandler) Rankings(c *gin.Context) {
	ctx := c.Request.Context()
	if h.ingestor != nil {
		_, _ = h.ingestor.IngestIfStale(ctx, 3*time.Second)
	}

	dimension := strings.TrimSpace(c.Query("dimension"))
	if dimension == "" {
		dimension = "hosts"
	}
	rangeParam := strings.TrimSpace(c.Query("range"))
	if rangeParam == "" {
		rangeParam = "24h"
	}
	page, _ := strconv.Atoi(c.Query("page"))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}

	items, total, err := h.store.QueryAccessLogRankings(ctx, store.AccessLogAnalyticsFilter{
		Source:  c.Query("source"),
		Network: c.Query("network"),
		Range:   rangeParam,
		Now:     time.Now().UTC(),
	}, dimension, page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"dimension": dimension,
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func (h *AccessLogHandler) Clear(c *gin.Context) {
	olderThanDays, _ := strconv.Atoi(c.Query("older_than_days"))
	deleted, err := h.store.ClearAccessLogs(c.Request.Context(), olderThanDays)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if u := middleware.CurrentUser(c); u != nil {
		h.store.RecordAudit(
			c.Request.Context(),
			u.ID,
			u.Username,
			"access_logs.clear",
			"access_logs",
			strconv.Itoa(olderThanDays),
			middleware.RealClientIP(c),
			models.AuditSuccess,
			map[string]any{"older_than_days": olderThanDays, "deleted": deleted},
		)
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "deleted": deleted})
}
