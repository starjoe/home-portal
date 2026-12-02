package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"homelab-portal/internal/models"
)

// PortalPrefRow 表示用户的个人门户导航/壁纸偏好快照行（附带用户名以支持跨库对齐）
type PortalPrefRow struct {
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	DataJSON  string    `json:"data_json"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RawSnapshot 保存数据库内全部业务表的只读一致性快照
type RawSnapshot struct {
	Settings       *models.SystemSettings `json:"settings"`
	Users          []models.User          `json:"users"`
	PortalPrefs    []PortalPrefRow        `json:"portal_prefs"`
	DNSCredentials []models.DNSCredential `json:"dns_credentials"`
	Certificates   []models.Certificate   `json:"certificates"`
	Routers        []models.RouterConfig  `json:"routers"`
	Services       []models.Service       `json:"services"`
	ManagedRules   []models.ManagedRule   `json:"managed_rules"`
	AuditLogs      []models.AuditLog      `json:"audit_logs"`
}

// RestoreDNSCredentialInput 为导入事务提供 DNS 凭证及是否含密文标记
type RestoreDNSCredentialInput struct {
	models.DNSCredential
	HasSecret bool
}

// RestoreRouterInput 为导入事务提供路由器配置及是否含密文标记
type RestoreRouterInput struct {
	models.RouterConfig
	HasSecret bool
}

// RestoreTxParams 描述一次事务性快照还原的输入参数
type RestoreTxParams struct {
	Mode               string // merge | replace
	RestoreSettings    bool
	RestoreUsers       bool
	RestorePortalPrefs bool
	RestoreServices    bool
	RestoreInfra       bool
	RestoreAuditLogs   bool
	OverwriteExisting  bool

	CurrentUserID   int64
	CurrentUsername string
	CurrentSession  *models.Session

	Settings       *models.SystemSettings
	Users          []models.User
	PortalPrefs    []PortalPrefRow
	DNSCredentials []RestoreDNSCredentialInput
	Certificates   []models.Certificate
	Routers        []RestoreRouterInput
	Services       []models.Service
	ManagedRules   []models.ManagedRule
	AuditLogs      []models.AuditLog
}

// ModuleRestoreCount 记录单个模块的恢复统计
type ModuleRestoreCount struct {
	Created int `json:"created"`
	Updated int `json:"updated"`
	Skipped int `json:"skipped"`
}

// RestoreCounts 汇总各模块的恢复数量
type RestoreCounts struct {
	SettingsUpdated bool               `json:"settings_updated"`
	Users           ModuleRestoreCount `json:"users"`
	PortalPrefs     ModuleRestoreCount `json:"portal_prefs"`
	DNSCredentials  ModuleRestoreCount `json:"dns_credentials"`
	Certificates    ModuleRestoreCount `json:"certificates"`
	Routers         ModuleRestoreCount `json:"routers"`
	Services        ModuleRestoreCount `json:"services"`
	ManagedRules    ModuleRestoreCount `json:"managed_rules"`
	AuditLogs       ModuleRestoreCount `json:"audit_logs"`
}

// RestoreTxResult 描述事务提交后的映射结果与提示
type RestoreTxResult struct {
	Counts         RestoreCounts   `json:"counts"`
	CertIDMap      map[int64]int64 `json:"-"`
	Warnings       []string        `json:"warnings"`
	ReauthRequired bool            `json:"reauth_required"`
}

// ExportRawSnapshot 在单次只读事务内导出全部核心业务表快照
func (s *Store) ExportRawSnapshot(ctx context.Context, includeAuditLogs bool, auditLimit int) (*RawSnapshot, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	snap := &RawSnapshot{}

	settings, err := getSettingsTx(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("导出系统设置失败: %w", err)
	}
	snap.Settings = settings

	users, err := listUsersTx(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("导出用户账号失败: %w", err)
	}
	snap.Users = users

	prefs, err := listPortalPrefsTx(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("导出个人导航偏好失败: %w", err)
	}
	snap.PortalPrefs = prefs

	creds, err := listDNSCredentialsTx(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("导出 DNS 凭证失败: %w", err)
	}
	snap.DNSCredentials = creds

	certs, err := listCertificatesTx(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("导出 SSL 证书失败: %w", err)
	}
	snap.Certificates = certs

	routers, err := listRoutersTx(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("导出路由器配置失败: %w", err)
	}
	snap.Routers = routers

	services, err := listServicesTx(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("导出服务配置失败: %w", err)
	}
	snap.Services = services

	rules, err := listManagedRulesTx(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("导出托管规则失败: %w", err)
	}
	snap.ManagedRules = rules

	if includeAuditLogs {
		if auditLimit <= 0 || auditLimit > 50000 {
			auditLimit = 10000
		}
		logs, err := listAuditLogsTx(ctx, tx, auditLimit)
		if err != nil {
			return nil, fmt.Errorf("导出审计日志失败: %w", err)
		}
		snap.AuditLogs = logs
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return snap, nil
}

// UpdateCertificatePaths 更新目标实例证书落盘后的真实文件路径
func (s *Store) UpdateCertificatePaths(ctx context.Context, certID int64, certPath, keyPath string) error {
	res, err := s.db.ExecContext(ctx, `
UPDATE certificates SET cert_path = ?, key_path = ?, updated_at = ? WHERE id = ?`,
		certPath, keyPath, time.Now().UTC(), certID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// RestoreSnapshot 在单个事务内按 merge 或 replace 模式还原数据
func (s *Store) RestoreSnapshot(ctx context.Context, params RestoreTxParams) (*RestoreTxResult, error) {
	mode := strings.ToLower(strings.TrimSpace(params.Mode))
	if mode != "replace" {
		mode = "merge"
	}

	if mode == "replace" && params.RestoreUsers {
		if !hasEnabledAdminWithPassword(params.Users) {
			return nil, errors.New("全量还原用户账号失败：备份中至少需要包含 1 个已启用且包含有效密码哈希的管理员账号（防自锁保护）")
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res := &RestoreTxResult{
		CertIDMap: make(map[int64]int64),
		Warnings:  []string{},
	}

	if mode == "replace" {
		if err := s.restoreReplaceTx(ctx, tx, params, res); err != nil {
			return nil, err
		}
	} else {
		if err := s.restoreMergeTx(ctx, tx, params, res); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("提交恢复事务失败: %w", err)
	}
	return res, nil
}

func (s *Store) restoreReplaceTx(ctx context.Context, tx *sql.Tx, params RestoreTxParams, res *RestoreTxResult) error {
	now := time.Now().UTC()

	// 若清空重建用户但未选中还原个人偏好，先备份内存中的现有个人偏好以防级联删除
	var preservedPrefs []PortalPrefRow
	if params.RestoreUsers && !params.RestorePortalPrefs {
		existingPrefs, err := listPortalPrefsTx(ctx, tx)
		if err != nil {
			return err
		}
		preservedPrefs = existingPrefs
	}

	// 1. 用户账号（全量替换并保全当前管理员会话）
	if params.RestoreUsers {
		if _, err := tx.ExecContext(ctx, `DELETE FROM users`); err != nil {
			return fmt.Errorf("清空 users 表失败: %w", err)
		}
		var restoredAdminID int64
		for _, u := range params.Users {
			if strings.TrimSpace(u.Username) == "" || strings.TrimSpace(u.PasswordHash) == "" {
				res.Counts.Users.Skipped++
				res.Warnings = append(res.Warnings, fmt.Sprintf("用户 %q 缺少密码哈希，已跳过", u.Username))
				continue
			}
			displayName := u.DisplayName
			if displayName == "" {
				displayName = u.Username
			}
			recCodes := u.RecoveryCodesJSON
			if recCodes == "" {
				recCodes = "[]"
			}
			createdAt := nonZeroTime(u.CreatedAt, now)
			updatedAt := nonZeroTime(u.UpdatedAt, now)
			var newID int64
			if u.ID > 0 {
				_, err := tx.ExecContext(ctx, `
INSERT INTO users (id, username, display_name, email, email_verified, password_hash, role, totp_secret_enc, totp_enabled, recovery_codes_json, enabled, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					u.ID, u.Username, displayName, normalizeEmail(u.Email), boolToInt(u.EmailVerified && normalizeEmail(u.Email) != ""), u.PasswordHash, normalizeRole(u.Role), u.TOTPSecretEnc,
					boolToInt(u.TOTPEnabled), recCodes, boolToInt(u.Enabled), createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原用户 %q 失败: %w", u.Username, err)
				}
				newID = u.ID
			} else {
				execRes, err := tx.ExecContext(ctx, `
INSERT INTO users (username, display_name, email, email_verified, password_hash, role, totp_secret_enc, totp_enabled, recovery_codes_json, enabled, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					u.Username, displayName, normalizeEmail(u.Email), boolToInt(u.EmailVerified && normalizeEmail(u.Email) != ""), u.PasswordHash, normalizeRole(u.Role), u.TOTPSecretEnc,
					boolToInt(u.TOTPEnabled), recCodes, boolToInt(u.Enabled), createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原用户 %q 失败: %w", u.Username, err)
				}
				newID, _ = execRes.LastInsertId()
			}
			res.Counts.Users.Created++
			if u.Username == params.CurrentUsername && normalizeRole(u.Role) == models.RoleAdmin && u.Enabled {
				restoredAdminID = newID
			}
		}
		if err := syncSQLiteSequenceTx(ctx, tx, "users"); err != nil {
			return err
		}

		if restoredAdminID > 0 && params.CurrentSession != nil {
			_, err := tx.ExecContext(ctx, `
INSERT INTO sessions (token_hash, user_id, pending_2fa, client_ip, user_agent, expires_at, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
				params.CurrentSession.TokenHash, restoredAdminID, boolToInt(params.CurrentSession.Pending2FA),
				params.CurrentSession.ClientIP, params.CurrentSession.UserAgent,
				params.CurrentSession.ExpiresAt.UTC(), nonZeroTime(params.CurrentSession.CreatedAt, now))
			if err != nil {
				return fmt.Errorf("重建当前管理员会话失败: %w", err)
			}
		} else {
			res.ReauthRequired = true
		}

		// 若未选中导入个人偏好，恢复原有同名用户偏好
		if !params.RestorePortalPrefs && len(preservedPrefs) > 0 {
			usernameMap, err := loadUsernameIDMapTx(ctx, tx)
			if err != nil {
				return err
			}
			for _, p := range preservedPrefs {
				if uid, ok := usernameMap[p.Username]; ok {
					_, _ = tx.ExecContext(ctx, `
INSERT INTO user_portal_prefs (user_id, data_json, updated_at) VALUES (?, ?, ?)
ON CONFLICT(user_id) DO UPDATE SET data_json = excluded.data_json, updated_at = excluded.updated_at`,
						uid, p.DataJSON, nonZeroTime(p.UpdatedAt, now))
				}
			}
		}
	}

	// 2. 个人导航偏好
	if params.RestorePortalPrefs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM user_portal_prefs`); err != nil {
			return fmt.Errorf("清空 user_portal_prefs 表失败: %w", err)
		}
		usernameMap, err := loadUsernameIDMapTx(ctx, tx)
		if err != nil {
			return err
		}
		existingUserIDs, err := loadExistingIDSetTx(ctx, tx, "users")
		if err != nil {
			return err
		}
		for _, p := range params.PortalPrefs {
			targetUID := int64(0)
			if p.Username != "" {
				if uid, ok := usernameMap[p.Username]; ok {
					targetUID = uid
				}
			}
			if targetUID == 0 && p.UserID > 0 && existingUserIDs[p.UserID] {
				targetUID = p.UserID
			}
			if targetUID == 0 {
				res.Counts.PortalPrefs.Skipped++
				res.Warnings = append(res.Warnings, fmt.Sprintf("个人偏好（用户 %q）未找到对应账号，已跳过", p.Username))
				continue
			}
			_, err := tx.ExecContext(ctx, `
