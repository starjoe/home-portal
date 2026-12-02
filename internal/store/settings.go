package store

import (
	"context"
	"strings"
	"time"

	"homelab-portal/internal/models"
)

func normalizeSMTPEncryption(enc string) string {
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "ssl", "smtps":
		return "ssl"
	case "none", "plain":
		return "none"
	default:
		return "starttls"
	}
}

func normalizeSMTPPort(port int, enc string) int {
	if port > 0 && port <= 65535 {
		return port
	}
	switch enc {
	case "ssl":
		return 465
	case "none":
		return 25
	default:
		return 587
	}
}

// GetSettings 获取全局系统配置
func (s *Store) GetSettings(ctx context.Context) (*models.SystemSettings, error) {
	var cfg models.SystemSettings
	var lanProbe, adminLANOnly int
	var regEnabled, regVerify, pwdReset, smtpEnabled, smtpSkipTLS int
	err := s.db.QueryRowContext(ctx, `
SELECT site_title, ddns_domain, default_wan_https_port, host_lan_ip,
       lan_probe_enabled, admin_lan_only, admin_allow_cidrs, admin_deny_status,
       acme_email, acme_ca, default_dns_credential_id,
       registration_enabled, registration_require_email_verify, password_reset_enabled,
       smtp_enabled, smtp_host, smtp_port, smtp_encryption, smtp_username,
       smtp_password_enc, smtp_from_email, smtp_from_name, smtp_skip_tls_verify
FROM system_settings WHERE id = 1`).Scan(
		&cfg.SiteTitle, &cfg.DDNSDomain, &cfg.DefaultWANHTTPSPort, &cfg.HostLANIP,
		&lanProbe, &adminLANOnly, &cfg.AdminAllowCIDRs, &cfg.AdminDenyStatus,
		&cfg.ACMEEmail, &cfg.ACMECA, &cfg.DefaultDNSCredentialID,
		&regEnabled, &regVerify, &pwdReset,
		&smtpEnabled, &cfg.SMTPHost, &cfg.SMTPPort, &cfg.SMTPEncryption, &cfg.SMTPUsername,
		&cfg.SMTPPasswordEnc, &cfg.SMTPFromEmail, &cfg.SMTPFromName, &smtpSkipTLS,
	)
	if err != nil {
		return nil, err
	}
	cfg.LANProbeEnabled = lanProbe != 0
	cfg.AdminLANOnly = adminLANOnly != 0
	cfg.RegistrationEnabled = regEnabled != 0
	cfg.RegistrationRequireEmailVerify = regVerify != 0
	cfg.PasswordResetEnabled = pwdReset != 0
	cfg.SMTPEnabled = smtpEnabled != 0
	cfg.SMTPSkipTLSVerify = smtpSkipTLS != 0
	cfg.SMTPEncryption = normalizeSMTPEncryption(cfg.SMTPEncryption)
	cfg.SMTPPort = normalizeSMTPPort(cfg.SMTPPort, cfg.SMTPEncryption)
	cfg.HasSMTPPassword = cfg.SMTPPasswordEnc != ""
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
	enc := normalizeSMTPEncryption(cfg.SMTPEncryption)
	smtpPort := normalizeSMTPPort(cfg.SMTPPort, enc)
	cfg.SMTPEncryption = enc
	cfg.SMTPPort = smtpPort
	cfg.HasSMTPPassword = cfg.SMTPPasswordEnc != ""

	_, err := s.db.ExecContext(ctx, `
UPDATE system_settings SET
	site_title = ?, ddns_domain = ?, default_wan_https_port = ?, host_lan_ip = ?,
	lan_probe_enabled = ?, admin_lan_only = ?, admin_allow_cidrs = ?, admin_deny_status = ?,
	acme_email = ?, acme_ca = ?, default_dns_credential_id = ?,
	registration_enabled = ?, registration_require_email_verify = ?, password_reset_enabled = ?,
	smtp_enabled = ?, smtp_host = ?, smtp_port = ?, smtp_encryption = ?, smtp_username = ?,
	smtp_password_enc = ?, smtp_from_email = ?, smtp_from_name = ?, smtp_skip_tls_verify = ?,
	updated_at = ?
WHERE id = 1`,
		cfg.SiteTitle, cfg.DDNSDomain, wanPort, cfg.HostLANIP,
		boolToInt(cfg.LANProbeEnabled), boolToInt(cfg.AdminLANOnly), cfg.AdminAllowCIDRs, denyStatus,
		cfg.ACMEEmail, cfg.ACMECA, cfg.DefaultDNSCredentialID,
		boolToInt(cfg.RegistrationEnabled), boolToInt(cfg.RegistrationRequireEmailVerify), boolToInt(cfg.PasswordResetEnabled),
		boolToInt(cfg.SMTPEnabled), strings.TrimSpace(cfg.SMTPHost), smtpPort, enc, strings.TrimSpace(cfg.SMTPUsername),
		cfg.SMTPPasswordEnc, strings.TrimSpace(cfg.SMTPFromEmail), strings.TrimSpace(cfg.SMTPFromName), boolToInt(cfg.SMTPSkipTLSVerify),
		time.Now().UTC(),
	)
	return err
}
