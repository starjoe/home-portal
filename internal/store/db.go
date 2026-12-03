package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"homelab-portal/internal/config"
)

// Store 封装 SQLite 数据库连接及所有业务仓储方法
type Store struct {
	db      *sql.DB
	mu      sync.Mutex
	closers []func()
}

// Open 打开 SQLite 数据库（启用 WAL 模式与外键约束）并自动执行建表迁移
func Open(dbPath string, defaults *config.Config) (*Store, error) {
	dsn := dbPath
	if dsn != ":memory:" && !strings.HasPrefix(dsn, "file:") {
		dsn = fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)", dbPath)
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开 SQLite 数据库失败: %w", err)
	}
	// SQLite 单写多读下限制最大连接数为 1 可避免并发写锁冲突
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(time.Hour)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("连接 SQLite 失败: %w", err)
	}

	// 显式确保 PRAGMA 生效（包括 :memory: 测试库）
	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}
	if dbPath != ":memory:" {
		pragmas = append(pragmas, "PRAGMA journal_mode = WAL;", "PRAGMA synchronous = NORMAL;")
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("执行 SQLite PRAGMA (%s) 失败: %w", p, err)
		}
	}

	s := &Store{db: db}
	if err := s.migrate(context.Background(), defaults); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// RegisterCloser 注册在数据库关闭前同步触发的清理回调（如异步日志刷盘协程）
func (s *Store) RegisterCloser(fn func()) {
	if s == nil || fn == nil {
		return
	}
	s.mu.Lock()
	s.closers = append(s.closers, fn)
	s.mu.Unlock()
}

