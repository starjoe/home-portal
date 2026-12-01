package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"homelab-portal/internal/models"
)

// AccessLogQueryFilter 访问日志分页检索条件
type AccessLogQueryFilter struct {
	Source      string
	StatusClass string // 2xx, 3xx, 4xx, 5xx, error
	Method      string
	Network     string // lan, wan
	Host        string
	ClientIP    string
	Keyword     string
	Since       *time.Time
	Page        int
	PageSize    int
}

// AccessLogAnalyticsFilter 日志分析统计条件
type AccessLogAnalyticsFilter struct {
	Source  string
	Network string
	Range   string // 1h, 24h, 7d, 30d
	Since   time.Time
	Now     time.Time
}

// AccessLogSummary 汇总指标
type AccessLogSummary struct {
	TotalRequests  int     `json:"total_requests"`
	UniqueIPs      int     `json:"unique_ips"`
	ErrorRequests  int     `json:"error_requests"`
	ErrorRate      float64 `json:"error_rate"`
	TotalBytes     int64   `json:"total_bytes"`
	AvgLatencyMs   float64 `json:"avg_latency_ms"`
	LANRequests    int     `json:"lan_requests"`
	WANRequests    int     `json:"wan_requests"`
	NginxRequests  int     `json:"nginx_requests"`
	PortalRequests int     `json:"portal_requests"`
}

// StatusBucket 状态码分类计数
type StatusBucket struct {
	Class string `json:"class"`
	Count int    `json:"count"`
}

// MethodBucket 请求方法计数
type MethodBucket struct {
	Method string `json:"method"`
	Count  int    `json:"count"`
}

// TimelinePoint 时间趋势柱状/折线数据点
type TimelinePoint struct {
	Bucket     string `json:"bucket"`
	Total      int    `json:"total"`
	OKCount    int    `json:"ok_count"`
	ErrorCount int    `json:"error_count"`
	BytesSent  int64  `json:"bytes_sent"`
}

// AccessLogAnalytics 聚合分析响应
type AccessLogAnalytics struct {
	Range           string           `json:"range"`
	Summary         AccessLogSummary `json:"summary"`
	StatusBreakdown []StatusBucket   `json:"status_breakdown"`
	MethodBreakdown []MethodBucket   `json:"method_breakdown"`
	Timeline        []TimelinePoint  `json:"timeline"`
}

