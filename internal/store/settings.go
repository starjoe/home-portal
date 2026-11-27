package store

import (
	"context"
	"time"

	"homelab-portal/internal/models"
)

// GetSettings 获取全局系统配置
func (s *Store) GetSettings(ctx context.Context) (*models.SystemSettings, error) {
	var cfg models.SystemSettings
	var lanProbe, adminLANOnly int
	err := s.db.QueryRowContext(ctx, `
SELECT site_title, ddns_domain, default_wan_https_port, host_lan_ip,
       lan_probe_enabled, admin_lan_only, admin_allow_cidrs, admin_deny_status,
       acme_email, acme_ca, default_dns_credential_id
FROM system_settings WHERE id = 1`).Scan(
		&cfg.SiteTitle, &cfg.DDNSDomain, &cfg.DefaultWANHTTPSPort, &cfg.HostLANIP,
		&lanProbe, &adminLANOnly, &cfg.AdminAllowCIDRs, &cfg.AdminDenyStatus,
		&cfg.ACMEEmail, &cfg.ACMECA, &cfg.DefaultDNSCredentialID,
	)
	if err != nil {
		return nil, err
	}
	cfg.LANProbeEnabled = lanProbe != 0
	cfg.AdminLANOnly = adminLANOnly != 0
	if cfg.AdminDenyStatus != 404 {
		cfg.AdminDenyStatus = 403
	}
	if cfg.DefaultWANHTTPSPort <= 0 {
		cfg.DefaultWANHTTPSPort = 8443
	}
	return &cfg, nil
}

// SaveSettings 保存全局系统配置
func (s *Store) SaveSettings(ctx context.Context, cfg *models.SystemSettings) error {
	denyStatus := cfg.AdminDenyStatus
	if denyStatus != 404 {
		denyStatus = 403
	}
	wanPort := cfg.DefaultWANHTTPSPort
	if wanPort <= 0 {
		wanPort = 8443
	}
	_, err := s.db.ExecContext(ctx, `
UPDATE system_settings SET
	site_title = ?, ddns_domain = ?, default_wan_https_port = ?, host_lan_ip = ?,
	lan_probe_enabled = ?, admin_lan_only = ?, admin_allow_cidrs = ?, admin_deny_status = ?,
	acme_email = ?, acme_ca = ?, default_dns_credential_id = ?, updated_at = ?
WHERE id = 1`,
		cfg.SiteTitle, cfg.DDNSDomain, wanPort, cfg.HostLANIP,
		boolToInt(cfg.LANProbeEnabled), boolToInt(cfg.AdminLANOnly), cfg.AdminAllowCIDRs, denyStatus,
		cfg.ACMEEmail, cfg.ACMECA, cfg.DefaultDNSCredentialID, time.Now().UTC(),
	)
	return err
}
