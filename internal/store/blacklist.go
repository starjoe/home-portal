package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"homelab-portal/internal/models"
)

// BannedIPQueryFilter 黑名单列表分页筛选条件
type BannedIPQueryFilter struct {
	Status     string // active | expired | unbanned
	ReasonType string // manual | auth_bruteforce | admin_probe | vuln_scan | error_burst
	Keyword    string
	Page       int
	PageSize   int
}

// GetAutoBanPolicy 读取自动拉黑与双层防火墙联动策略（id=1）
func (s *Store) GetAutoBanPolicy(ctx context.Context) (*models.AutoBanPolicy, error) {
	def := models.DefaultAutoBanPolicy()
	var p models.AutoBanPolicy
	var enabled, enfPortal, enfNginx, enfRouter, protectLAN, escalation int
	var authEn, adminEn, vulnEn, errBurstEn int

	err := s.db.QueryRowContext(ctx, `
SELECT enabled, enforce_portal, enforce_nginx, enforce_router, router_id, router_alias_name,
       protect_lan, whitelist_cidrs, default_ban_minutes, escalation_enabled,
       auth_brute_enabled, auth_brute_window_sec, auth_brute_threshold, auth_brute_ban_minutes,
       admin_probe_enabled, admin_probe_window_sec, admin_probe_threshold, admin_probe_ban_minutes,
       vuln_scan_enabled, vuln_scan_window_sec, vuln_scan_threshold, vuln_scan_ban_minutes, vuln_scan_patterns,
       error_burst_enabled, error_burst_window_sec, error_burst_threshold, error_burst_ban_minutes,
       updated_at
FROM auto_ban_policies WHERE id = 1`).Scan(
		&enabled, &enfPortal, &enfNginx, &enfRouter, &p.RouterID, &p.RouterAliasName,
		&protectLAN, &p.WhitelistCIDRs, &p.DefaultBanMinutes, &escalation,
		&authEn, &p.AuthBruteWindowSec, &p.AuthBruteThreshold, &p.AuthBruteBanMinutes,
		&adminEn, &p.AdminProbeWindowSec, &p.AdminProbeThreshold, &p.AdminProbeBanMinutes,
		&vulnEn, &p.VulnScanWindowSec, &p.VulnScanThreshold, &p.VulnScanBanMinutes, &p.VulnScanPatterns,
		&errBurstEn, &p.ErrorBurstWindowSec, &p.ErrorBurstThreshold, &p.ErrorBurstBanMinutes,
		&p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	if err != nil {
		return nil, err
	}

	p.Enabled = enabled != 0
	p.EnforcePortal = enfPortal != 0
	p.EnforceNginx = enfNginx != 0
	p.EnforceRouter = enfRouter != 0
	p.ProtectLAN = protectLAN != 0
	p.EscalationEnabled = escalation != 0
	p.AuthBruteEnabled = authEn != 0
	p.AdminProbeEnabled = adminEn != 0
	p.VulnScanEnabled = vulnEn != 0
	p.ErrorBurstEnabled = errBurstEn != 0

	if strings.TrimSpace(p.RouterAliasName) == "" {
		p.RouterAliasName = def.RouterAliasName
	}
	if p.DefaultBanMinutes <= 0 {
		p.DefaultBanMinutes = def.DefaultBanMinutes
	}
	if strings.TrimSpace(p.VulnScanPatterns) == "" {
		p.VulnScanPatterns = def.VulnScanPatterns
	}
	return &p, nil
}

// SaveAutoBanPolicy 持久化全局自动拉黑策略
func (s *Store) SaveAutoBanPolicy(ctx context.Context, p *models.AutoBanPolicy) error {
	if p == nil {
		return errors.New("策略配置不能为空")
	}
	alias := strings.TrimSpace(p.RouterAliasName)
	if alias == "" {
		alias = "HomePortal_Blacklist"
	}
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `
INSERT INTO auto_ban_policies (
	id, enabled, enforce_portal, enforce_nginx, enforce_router, router_id, router_alias_name,
	protect_lan, whitelist_cidrs, default_ban_minutes, escalation_enabled,
	auth_brute_enabled, auth_brute_window_sec, auth_brute_threshold, auth_brute_ban_minutes,
	admin_probe_enabled, admin_probe_window_sec, admin_probe_threshold, admin_probe_ban_minutes,
	vuln_scan_enabled, vuln_scan_window_sec, vuln_scan_threshold, vuln_scan_ban_minutes, vuln_scan_patterns,
	error_burst_enabled, error_burst_window_sec, error_burst_threshold, error_burst_ban_minutes,
	updated_at
) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	enabled = excluded.enabled,
	enforce_portal = excluded.enforce_portal,
	enforce_nginx = excluded.enforce_nginx,
	enforce_router = excluded.enforce_router,
	router_id = excluded.router_id,
	router_alias_name = excluded.router_alias_name,
	protect_lan = excluded.protect_lan,
	whitelist_cidrs = excluded.whitelist_cidrs,
	default_ban_minutes = excluded.default_ban_minutes,
	escalation_enabled = excluded.escalation_enabled,
	auth_brute_enabled = excluded.auth_brute_enabled,
	auth_brute_window_sec = excluded.auth_brute_window_sec,
	auth_brute_threshold = excluded.auth_brute_threshold,
	auth_brute_ban_minutes = excluded.auth_brute_ban_minutes,
	admin_probe_enabled = excluded.admin_probe_enabled,
	admin_probe_window_sec = excluded.admin_probe_window_sec,
	admin_probe_threshold = excluded.admin_probe_threshold,
	admin_probe_ban_minutes = excluded.admin_probe_ban_minutes,
	vuln_scan_enabled = excluded.vuln_scan_enabled,
	vuln_scan_window_sec = excluded.vuln_scan_window_sec,
	vuln_scan_threshold = excluded.vuln_scan_threshold,
	vuln_scan_ban_minutes = excluded.vuln_scan_ban_minutes,
	vuln_scan_patterns = excluded.vuln_scan_patterns,
	error_burst_enabled = excluded.error_burst_enabled,
	error_burst_window_sec = excluded.error_burst_window_sec,
	error_burst_threshold = excluded.error_burst_threshold,
	error_burst_ban_minutes = excluded.error_burst_ban_minutes,
	updated_at = excluded.updated_at`,
		boolToInt(p.Enabled), boolToInt(p.EnforcePortal), boolToInt(p.EnforceNginx), boolToInt(p.EnforceRouter),
		p.RouterID, alias, boolToInt(p.ProtectLAN), strings.TrimSpace(p.WhitelistCIDRs),
		p.DefaultBanMinutes, boolToInt(p.EscalationEnabled),
		boolToInt(p.AuthBruteEnabled), p.AuthBruteWindowSec, p.AuthBruteThreshold, p.AuthBruteBanMinutes,
		boolToInt(p.AdminProbeEnabled), p.AdminProbeWindowSec, p.AdminProbeThreshold, p.AdminProbeBanMinutes,
		boolToInt(p.VulnScanEnabled), p.VulnScanWindowSec, p.VulnScanThreshold, p.VulnScanBanMinutes, strings.TrimSpace(p.VulnScanPatterns),
		boolToInt(p.ErrorBurstEnabled), p.ErrorBurstWindowSec, p.ErrorBurstThreshold, p.ErrorBurstBanMinutes,
		now,
	)
	if err == nil {
		p.RouterAliasName = alias
		p.UpdatedAt = now
	}
	return err
}