// RankingItem 排行榜单条记录
type RankingItem struct {
	Key          string  `json:"key"`
	SubLabel     string  `json:"sub_label"`
	Requests     int     `json:"requests"`
	UniqueIPs    int     `json:"unique_ips"`
	ErrorCount   int     `json:"error_count"`
	ErrorRate    float64 `json:"error_rate"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
	TotalBytes   int64   `json:"total_bytes"`
	IsLAN        bool    `json:"is_lan"`
	LastSeen     string  `json:"last_seen"`
}

// BatchInsertAccessLogs 事务批量写入访问日志
func (s *Store) BatchInsertAccessLogs(ctx context.Context, entries []models.AccessLog) error {
	if len(entries) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
INSERT INTO access_logs (
	source, service_id, service_name, host, method, path, status_code,
	bytes_sent, latency_ms, client_ip, is_lan, username, referer, user_agent, upstream_addr, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().UTC()
	for i := range entries {
		e := entries[i]
		ts := e.CreatedAt.UTC()
		if ts.IsZero() {
			ts = now
		}
		src := strings.TrimSpace(e.Source)
		if src == "" {
			src = models.AccessLogSourcePortal
		}
		method := strings.ToUpper(strings.TrimSpace(e.Method))
		if method == "" {
			method = "GET"
		}
		pathVal := strings.TrimSpace(e.Path)
		if pathVal == "" {
			pathVal = "/"
		}
		if _, err := stmt.ExecContext(ctx,
			src, e.ServiceID, e.ServiceName, strings.ToLower(strings.TrimSpace(e.Host)),
			method, pathVal, e.StatusCode, e.BytesSent, e.LatencyMs,
			strings.TrimSpace(e.ClientIP), boolToInt(e.IsLAN), strings.TrimSpace(e.Username),
			e.Referer, e.UserAgent, e.UpstreamAddr, ts,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func buildAccessLogWhere(source, statusClass, method, network, host, clientIP, keyword string, since *time.Time) (string, []any) {
	var where []string
	var args []any

	if v := strings.TrimSpace(source); v != "" {
		where = append(where, "source = ?")
		args = append(args, v)
	}
	switch strings.ToLower(strings.TrimSpace(statusClass)) {
	case "2xx":
		where = append(where, "status_code >= 200 AND status_code < 300")
	case "3xx":
		where = append(where, "status_code >= 300 AND status_code < 400")
	case "4xx":
		where = append(where, "status_code >= 400 AND status_code < 500")
	case "5xx":
		where = append(where, "status_code >= 500")
	case "error":
		where = append(where, "status_code >= 400")
	}
	if v := strings.ToUpper(strings.TrimSpace(method)); v != "" {
		where = append(where, "method = ?")
		args = append(args, v)
	}
	switch strings.ToLower(strings.TrimSpace(network)) {
	case "lan":
		where = append(where, "is_lan = 1")
	case "wan":
		where = append(where, "is_lan = 0")
	}
	if v := strings.ToLower(strings.TrimSpace(host)); v != "" {
		where = append(where, "host = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(clientIP); v != "" {
		where = append(where, "client_ip = ?")
		args = append(args, v)
	}
	if since != nil && !since.IsZero() {
		where = append(where, "created_at >= ?")
		args = append(args, since.UTC())
	}
	if kw := strings.TrimSpace(keyword); kw != "" {
		like := "%" + kw + "%"
		where = append(where, "(host LIKE ? OR service_name LIKE ? OR path LIKE ? OR client_ip LIKE ? OR username LIKE ? OR user_agent LIKE ?)")
		args = append(args, like, like, like, like, like, like)
	}

	if len(where) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(where, " AND "), args
}

// QueryAccessLogs 分页查询访问日志
func (s *Store) QueryAccessLogs(ctx context.Context, f AccessLogQueryFilter) ([]models.AccessLog, int, error) {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.PageSize <= 0 || f.PageSize > 200 {
		f.PageSize = 20
	}

	whereClause, args := buildAccessLogWhere(f.Source, f.StatusClass, f.Method, f.Network, f.Host, f.ClientIP, f.Keyword, f.Since)

	var total int
	countSQL := "SELECT COUNT(1) FROM access_logs" + whereClause
	if err := s.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	querySQL := `
SELECT id, source, service_id, service_name, host, method, path, status_code,
       bytes_sent, latency_ms, client_ip, is_lan, username, referer, user_agent, upstream_addr, created_at
FROM access_logs` + whereClause + ` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), f.PageSize, offset)

	rows, err := s.db.QueryContext(ctx, querySQL, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]models.AccessLog, 0, f.PageSize)
	for rows.Next() {
		var item models.AccessLog
		var isLANInt int
		if err := rows.Scan(
			&item.ID, &item.Source, &item.ServiceID, &item.ServiceName, &item.Host,
			&item.Method, &item.Path, &item.StatusCode, &item.BytesSent, &item.LatencyMs,
			&item.ClientIP, &isLANInt, &item.Username, &item.Referer, &item.UserAgent,
			&item.UpstreamAddr, &item.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		item.IsLAN = isLANInt == 1
		list = append(list, item)
	}
	return list, total, rows.Err()
}

// ListRecentAccessHosts 列出近期访问日志中出现过的域名列表
func (s *Store) ListRecentAccessHosts(ctx context.Context, since *time.Time, limit int) ([]string, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var where []string
	var args []any
	where = append(where, "host != ''")
	if since != nil && !since.IsZero() {
		where = append(where, "created_at >= ?")
		args = append(args, since.UTC())
	}
	sqlStr := "SELECT host FROM access_logs WHERE " + strings.Join(where, " AND ") + " GROUP BY host ORDER BY COUNT(1) DESC, host ASC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var hosts []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		hosts = append(hosts, h)
	}
	return hosts, rows.Err()
}