// Close 关闭数据库连接（先逆序触发已注册的清理回调）
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	closers := append([]func(){}, s.closers...)
	s.closers = nil
	s.mu.Unlock()
	for i := len(closers) - 1; i >= 0; i-- {
		closers[i]()
	}
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context, defaults *config.Config) error {
	ddl := `
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	username TEXT NOT NULL UNIQUE,
	display_name TEXT NOT NULL DEFAULT '',
	email TEXT NOT NULL DEFAULT '',
	email_verified INTEGER NOT NULL DEFAULT 0,
	password_hash TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'member',
	totp_secret_enc TEXT NOT NULL DEFAULT '',
	totp_enabled INTEGER NOT NULL DEFAULT 0,
	recovery_codes_json TEXT NOT NULL DEFAULT '[]',
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS sessions (
	token_hash TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL,
	pending_2fa INTEGER NOT NULL DEFAULT 0,
	client_ip TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT '',
	expires_at DATETIME NOT NULL,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS system_settings (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	site_title TEXT NOT NULL DEFAULT '家庭网络门户',
	ddns_domain TEXT NOT NULL DEFAULT '',
	default_wan_https_port INTEGER NOT NULL DEFAULT 8443,
	host_lan_ip TEXT NOT NULL DEFAULT '',
	lan_probe_enabled INTEGER NOT NULL DEFAULT 1,
	admin_lan_only INTEGER NOT NULL DEFAULT 1,
	admin_allow_cidrs TEXT NOT NULL DEFAULT '',
	admin_deny_status INTEGER NOT NULL DEFAULT 403,
	acme_email TEXT NOT NULL DEFAULT '',
	acme_ca TEXT NOT NULL DEFAULT 'letsencrypt',
	default_dns_credential_id INTEGER NOT NULL DEFAULT 0,
	default_portal_nav_json TEXT NOT NULL DEFAULT '',
	registration_enabled INTEGER NOT NULL DEFAULT 0,
	registration_require_email_verify INTEGER NOT NULL DEFAULT 0,
	password_reset_enabled INTEGER NOT NULL DEFAULT 1,
	smtp_enabled INTEGER NOT NULL DEFAULT 0,
	smtp_host TEXT NOT NULL DEFAULT '',
	smtp_port INTEGER NOT NULL DEFAULT 587,
	smtp_encryption TEXT NOT NULL DEFAULT 'starttls',
	smtp_username TEXT NOT NULL DEFAULT '',
	smtp_password_enc TEXT NOT NULL DEFAULT '',
	smtp_from_email TEXT NOT NULL DEFAULT '',
	smtp_from_name TEXT NOT NULL DEFAULT '',
	smtp_skip_tls_verify INTEGER NOT NULL DEFAULT 0,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS email_verification_codes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	email TEXT NOT NULL,
	purpose TEXT NOT NULL,
	code_hash TEXT NOT NULL,
	client_ip TEXT NOT NULL DEFAULT '',
	attempts INTEGER NOT NULL DEFAULT 0,
	expires_at DATETIME NOT NULL,
	used_at DATETIME,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_email_codes_lookup ON email_verification_codes(email, purpose, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_email_codes_ip_created ON email_verification_codes(client_ip, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_email_codes_expires ON email_verification_codes(expires_at);

CREATE TABLE IF NOT EXISTS dns_credentials (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	provider TEXT NOT NULL,
	config_enc TEXT NOT NULL,
	config_masked_json TEXT NOT NULL DEFAULT '{}',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS certificates (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	domains_json TEXT NOT NULL,
	dns_credential_id INTEGER NOT NULL DEFAULT 0,
	ca_provider TEXT NOT NULL DEFAULT 'letsencrypt',
	cert_path TEXT NOT NULL DEFAULT '',
	key_path TEXT NOT NULL DEFAULT '',
	issuer TEXT NOT NULL DEFAULT '',
	expires_at DATETIME,
	auto_renew INTEGER NOT NULL DEFAULT 1,
	status TEXT NOT NULL DEFAULT 'pending',
	last_error TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS router_configs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	type TEXT NOT NULL DEFAULT 'opnsense',
	endpoint TEXT NOT NULL,
	auth_enc TEXT NOT NULL,
	auth_masked TEXT NOT NULL DEFAULT '',
	wan_interface TEXT NOT NULL DEFAULT 'wan',
	insecure_skip_verify INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1,
	is_default INTEGER NOT NULL DEFAULT 0,
	last_sync_at DATETIME,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS services (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	group_name TEXT NOT NULL DEFAULT '常用服务',
	description TEXT NOT NULL DEFAULT '',
	icon TEXT NOT NULL DEFAULT 'globe',
	sort_order INTEGER NOT NULL DEFAULT 100,
	visibility TEXT NOT NULL DEFAULT 'member',
	lan_url TEXT NOT NULL DEFAULT '',
	external_url TEXT NOT NULL DEFAULT '',
	expose_wan INTEGER NOT NULL DEFAULT 0,
	protocol TEXT NOT NULL DEFAULT 'l7',
	l4_proto TEXT NOT NULL DEFAULT 'tcp',
	l4_direct_forward INTEGER NOT NULL DEFAULT 0,
	domain TEXT NOT NULL DEFAULT '',
	wan_port INTEGER NOT NULL DEFAULT 8443,
	listen_port INTEGER NOT NULL DEFAULT 8443,
	upstream_host TEXT NOT NULL DEFAULT '',
	upstream_port INTEGER NOT NULL DEFAULT 0,
	upstream_scheme TEXT NOT NULL DEFAULT 'http',
	extra_ports_json TEXT NOT NULL DEFAULT '[]',
	path_routes_json TEXT NOT NULL DEFAULT '[]',
	endpoints_json TEXT NOT NULL DEFAULT '[]',
	cert_id INTEGER NOT NULL DEFAULT 0,
	force_https INTEGER NOT NULL DEFAULT 1,
	websocket_enabled INTEGER NOT NULL DEFAULT 1,
	real_ip_enabled INTEGER NOT NULL DEFAULT 1,
	client_max_body_size TEXT NOT NULL DEFAULT '100m',
	custom_nginx_config TEXT NOT NULL DEFAULT '',
	router_id INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'draft',
	last_error TEXT NOT NULL DEFAULT '',
	health_status TEXT NOT NULL DEFAULT 'unknown',
	health_latency_ms INTEGER NOT NULL DEFAULT 0,
	health_checked_at DATETIME,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_services_expose_port ON services(expose_wan, router_id, wan_port);

CREATE TABLE IF NOT EXISTS managed_rules (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	router_id INTEGER NOT NULL,
	wan_port INTEGER NOT NULL,
	proto TEXT NOT NULL,
	target_ip TEXT NOT NULL,
	target_port INTEGER NOT NULL,
	dnat_rule_id TEXT NOT NULL DEFAULT '',
	filter_rule_id TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	sync_status TEXT NOT NULL DEFAULT 'synced',
	last_checked_at DATETIME,
	last_error TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	UNIQUE(router_id, proto, wan_port)
);

CREATE TABLE IF NOT EXISTS audit_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL DEFAULT 0,
	username TEXT NOT NULL DEFAULT '',
	action TEXT NOT NULL,
	target_type TEXT NOT NULL DEFAULT '',
	target_id TEXT NOT NULL DEFAULT '',
	client_ip TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'success',
	detail_json TEXT NOT NULL DEFAULT '{}',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_audit_logs_created_at ON audit_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_audit_logs_action ON audit_logs(action);

CREATE TABLE IF NOT EXISTS user_portal_prefs (
	user_id INTEGER PRIMARY KEY,
	data_json TEXT NOT NULL DEFAULT '{}',
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS access_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	source TEXT NOT NULL DEFAULT 'portal',
	service_id INTEGER NOT NULL DEFAULT 0,
	service_name TEXT NOT NULL DEFAULT '',
	host TEXT NOT NULL DEFAULT '',
	scheme TEXT NOT NULL DEFAULT '',
	server_port INTEGER NOT NULL DEFAULT 0,
	method TEXT NOT NULL DEFAULT 'GET',
	path TEXT NOT NULL DEFAULT '/',
	query_string TEXT NOT NULL DEFAULT '',
	protocol TEXT NOT NULL DEFAULT '',
	tls_version TEXT NOT NULL DEFAULT '',
	status_code INTEGER NOT NULL DEFAULT 200,
	request_length INTEGER NOT NULL DEFAULT 0,
	bytes_sent INTEGER NOT NULL DEFAULT 0,
	latency_ms INTEGER NOT NULL DEFAULT 0,
	upstream_status TEXT NOT NULL DEFAULT '',
	upstream_latency_ms INTEGER NOT NULL DEFAULT 0,
	client_ip TEXT NOT NULL DEFAULT '',
	remote_addr TEXT NOT NULL DEFAULT '',
	xff TEXT NOT NULL DEFAULT '',
	ip_version TEXT NOT NULL DEFAULT '',
	network_scope TEXT NOT NULL DEFAULT '',
	ip_country TEXT NOT NULL DEFAULT '',
	ip_country_code TEXT NOT NULL DEFAULT '',
	ip_region TEXT NOT NULL DEFAULT '',
	ip_city TEXT NOT NULL DEFAULT '',
	ip_isp TEXT NOT NULL DEFAULT '',
	ip_asn TEXT NOT NULL DEFAULT '',
	is_lan INTEGER NOT NULL DEFAULT 0,
	username TEXT NOT NULL DEFAULT '',
	auth_type TEXT NOT NULL DEFAULT 'none',
	referer TEXT NOT NULL DEFAULT '',
	referer_host TEXT NOT NULL DEFAULT '',
	origin TEXT NOT NULL DEFAULT '',
	user_agent TEXT NOT NULL DEFAULT '',
	content_type TEXT NOT NULL DEFAULT '',
	request_id TEXT NOT NULL DEFAULT '',
	upstream_addr TEXT NOT NULL DEFAULT '',
	risk_level TEXT NOT NULL DEFAULT 'none',
	security_flags TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_access_logs_created_at ON access_logs(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_access_logs_source_created ON access_logs(source, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_access_logs_status ON access_logs(status_code);
CREATE INDEX IF NOT EXISTS idx_access_logs_client_ip ON access_logs(client_ip);
CREATE INDEX IF NOT EXISTS idx_access_logs_host ON access_logs(host);

CREATE TABLE IF NOT EXISTS ip_geo_cache (
	ip TEXT PRIMARY KEY,
	country TEXT NOT NULL DEFAULT '',
	country_code TEXT NOT NULL DEFAULT '',
	region TEXT NOT NULL DEFAULT '',
	city TEXT NOT NULL DEFAULT '',
	isp TEXT NOT NULL DEFAULT '',
	org TEXT NOT NULL DEFAULT '',
	asn TEXT NOT NULL DEFAULT '',
	timezone TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL DEFAULT '',
	lookup_ok INTEGER NOT NULL DEFAULT 0,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	expires_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ip_geo_cache_expires ON ip_geo_cache(expires_at);

CREATE TABLE IF NOT EXISTS access_log_cursors (
	file_path TEXT PRIMARY KEY,
	offset INTEGER NOT NULL DEFAULT 0,
	file_size INTEGER NOT NULL DEFAULT 0,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS auto_ban_policies (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	enabled INTEGER NOT NULL DEFAULT 1,
	enforce_portal INTEGER NOT NULL DEFAULT 1,
	enforce_nginx INTEGER NOT NULL DEFAULT 1,
	enforce_router INTEGER NOT NULL DEFAULT 0,
	router_id INTEGER NOT NULL DEFAULT 0,
	router_alias_name TEXT NOT NULL DEFAULT 'HomePortal_Blacklist',
	protect_lan INTEGER NOT NULL DEFAULT 1,
	whitelist_cidrs TEXT NOT NULL DEFAULT '',
	default_ban_minutes INTEGER NOT NULL DEFAULT 60,
	escalation_enabled INTEGER NOT NULL DEFAULT 1,
	auth_brute_enabled INTEGER NOT NULL DEFAULT 1,
	auth_brute_window_sec INTEGER NOT NULL DEFAULT 300,
	auth_brute_threshold INTEGER NOT NULL DEFAULT 8,
	auth_brute_ban_minutes INTEGER NOT NULL DEFAULT 60,
	admin_probe_enabled INTEGER NOT NULL DEFAULT 1,
	admin_probe_window_sec INTEGER NOT NULL DEFAULT 300,
	admin_probe_threshold INTEGER NOT NULL DEFAULT 5,
	admin_probe_ban_minutes INTEGER NOT NULL DEFAULT 180,
	vuln_scan_enabled INTEGER NOT NULL DEFAULT 1,
	vuln_scan_window_sec INTEGER NOT NULL DEFAULT 300,
	vuln_scan_threshold INTEGER NOT NULL DEFAULT 5,
	vuln_scan_ban_minutes INTEGER NOT NULL DEFAULT 720,
	vuln_scan_patterns TEXT NOT NULL DEFAULT '',
	error_burst_enabled INTEGER NOT NULL DEFAULT 1,
	error_burst_window_sec INTEGER NOT NULL DEFAULT 60,
	error_burst_threshold INTEGER NOT NULL DEFAULT 40,
	error_burst_ban_minutes INTEGER NOT NULL DEFAULT 60,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS banned_ips (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	ip TEXT NOT NULL UNIQUE,
	status TEXT NOT NULL DEFAULT 'active',
	reason_type TEXT NOT NULL DEFAULT 'manual',
	reason_detail TEXT NOT NULL DEFAULT '',
	source TEXT NOT NULL DEFAULT 'portal',
	trigger_count INTEGER NOT NULL DEFAULT 1,
	offense_count INTEGER NOT NULL DEFAULT 1,
	sample_path TEXT NOT NULL DEFAULT '',
	permanent INTEGER NOT NULL DEFAULT 0,
	expires_at DATETIME,
	banned_by TEXT NOT NULL DEFAULT 'system',
	nginx_synced INTEGER NOT NULL DEFAULT 0,
	router_synced INTEGER NOT NULL DEFAULT 0,
	router_sync_error TEXT NOT NULL DEFAULT '',
	unbanned_at DATETIME,
	unbanned_by TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_banned_ips_status_expires ON banned_ips(status, expires_at);
CREATE INDEX IF NOT EXISTS idx_banned_ips_updated ON banned_ips(updated_at DESC);
`
	if _, err := s.db.ExecContext(ctx, ddl); err != nil {
		return fmt.Errorf("执行数据库迁移失败: %w", err)
	}

	// 平滑升级已有 SQLite 数据库：补齐新增列 external_url / extra_ports_json
	if err := s.ensureColumn(ctx, "services", "external_url", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("升级 services 表结构失败: %w", err)
	}
	if err := s.ensureColumn(ctx, "services", "extra_ports_json", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
		return fmt.Errorf("升级 services 表 extra_ports_json 字段失败: %w", err)
	}
	if err := s.ensureColumn(ctx, "services", "l4_direct_forward", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return fmt.Errorf("升级 services 表 l4_direct_forward 字段失败: %w", err)
	}
	if err := s.ensureColumn(ctx, "services", "path_routes_json", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
		return fmt.Errorf("升级 services 表 path_routes_json 字段失败: %w", err)
	}
	if err := s.ensureColumn(ctx, "services", "endpoints_json", "TEXT NOT NULL DEFAULT '[]'"); err != nil {
		return fmt.Errorf("升级 services 表 endpoints_json 字段失败: %w", err)
	}
	if err := s.ensureColumn(ctx, "system_settings", "default_portal_nav_json", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("升级 system_settings 表 default_portal_nav_json 字段失败: %w", err)
	}
	if err := s.ensureColumn(ctx, "users", "email", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return fmt.Errorf("升级 users 表 email 字段失败: %w", err)
	}
	if err := s.ensureColumn(ctx, "users", "email_verified", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return fmt.Errorf("升级 users 表 email_verified 字段失败: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_unique ON users(email) WHERE email != '';`); err != nil {
		return fmt.Errorf("创建 users.email 唯一索引失败: %w", err)
	}
	for _, col := range []struct {
		name string
		def  string
	}{
		{"registration_enabled", "INTEGER NOT NULL DEFAULT 0"},
		{"registration_require_email_verify", "INTEGER NOT NULL DEFAULT 0"},
		{"password_reset_enabled", "INTEGER NOT NULL DEFAULT 1"},
		{"smtp_enabled", "INTEGER NOT NULL DEFAULT 0"},
		{"smtp_host", "TEXT NOT NULL DEFAULT ''"},
		{"smtp_port", "INTEGER NOT NULL DEFAULT 587"},
		{"smtp_encryption", "TEXT NOT NULL DEFAULT 'starttls'"},
		{"smtp_username", "TEXT NOT NULL DEFAULT ''"},
		{"smtp_password_enc", "TEXT NOT NULL DEFAULT ''"},
		{"smtp_from_email", "TEXT NOT NULL DEFAULT ''"},
		{"smtp_from_name", "TEXT NOT NULL DEFAULT ''"},
		{"smtp_skip_tls_verify", "INTEGER NOT NULL DEFAULT 0"},
	} {
		if err := s.ensureColumn(ctx, "system_settings", col.name, col.def); err != nil {
			return fmt.Errorf("升级 system_settings 表 %s 字段失败: %w", col.name, err)
		}
	}

	// 平滑升级已有 access_logs 表结构（必须在为新增列建索引前执行）
	for _, col := range []struct {
		name string
		def  string
	}{
		{"scheme", "TEXT NOT NULL DEFAULT ''"},
		{"server_port", "INTEGER NOT NULL DEFAULT 0"},
		{"protocol", "TEXT NOT NULL DEFAULT ''"},
		{"tls_version", "TEXT NOT NULL DEFAULT ''"},
		{"query_string", "TEXT NOT NULL DEFAULT ''"},
		{"request_length", "INTEGER NOT NULL DEFAULT 0"},
		{"upstream_status", "TEXT NOT NULL DEFAULT ''"},
		{"upstream_latency_ms", "INTEGER NOT NULL DEFAULT 0"},
		{"remote_addr", "TEXT NOT NULL DEFAULT ''"},
		{"xff", "TEXT NOT NULL DEFAULT ''"},
		{"ip_version", "TEXT NOT NULL DEFAULT ''"},
		{"network_scope", "TEXT NOT NULL DEFAULT ''"},
		{"ip_country", "TEXT NOT NULL DEFAULT ''"},
		{"ip_country_code", "TEXT NOT NULL DEFAULT ''"},
		{"ip_region", "TEXT NOT NULL DEFAULT ''"},
		{"ip_city", "TEXT NOT NULL DEFAULT ''"},
		{"ip_isp", "TEXT NOT NULL DEFAULT ''"},
		{"ip_asn", "TEXT NOT NULL DEFAULT ''"},
		{"auth_type", "TEXT NOT NULL DEFAULT 'none'"},
		{"referer_host", "TEXT NOT NULL DEFAULT ''"},
		{"origin", "TEXT NOT NULL DEFAULT ''"},
		{"content_type", "TEXT NOT NULL DEFAULT ''"},
		{"request_id", "TEXT NOT NULL DEFAULT ''"},
		{"risk_level", "TEXT NOT NULL DEFAULT 'none'"},
		{"security_flags", "TEXT NOT NULL DEFAULT ''"},
	} {
		if err := s.ensureColumn(ctx, "access_logs", col.name, col.def); err != nil {
			return fmt.Errorf("升级 access_logs 表 %s 字段失败: %w", col.name, err)
		}
	}
	for _, idxDDL := range []string{
		`CREATE INDEX IF NOT EXISTS idx_access_logs_risk_level ON access_logs(risk_level, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_access_logs_ip_country ON access_logs(ip_country_code, created_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_access_logs_referer_host ON access_logs(referer_host, created_at DESC);`,
	} {
		if _, err := s.db.ExecContext(ctx, idxDDL); err != nil {
			return fmt.Errorf("创建 access_logs 扩展索引失败: %w", err)
		}
	}

	adminLANOnly := true
	allowCIDRs := "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"
	denyStatus := 403
	if defaults != nil {
		adminLANOnly = defaults.AdminLANOnly
		if len(defaults.AdminAllowCIDRs) > 0 {
			allowCIDRs = strings.Join(defaults.AdminAllowCIDRs, ",")
		}
		if defaults.AdminDenyStatus == 404 {
			denyStatus = 404
		}
	}

	_, err := s.db.ExecContext(ctx, `
INSERT OR IGNORE INTO system_settings (
	id, site_title, ddns_domain, default_wan_https_port, host_lan_ip,
	lan_probe_enabled, admin_lan_only, admin_allow_cidrs, admin_deny_status,
	acme_email, acme_ca, default_dns_credential_id
) VALUES (1, '家庭网络门户', '', 8443, '', 1, ?, ?, ?, '', 'letsencrypt', 0);
`, boolToInt(adminLANOnly), allowCIDRs, denyStatus)
	if err != nil {
		return fmt.Errorf("初始化默认系统设置失败: %w", err)
	}

	_, err = s.db.ExecContext(ctx, `
INSERT OR IGNORE INTO auto_ban_policies (
	id, enabled, enforce_portal, enforce_nginx, enforce_router, router_id, router_alias_name,
	protect_lan, whitelist_cidrs, default_ban_minutes, escalation_enabled,
	auth_brute_enabled, auth_brute_window_sec, auth_brute_threshold, auth_brute_ban_minutes,
	admin_probe_enabled, admin_probe_window_sec, admin_probe_threshold, admin_probe_ban_minutes,
	vuln_scan_enabled, vuln_scan_window_sec, vuln_scan_threshold, vuln_scan_ban_minutes, vuln_scan_patterns,
	error_burst_enabled, error_burst_window_sec, error_burst_threshold, error_burst_ban_minutes
) VALUES (
	1, 1, 1, 1, 0, 0, 'HomePortal_Blacklist',
	1, '', 60, 1,
	1, 300, 8, 60,
	1, 300, 5, 180,
	1, 300, 5, 720, ?,
	1, 60, 40, 60
);
`, "/.env,/wp-login.php,/wp-admin,/xmlrpc.php,/phpmyadmin,/pma,/adminer,/.git/,/.svn/,/.ds_store,/cgi-bin/,/actuator,/solr/,/vendor/phpunit,/boaform/,/eval-stdin.php,/config.php,/backup.sql,/etc/passwd,..%2f,../")
	if err != nil {
		return fmt.Errorf("初始化默认自动拉黑策略失败: %w", err)
	}
	return nil
}

func (s *Store) ensureColumn(ctx context.Context, table, column, defExpr string) error {
	rows, err := s.db.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == column {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, defExpr))
	return err
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