// UpsertBannedIP 插入或重新激活一条封禁记录（按 ip 唯一去重）
func (s *Store) UpsertBannedIP(ctx context.Context, item *models.BannedIP) error {
	if item == nil || strings.TrimSpace(item.IP) == "" {
		return errors.New("IP 地址不能为空")
	}
	now := time.Now().UTC()
	ip := strings.TrimSpace(item.IP)
	status := strings.TrimSpace(item.Status)
	if status == "" {
		status = models.BanStatusActive
	}
	if item.TriggerCount <= 0 {
		item.TriggerCount = 1
	}
	if item.OffenseCount <= 0 {
		item.OffenseCount = 1
	}
	var expiresVal any
	if !item.Permanent && item.ExpiresAt != nil && !item.ExpiresAt.IsZero() {
		expiresVal = item.ExpiresAt.UTC()
	}

	_, err := s.db.ExecContext(ctx, `
INSERT INTO banned_ips (
	ip, status, reason_type, reason_detail, source, trigger_count, offense_count,
	sample_path, permanent, expires_at, banned_by, nginx_synced, router_synced,
	router_sync_error, unbanned_at, unbanned_by, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, '', ?, ?)
ON CONFLICT(ip) DO UPDATE SET
	status = excluded.status,
	reason_type = excluded.reason_type,
	reason_detail = excluded.reason_detail,
	source = excluded.source,
	trigger_count = excluded.trigger_count,
	offense_count = excluded.offense_count,
	sample_path = excluded.sample_path,
	permanent = excluded.permanent,
	expires_at = excluded.expires_at,
	banned_by = excluded.banned_by,
	nginx_synced = excluded.nginx_synced,
	router_synced = excluded.router_synced,
	router_sync_error = excluded.router_sync_error,
	unbanned_at = NULL,
	unbanned_by = '',
	updated_at = excluded.updated_at`,
		ip, status, item.ReasonType, item.ReasonDetail, item.Source, item.TriggerCount, item.OffenseCount,
		item.SamplePath, boolToInt(item.Permanent), expiresVal, item.BannedBy,
		boolToInt(item.NginxSynced), boolToInt(item.RouterSynced), item.RouterSyncError, now, now,
	)
	if err != nil {
		return err
	}
	saved, err := s.GetBannedIPByIP(ctx, ip)
	if err == nil {
		*item = *saved
	}
	return nil
}