// GetAccessLogAnalytics 聚合统计访问量、异常率、来源分布与时间趋势
func (s *Store) GetAccessLogAnalytics(ctx context.Context, f AccessLogAnalyticsFilter) (*AccessLogAnalytics, error) {
	now := f.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	rangeKey, since, step, bucketCount := resolveAnalyticsRange(f.Range, f.Since, now)
	whereClause, args := buildAccessLogWhere(f.Source, "", "", f.Network, "", "", "", &since)

	var summary AccessLogSummary
	var c2xx, c3xx, c4xx, c5xx int
	sumSQL := `
SELECT
	COUNT(1),
	COUNT(DISTINCT NULLIF(client_ip, '')),
	COALESCE(SUM(CASE WHEN status_code >= 400 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(bytes_sent), 0),
	COALESCE(AVG(latency_ms), 0),
	COALESCE(SUM(CASE WHEN is_lan = 1 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN is_lan = 0 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN source = 'nginx' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN source = 'portal' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status_code >= 200 AND status_code < 300 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status_code >= 300 AND status_code < 400 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status_code >= 400 AND status_code < 500 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status_code >= 500 THEN 1 ELSE 0 END), 0)
FROM access_logs` + whereClause

	if err := s.db.QueryRowContext(ctx, sumSQL, args...).Scan(
		&summary.TotalRequests,
		&summary.UniqueIPs,
		&summary.ErrorRequests,
		&summary.TotalBytes,
		&summary.AvgLatencyMs,
		&summary.LANRequests,
		&summary.WANRequests,
		&summary.NginxRequests,
		&summary.PortalRequests,
		&c2xx, &c3xx, &c4xx, &c5xx,
	); err != nil {
		return nil, err
	}
	if summary.TotalRequests > 0 {
		summary.ErrorRate = math.Round((float64(summary.ErrorRequests)*10000)/float64(summary.TotalRequests)) / 100
		summary.AvgLatencyMs = math.Round(summary.AvgLatencyMs*10) / 10
	}

	statusBreakdown := []StatusBucket{
		{Class: "2xx", Count: c2xx},
		{Class: "3xx", Count: c3xx},
		{Class: "4xx", Count: c4xx},
		{Class: "5xx", Count: c5xx},
	}

	methodSQL := "SELECT method, COUNT(1) AS cnt FROM access_logs" + whereClause + " GROUP BY method ORDER BY cnt DESC LIMIT 8"
	mRows, err := s.db.QueryContext(ctx, methodSQL, args...)
	if err != nil {
		return nil, err
	}
	defer mRows.Close()
	methodBreakdown := make([]MethodBucket, 0, 8)
	for mRows.Next() {
		var mb MethodBucket
		if err := mRows.Scan(&mb.Method, &mb.Count); err != nil {
			return nil, err
		}
		methodBreakdown = append(methodBreakdown, mb)
	}
	if err := mRows.Err(); err != nil {
		return nil, err
	}

	timeline, err := s.buildTimeline(ctx, whereClause, args, now, step, bucketCount)
	if err != nil {
		return nil, err
	}

	return &AccessLogAnalytics{
		Range:           rangeKey,
		Summary:         summary,
		StatusBreakdown: statusBreakdown,
		MethodBreakdown: methodBreakdown,
		Timeline:        timeline,
	}, nil
}

func resolveAnalyticsRange(rangeStr string, customSince, now time.Time) (string, time.Time, time.Duration, int) {
	switch strings.ToLower(strings.TrimSpace(rangeStr)) {
	case "1h":
		since := now.Add(-1 * time.Hour)
		if !customSince.IsZero() {
			since = customSince.UTC()
		}
		return "1h", since, 5 * time.Minute, 12
	case "7d":
		since := now.Add(-7 * 24 * time.Hour)
		if !customSince.IsZero() {
			since = customSince.UTC()
		}
		return "7d", since, 24 * time.Hour, 7
	case "30d":
		since := now.Add(-30 * 24 * time.Hour)
		if !customSince.IsZero() {
			since = customSince.UTC()
		}
		return "30d", since, 24 * time.Hour, 30
	default:
		since := now.Add(-24 * time.Hour)
		if !customSince.IsZero() {
			since = customSince.UTC()
		}
		return "24h", since, 1 * time.Hour, 24
	}
}

