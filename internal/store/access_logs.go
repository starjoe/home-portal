package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"homelab-portal/internal/ipinfo"
	"homelab-portal/internal/models"
)

// AccessLogQueryFilter 访问日志分页检索条件
type AccessLogQueryFilter struct {
	Source       string
	StatusClass  string // 2xx, 3xx, 4xx, 5xx, error
	Method       string
	Network      string // lan, wan
	Host         string
	ClientIP     string
	RiskLevel    string // any, high, medium, low, none
	Referer      string
	Country      string
	SecurityFlag string
	Keyword      string
	Since        *time.Time
	Page         int
	PageSize     int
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
	TotalRequests    int     `json:"total_requests"`
	UniqueIPs        int     `json:"unique_ips"`
	ErrorRequests    int     `json:"error_requests"`
	ErrorRate        float64 `json:"error_rate"`
	TotalBytes       int64   `json:"total_bytes"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
	LANRequests      int     `json:"lan_requests"`
	WANRequests      int     `json:"wan_requests"`
	NginxRequests    int     `json:"nginx_requests"`
	PortalRequests   int     `json:"portal_requests"`
	RiskRequests     int     `json:"risk_requests"`
	HighRiskRequests int     `json:"high_risk_requests"`
	RefererRequests  int     `json:"referer_requests"`
}

// StatusBucket 状态码分类计数
type StatusBucket struct {
	Class string `json:"class"`
	Count int    `json:"count"`
}

// RiskBucket 安全风险等级分布计数
type RiskBucket struct {
	Level string `json:"level"`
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
	RiskBreakdown   []RiskBucket     `json:"risk_breakdown"`
	MethodBreakdown []MethodBucket   `json:"method_breakdown"`
	Timeline        []TimelinePoint  `json:"timeline"`
}

// RankingItem 排行榜单条记录
type RankingItem struct {
	Key          string  `json:"key"`
	SubLabel     string  `json:"sub_label"`
	Country      string  `json:"country"`
	CountryCode  string  `json:"country_code"`
	Location     string  `json:"location"`
	ISP          string  `json:"isp"`
	ASN          string  `json:"asn"`
	RiskCount    int     `json:"risk_count"`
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
	source, service_id, service_name, host, scheme, server_port, method, path, query_string,
	protocol, tls_version, status_code, request_length, bytes_sent, latency_ms, upstream_status,
	upstream_latency_ms, client_ip, remote_addr, xff, ip_version, network_scope, ip_country,
	ip_country_code, ip_region, ip_city, ip_isp, ip_asn, is_lan, username, auth_type,
	referer, referer_host, origin, user_agent, content_type, request_id, upstream_addr,
	risk_level, security_flags, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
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
		clientIP := strings.TrimSpace(e.ClientIP)
		ipVersion := strings.TrimSpace(e.IPVersion)
		networkScope := strings.TrimSpace(e.NetworkScope)
		if (ipVersion == "" || networkScope == "") && clientIP != "" {
			v, scope := ipinfo.ClassifyIP(clientIP, e.IsLAN)
			if ipVersion == "" {
				ipVersion = v
			}
			if networkScope == "" {
				networkScope = scope
			}
		}
		refererHost := strings.TrimSpace(e.RefererHost)
		if refererHost == "" && strings.TrimSpace(e.Referer) != "" {
			refererHost = ipinfo.ExtractRefererHost(e.Referer)
		}
		authType := strings.TrimSpace(e.AuthType)
		if authType == "" {
			authType = "none"
		}
		riskLevel := strings.ToLower(strings.TrimSpace(e.RiskLevel))
		if riskLevel == "" {
			riskLevel = models.RiskLevelNone
		}
		if _, err := stmt.ExecContext(ctx,
			src, e.ServiceID, e.ServiceName, strings.ToLower(strings.TrimSpace(e.Host)),
			strings.ToLower(strings.TrimSpace(e.Scheme)), e.ServerPort, method, pathVal, strings.TrimSpace(e.QueryString),
			strings.TrimSpace(e.Protocol), strings.TrimSpace(e.TLSVersion), e.StatusCode, e.RequestLength, e.BytesSent, e.LatencyMs, strings.TrimSpace(e.UpstreamStatus),
			e.UpstreamLatencyMs, clientIP, strings.TrimSpace(e.RemoteAddr), strings.TrimSpace(e.XFF), ipVersion, networkScope, strings.TrimSpace(e.IPCountry),
			ipinfo.NormalizeCountryCode(e.IPCountryCode), strings.TrimSpace(e.IPRegion), strings.TrimSpace(e.IPCity), strings.TrimSpace(e.IPISP), strings.TrimSpace(e.IPASN), boolToInt(e.IsLAN), strings.TrimSpace(e.Username), authType,
			e.Referer, refererHost, strings.TrimSpace(e.Origin), e.UserAgent, strings.TrimSpace(e.ContentType), strings.TrimSpace(e.RequestID), e.UpstreamAddr,
			riskLevel, strings.TrimSpace(e.SecurityFlags), ts,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func buildAccessLogWhere(f AccessLogQueryFilter) (string, []any) {
	var where []string
	var args []any

	if v := strings.TrimSpace(f.Source); v != "" {
		where = append(where, "source = ?")
		args = append(args, v)
	}
	switch strings.ToLower(strings.TrimSpace(f.StatusClass)) {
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
	if v := strings.ToUpper(strings.TrimSpace(f.Method)); v != "" {
		where = append(where, "method = ?")
		args = append(args, v)
	}
	switch strings.ToLower(strings.TrimSpace(f.Network)) {
	case "lan":
		where = append(where, "is_lan = 1")
	case "wan":
		where = append(where, "is_lan = 0")
	}
	if v := strings.ToLower(strings.TrimSpace(f.Host)); v != "" {
		where = append(where, "host = ?")
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.ClientIP); v != "" {
		where = append(where, "client_ip = ?")
		args = append(args, v)
	}
	switch strings.ToLower(strings.TrimSpace(f.RiskLevel)) {
	case "any", "risk":
		where = append(where, "risk_level != '' AND risk_level != 'none'")
	case models.RiskLevelHigh, models.RiskLevelMedium, models.RiskLevelLow, models.RiskLevelNone:
		where = append(where, "risk_level = ?")
		args = append(args, strings.ToLower(strings.TrimSpace(f.RiskLevel)))
	}
	if v := strings.TrimSpace(f.Referer); v != "" {
		like := "%" + v + "%"
		where = append(where, "(referer_host = ? OR referer LIKE ?)")
		args = append(args, strings.ToLower(v), like)
	}
	if v := strings.TrimSpace(f.Country); v != "" {
		switch strings.ToLower(v) {
		case "lan":
			where = append(where, "is_lan = 1")
		case "unknown":
			where = append(where, "is_lan = 0 AND ip_country_code = '' AND ip_country = ''")
		default:
			like := "%" + v + "%"
			where = append(where, "(UPPER(ip_country_code) = UPPER(?) OR ip_country LIKE ?)")
			args = append(args, v, like)
		}
	}
	if v := strings.ToLower(strings.TrimSpace(f.SecurityFlag)); v != "" {
		where = append(where, "(',' || LOWER(security_flags) || ',') LIKE ?")
		args = append(args, "%,"+v+",%")
	}
	if f.Since != nil && !f.Since.IsZero() {
		where = append(where, "created_at >= ?")
		args = append(args, f.Since.UTC())
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		where = append(where, `(
			host LIKE ? OR service_name LIKE ? OR path LIKE ? OR query_string LIKE ? OR
			client_ip LIKE ? OR remote_addr LIKE ? OR ip_country LIKE ? OR ip_city LIKE ? OR
			ip_isp LIKE ? OR ip_asn LIKE ? OR username LIKE ? OR referer LIKE ? OR
			referer_host LIKE ? OR user_agent LIKE ? OR security_flags LIKE ? OR request_id LIKE ?
		)`)
		for i := 0; i < 16; i++ {
			args = append(args, like)
		}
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

	whereClause, args := buildAccessLogWhere(f)

	var total int
	countSQL := "SELECT COUNT(1) FROM access_logs" + whereClause
	if err := s.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	querySQL := `
SELECT id, source, service_id, service_name, host, scheme, server_port, method, path, query_string,
       protocol, tls_version, status_code, request_length, bytes_sent, latency_ms, upstream_status,
       upstream_latency_ms, client_ip, remote_addr, xff, ip_version, network_scope, ip_country,
       ip_country_code, ip_region, ip_city, ip_isp, ip_asn, is_lan, username, auth_type,
       referer, referer_host, origin, user_agent, content_type, request_id, upstream_addr,
       risk_level, security_flags, created_at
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
			&item.Scheme, &item.ServerPort, &item.Method, &item.Path, &item.QueryString,
			&item.Protocol, &item.TLSVersion, &item.StatusCode, &item.RequestLength, &item.BytesSent, &item.LatencyMs, &item.UpstreamStatus,
			&item.UpstreamLatencyMs, &item.ClientIP, &item.RemoteAddr, &item.XFF, &item.IPVersion, &item.NetworkScope, &item.IPCountry,
			&item.IPCountryCode, &item.IPRegion, &item.IPCity, &item.IPISP, &item.IPASN, &isLANInt, &item.Username, &item.AuthType,
			&item.Referer, &item.RefererHost, &item.Origin, &item.UserAgent, &item.ContentType, &item.RequestID, &item.UpstreamAddr,
			&item.RiskLevel, &item.SecurityFlags, &item.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		item.IsLAN = isLANInt == 1
		list = append(list, item)
	}
	return list, total, rows.Err()
}