// GetBannedIPByIP 按 IP 查询封禁记录
func (s *Store) GetBannedIPByIP(ctx context.Context, ip string) (*models.BannedIP, error) {
	return s.scanBannedIPRow(s.db.QueryRowContext(ctx, `
SELECT id, ip, status, reason_type, reason_detail, source, trigger_count, offense_count,
       sample_path, permanent, expires_at, banned_by, nginx_synced, router_synced,
       router_sync_error, unbanned_at, unbanned_by, created_at, updated_at
FROM banned_ips WHERE ip = ?`, strings.TrimSpace(ip)))
}

// GetBannedIPByID 按 ID 查询封禁记录
func (s *Store) GetBannedIPByID(ctx context.Context, id int64) (*models.BannedIP, error) {
	return s.scanBannedIPRow(s.db.QueryRowContext(ctx, `
SELECT id, ip, status, reason_type, reason_detail, source, trigger_count, offense_count,
       sample_path, permanent, expires_at, banned_by, nginx_synced, router_synced,
       router_sync_error, unbanned_at, unbanned_by, created_at, updated_at
FROM banned_ips WHERE id = ?`, id))
}

type bannedIPScanner interface {
	Scan(dest ...any) error
}

func scanBannedIP(sc bannedIPScanner) (*models.BannedIP, error) {
	var item models.BannedIP
	var perm, ngxSynced, rtrSynced int
	var expiresAt, unbannedAt sql.NullTime
	err := sc.Scan(
		&item.ID, &item.IP, &item.Status, &item.ReasonType, &item.ReasonDetail, &item.Source,
		&item.TriggerCount, &item.OffenseCount, &item.SamplePath, &perm, &expiresAt, &item.BannedBy,
		&ngxSynced, &rtrSynced, &item.RouterSyncError, &unbannedAt, &item.UnbannedBy,
		&item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	item.Permanent = perm != 0
	item.NginxSynced = ngxSynced != 0
	item.RouterSynced = rtrSynced != 0
	if expiresAt.Valid {
		t := expiresAt.Time.UTC()
		item.ExpiresAt = &t
	}
	if unbannedAt.Valid {
		t := unbannedAt.Time.UTC()
		item.UnbannedAt = &t
	}
	return &item, nil
}

func (s *Store) scanBannedIPRow(row *sql.Row) (*models.BannedIP, error) {
	item, err := scanBannedIP(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return item, nil
}

// ListActiveBannedIPs 返回当前所有处于 active 且未过期的封禁记录
func (s *Store) ListActiveBannedIPs(ctx context.Context) ([]models.BannedIP, error) {
	now := time.Now().UTC()
	rows, err := s.db.QueryContext(ctx, `
SELECT id, ip, status, reason_type, reason_detail, source, trigger_count, offense_count,
       sample_path, permanent, expires_at, banned_by, nginx_synced, router_synced,
       router_sync_error, unbanned_at, unbanned_by, created_at, updated_at
FROM banned_ips
WHERE status = ? AND (permanent = 1 OR expires_at IS NULL OR expires_at > ?)
ORDER BY updated_at DESC, id DESC`, models.BanStatusActive, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.BannedIP
	for rows.Next() {
		item, err := scanBannedIP(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	return list, rows.Err()
}

// QueryBannedIPs 分页检索黑名单记录
func (s *Store) QueryBannedIPs(ctx context.Context, f BannedIPQueryFilter) ([]models.BannedIP, int, error) {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.PageSize <= 0 || f.PageSize > 200 {
		f.PageSize = 20
	}

	var where []string
	var args []any
	if st := strings.TrimSpace(f.Status); st != "" {
		where = append(where, "status = ?")
		args = append(args, st)
	}
	if rt := strings.TrimSpace(f.ReasonType); rt != "" {
		where = append(where, "reason_type = ?")
		args = append(args, rt)
	}
	if kw := strings.TrimSpace(f.Keyword); kw != "" {
		like := "%" + kw + "%"
		where = append(where, "(ip LIKE ? OR reason_detail LIKE ? OR sample_path LIKE ? OR banned_by LIKE ?)")
		args = append(args, like, like, like, like)
	}

	whereClause := ""
	if len(where) > 0 {
		whereClause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(1) FROM banned_ips"+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (f.Page - 1) * f.PageSize
	querySQL := `
SELECT id, ip, status, reason_type, reason_detail, source, trigger_count, offense_count,
       sample_path, permanent, expires_at, banned_by, nginx_synced, router_synced,
       router_sync_error, unbanned_at, unbanned_by, created_at, updated_at
FROM banned_ips` + whereClause + ` ORDER BY CASE WHEN status = 'active' THEN 0 ELSE 1 END ASC, updated_at DESC, id DESC LIMIT ? OFFSET ?`
	queryArgs := append(append([]any{}, args...), f.PageSize, offset)

	rows, err := s.db.QueryContext(ctx, querySQL, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := make([]models.BannedIP, 0, f.PageSize)
	for rows.Next() {
		item, err := scanBannedIP(rows)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, *item)
	}
	return list, total, rows.Err()
}

// UnbanIP 将指定记录标记为已解封
func (s *Store) UnbanIP(ctx context.Context, id int64, actor string) (*models.BannedIP, error) {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, `
UPDATE banned_ips SET
	status = ?,
	nginx_synced = 0,
	router_synced = 0,
	router_sync_error = '',
	unbanned_at = ?,
	unbanned_by = ?,
	updated_at = ?
WHERE id = ?`, models.BanStatusUnbanned, now, strings.TrimSpace(actor), now, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}
	return s.GetBannedIPByID(ctx, id)
}

// DeleteBannedIP 彻底删除封禁历史记录
func (s *Store) DeleteBannedIP(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM banned_ips WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ExpireDueBans 将所有已过期的 active 封禁记录标记为 expired 并返回受影响记录列表
func (s *Store) ExpireDueBans(ctx context.Context, now time.Time) ([]models.BannedIP, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT id, ip, status, reason_type, reason_detail, source, trigger_count, offense_count,
       sample_path, permanent, expires_at, banned_by, nginx_synced, router_synced,
       router_sync_error, unbanned_at, unbanned_by, created_at, updated_at
FROM banned_ips
WHERE status = ? AND permanent = 0 AND expires_at IS NOT NULL AND expires_at <= ?`,
		models.BanStatusActive, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var expired []models.BannedIP
	for rows.Next() {
		item, err := scanBannedIP(rows)
		if err != nil {
			return nil, err
		}
		expired = append(expired, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(expired) == 0 {
		return nil, nil
	}

	if _, err := s.db.ExecContext(ctx, `
UPDATE banned_ips SET
	status = ?,
	nginx_synced = 0,
	router_synced = 0,
	updated_at = ?
WHERE status = ? AND permanent = 0 AND expires_at IS NOT NULL AND expires_at <= ?`,
		models.BanStatusExpired, now, models.BanStatusActive, now); err != nil {
		return nil, err
	}
	return expired, nil
}

// UpdateBanSyncState 更新单条记录的 Nginx / 路由器同步状态
func (s *Store) UpdateBanSyncState(ctx context.Context, id int64, nginxSynced, routerSynced bool, routerErr string) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE banned_ips SET
	nginx_synced = ?,
	router_synced = ?,
	router_sync_error = ?,
	updated_at = ?
WHERE id = ?`, boolToInt(nginxSynced), boolToInt(routerSynced), strings.TrimSpace(routerErr), time.Now().UTC(), id)
	return err
}

// UpdateAllActiveNginxSyncState 批量更新所有 active 记录的 Nginx 同步标记
func (s *Store) UpdateAllActiveNginxSyncState(ctx context.Context, synced bool) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE banned_ips SET nginx_synced = ?, updated_at = ? WHERE status = ?`,
		boolToInt(synced), time.Now().UTC(), models.BanStatusActive)
	return err
}

// UpdateAllActiveRouterSyncState 批量更新所有 active 记录的路由器同步状态
func (s *Store) UpdateAllActiveRouterSyncState(ctx context.Context, synced bool, syncErr string) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE banned_ips SET router_synced = ?, router_sync_error = ?, updated_at = ? WHERE status = ?`,
		boolToInt(synced), strings.TrimSpace(syncErr), time.Now().UTC(), models.BanStatusActive)
	return err
}

// GetBlacklistStats 返回黑名单统计摘要
func (s *Store) GetBlacklistStats(ctx context.Context) (*models.BlacklistStats, error) {
	var stats models.BlacklistStats
	dayAgo := time.Now().UTC().Add(-24 * time.Hour)
	err := s.db.QueryRowContext(ctx, `
SELECT
	COALESCE(SUM(CASE WHEN status = 'active' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status = 'active' AND permanent = 1 THEN 1 ELSE 0 END), 0),
	COUNT(1),
	COALESCE(SUM(CASE WHEN updated_at >= ? AND status = 'active' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status = 'active' AND reason_type != 'manual' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status = 'active' AND reason_type = 'manual' THEN 1 ELSE 0 END), 0),
	COALESCE(SUM(CASE WHEN status = 'active' AND router_sync_error != '' THEN 1 ELSE 0 END), 0)
FROM banned_ips`, dayAgo).Scan(
		&stats.ActiveCount,
		&stats.PermanentCount,
		&stats.TotalCount,
		&stats.TodayBansCount,
		&stats.AutoBansCount,
		&stats.ManualBansCount,
		&stats.RouterErrorCount,
	)
	if err != nil {
		return nil, err
	}
	return &stats, nil
}