func (s *Store) buildTimeline(ctx context.Context, whereClause string, args []any, now time.Time, step time.Duration, bucketCount int) ([]TimelinePoint, error) {
	endAligned := now.UTC().Truncate(step)
	startAligned := endAligned.Add(-time.Duration(bucketCount-1) * step)
	points := make([]TimelinePoint, bucketCount)
	for i := 0; i < bucketCount; i++ {
		ts := startAligned.Add(time.Duration(i) * step)
		points[i] = TimelinePoint{Bucket: ts.Format(time.RFC3339)}
	}

	rows, err := s.db.QueryContext(ctx, "SELECT created_at, status_code, bytes_sent FROM access_logs"+whereClause, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var ts time.Time
		var status int
		var bytesSent int64
		if err := rows.Scan(&ts, &status, &bytesSent); err != nil {
			return nil, err
		}
		aligned := ts.UTC().Truncate(step)
		idx := int(aligned.Sub(startAligned) / step)
		if idx < 0 || idx >= bucketCount {
			continue
		}
		points[idx].Total++
		points[idx].BytesSent += bytesSent
		if status >= 400 {
			points[idx].ErrorCount++
		} else {
			points[idx].OKCount++
		}
	}
	return points, rows.Err()
}

// QueryAccessLogRankings 按指定维度（hosts / paths / ips / errors）分页聚合排行
func (s *Store) QueryAccessLogRankings(ctx context.Context, f AccessLogAnalyticsFilter, dimension string, page, pageSize int) ([]RankingItem, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 10
	}
	now := f.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, since, _, _ := resolveAnalyticsRange(f.Range, f.Since, now)

	dim := strings.ToLower(strings.TrimSpace(dimension))
	if dim == "" {
		dim = "hosts"
	}

	var statusFilter string
	if dim == "errors" {
		statusFilter = "error"
	}
	whereClause, args := buildAccessLogWhere(f.Source, statusFilter, "", f.Network, "", "", "", &since)

	var countExpr, selectExpr, groupExpr string
	switch dim {
	case "paths":
		countExpr = "COUNT(DISTINCT path)"
		selectExpr = "path AS k, COALESCE(MAX(NULLIF(host, '')), '') AS sub_label, 0 AS is_lan"
		groupExpr = "path"
	case "ips":
		countExpr = "COUNT(DISTINCT client_ip)"
		selectExpr = "COALESCE(NULLIF(client_ip, ''), '-') AS k, COALESCE(MAX(NULLIF(username, '')), '') AS sub_label, MAX(is_lan) AS is_lan"
		groupExpr = "COALESCE(NULLIF(client_ip, ''), '-')"
	case "errors":
		countExpr = "COUNT(DISTINCT (COALESCE(host, '') || '|' || path))"
		selectExpr = "path AS k, COALESCE(NULLIF(host, ''), '(direct)') AS sub_label, 0 AS is_lan"
		groupExpr = "COALESCE(NULLIF(host, ''), '(direct)'), path"
	default: // hosts
		countExpr = "COUNT(DISTINCT COALESCE(NULLIF(host, ''), '(direct)'))"
		selectExpr = "COALESCE(NULLIF(host, ''), '(direct)') AS k, COALESCE(MAX(NULLIF(service_name, '')), '') AS sub_label, 0 AS is_lan"
		groupExpr = "COALESCE(NULLIF(host, ''), '(direct)')"
	}

	var total int
	countSQL := fmt.Sprintf("SELECT %s FROM access_logs%s", countExpr, whereClause)
	if err := s.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	querySQL := fmt.Sprintf(`
SELECT
	%s,
	COUNT(1) AS reqs,
	COUNT(DISTINCT NULLIF(client_ip, '')) AS uniq_ips,
	COALESCE(SUM(CASE WHEN status_code >= 400 THEN 1 ELSE 0 END), 0) AS err_cnt,
	COALESCE(AVG(latency_ms), 0) AS avg_lat,
	COALESCE(SUM(bytes_sent), 0) AS sum_bytes,
	COALESCE(MAX(created_at), '') AS last_seen
FROM access_logs%s
GROUP BY %s
ORDER BY reqs DESC, last_seen DESC
LIMIT ? OFFSET ?`, selectExpr, whereClause, groupExpr)

	queryArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := s.db.QueryContext(ctx, querySQL, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := make([]RankingItem, 0, pageSize)
	for rows.Next() {
		var item RankingItem
		var isLANInt int
		var lastSeenRaw string
		if err := rows.Scan(
			&item.Key,
			&item.SubLabel,
			&isLANInt,
			&item.Requests,
			&item.UniqueIPs,
			&item.ErrorCount,
			&item.AvgLatencyMs,
			&item.TotalBytes,
			&lastSeenRaw,
		); err != nil {
			return nil, 0, err
		}
		item.IsLAN = isLANInt == 1
		item.AvgLatencyMs = math.Round(item.AvgLatencyMs*10) / 10
		if item.Requests > 0 {
			item.ErrorRate = math.Round((float64(item.ErrorCount)*10000)/float64(item.Requests)) / 100
		}
		item.LastSeen = normalizeTimestampString(lastSeenRaw)
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func normalizeTimestampString(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999 -0700 MST",
		"2006-01-02 15:04:05 -0700 MST",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return trimmed
}

// CleanupAccessLogs 清理过期或超出上限的历史访问日志
func (s *Store) CleanupAccessLogs(ctx context.Context, retentionDays int, maxRows int) (int64, error) {
	var totalDeleted int64
	if retentionDays > 0 {
		cutoff := time.Now().UTC().Add(-time.Duration(retentionDays) * 24 * time.Hour)
		res, err := s.db.ExecContext(ctx, "DELETE FROM access_logs WHERE created_at < ?", cutoff)
		if err != nil {
			return totalDeleted, err
		}
		n, _ := res.RowsAffected()
		totalDeleted += n
	}
	if maxRows > 0 {
		var count int
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(1) FROM access_logs").Scan(&count); err != nil {
			return totalDeleted, err
		}
		if count > maxRows {
			excess := count - maxRows
			res, err := s.db.ExecContext(ctx, `
DELETE FROM access_logs WHERE id IN (
	SELECT id FROM access_logs ORDER BY created_at ASC, id ASC LIMIT ?
)`, excess)
			if err != nil {
				return totalDeleted, err
			}
			n, _ := res.RowsAffected()
			totalDeleted += n
		}
	}
	return totalDeleted, nil
}

// ClearAccessLogs 按条件清空访问日志（olderThanDays <= 0 表示全部清空）
func (s *Store) ClearAccessLogs(ctx context.Context, olderThanDays int) (int64, error) {
	if olderThanDays <= 0 {
		res, err := s.db.ExecContext(ctx, "DELETE FROM access_logs")
		if err != nil {
			return 0, err
		}
		n, _ := res.RowsAffected()
		return n, nil
	}
	cutoff := time.Now().UTC().Add(-time.Duration(olderThanDays) * 24 * time.Hour)
	res, err := s.db.ExecContext(ctx, "DELETE FROM access_logs WHERE created_at < ?", cutoff)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// GetAccessLogCursor 读取指定日志文件上次采集偏移量
func (s *Store) GetAccessLogCursor(ctx context.Context, filePath string) (int64, int64, error) {
	var offset, fileSize int64
	err := s.db.QueryRowContext(ctx, "SELECT offset, file_size FROM access_log_cursors WHERE file_path = ?", filePath).Scan(&offset, &fileSize)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, err
	}
	return offset, fileSize, nil
}

// SaveAccessLogCursor 持久化日志文件采集偏移量
func (s *Store) SaveAccessLogCursor(ctx context.Context, filePath string, offset, fileSize int64) error {
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `
INSERT INTO access_log_cursors (file_path, offset, file_size, updated_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(file_path) DO UPDATE SET
	offset = excluded.offset,
	file_size = excluded.file_size,
	updated_at = excluded.updated_at`,
		filePath, offset, fileSize, now,
	)
	return err
}
