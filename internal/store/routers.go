package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"homelab-portal/internal/models"
)

// CreateRouterConfig 创建路由器配置
func (s *Store) CreateRouterConfig(ctx context.Context, r *models.RouterConfig) error {
	now := time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if r.IsDefault {
		if _, err := tx.ExecContext(ctx, `UPDATE router_configs SET is_default = 0`); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `
INSERT INTO router_configs (name, type, endpoint, auth_enc, auth_masked, wan_interface, insecure_skip_verify, enabled, is_default, last_sync_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Name, r.Type, r.Endpoint, r.AuthEnc, r.AuthMasked, r.WANInterface,
		boolToInt(r.InsecureSkipVerify), boolToInt(r.Enabled), boolToInt(r.IsDefault), r.LastSyncAt, now, now)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.ID = id
	r.CreatedAt = now
	r.UpdatedAt = now
	return nil
}

// UpdateRouterConfig 更新路由器配置
func (s *Store) UpdateRouterConfig(ctx context.Context, r *models.RouterConfig) error {
	now := time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if r.IsDefault {
		if _, err := tx.ExecContext(ctx, `UPDATE router_configs SET is_default = 0 WHERE id != ?`, r.ID); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `
UPDATE router_configs SET
	name = ?, type = ?, endpoint = ?, auth_enc = ?, auth_masked = ?, wan_interface = ?,
	insecure_skip_verify = ?, enabled = ?, is_default = ?, last_sync_at = ?, updated_at = ?
WHERE id = ?`,
		r.Name, r.Type, r.Endpoint, r.AuthEnc, r.AuthMasked, r.WANInterface,
		boolToInt(r.InsecureSkipVerify), boolToInt(r.Enabled), boolToInt(r.IsDefault), r.LastSyncAt, now, r.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.UpdatedAt = now
	return nil
}

// GetRouterConfig 按 ID 查询路由器
func (s *Store) GetRouterConfig(ctx context.Context, id int64) (*models.RouterConfig, error) {
	return s.scanRouter(s.db.QueryRowContext(ctx, `
SELECT id, name, type, endpoint, auth_enc, auth_masked, wan_interface, insecure_skip_verify, enabled, is_default, last_sync_at, created_at, updated_at
FROM router_configs WHERE id = ?`, id))
}

// GetDefaultEnabledRouter 获取默认且已启用的路由器（若无默认则取第一个启用的）
func (s *Store) GetDefaultEnabledRouter(ctx context.Context) (*models.RouterConfig, error) {
	return s.scanRouter(s.db.QueryRowContext(ctx, `
SELECT id, name, type, endpoint, auth_enc, auth_masked, wan_interface, insecure_skip_verify, enabled, is_default, last_sync_at, created_at, updated_at
FROM router_configs WHERE enabled = 1 ORDER BY is_default DESC, id ASC LIMIT 1`))
}

func (s *Store) scanRouter(row *sql.Row) (*models.RouterConfig, error) {
	var r models.RouterConfig
	var insecure, enabled, isDefault int
	var lastSync sql.NullTime
	err := row.Scan(
		&r.ID, &r.Name, &r.Type, &r.Endpoint, &r.AuthEnc, &r.AuthMasked, &r.WANInterface,
		&insecure, &enabled, &isDefault, &lastSync, &r.CreatedAt, &r.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.InsecureSkipVerify = insecure != 0
	r.Enabled = enabled != 0
	r.IsDefault = isDefault != 0
	if lastSync.Valid {
		t := lastSync.Time
		r.LastSyncAt = &t
	}
	return &r, nil
}

// ListRouterConfigs 列出所有路由器配置
func (s *Store) ListRouterConfigs(ctx context.Context) ([]models.RouterConfig, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, type, endpoint, auth_enc, auth_masked, wan_interface, insecure_skip_verify, enabled, is_default, last_sync_at, created_at, updated_at
FROM router_configs ORDER BY is_default DESC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.RouterConfig
	for rows.Next() {
		var r models.RouterConfig
		var insecure, enabled, isDefault int
		var lastSync sql.NullTime
		if err := rows.Scan(
			&r.ID, &r.Name, &r.Type, &r.Endpoint, &r.AuthEnc, &r.AuthMasked, &r.WANInterface,
			&insecure, &enabled, &isDefault, &lastSync, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		r.InsecureSkipVerify = insecure != 0
		r.Enabled = enabled != 0
		r.IsDefault = isDefault != 0
		if lastSync.Valid {
			t := lastSync.Time
			r.LastSyncAt = &t
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// DeleteRouterConfig 删除路由器配置
func (s *Store) DeleteRouterConfig(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM router_configs WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpsertManagedRule 插入或更新一条端口托管规则（唯一键: router_id + proto + wan_port）
func (s *Store) UpsertManagedRule(ctx context.Context, rule *models.ManagedRule) error {
	now := time.Now().UTC()
	_, err := s.db.ExecContext(ctx, `
INSERT INTO managed_rules (router_id, wan_port, proto, target_ip, target_port, dnat_rule_id, filter_rule_id, description, sync_status, last_checked_at, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(router_id, proto, wan_port) DO UPDATE SET
	target_ip = excluded.target_ip,
	target_port = excluded.target_port,
	dnat_rule_id = excluded.dnat_rule_id,
	filter_rule_id = excluded.filter_rule_id,
	description = excluded.description,
	sync_status = excluded.sync_status,
	last_checked_at = excluded.last_checked_at,
	last_error = excluded.last_error,
	updated_at = excluded.updated_at`,
		rule.RouterID, rule.WANPort, rule.Proto, rule.TargetIP, rule.TargetPort,
		rule.DNATRuleID, rule.FilterRuleID, rule.Description, rule.SyncStatus,
		rule.LastCheckedAt, rule.LastError, now, now)
	if err != nil {
		return err
	}
	saved, err := s.GetManagedRuleByPort(ctx, rule.RouterID, rule.Proto, rule.WANPort)
	if err == nil {
		*rule = *saved
	}
	return nil
}

// GetManagedRuleByPort 按 (router_id, proto, wan_port) 查询托管规则
func (s *Store) GetManagedRuleByPort(ctx context.Context, routerID int64, proto string, wanPort int) (*models.ManagedRule, error) {
	var m models.ManagedRule
	var checked sql.NullTime
	err := s.db.QueryRowContext(ctx, `
SELECT id, router_id, wan_port, proto, target_ip, target_port, dnat_rule_id, filter_rule_id, description, sync_status, last_checked_at, last_error, created_at, updated_at
FROM managed_rules WHERE router_id = ? AND proto = ? AND wan_port = ?`, routerID, proto, wanPort).Scan(
		&m.ID, &m.RouterID, &m.WANPort, &m.Proto, &m.TargetIP, &m.TargetPort,
		&m.DNATRuleID, &m.FilterRuleID, &m.Description, &m.SyncStatus, &checked, &m.LastError, &m.CreatedAt, &m.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if checked.Valid {
		t := checked.Time
		m.LastCheckedAt = &t
	}
	return &m, nil
}

// ListManagedRules 列出托管规则（routerID 为 0 时返回全部）
func (s *Store) ListManagedRules(ctx context.Context, routerID int64) ([]models.ManagedRule, error) {
	var rows *sql.Rows
	var err error
	if routerID > 0 {
		rows, err = s.db.QueryContext(ctx, `
SELECT id, router_id, wan_port, proto, target_ip, target_port, dnat_rule_id, filter_rule_id, description, sync_status, last_checked_at, last_error, created_at, updated_at
FROM managed_rules WHERE router_id = ? ORDER BY wan_port ASC`, routerID)
	} else {
		rows, err = s.db.QueryContext(ctx, `
SELECT id, router_id, wan_port, proto, target_ip, target_port, dnat_rule_id, filter_rule_id, description, sync_status, last_checked_at, last_error, created_at, updated_at
FROM managed_rules ORDER BY router_id ASC, wan_port ASC`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.ManagedRule
	for rows.Next() {
		var m models.ManagedRule
		var checked sql.NullTime
		if err := rows.Scan(
			&m.ID, &m.RouterID, &m.WANPort, &m.Proto, &m.TargetIP, &m.TargetPort,
			&m.DNATRuleID, &m.FilterRuleID, &m.Description, &m.SyncStatus, &checked, &m.LastError, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if checked.Valid {
			t := checked.Time
			m.LastCheckedAt = &t
		}
		list = append(list, m)
	}
	return list, rows.Err()
}

// DeleteManagedRule 删除托管规则记录
func (s *Store) DeleteManagedRule(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM managed_rules WHERE id = ?`, id)
	return err
}

// CountActiveServicesByPort 统计仍在共用同一路由器外网端口与协议的活跃服务数（含多业务组及多端口附加映射，用于端口引用计数）
func (s *Store) CountActiveServicesByPort(ctx context.Context, routerID int64, proto string, wanPort int, excludeServiceID int64) (int, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, router_id, protocol, l4_proto, l4_direct_forward, wan_port, listen_port, upstream_host, upstream_port, extra_ports_json, endpoints_json FROM services
WHERE expose_wan = 1 AND id != ? AND status IN ('running', 'drift')`,
		excludeServiceID)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	targetProto := models.NormalizeTransportProto(proto)
	count := 0
	for rows.Next() {
		var id, svcRouterID int64
		var svcProto, l4Proto, upstreamHost, extraJSON, endpointsJSON string
		var l4Direct, svcWANPort, svcListenPort, upstreamPort int
		if err := rows.Scan(&id, &svcRouterID, &svcProto, &l4Proto, &l4Direct, &svcWANPort, &svcListenPort, &upstreamHost, &upstreamPort, &extraJSON, &endpointsJSON); err != nil {
			return 0, err
		}
		svc := models.Service{
			ID:              id,
			RouterID:        svcRouterID,
			ExposeWAN:       true,
			Protocol:        svcProto,
			L4Proto:         l4Proto,
			L4DirectForward: l4Direct != 0,
			WANPort:         svcWANPort,
			ListenPort:      svcListenPort,
			UpstreamHost:    upstreamHost,
			UpstreamPort:    upstreamPort,
		}
		if extraJSON != "" {
			_ = json.Unmarshal([]byte(extraJSON), &svc.ExtraPorts)
		}
		if endpointsJSON != "" {
			_ = json.Unmarshal([]byte(endpointsJSON), &svc.Endpoints)
		}
		for _, ep := range svc.ExposedPortEndpoints() {
			if ep.RouterID == routerID && ep.WANPort == wanPort && (ep.Proto == targetProto || ep.Proto == models.L4ProtoTCPUDP || targetProto == models.L4ProtoTCPUDP) {
				count++
				break
			}
		}
	}
	return count, rows.Err()
}