// GetIPGeoCache 查询持久化 IP 归属地缓存
func (s *Store) GetIPGeoCache(ctx context.Context, ip string) (*models.IPGeoCache, error) {
	var rec models.IPGeoCache
	var lookupOKInt int
	err := s.db.QueryRowContext(ctx, `
SELECT ip, country, country_code, region, city, isp, org, asn, timezone, source, lookup_ok, updated_at, expires_at
FROM ip_geo_cache WHERE ip = ?`, strings.TrimSpace(ip)).Scan(
		&rec.IP, &rec.Country, &rec.CountryCode, &rec.Region, &rec.City,
		&rec.ISP, &rec.Org, &rec.ASN, &rec.Timezone, &rec.Source,
		&lookupOKInt, &rec.UpdatedAt, &rec.ExpiresAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rec.LookupOK = lookupOKInt == 1
	return &rec, nil
}

// UpsertIPGeoCache 保存或更新公网 IP 归属地缓存
func (s *Store) UpsertIPGeoCache(ctx context.Context, rec models.IPGeoCache) error {
	now := time.Now().UTC()
	if rec.UpdatedAt.IsZero() {
		rec.UpdatedAt = now
	}
	if rec.ExpiresAt.IsZero() {
		rec.ExpiresAt = now.Add(24 * time.Hour)
	}
	_, err := s.db.ExecContext(ctx, `
INSERT INTO ip_geo_cache (
	ip, country, country_code, region, city, isp, org, asn, timezone, source, lookup_ok, updated_at, expires_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(ip) DO UPDATE SET
	country = excluded.country,
	country_code = excluded.country_code,
	region = excluded.region,
	city = excluded.city,
	isp = excluded.isp,
	org = excluded.org,
	asn = excluded.asn,
	timezone = excluded.timezone,
	source = excluded.source,
	lookup_ok = excluded.lookup_ok,
	updated_at = excluded.updated_at,
	expires_at = excluded.expires_at`,
		strings.TrimSpace(rec.IP), rec.Country, ipinfo.NormalizeCountryCode(rec.CountryCode),
		rec.Region, rec.City, rec.ISP, rec.Org, rec.ASN, rec.Timezone, rec.Source,
		boolToInt(rec.LookupOK), rec.UpdatedAt.UTC(), rec.ExpiresAt.UTC(),
	)
	return err
}

// BackfillAccessLogGeo 按 IP 异步回填已入库访问日志中缺失的归属地与网络情报字段
func (s *Store) BackfillAccessLogGeo(ctx context.Context, rec models.IPGeoCache) error {
	if !rec.LookupOK || strings.TrimSpace(rec.IP) == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
UPDATE access_logs
SET
	ip_country = COALESCE(NULLIF(ip_country, ''), ?),
	ip_country_code = COALESCE(NULLIF(ip_country_code, ''), ?),
	ip_region = COALESCE(NULLIF(ip_region, ''), ?),
	ip_city = COALESCE(NULLIF(ip_city, ''), ?),
	ip_isp = COALESCE(NULLIF(ip_isp, ''), ?),
	ip_asn = COALESCE(NULLIF(ip_asn, ''), ?)
WHERE client_ip = ? AND (ip_country = '' OR ip_isp = '' OR ip_country_code = '')`,
		rec.Country, ipinfo.NormalizeCountryCode(rec.CountryCode), rec.Region, rec.City, rec.ISP, rec.ASN, strings.TrimSpace(rec.IP),
	)
	return err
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

// GetAccessLogAnalytics 聚合统计访问量、异常率、安全风险分布与时间趋势
func (s *Store) GetAccessLogAnalytics(ctx context.Context, f AccessLogAnalyticsFilter) (*AccessLogAnalytics, error) {
	now := f.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	rangeKey, since, step, bucketCount := resolveAnalyticsRange(f.Range, f.Since, now)
	whereClause, args := buildAccessLogWhere(AccessLogQueryFilter{
		Source:  f.Source,
		Network: f.Network,
		Since:   &since,
	})

	var summary AccessLogSummary
	var c2xx, c3xx, c4xx, c5xx int
	var rHigh, rMed, rLow, rNone int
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
	COALESCE(SUM(CASE WHEN risk_level != '' AND risk_level != 'none' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN risk_level = 'high' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN referer != '' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status_code >= 200 AND status_code < 300 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status_code >= 300 AND status_code < 400 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status_code >= 400 AND status_code < 500 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status_code >= 500 THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN risk_level = 'high' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN risk_level = 'medium' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN risk_level = 'low' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN risk_level = '' OR risk_level = 'none' THEN 1 ELSE 0 END), 0)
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
		&summary.RiskRequests,
		&summary.HighRiskRequests,
		&summary.RefererRequests,
		&c2xx, &c3xx, &c4xx, &c5xx,
		&rHigh, &rMed, &rLow, &rNone,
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

	riskBreakdown := []RiskBucket{
		{Level: models.RiskLevelHigh, Count: rHigh},
		{Level: models.RiskLevelMedium, Count: rMed},
		{Level: models.RiskLevelLow, Count: rLow},
		{Level: models.RiskLevelNone, Count: rNone},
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
		RiskBreakdown:   riskBreakdown,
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

// QueryAccessLogRankings 按指定维度（hosts / paths / ips / errors / referers / countries / risks）分页聚合排行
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

	qf := AccessLogQueryFilter{
		Source:  f.Source,
		Network: f.Network,
		Since:   &since,
	}
	if dim == "errors" {
		qf.StatusClass = "error"
	} else if dim == "risks" {
		qf.RiskLevel = "any"
	}

	whereClause, args := buildAccessLogWhere(qf)
	if dim == "referers" {
		if whereClause == "" {
			whereClause = " WHERE referer != ''"
		} else {
			whereClause += " AND referer != ''"
		}
	}

	var countExpr, selectExpr, groupExpr string
	switch dim {
	case "paths":
		countExpr = "COUNT(DISTINCT path)"
		selectExpr = "path AS k, COALESCE(MAX(NULLIF(host, '')), '') AS sub_label, '' AS ctry, '' AS ccode, '' AS reg, '' AS cty, '' AS isp, '' AS asn, 0 AS is_lan"
		groupExpr = "path"
	case "ips":
		countExpr = "COUNT(DISTINCT client_ip)"
		selectExpr = `COALESCE(NULLIF(client_ip, ''), '-') AS k,
			COALESCE(MAX(NULLIF(username, '')), '') AS sub_label,
			COALESCE(MAX(NULLIF(ip_country, '')), '') AS ctry,
			COALESCE(MAX(NULLIF(ip_country_code, '')), '') AS ccode,
			COALESCE(MAX(NULLIF(ip_region, '')), '') AS reg,
			COALESCE(MAX(NULLIF(ip_city, '')), '') AS cty,
			COALESCE(MAX(NULLIF(ip_isp, '')), '') AS isp,
			COALESCE(MAX(NULLIF(ip_asn, '')), '') AS asn,
			MAX(is_lan) AS is_lan`
		groupExpr = "COALESCE(NULLIF(client_ip, ''), '-')"
	case "errors":
		countExpr = "COUNT(DISTINCT (COALESCE(host, '') || '|' || path))"
		selectExpr = "path AS k, COALESCE(NULLIF(host, ''), '(direct)') AS sub_label, '' AS ctry, '' AS ccode, '' AS reg, '' AS cty, '' AS isp, '' AS asn, 0 AS is_lan"
		groupExpr = "COALESCE(NULLIF(host, ''), '(direct)'), path"
	case "referers":
		countExpr = "COUNT(DISTINCT COALESCE(NULLIF(referer_host, ''), referer))"
		selectExpr = "COALESCE(NULLIF(referer_host, ''), referer) AS k, COALESCE(MAX(NULLIF(referer, '')), '') AS sub_label, '' AS ctry, '' AS ccode, '' AS reg, '' AS cty, '' AS isp, '' AS asn, 0 AS is_lan"
		groupExpr = "COALESCE(NULLIF(referer_host, ''), referer)"
	case "countries":
		countExpr = "COUNT(DISTINCT CASE WHEN is_lan = 1 THEN 'LAN' ELSE COALESCE(NULLIF(ip_country_code, ''), NULLIF(ip_country, ''), 'Unknown') END)"
		selectExpr = `CASE WHEN is_lan = 1 THEN 'LAN' ELSE COALESCE(NULLIF(ip_country_code, ''), NULLIF(ip_country, ''), 'Unknown') END AS k,
			COALESCE(MAX(NULLIF(ip_isp, '')), '') AS sub_label,
			CASE WHEN MAX(is_lan) = 1 THEN 'LAN' ELSE COALESCE(MAX(NULLIF(ip_country, '')), '') END AS ctry,
			CASE WHEN MAX(is_lan) = 1 THEN 'LAN' ELSE COALESCE(MAX(NULLIF(ip_country_code, '')), '') END AS ccode,
			'' AS reg, '' AS cty, '' AS isp, '' AS asn,
			MAX(is_lan) AS is_lan`
		groupExpr = "CASE WHEN is_lan = 1 THEN 'LAN' ELSE COALESCE(NULLIF(ip_country_code, ''), NULLIF(ip_country, ''), 'Unknown') END"
	case "risks":
		countExpr = "COUNT(DISTINCT (COALESCE(NULLIF(security_flags, ''), risk_level) || '|' || path))"
		selectExpr = "COALESCE(NULLIF(security_flags, ''), risk_level) AS k, path AS sub_label, COALESCE(MAX(NULLIF(risk_level, '')), '') AS ctry, '' AS ccode, '' AS reg, '' AS cty, COALESCE(MAX(NULLIF(host, '')), '') AS isp, '' AS asn, 0 AS is_lan"
		groupExpr = "COALESCE(NULLIF(security_flags, ''), risk_level), path"
	default: // hosts
		countExpr = "COUNT(DISTINCT COALESCE(NULLIF(host, ''), '(direct)'))"
		selectExpr = "COALESCE(NULLIF(host, ''), '(direct)') AS k, COALESCE(MAX(NULLIF(service_name, '')), '') AS sub_label, '' AS ctry, '' AS ccode, '' AS reg, '' AS cty, '' AS isp, '' AS asn, 0 AS is_lan"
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
	COALESCE(SUM(CASE WHEN risk_level != '' AND risk_level != 'none' THEN 1 ELSE 0 END), 0) AS risk_cnt,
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
		var region, city string
		var isLANInt int
		var lastSeenRaw string
		if err := rows.Scan(
			&item.Key,
			&item.SubLabel,
			&item.Country,
			&item.CountryCode,
			&region,
			&city,
			&item.ISP,
			&item.ASN,
			&isLANInt,
			&item.Requests,
			&item.UniqueIPs,
			&item.ErrorCount,
			&item.RiskCount,
			&item.AvgLatencyMs,
			&item.TotalBytes,
			&lastSeenRaw,
		); err != nil {
			return nil, 0, err
		}
		item.IsLAN = isLANInt == 1
		if dim == "ips" {
			item.Location = formatGeoSummary(item.Country, item.CountryCode, region, city)
		}
		item.AvgLatencyMs = math.Round(item.AvgLatencyMs*10) / 10
		if item.Requests > 0 {
			item.ErrorRate = math.Round((float64(item.ErrorCount)*10000)/float64(item.Requests)) / 100
		}
		item.LastSeen = normalizeTimestampString(lastSeenRaw)
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func formatGeoSummary(country, countryCode, region, city string) string {
	parts := make([]string, 0, 3)
	if country != "" {
		parts = append(parts, country)
	} else if countryCode != "" {
		parts = append(parts, countryCode)
	}
	if region != "" && region != country {
		parts = append(parts, region)
	}
	if city != "" && city != region && city != country {
		parts = append(parts, city)
	}
	return strings.Join(parts, " · ")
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
