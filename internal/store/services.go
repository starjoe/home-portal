package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"homelab-portal/internal/models"
)

// CreateService 创建应用/服务记录
func (s *Store) CreateService(ctx context.Context, svc *models.Service) error {
	now := time.Now().UTC()
	applyServiceDefaults(svc)
	res, err := s.db.ExecContext(ctx, `
INSERT INTO services (
	name, group_name, description, icon, sort_order, visibility, lan_url, external_url, expose_wan,
	protocol, l4_proto, l4_direct_forward, domain, wan_port, listen_port, upstream_host, upstream_port, upstream_scheme, extra_ports_json, path_routes_json, endpoints_json,
	cert_id, force_https, websocket_enabled, real_ip_enabled, client_max_body_size, custom_nginx_config,
	router_id, status, last_error, health_status, health_latency_ms, health_checked_at, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		svc.Name, svc.GroupName, svc.Description, svc.Icon, svc.SortOrder, svc.Visibility, svc.LANURL, svc.ExternalURL, boolToInt(svc.ExposeWAN),
		svc.Protocol, svc.L4Proto, boolToInt(svc.L4DirectForward), svc.Domain, svc.WANPort, svc.ListenPort, svc.UpstreamHost, svc.UpstreamPort, svc.UpstreamScheme, svc.ExtraPortsJSON, svc.PathRoutesJSON, svc.EndpointsJSON,
		svc.CertID, boolToInt(svc.ForceHTTPS), boolToInt(svc.WebSocketEnabled), boolToInt(svc.RealIPEnabled), svc.ClientMaxBodySize, svc.CustomNginxConfig,
		svc.RouterID, svc.Status, svc.LastError, svc.HealthStatus, svc.HealthLatencyMs, svc.HealthCheckedAt, now, now)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	svc.ID = id
	svc.CreatedAt = now
	svc.UpdatedAt = now
	return nil
}

// UpdateService 更新应用/服务记录
func (s *Store) UpdateService(ctx context.Context, svc *models.Service) error {
	now := time.Now().UTC()
	applyServiceDefaults(svc)
	res, err := s.db.ExecContext(ctx, `
UPDATE services SET
	name = ?, group_name = ?, description = ?, icon = ?, sort_order = ?, visibility = ?, lan_url = ?, external_url = ?, expose_wan = ?,
	protocol = ?, l4_proto = ?, l4_direct_forward = ?, domain = ?, wan_port = ?, listen_port = ?, upstream_host = ?, upstream_port = ?, upstream_scheme = ?, extra_ports_json = ?, path_routes_json = ?, endpoints_json = ?,
	cert_id = ?, force_https = ?, websocket_enabled = ?, real_ip_enabled = ?, client_max_body_size = ?, custom_nginx_config = ?,
	router_id = ?, status = ?, last_error = ?, updated_at = ?
WHERE id = ?`,
		svc.Name, svc.GroupName, svc.Description, svc.Icon, svc.SortOrder, svc.Visibility, svc.LANURL, svc.ExternalURL, boolToInt(svc.ExposeWAN),
		svc.Protocol, svc.L4Proto, boolToInt(svc.L4DirectForward), svc.Domain, svc.WANPort, svc.ListenPort, svc.UpstreamHost, svc.UpstreamPort, svc.UpstreamScheme, svc.ExtraPortsJSON, svc.PathRoutesJSON, svc.EndpointsJSON,
		svc.CertID, boolToInt(svc.ForceHTTPS), boolToInt(svc.WebSocketEnabled), boolToInt(svc.RealIPEnabled), svc.ClientMaxBodySize, svc.CustomNginxConfig,
		svc.RouterID, svc.Status, svc.LastError, now, svc.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	svc.UpdatedAt = now
	return nil
}

// GetService 按 ID 查询服务
func (s *Store) GetService(ctx context.Context, id int64) (*models.Service, error) {
	return s.scanService(s.db.QueryRowContext(ctx, `
SELECT id, name, group_name, description, icon, sort_order, visibility, lan_url, external_url, expose_wan,
       protocol, l4_proto, l4_direct_forward, domain, wan_port, listen_port, upstream_host, upstream_port, upstream_scheme, extra_ports_json, path_routes_json, endpoints_json,
       cert_id, force_https, websocket_enabled, real_ip_enabled, client_max_body_size, custom_nginx_config,
       router_id, status, last_error, health_status, health_latency_ms, health_checked_at, created_at, updated_at
FROM services WHERE id = ?`, id))
}

// ListServices 列出所有服务（按 sort_order, id 排序）
func (s *Store) ListServices(ctx context.Context) ([]models.Service, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id, name, group_name, description, icon, sort_order, visibility, lan_url, external_url, expose_wan,
       protocol, l4_proto, l4_direct_forward, domain, wan_port, listen_port, upstream_host, upstream_port, upstream_scheme, extra_ports_json, path_routes_json, endpoints_json,
       cert_id, force_https, websocket_enabled, real_ip_enabled, client_max_body_size, custom_nginx_config,
       router_id, status, last_error, health_status, health_latency_ms, health_checked_at, created_at, updated_at
FROM services ORDER BY sort_order ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Service
	for rows.Next() {
		svc, err := scanServiceFromRows(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *svc)
	}
	return list, rows.Err()
}

// UpdateServiceHealth 更新服务健康检查状态
func (s *Store) UpdateServiceHealth(ctx context.Context, id int64, status string, latencyMs int64, checkedAt time.Time) error {
	_, err := s.db.ExecContext(ctx, `
UPDATE services SET health_status = ?, health_latency_ms = ?, health_checked_at = ? WHERE id = ?`,
		status, latencyMs, checkedAt.UTC(), id)
	return err
}

// DeleteService 删除服务
func (s *Store) DeleteService(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM services WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) scanService(row *sql.Row) (*models.Service, error) {
	var svc models.Service
	var exposeWAN, l4Direct, forceHTTPS, ws, realIP int
	var checkedAt sql.NullTime
	err := row.Scan(
		&svc.ID, &svc.Name, &svc.GroupName, &svc.Description, &svc.Icon, &svc.SortOrder, &svc.Visibility, &svc.LANURL, &svc.ExternalURL, &exposeWAN,
		&svc.Protocol, &svc.L4Proto, &l4Direct, &svc.Domain, &svc.WANPort, &svc.ListenPort, &svc.UpstreamHost, &svc.UpstreamPort, &svc.UpstreamScheme, &svc.ExtraPortsJSON, &svc.PathRoutesJSON, &svc.EndpointsJSON,
		&svc.CertID, &forceHTTPS, &ws, &realIP, &svc.ClientMaxBodySize, &svc.CustomNginxConfig,
		&svc.RouterID, &svc.Status, &svc.LastError, &svc.HealthStatus, &svc.HealthLatencyMs, &checkedAt, &svc.CreatedAt, &svc.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	hydrateScannedService(&svc, exposeWAN, l4Direct, forceHTTPS, ws, realIP, checkedAt)
	return &svc, nil
}

func scanServiceFromRows(rows *sql.Rows) (*models.Service, error) {
	var svc models.Service
	var exposeWAN, l4Direct, forceHTTPS, ws, realIP int
	var checkedAt sql.NullTime
	err := rows.Scan(
		&svc.ID, &svc.Name, &svc.GroupName, &svc.Description, &svc.Icon, &svc.SortOrder, &svc.Visibility, &svc.LANURL, &svc.ExternalURL, &exposeWAN,
		&svc.Protocol, &svc.L4Proto, &l4Direct, &svc.Domain, &svc.WANPort, &svc.ListenPort, &svc.UpstreamHost, &svc.UpstreamPort, &svc.UpstreamScheme, &svc.ExtraPortsJSON, &svc.PathRoutesJSON, &svc.EndpointsJSON,
		&svc.CertID, &forceHTTPS, &ws, &realIP, &svc.ClientMaxBodySize, &svc.CustomNginxConfig,
		&svc.RouterID, &svc.Status, &svc.LastError, &svc.HealthStatus, &svc.HealthLatencyMs, &checkedAt, &svc.CreatedAt, &svc.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	hydrateScannedService(&svc, exposeWAN, l4Direct, forceHTTPS, ws, realIP, checkedAt)
	return &svc, nil
}

func hydrateScannedService(svc *models.Service, exposeWAN, l4Direct, forceHTTPS, ws, realIP int, checkedAt sql.NullTime) {
	svc.ExposeWAN = exposeWAN != 0
	svc.L4DirectForward = l4Direct != 0
	svc.ForceHTTPS = forceHTTPS != 0
	svc.WebSocketEnabled = ws != 0
	svc.RealIPEnabled = realIP != 0
	if checkedAt.Valid {
		t := checkedAt.Time
		svc.HealthCheckedAt = &t
	}
	if svc.ExtraPortsJSON != "" {
		_ = json.Unmarshal([]byte(svc.ExtraPortsJSON), &svc.ExtraPorts)
	}
	if svc.ExtraPorts == nil {
		svc.ExtraPorts = []models.ServicePortMapping{}
	}
	if svc.PathRoutesJSON != "" {
		_ = json.Unmarshal([]byte(svc.PathRoutesJSON), &svc.PathRoutes)
	}
	if svc.PathRoutes == nil {
		svc.PathRoutes = []models.ServicePathRoute{}
	}
	if svc.EndpointsJSON != "" {
		_ = json.Unmarshal([]byte(svc.EndpointsJSON), &svc.Endpoints)
	}
	if svc.Endpoints == nil {
		svc.Endpoints = []models.ServiceEndpoint{}
	}
}

func applyServiceDefaults(svc *models.Service) {
	if svc.GroupName == "" {
		svc.GroupName = "常用服务"
	}
	if svc.Icon == "" {
		svc.Icon = "globe"
	}
	if svc.Visibility == "" {
		svc.Visibility = models.VisibilityMember
	}
	if svc.Protocol == "" {
		svc.Protocol = models.ProtocolL7
	}
	if svc.L4Proto == "" {
		svc.L4Proto = models.L4ProtoTCP
	}
	if svc.UpstreamScheme == "" {
		svc.UpstreamScheme = "http"
	}
	if svc.ClientMaxBodySize == "" {
		svc.ClientMaxBodySize = "100m"
	}
	if svc.HealthStatus == "" {
		svc.HealthStatus = models.HealthUnknown
	}
	if svc.Status == "" {
		svc.Status = models.ServiceStatusDraft
	}
	if len(svc.ExtraPorts) == 0 {
		svc.ExtraPorts = []models.ServicePortMapping{}
		svc.ExtraPortsJSON = "[]"
	} else {
		b, _ := json.Marshal(svc.ExtraPorts)
		svc.ExtraPortsJSON = string(b)
	}
	if len(svc.PathRoutes) == 0 {
		svc.PathRoutes = []models.ServicePathRoute{}
		svc.PathRoutesJSON = "[]"
	} else {
		b, _ := json.Marshal(svc.PathRoutes)
		svc.PathRoutesJSON = string(b)
	}
	if len(svc.Endpoints) == 0 {
		svc.Endpoints = []models.ServiceEndpoint{}
		svc.EndpointsJSON = "[]"
	} else {
		b, _ := json.Marshal(svc.Endpoints)
		svc.EndpointsJSON = string(b)
	}
}