INSERT INTO user_portal_prefs (user_id, data_json, updated_at)
VALUES (?, ?, ?)
ON CONFLICT(user_id) DO UPDATE SET data_json = excluded.data_json, updated_at = excluded.updated_at`,
				targetUID, p.DataJSON, nonZeroTime(p.UpdatedAt, now))
			if err != nil {
				return fmt.Errorf("还原用户 %q 个人偏好失败: %w", p.Username, err)
			}
			res.Counts.PortalPrefs.Created++
		}
	}

	// 3. 基础设施（DNS 凭证、SSL 证书、路由器、托管规则）
	if params.RestoreInfra {
		if _, err := tx.ExecContext(ctx, `DELETE FROM dns_credentials`); err != nil {
			return fmt.Errorf("清空 dns_credentials 表失败: %w", err)
		}
		for _, c := range params.DNSCredentials {
			if !c.HasSecret {
				res.Warnings = append(res.Warnings, fmt.Sprintf("DNS 凭证「%s」不含敏感密钥，已保留元数据，请重新录入密钥", c.Name))
			}
			maskedBytes, _ := json.Marshal(c.ConfigMasked)
			createdAt := nonZeroTime(c.CreatedAt, now)
			updatedAt := nonZeroTime(c.UpdatedAt, now)
			if c.ID > 0 {
				_, err := tx.ExecContext(ctx, `
INSERT INTO dns_credentials (id, name, provider, config_enc, config_masked_json, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)`,
					c.ID, c.Name, c.Provider, c.ConfigEnc, string(maskedBytes), createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原 DNS 凭证「%s」失败: %w", c.Name, err)
				}
			} else {
				_, err := tx.ExecContext(ctx, `
INSERT INTO dns_credentials (name, provider, config_enc, config_masked_json, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)`,
					c.Name, c.Provider, c.ConfigEnc, string(maskedBytes), createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原 DNS 凭证「%s」失败: %w", c.Name, err)
				}
			}
			res.Counts.DNSCredentials.Created++
		}
		if err := syncSQLiteSequenceTx(ctx, tx, "dns_credentials"); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM certificates`); err != nil {
			return fmt.Errorf("清空 certificates 表失败: %w", err)
		}
		for _, cert := range params.Certificates {
			domainsJSON := cert.DomainsJSON
			if domainsJSON == "" {
				b, _ := json.Marshal(cert.Domains)
				domainsJSON = string(b)
			}
			if domainsJSON == "" {
				domainsJSON = "[]"
			}
			createdAt := nonZeroTime(cert.CreatedAt, now)
			updatedAt := nonZeroTime(cert.UpdatedAt, now)
			var finalID int64
			if cert.ID > 0 {
				_, err := tx.ExecContext(ctx, `
INSERT INTO certificates (id, name, domains_json, dns_credential_id, ca_provider, cert_path, key_path, issuer, expires_at, auto_renew, status, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					cert.ID, cert.Name, domainsJSON, cert.DNSCredentialID, cert.CAProvider, cert.CertPath, cert.KeyPath,
					cert.Issuer, cert.ExpiresAt, boolToInt(cert.AutoRenew), cert.Status, cert.LastError, createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原证书「%s」失败: %w", cert.Name, err)
				}
				finalID = cert.ID
			} else {
				execRes, err := tx.ExecContext(ctx, `
INSERT INTO certificates (name, domains_json, dns_credential_id, ca_provider, cert_path, key_path, issuer, expires_at, auto_renew, status, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					cert.Name, domainsJSON, cert.DNSCredentialID, cert.CAProvider, cert.CertPath, cert.KeyPath,
					cert.Issuer, cert.ExpiresAt, boolToInt(cert.AutoRenew), cert.Status, cert.LastError, createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原证书「%s」失败: %w", cert.Name, err)
				}
				finalID, _ = execRes.LastInsertId()
			}
			if cert.ID > 0 {
				res.CertIDMap[cert.ID] = finalID
			}
			res.Counts.Certificates.Created++
		}
		if err := syncSQLiteSequenceTx(ctx, tx, "certificates"); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM router_configs`); err != nil {
			return fmt.Errorf("清空 router_configs 表失败: %w", err)
		}
		for _, r := range params.Routers {
			if !r.HasSecret {
				res.Warnings = append(res.Warnings, fmt.Sprintf("路由器「%s」不含认证凭据，已保留元数据，请重新填写密钥", r.Name))
			}
			createdAt := nonZeroTime(r.CreatedAt, now)
			updatedAt := nonZeroTime(r.UpdatedAt, now)
			if r.ID > 0 {
				_, err := tx.ExecContext(ctx, `
INSERT INTO router_configs (id, name, type, endpoint, auth_enc, auth_masked, wan_interface, insecure_skip_verify, enabled, is_default, last_sync_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					r.ID, r.Name, r.Type, r.Endpoint, r.AuthEnc, r.AuthMasked, r.WANInterface,
					boolToInt(r.InsecureSkipVerify), boolToInt(r.Enabled), boolToInt(r.IsDefault), r.LastSyncAt, createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原路由器「%s」失败: %w", r.Name, err)
				}
			} else {
				_, err := tx.ExecContext(ctx, `
INSERT INTO router_configs (name, type, endpoint, auth_enc, auth_masked, wan_interface, insecure_skip_verify, enabled, is_default, last_sync_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					r.Name, r.Type, r.Endpoint, r.AuthEnc, r.AuthMasked, r.WANInterface,
					boolToInt(r.InsecureSkipVerify), boolToInt(r.Enabled), boolToInt(r.IsDefault), r.LastSyncAt, createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原路由器「%s」失败: %w", r.Name, err)
				}
			}
			res.Counts.Routers.Created++
		}
		if err := syncSQLiteSequenceTx(ctx, tx, "router_configs"); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM managed_rules`); err != nil {
			return fmt.Errorf("清空 managed_rules 表失败: %w", err)
		}
		for _, rule := range params.ManagedRules {
			createdAt := nonZeroTime(rule.CreatedAt, now)
			updatedAt := nonZeroTime(rule.UpdatedAt, now)
			if rule.ID > 0 {
				_, err := tx.ExecContext(ctx, `
INSERT INTO managed_rules (id, router_id, wan_port, proto, target_ip, target_port, dnat_rule_id, filter_rule_id, description, sync_status, last_checked_at, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					rule.ID, rule.RouterID, rule.WANPort, rule.Proto, rule.TargetIP, rule.TargetPort,
					rule.DNATRuleID, rule.FilterRuleID, rule.Description, rule.SyncStatus, rule.LastCheckedAt, rule.LastError, createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原托管规则 #%d 失败: %w", rule.ID, err)
				}
			} else {
				_, err := tx.ExecContext(ctx, `
INSERT INTO managed_rules (router_id, wan_port, proto, target_ip, target_port, dnat_rule_id, filter_rule_id, description, sync_status, last_checked_at, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					rule.RouterID, rule.WANPort, rule.Proto, rule.TargetIP, rule.TargetPort,
					rule.DNATRuleID, rule.FilterRuleID, rule.Description, rule.SyncStatus, rule.LastCheckedAt, rule.LastError, createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原托管规则失败: %w", err)
				}
			}
			res.Counts.ManagedRules.Created++
		}
		if err := syncSQLiteSequenceTx(ctx, tx, "managed_rules"); err != nil {
			return err
		}
	}

	// 4. 全局系统设置
	if params.RestoreSettings && params.Settings != nil {
		if err := saveSettingsTx(ctx, tx, params.Settings); err != nil {
			return fmt.Errorf("还原系统设置失败: %w", err)
		}
		res.Counts.SettingsUpdated = true
	}

	// 5. 应用与服务
	if params.RestoreServices {
		if _, err := tx.ExecContext(ctx, `DELETE FROM services`); err != nil {
			return fmt.Errorf("清空 services 表失败: %w", err)
		}
		for i := range params.Services {
			svc := params.Services[i]
			applyServiceDefaults(&svc)
			createdAt := nonZeroTime(svc.CreatedAt, now)
			updatedAt := nonZeroTime(svc.UpdatedAt, now)
			if svc.ID > 0 {
				_, err := tx.ExecContext(ctx, `
INSERT INTO services (
	id, name, group_name, description, icon, sort_order, visibility, lan_url, external_url, expose_wan,
	protocol, l4_proto, l4_direct_forward, domain, wan_port, listen_port, upstream_host, upstream_port, upstream_scheme, extra_ports_json, path_routes_json, endpoints_json,
	cert_id, force_https, websocket_enabled, real_ip_enabled, client_max_body_size, custom_nginx_config,
	router_id, status, last_error, health_status, health_latency_ms, health_checked_at, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					svc.ID, svc.Name, svc.GroupName, svc.Description, svc.Icon, svc.SortOrder, svc.Visibility, svc.LANURL, svc.ExternalURL, boolToInt(svc.ExposeWAN),
					svc.Protocol, svc.L4Proto, boolToInt(svc.L4DirectForward), svc.Domain, svc.WANPort, svc.ListenPort, svc.UpstreamHost, svc.UpstreamPort, svc.UpstreamScheme, svc.ExtraPortsJSON, svc.PathRoutesJSON, svc.EndpointsJSON,
					svc.CertID, boolToInt(svc.ForceHTTPS), boolToInt(svc.WebSocketEnabled), boolToInt(svc.RealIPEnabled), svc.ClientMaxBodySize, svc.CustomNginxConfig,
					svc.RouterID, svc.Status, svc.LastError, svc.HealthStatus, svc.HealthLatencyMs, svc.HealthCheckedAt, createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原服务「%s」失败: %w", svc.Name, err)
				}
			} else {
				_, err := tx.ExecContext(ctx, `
INSERT INTO services (
	name, group_name, description, icon, sort_order, visibility, lan_url, external_url, expose_wan,
	protocol, l4_proto, l4_direct_forward, domain, wan_port, listen_port, upstream_host, upstream_port, upstream_scheme, extra_ports_json, path_routes_json, endpoints_json,
	cert_id, force_https, websocket_enabled, real_ip_enabled, client_max_body_size, custom_nginx_config,
	router_id, status, last_error, health_status, health_latency_ms, health_checked_at, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					svc.Name, svc.GroupName, svc.Description, svc.Icon, svc.SortOrder, svc.Visibility, svc.LANURL, svc.ExternalURL, boolToInt(svc.ExposeWAN),
					svc.Protocol, svc.L4Proto, boolToInt(svc.L4DirectForward), svc.Domain, svc.WANPort, svc.ListenPort, svc.UpstreamHost, svc.UpstreamPort, svc.UpstreamScheme, svc.ExtraPortsJSON, svc.PathRoutesJSON, svc.EndpointsJSON,
					svc.CertID, boolToInt(svc.ForceHTTPS), boolToInt(svc.WebSocketEnabled), boolToInt(svc.RealIPEnabled), svc.ClientMaxBodySize, svc.CustomNginxConfig,
					svc.RouterID, svc.Status, svc.LastError, svc.HealthStatus, svc.HealthLatencyMs, svc.HealthCheckedAt, createdAt, updatedAt)
				if err != nil {
					return fmt.Errorf("还原服务「%s」失败: %w", svc.Name, err)
				}
			}
			res.Counts.Services.Created++
		}
		if err := syncSQLiteSequenceTx(ctx, tx, "services"); err != nil {
			return err
		}
	}

	// 6. 审计日志
	if params.RestoreAuditLogs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM audit_logs`); err != nil {
			return fmt.Errorf("清空 audit_logs 表失败: %w", err)
		}
		for _, l := range params.AuditLogs {
			detail := l.DetailJSON
			if detail == "" {
				detail = "{}"
			}
			status := l.Status
			if status == "" {
				status = models.AuditSuccess
			}
			createdAt := nonZeroTime(l.CreatedAt, now)
			if l.ID > 0 {
				_, err := tx.ExecContext(ctx, `
INSERT INTO audit_logs (id, user_id, username, action, target_type, target_id, client_ip, status, detail_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					l.ID, l.UserID, l.Username, l.Action, l.TargetType, l.TargetID, l.ClientIP, status, detail, createdAt)
				if err != nil {
					return fmt.Errorf("还原审计日志 #%d 失败: %w", l.ID, err)
				}
			} else {
				_, err := tx.ExecContext(ctx, `
INSERT INTO audit_logs (user_id, username, action, target_type, target_id, client_ip, status, detail_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					l.UserID, l.Username, l.Action, l.TargetType, l.TargetID, l.ClientIP, status, detail, createdAt)
				if err != nil {
					return fmt.Errorf("还原审计日志失败: %w", err)
				}
			}
			res.Counts.AuditLogs.Created++
		}
		if err := syncSQLiteSequenceTx(ctx, tx, "audit_logs"); err != nil {
			return err
		}
	}

	return nil
}

func (s *Store) restoreMergeTx(ctx context.Context, tx *sql.Tx, params RestoreTxParams, res *RestoreTxResult) error {
	now := time.Now().UTC()

	usernameToID, err := loadUsernameIDMapTx(ctx, tx)
	if err != nil {
		return err
	}
	dnsCredIDMap := make(map[int64]int64)
	certIDMap := make(map[int64]int64)
	routerIDMap := make(map[int64]int64)

	// 1. 合并用户账号（绝不覆盖当前操作管理员）
	if params.RestoreUsers {
		for _, u := range params.Users {
			uname := strings.TrimSpace(u.Username)
			if uname == "" {
				res.Counts.Users.Skipped++
				continue
			}
			if uname == params.CurrentUsername {
				res.Counts.Users.Skipped++
				continue
			}
			existingID, exists := usernameToID[uname]
			if !exists {
				if strings.TrimSpace(u.PasswordHash) == "" {
					res.Counts.Users.Skipped++
					res.Warnings = append(res.Warnings, fmt.Sprintf("用户 %q 不包含密码哈希，无法新建，已跳过", uname))
					continue
				}
				displayName := u.DisplayName
				if displayName == "" {
					displayName = uname
				}
				recCodes := u.RecoveryCodesJSON
				if recCodes == "" {
					recCodes = "[]"
				}
				execRes, err := tx.ExecContext(ctx, `
INSERT INTO users (username, display_name, email, email_verified, password_hash, role, totp_secret_enc, totp_enabled, recovery_codes_json, enabled, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					uname, displayName, normalizeEmail(u.Email), boolToInt(u.EmailVerified && normalizeEmail(u.Email) != ""), u.PasswordHash, normalizeRole(u.Role), u.TOTPSecretEnc,
					boolToInt(u.TOTPEnabled), recCodes, boolToInt(u.Enabled), nonZeroTime(u.CreatedAt, now), now)
				if err != nil {
					return fmt.Errorf("合并创建用户 %q 失败: %w", uname, err)
				}
				newID, _ := execRes.LastInsertId()
				usernameToID[uname] = newID
				res.Counts.Users.Created++
			} else if params.OverwriteExisting {
				displayName := u.DisplayName
				if displayName == "" {
					displayName = uname
				}
				normEmail := normalizeEmail(u.Email)
				if _, err := tx.ExecContext(ctx, `
UPDATE users SET display_name = ?, email = ?, email_verified = ?, role = ?, enabled = ?, updated_at = ? WHERE id = ?`,
					displayName, normEmail, boolToInt(u.EmailVerified && normEmail != ""), normalizeRole(u.Role), boolToInt(u.Enabled), now, existingID); err != nil {
					return fmt.Errorf("更新用户 %q 失败: %w", uname, err)
				}
				if strings.TrimSpace(u.PasswordHash) != "" {
					if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, u.PasswordHash, existingID); err != nil {
						return err
					}
				}
				if u.TOTPEnabled && u.TOTPSecretEnc != "" {
					recCodes := u.RecoveryCodesJSON
					if recCodes == "" {
						recCodes = "[]"
					}
					if _, err := tx.ExecContext(ctx, `UPDATE users SET totp_secret_enc = ?, totp_enabled = 1, recovery_codes_json = ? WHERE id = ?`,
						u.TOTPSecretEnc, recCodes, existingID); err != nil {
						return err
					}
				}
				res.Counts.Users.Updated++
			} else {
				res.Counts.Users.Skipped++
			}
		}
	}

	// 2. 合并个人导航偏好
	if params.RestorePortalPrefs {
		for _, p := range params.PortalPrefs {
			uid, ok := usernameToID[strings.TrimSpace(p.Username)]
			if !ok {
				res.Counts.PortalPrefs.Skipped++
				res.Warnings = append(res.Warnings, fmt.Sprintf("个人偏好（用户 %q）未找到匹配账号，已跳过", p.Username))
				continue
			}
			_, err := tx.ExecContext(ctx, `
INSERT INTO user_portal_prefs (user_id, data_json, updated_at)
VALUES (?, ?, ?)
ON CONFLICT(user_id) DO UPDATE SET data_json = excluded.data_json, updated_at = excluded.updated_at`,
				uid, p.DataJSON, nonZeroTime(p.UpdatedAt, now))
			if err != nil {
				return fmt.Errorf("合并用户 %q 个人偏好失败: %w", p.Username, err)
			}
			res.Counts.PortalPrefs.Updated++
		}
	}

	// 3. 合并基础设施（DNS 凭证 -> 证书 -> 路由器 -> 托管规则）
	if params.RestoreInfra {
		existingCreds, err := listDNSCredentialsTx(ctx, tx)
		if err != nil {
			return err
		}
		credKeyMap := make(map[string]int64, len(existingCreds))
		for _, c := range existingCreds {
			credKeyMap[strings.ToLower(strings.TrimSpace(c.Name))+"\x00"+strings.ToLower(strings.TrimSpace(c.Provider))] = c.ID
		}

		for _, c := range params.DNSCredentials {
			key := strings.ToLower(strings.TrimSpace(c.Name)) + "\x00" + strings.ToLower(strings.TrimSpace(c.Provider))
			existingID, exists := credKeyMap[key]
			if !exists {
				if !c.HasSecret {
					res.Counts.DNSCredentials.Skipped++
					res.Warnings = append(res.Warnings, fmt.Sprintf("DNS 凭证「%s」不含敏感密钥且目标库不存在，已跳过", c.Name))
					continue
				}
				maskedBytes, _ := json.Marshal(c.ConfigMasked)
				execRes, err := tx.ExecContext(ctx, `
INSERT INTO dns_credentials (name, provider, config_enc, config_masked_json, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)`,
					c.Name, c.Provider, c.ConfigEnc, string(maskedBytes), nonZeroTime(c.CreatedAt, now), now)
				if err != nil {
					return fmt.Errorf("合并创建 DNS 凭证「%s」失败: %w", c.Name, err)
				}
				newID, _ := execRes.LastInsertId()
				credKeyMap[key] = newID
				if c.ID > 0 {
					dnsCredIDMap[c.ID] = newID
				}
				res.Counts.DNSCredentials.Created++
			} else {
				if c.ID > 0 {
					dnsCredIDMap[c.ID] = existingID
				}
				if params.OverwriteExisting && c.HasSecret {
					maskedBytes, _ := json.Marshal(c.ConfigMasked)
					if _, err := tx.ExecContext(ctx, `
UPDATE dns_credentials SET config_enc = ?, config_masked_json = ?, updated_at = ? WHERE id = ?`,
						c.ConfigEnc, string(maskedBytes), now, existingID); err != nil {
						return fmt.Errorf("更新 DNS 凭证「%s」失败: %w", c.Name, err)
					}
					res.Counts.DNSCredentials.Updated++
				} else {
					res.Counts.DNSCredentials.Skipped++
				}
			}
		}

		existingCredIDs, err := loadExistingIDSetTx(ctx, tx, "dns_credentials")
		if err != nil {
			return err
		}
		existingCerts, err := listCertificatesTx(ctx, tx)
		if err != nil {
			return err
		}
		certByName := make(map[string]int64, len(existingCerts))
		certByDomains := make(map[string]int64, len(existingCerts))
		for _, ec := range existingCerts {
			certByName[strings.ToLower(strings.TrimSpace(ec.Name))] = ec.ID
			certByDomains[canonicalDomainsKey(ec.Domains)] = ec.ID
		}

		for _, cert := range params.Certificates {
			mappedCredID := int64(0)
			if cert.DNSCredentialID > 0 {
				if id, ok := dnsCredIDMap[cert.DNSCredentialID]; ok {
					mappedCredID = id
				} else if existingCredIDs[cert.DNSCredentialID] {
					mappedCredID = cert.DNSCredentialID
				}
			}
			domainsJSON := cert.DomainsJSON
			if domainsJSON == "" {
				b, _ := json.Marshal(cert.Domains)
				domainsJSON = string(b)
			}
			if domainsJSON == "" {
				domainsJSON = "[]"
			}
			nameKey := strings.ToLower(strings.TrimSpace(cert.Name))
			domKey := canonicalDomainsKey(cert.Domains)

			existingID, exists := certByName[nameKey]
			if !exists && domKey != "" {
				existingID, exists = certByDomains[domKey]
			}
			if !exists {
				execRes, err := tx.ExecContext(ctx, `
INSERT INTO certificates (name, domains_json, dns_credential_id, ca_provider, cert_path, key_path, issuer, expires_at, auto_renew, status, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					cert.Name, domainsJSON, mappedCredID, cert.CAProvider, cert.CertPath, cert.KeyPath,
					cert.Issuer, cert.ExpiresAt, boolToInt(cert.AutoRenew), cert.Status, cert.LastError, nonZeroTime(cert.CreatedAt, now), now)
				if err != nil {
					return fmt.Errorf("合并创建证书「%s」失败: %w", cert.Name, err)
				}
				newID, _ := execRes.LastInsertId()
				certByName[nameKey] = newID
				if domKey != "" {
					certByDomains[domKey] = newID
				}
				if cert.ID > 0 {
					certIDMap[cert.ID] = newID
					res.CertIDMap[cert.ID] = newID
				}
				res.Counts.Certificates.Created++
			} else {
				if cert.ID > 0 {
					certIDMap[cert.ID] = existingID
				}
				if params.OverwriteExisting {
					if _, err := tx.ExecContext(ctx, `
UPDATE certificates SET name = ?, domains_json = ?, dns_credential_id = ?, ca_provider = ?, issuer = ?, expires_at = ?, auto_renew = ?, status = ?, last_error = ?, updated_at = ?
WHERE id = ?`,
						cert.Name, domainsJSON, mappedCredID, cert.CAProvider, cert.Issuer, cert.ExpiresAt,
						boolToInt(cert.AutoRenew), cert.Status, cert.LastError, now, existingID); err != nil {
						return fmt.Errorf("更新证书「%s」失败: %w", cert.Name, err)
					}
					if cert.ID > 0 {
						res.CertIDMap[cert.ID] = existingID
					}
					res.Counts.Certificates.Updated++
				} else {
					res.Counts.Certificates.Skipped++
				}
			}
		}

		existingRouters, err := listRoutersTx(ctx, tx)
		if err != nil {
			return err
		}
		routerKeyMap := make(map[string]int64, len(existingRouters))
		hasDefaultRouter := false
		for _, er := range existingRouters {
			routerKeyMap[strings.ToLower(strings.TrimSpace(er.Name))+"\x00"+strings.ToLower(strings.TrimSpace(er.Endpoint))] = er.ID
			if er.IsDefault {
				hasDefaultRouter = true
			}
		}

		for _, r := range params.Routers {
			key := strings.ToLower(strings.TrimSpace(r.Name)) + "\x00" + strings.ToLower(strings.TrimSpace(r.Endpoint))
			existingID, exists := routerKeyMap[key]
			if !exists {
				if !r.HasSecret {
					res.Counts.Routers.Skipped++
					res.Warnings = append(res.Warnings, fmt.Sprintf("路由器「%s」不含认证凭据且目标库不存在，已跳过", r.Name))
					continue
				}
				isDefault := r.IsDefault && !hasDefaultRouter
				if isDefault {
					hasDefaultRouter = true
				}
				execRes, err := tx.ExecContext(ctx, `
INSERT INTO router_configs (name, type, endpoint, auth_enc, auth_masked, wan_interface, insecure_skip_verify, enabled, is_default, last_sync_at, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					r.Name, r.Type, r.Endpoint, r.AuthEnc, r.AuthMasked, r.WANInterface,
					boolToInt(r.InsecureSkipVerify), boolToInt(r.Enabled), boolToInt(isDefault), r.LastSyncAt, nonZeroTime(r.CreatedAt, now), now)
				if err != nil {
					return fmt.Errorf("合并创建路由器「%s」失败: %w", r.Name, err)
				}
				newID, _ := execRes.LastInsertId()
				routerKeyMap[key] = newID
				if r.ID > 0 {
					routerIDMap[r.ID] = newID
				}
				res.Counts.Routers.Created++
			} else {
				if r.ID > 0 {
					routerIDMap[r.ID] = existingID
				}
				if params.OverwriteExisting && r.HasSecret {
					if _, err := tx.ExecContext(ctx, `
UPDATE router_configs SET type = ?, auth_enc = ?, auth_masked = ?, wan_interface = ?, insecure_skip_verify = ?, enabled = ?, updated_at = ? WHERE id = ?`,
						r.Type, r.AuthEnc, r.AuthMasked, r.WANInterface, boolToInt(r.InsecureSkipVerify), boolToInt(r.Enabled), now, existingID); err != nil {
						return fmt.Errorf("更新路由器「%s」失败: %w", r.Name, err)
					}
					res.Counts.Routers.Updated++
				} else {
					res.Counts.Routers.Skipped++
				}
			}
		}

		existingRouterIDs, err := loadExistingIDSetTx(ctx, tx, "router_configs")
		if err != nil {
			return err
		}
		for _, rule := range params.ManagedRules {
			targetRouterID := int64(0)
			if id, ok := routerIDMap[rule.RouterID]; ok {
				targetRouterID = id
			} else if existingRouterIDs[rule.RouterID] {
				targetRouterID = rule.RouterID
			}
			if targetRouterID == 0 {
				res.Counts.ManagedRules.Skipped++
				continue
			}
			var existingRuleID int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM managed_rules WHERE router_id = ? AND proto = ? AND wan_port = ?`,
				targetRouterID, rule.Proto, rule.WANPort).Scan(&existingRuleID)
			if errors.Is(err, sql.ErrNoRows) {
				_, err = tx.ExecContext(ctx, `
INSERT INTO managed_rules (router_id, wan_port, proto, target_ip, target_port, dnat_rule_id, filter_rule_id, description, sync_status, last_checked_at, last_error, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					targetRouterID, rule.WANPort, rule.Proto, rule.TargetIP, rule.TargetPort,
					rule.DNATRuleID, rule.FilterRuleID, rule.Description, rule.SyncStatus, rule.LastCheckedAt, rule.LastError, nonZeroTime(rule.CreatedAt, now), now)
				if err != nil {
					return fmt.Errorf("合并托管规则失败: %w", err)
				}
				res.Counts.ManagedRules.Created++
			} else if err == nil {
				if params.OverwriteExisting {
					_, err = tx.ExecContext(ctx, `
UPDATE managed_rules SET target_ip = ?, target_port = ?, dnat_rule_id = ?, filter_rule_id = ?, description = ?, sync_status = ?, last_checked_at = ?, last_error = ?, updated_at = ?
WHERE id = ?`,
						rule.TargetIP, rule.TargetPort, rule.DNATRuleID, rule.FilterRuleID, rule.Description,
						rule.SyncStatus, rule.LastCheckedAt, rule.LastError, now, existingRuleID)
					if err != nil {
						return fmt.Errorf("更新托管规则失败: %w", err)
					}
					res.Counts.ManagedRules.Updated++
				} else {
					res.Counts.ManagedRules.Skipped++
				}
			} else {
				return err
			}
		}
	}

	// 4. 合并系统设置
	if params.RestoreSettings && params.Settings != nil {
		settingsCopy := *params.Settings
		if settingsCopy.DefaultDNSCredentialID > 0 {
			if id, ok := dnsCredIDMap[settingsCopy.DefaultDNSCredentialID]; ok {
				settingsCopy.DefaultDNSCredentialID = id
			} else {
				existingCredIDs, err := loadExistingIDSetTx(ctx, tx, "dns_credentials")
				if err != nil {
					return err
				}
				if !existingCredIDs[settingsCopy.DefaultDNSCredentialID] {
					settingsCopy.DefaultDNSCredentialID = 0
				}
			}
		}
		if err := saveSettingsTx(ctx, tx, &settingsCopy); err != nil {
			return fmt.Errorf("合并系统设置失败: %w", err)
		}
		res.Counts.SettingsUpdated = true
	}

	// 5. 合并应用与服务（按名称去重，重映射 cert_id / router_id）
	if params.RestoreServices {
		existingCertIDs, err := loadExistingIDSetTx(ctx, tx, "certificates")
		if err != nil {
			return err
		}
		existingRouterIDs, err := loadExistingIDSetTx(ctx, tx, "router_configs")
		if err != nil {
			return err
		}
		existingServices, err := listServicesTx(ctx, tx)
		if err != nil {
			return err
		}
		serviceByName := make(map[string]int64, len(existingServices))
		for _, es := range existingServices {
			serviceByName[strings.ToLower(strings.TrimSpace(es.Name))] = es.ID
		}

		for i := range params.Services {
			svc := params.Services[i]
			applyServiceDefaults(&svc)

			if svc.CertID > 0 {
				if mapped, ok := certIDMap[svc.CertID]; ok {
					svc.CertID = mapped
				} else if !existingCertIDs[svc.CertID] {
					res.Warnings = append(res.Warnings, fmt.Sprintf("服务「%s」原关联的证书 #%d 在目标库不存在，已重置为未指定", svc.Name, svc.CertID))
					svc.CertID = 0
				}
			}
			if svc.RouterID > 0 {
				if mapped, ok := routerIDMap[svc.RouterID]; ok {
					svc.RouterID = mapped
				} else if !existingRouterIDs[svc.RouterID] {
					res.Warnings = append(res.Warnings, fmt.Sprintf("服务「%s」原关联的路由器 #%d 在目标库不存在，已重置为未指定", svc.Name, svc.RouterID))
					svc.RouterID = 0
				}
			}
			for j := range svc.Endpoints {
				ep := &svc.Endpoints[j]
				if ep.CertID > 0 {
					if mapped, ok := certIDMap[ep.CertID]; ok {
						ep.CertID = mapped
					} else if !existingCertIDs[ep.CertID] {
						res.Warnings = append(res.Warnings, fmt.Sprintf("服务「%s」子业务原关联的证书 #%d 在目标库不存在，已重置为未指定", svc.Name, ep.CertID))
						ep.CertID = 0
					}
				}
				if ep.RouterID > 0 {
					if mapped, ok := routerIDMap[ep.RouterID]; ok {
						ep.RouterID = mapped
					} else if !existingRouterIDs[ep.RouterID] {
						res.Warnings = append(res.Warnings, fmt.Sprintf("服务「%s」子业务原关联的路由器 #%d 在目标库不存在，已重置为未指定", svc.Name, ep.RouterID))
						ep.RouterID = 0
					}
				}
			}
			applyServiceDefaults(&svc)

			nameKey := strings.ToLower(strings.TrimSpace(svc.Name))
			existingID, exists := serviceByName[nameKey]
			if !exists {
				execRes, err := tx.ExecContext(ctx, `
INSERT INTO services (
	name, group_name, description, icon, sort_order, visibility, lan_url, external_url, expose_wan,
	protocol, l4_proto, l4_direct_forward, domain, wan_port, listen_port, upstream_host, upstream_port, upstream_scheme, extra_ports_json, path_routes_json, endpoints_json,
	cert_id, force_https, websocket_enabled, real_ip_enabled, client_max_body_size, custom_nginx_config,
	router_id, status, last_error, health_status, health_latency_ms, health_checked_at, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					svc.Name, svc.GroupName, svc.Description, svc.Icon, svc.SortOrder, svc.Visibility, svc.LANURL, svc.ExternalURL, boolToInt(svc.ExposeWAN),
					svc.Protocol, svc.L4Proto, boolToInt(svc.L4DirectForward), svc.Domain, svc.WANPort, svc.ListenPort, svc.UpstreamHost, svc.UpstreamPort, svc.UpstreamScheme, svc.ExtraPortsJSON, svc.PathRoutesJSON, svc.EndpointsJSON,
					svc.CertID, boolToInt(svc.ForceHTTPS), boolToInt(svc.WebSocketEnabled), boolToInt(svc.RealIPEnabled), svc.ClientMaxBodySize, svc.CustomNginxConfig,
					svc.RouterID, svc.Status, svc.LastError, svc.HealthStatus, svc.HealthLatencyMs, svc.HealthCheckedAt, nonZeroTime(svc.CreatedAt, now), now)
				if err != nil {
					return fmt.Errorf("合并创建服务「%s」失败: %w", svc.Name, err)
				}
				newID, _ := execRes.LastInsertId()
				serviceByName[nameKey] = newID
				res.Counts.Services.Created++
			} else if params.OverwriteExisting {
				_, err := tx.ExecContext(ctx, `
UPDATE services SET
	group_name = ?, description = ?, icon = ?, sort_order = ?, visibility = ?, lan_url = ?, external_url = ?, expose_wan = ?,
	protocol = ?, l4_proto = ?, l4_direct_forward = ?, domain = ?, wan_port = ?, listen_port = ?, upstream_host = ?, upstream_port = ?, upstream_scheme = ?, extra_ports_json = ?, path_routes_json = ?, endpoints_json = ?,
	cert_id = ?, force_https = ?, websocket_enabled = ?, real_ip_enabled = ?, client_max_body_size = ?, custom_nginx_config = ?,
	router_id = ?, status = ?, last_error = ?, updated_at = ?
WHERE id = ?`,
					svc.GroupName, svc.Description, svc.Icon, svc.SortOrder, svc.Visibility, svc.LANURL, svc.ExternalURL, boolToInt(svc.ExposeWAN),
					svc.Protocol, svc.L4Proto, boolToInt(svc.L4DirectForward), svc.Domain, svc.WANPort, svc.ListenPort, svc.UpstreamHost, svc.UpstreamPort, svc.UpstreamScheme, svc.ExtraPortsJSON, svc.PathRoutesJSON, svc.EndpointsJSON,
					svc.CertID, boolToInt(svc.ForceHTTPS), boolToInt(svc.WebSocketEnabled), boolToInt(svc.RealIPEnabled), svc.ClientMaxBodySize, svc.CustomNginxConfig,
					svc.RouterID, svc.Status, svc.LastError, now, existingID)
				if err != nil {
					return fmt.Errorf("更新服务「%s」失败: %w", svc.Name, err)
				}
				res.Counts.Services.Updated++
			} else {
				res.Counts.Services.Skipped++
			}
		}
	}

	// 6. 合并审计日志（按时间戳+动作+操作人+目标去重）
	if params.RestoreAuditLogs {
		for _, l := range params.AuditLogs {
			var dummy int64
			err := tx.QueryRowContext(ctx, `
SELECT id FROM audit_logs WHERE username = ? AND action = ? AND target_type = ? AND target_id = ? AND created_at = ? LIMIT 1`,
				l.Username, l.Action, l.TargetType, l.TargetID, l.CreatedAt.UTC()).Scan(&dummy)
			if err == nil {
				res.Counts.AuditLogs.Skipped++
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			detail := l.DetailJSON
			if detail == "" {
				detail = "{}"
			}
			status := l.Status
			if status == "" {
				status = models.AuditSuccess
			}
			_, err = tx.ExecContext(ctx, `
INSERT INTO audit_logs (user_id, username, action, target_type, target_id, client_ip, status, detail_json, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				l.UserID, l.Username, l.Action, l.TargetType, l.TargetID, l.ClientIP, status, detail, nonZeroTime(l.CreatedAt, now))
			if err != nil {
				return fmt.Errorf("合并审计日志失败: %w", err)
			}
			res.Counts.AuditLogs.Created++
		}
	}

	return nil
}

// --- 事务内只读/辅助函数 ---

func getSettingsTx(ctx context.Context, tx *sql.Tx) (*models.SystemSettings, error) {
	var cfg models.SystemSettings
	var lanProbe, adminLANOnly int
	var regEnabled, regVerify, pwdReset, smtpEnabled, smtpSkipTLS int
	err := tx.QueryRowContext(ctx, `
SELECT site_title, ddns_domain, default_wan_https_port, host_lan_ip,
       lan_probe_enabled, admin_lan_only, admin_allow_cidrs, admin_deny_status,
       acme_email, acme_ca, default_dns_credential_id, default_portal_nav_json,
       registration_enabled, registration_require_email_verify, password_reset_enabled,
       smtp_enabled, smtp_host, smtp_port, smtp_encryption, smtp_username,
       smtp_password_enc, smtp_from_email, smtp_from_name, smtp_skip_tls_verify
FROM system_settings WHERE id = 1`).Scan(
		&cfg.SiteTitle, &cfg.DDNSDomain, &cfg.DefaultWANHTTPSPort, &cfg.HostLANIP,
		&lanProbe, &adminLANOnly, &cfg.AdminAllowCIDRs, &cfg.AdminDenyStatus,
		&cfg.ACMEEmail, &cfg.ACMECA, &cfg.DefaultDNSCredentialID, &cfg.DefaultPortalNavJSON,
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

func saveSettingsTx(ctx context.Context, tx *sql.Tx, cfg *models.SystemSettings) error {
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
	now := time.Now().UTC()
	if strings.TrimSpace(cfg.DefaultPortalNavJSON) != "" {
		_, err := tx.ExecContext(ctx, `
UPDATE system_settings SET
	site_title = ?, ddns_domain = ?, default_wan_https_port = ?, host_lan_ip = ?,
	lan_probe_enabled = ?, admin_lan_only = ?, admin_allow_cidrs = ?, admin_deny_status = ?,
	acme_email = ?, acme_ca = ?, default_dns_credential_id = ?, default_portal_nav_json = ?,
	registration_enabled = ?, registration_require_email_verify = ?, password_reset_enabled = ?,
	smtp_enabled = ?, smtp_host = ?, smtp_port = ?, smtp_encryption = ?, smtp_username = ?,
	smtp_password_enc = ?, smtp_from_email = ?, smtp_from_name = ?, smtp_skip_tls_verify = ?,
	updated_at = ?
WHERE id = 1`,
			cfg.SiteTitle, cfg.DDNSDomain, wanPort, cfg.HostLANIP,
			boolToInt(cfg.LANProbeEnabled), boolToInt(cfg.AdminLANOnly), cfg.AdminAllowCIDRs, denyStatus,
			cfg.ACMEEmail, cfg.ACMECA, cfg.DefaultDNSCredentialID, cfg.DefaultPortalNavJSON,
			boolToInt(cfg.RegistrationEnabled), boolToInt(cfg.RegistrationRequireEmailVerify), boolToInt(cfg.PasswordResetEnabled),
			boolToInt(cfg.SMTPEnabled), strings.TrimSpace(cfg.SMTPHost), smtpPort, enc, strings.TrimSpace(cfg.SMTPUsername),
			cfg.SMTPPasswordEnc, strings.TrimSpace(cfg.SMTPFromEmail), strings.TrimSpace(cfg.SMTPFromName), boolToInt(cfg.SMTPSkipTLSVerify),
			now,
		)
		return err
	}
	_, err := tx.ExecContext(ctx, `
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
		now,
	)
	return err
}

func listUsersTx(ctx context.Context, tx *sql.Tx) ([]models.User, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, username, display_name, email, email_verified, password_hash, role, totp_secret_enc, totp_enabled, recovery_codes_json, enabled, created_at, updated_at
FROM users ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.User
	for rows.Next() {
		var u models.User
		var emailVerified, totpEnabled, enabled int
		if err := rows.Scan(
			&u.ID, &u.Username, &u.DisplayName, &u.Email, &emailVerified, &u.PasswordHash, &u.Role,
			&u.TOTPSecretEnc, &totpEnabled, &u.RecoveryCodesJSON, &enabled,
			&u.CreatedAt, &u.UpdatedAt,
		); err != nil {
			return nil, err
		}
		u.EmailVerified = emailVerified != 0
		u.TOTPEnabled = totpEnabled != 0
		u.Enabled = enabled != 0
		list = append(list, u)
	}
	return list, rows.Err()
}

func listPortalPrefsTx(ctx context.Context, tx *sql.Tx) ([]PortalPrefRow, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT p.user_id, u.username, p.data_json, p.updated_at
FROM user_portal_prefs p
JOIN users u ON u.id = p.user_id
ORDER BY p.user_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []PortalPrefRow
	for rows.Next() {
		var row PortalPrefRow
		if err := rows.Scan(&row.UserID, &row.Username, &row.DataJSON, &row.UpdatedAt); err != nil {
			return nil, err
		}
		list = append(list, row)
	}
	return list, rows.Err()
}

func listDNSCredentialsTx(ctx context.Context, tx *sql.Tx) ([]models.DNSCredential, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, name, provider, config_enc, config_masked_json, created_at, updated_at
FROM dns_credentials ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.DNSCredential
	for rows.Next() {
		var c models.DNSCredential
		var maskedJSON string
		if err := rows.Scan(&c.ID, &c.Name, &c.Provider, &c.ConfigEnc, &maskedJSON, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(maskedJSON), &c.ConfigMasked)
		if c.ConfigMasked == nil {
			c.ConfigMasked = map[string]string{}
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func listCertificatesTx(ctx context.Context, tx *sql.Tx) ([]models.Certificate, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, name, domains_json, dns_credential_id, ca_provider, cert_path, key_path, issuer, expires_at, auto_renew, status, last_error, created_at, updated_at
FROM certificates ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Certificate
	for rows.Next() {
		var c models.Certificate
		var autoRenew int
		var expires sql.NullTime
		if err := rows.Scan(
			&c.ID, &c.Name, &c.DomainsJSON, &c.DNSCredentialID, &c.CAProvider,
			&c.CertPath, &c.KeyPath, &c.Issuer, &expires, &autoRenew, &c.Status, &c.LastError,
			&c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		c.AutoRenew = autoRenew != 0
		if expires.Valid {
			t := expires.Time
			c.ExpiresAt = &t
		}
		_ = json.Unmarshal([]byte(c.DomainsJSON), &c.Domains)
		list = append(list, c)
	}
	return list, rows.Err()
}

func listRoutersTx(ctx context.Context, tx *sql.Tx) ([]models.RouterConfig, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, name, type, endpoint, auth_enc, auth_masked, wan_interface, insecure_skip_verify, enabled, is_default, last_sync_at, created_at, updated_at
FROM router_configs ORDER BY id ASC`)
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

func listServicesTx(ctx context.Context, tx *sql.Tx) ([]models.Service, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, name, group_name, description, icon, sort_order, visibility, lan_url, external_url, expose_wan,
       protocol, l4_proto, l4_direct_forward, domain, wan_port, listen_port, upstream_host, upstream_port, upstream_scheme, extra_ports_json, path_routes_json, endpoints_json,
       cert_id, force_https, websocket_enabled, real_ip_enabled, client_max_body_size, custom_nginx_config,
       router_id, status, last_error, health_status, health_latency_ms, health_checked_at, created_at, updated_at
FROM services ORDER BY id ASC`)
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

func listManagedRulesTx(ctx context.Context, tx *sql.Tx) ([]models.ManagedRule, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, router_id, wan_port, proto, target_ip, target_port, dnat_rule_id, filter_rule_id, description, sync_status, last_checked_at, last_error, created_at, updated_at
FROM managed_rules ORDER BY id ASC`)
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

func listAuditLogsTx(ctx context.Context, tx *sql.Tx, limit int) ([]models.AuditLog, error) {
	rows, err := tx.QueryContext(ctx, `
SELECT id, user_id, username, action, target_type, target_id, client_ip, status, detail_json, created_at
FROM audit_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.AuditLog
	for rows.Next() {
		var l models.AuditLog
		if err := rows.Scan(
			&l.ID, &l.UserID, &l.Username, &l.Action, &l.TargetType, &l.TargetID,
			&l.ClientIP, &l.Status, &l.DetailJSON, &l.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// 反转为 ID 正序，便于跨库按序还原
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return list, nil
}

func loadUsernameIDMapTx(ctx context.Context, tx *sql.Tx) (map[string]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, username FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]int64)
	for rows.Next() {
		var id int64
		var uname string
		if err := rows.Scan(&id, &uname); err != nil {
			return nil, err
		}
		out[uname] = id
	}
	return out, rows.Err()
}

func loadExistingIDSetTx(ctx context.Context, tx *sql.Tx, table string) (map[int64]bool, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id FROM "+table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func syncSQLiteSequenceTx(ctx context.Context, tx *sql.Tx, table string) error {
	var maxID sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT MAX(id) FROM "+table).Scan(&maxID); err != nil {
		return err
	}
	// sqlite_sequence 可能在从未发生 AUTOINCREMENT 写入时不存在，需做容错
	var seqExists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(1) FROM sqlite_master WHERE type='table' AND name='sqlite_sequence'`).Scan(&seqExists); err != nil || seqExists == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sqlite_sequence WHERE name = ?`, table); err != nil {
		return err
	}
	if maxID.Valid && maxID.Int64 > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sqlite_sequence (name, seq) VALUES (?, ?)`, table, maxID.Int64); err != nil {
			return err
		}
	}
	return nil
}

func hasEnabledAdminWithPassword(users []models.User) bool {
	for _, u := range users {
		if normalizeRole(u.Role) == models.RoleAdmin && u.Enabled && strings.TrimSpace(u.PasswordHash) != "" {
			return true
		}
	}
	return false
}

func normalizeRole(r string) string {
	if strings.EqualFold(strings.TrimSpace(r), models.RoleAdmin) {
		return models.RoleAdmin
	}
	return models.RoleMember
}

func nonZeroTime(t, fallback time.Time) time.Time {
	if t.IsZero() {
		return fallback
	}
	return t.UTC()
}

func canonicalDomainsKey(domains []string) string {
	if len(domains) == 0 {
		return ""
	}
	norm := make([]string, 0, len(domains))
	for _, d := range domains {
		if s := strings.ToLower(strings.TrimSpace(d)); s != "" {
			norm = append(norm, s)
		}
	}
	if len(norm) == 0 {
		return ""
	}
	sort.Strings(norm)
	return strings.Join(norm, ",")
}
