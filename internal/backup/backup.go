package backup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/store"
)

const (
	FormatID          = "homelab-portal-backup"
	CurrentVersion    = 1
	MaxBackupFileSize = 64 << 20 // 64 MiB

	EncryptModeNone       = "none"
	EncryptModePassphrase = "passphrase"
	EncryptModeMasterKey  = "master-key"

	RestoreModeMerge   = "merge"
	RestoreModeReplace = "replace"
)

var (
	snapshotFilenamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,120}\.json$`)
	acmeFilePattern         = regexp.MustCompile(`^account_[a-fA-F0-9]+\.(key|json)$`)
)

// Envelope 是便携式备份文件及服务器本地快照的顶层信封结构
type Envelope struct {
	Format      string               `json:"format"`
	Version     int                  `json:"version"`
	ExportedAt  time.Time            `json:"exported_at"`
	Note        string               `json:"note,omitempty"`
	Encrypted   bool                 `json:"encrypted"`
	EncryptMode string               `json:"encrypt_mode"`
	KDF         *appcrypto.KDFParams `json:"kdf,omitempty"`
	Nonce       string               `json:"nonce,omitempty"`
	Ciphertext  string               `json:"ciphertext,omitempty"`
	Summary     Summary              `json:"summary"`
	Payload     *Payload             `json:"payload,omitempty"`
}

// RecordCounts 记录备份文件内各模块条目数量（外层明文可见）
type RecordCounts struct {
	Users          int `json:"users"`
	PortalPrefs    int `json:"portal_prefs"`
	DNSCredentials int `json:"dns_credentials"`
	Certificates   int `json:"certificates"`
	Routers        int `json:"routers"`
	Services       int `json:"services"`
	ManagedRules   int `json:"managed_rules"`
	ACMEFiles      int `json:"acme_files"`
	AuditLogs      int `json:"audit_logs"`
}

// Summary 描述导出范围与计数摘要
type Summary struct {
	IncludeSettings    bool         `json:"include_settings"`
	IncludeUsers       bool         `json:"include_users"`
	IncludePortalPrefs bool         `json:"include_portal_prefs"`
	IncludeServices    bool         `json:"include_services"`
	IncludeInfra       bool         `json:"include_infra"`
	IncludeCertsFiles  bool         `json:"include_certs_files"`
	IncludeSecrets     bool         `json:"include_secrets"`
	IncludeAuditLogs   bool         `json:"include_audit_logs"`
	Counts             RecordCounts `json:"counts"`
}

// UserBackup 表示备份载荷中的用户账号记录
type UserBackup struct {
	ID                int64     `json:"id"`
	Username          string    `json:"username"`
	DisplayName       string    `json:"display_name"`
	Email             string    `json:"email,omitempty"`
	EmailVerified     bool      `json:"email_verified,omitempty"`
	PasswordHash      string    `json:"password_hash,omitempty"`
	Role              string    `json:"role"`
	TOTPSecret        string    `json:"totp_secret,omitempty"`
	TOTPEnabled       bool      `json:"totp_enabled"`
	RecoveryCodesJSON string    `json:"recovery_codes_json,omitempty"`
	Enabled           bool      `json:"enabled"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// PortalPrefBackup 表示备份载荷中的用户个人导航/壁纸偏好
type PortalPrefBackup struct {
	UserID    int64     `json:"user_id"`
	Username  string    `json:"username"`
	DataJSON  string    `json:"data_json"`
	UpdatedAt time.Time `json:"updated_at"`
}

// DNSCredentialBackup 表示备份载荷中的 DNS-01 凭证（跨机迁移以明文嵌套于加密信封内）
type DNSCredentialBackup struct {
	ID           int64             `json:"id"`
	Name         string            `json:"name"`
	Provider     string            `json:"provider"`
	Config       map[string]string `json:"config,omitempty"`
	ConfigMasked map[string]string `json:"config_masked"`
	HasSecret    bool              `json:"has_secret"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// CertificateBackup 表示备份载荷中的 SSL 证书元数据与 PEM 文件内容
type CertificateBackup struct {
	models.Certificate
	CertPEM string `json:"cert_pem,omitempty"`
	KeyPEM  string `json:"key_pem,omitempty"`
	HasKey  bool   `json:"has_key"`
}

// RouterBackup 表示备份载荷中的路由器连接配置
type RouterBackup struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Type               string     `json:"type"`
	Endpoint           string     `json:"endpoint"`
	AuthPlain          string     `json:"auth_plain,omitempty"`
	AuthMasked         string     `json:"auth_masked"`
	HasSecret          bool       `json:"has_secret"`
	WANInterface       string     `json:"wan_interface"`
	InsecureSkipVerify bool       `json:"insecure_skip_verify"`
	Enabled            bool       `json:"enabled"`
	IsDefault          bool       `json:"is_default"`
	LastSyncAt         *time.Time `json:"last_sync_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// ACMEFileBackup 表示 ACME 账号缓存文件
type ACMEFileBackup struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// Payload 保存完整（已解密）的备份业务数据
type Payload struct {
	Settings          *models.SystemSettings `json:"settings,omitempty"`
	SMTPPasswordPlain string                 `json:"smtp_password_plain,omitempty"`
	Users             []UserBackup           `json:"users,omitempty"`
	PortalPrefs       []PortalPrefBackup     `json:"portal_prefs,omitempty"`
	DNSCredentials    []DNSCredentialBackup  `json:"dns_credentials,omitempty"`
	Certificates      []CertificateBackup    `json:"certificates,omitempty"`
	Routers           []RouterBackup         `json:"routers,omitempty"`
	Services          []models.Service       `json:"services,omitempty"`
	ManagedRules      []models.ManagedRule   `json:"managed_rules,omitempty"`
	ACMEFiles         []ACMEFileBackup       `json:"acme_files,omitempty"`
	AuditLogs         []models.AuditLog      `json:"audit_logs,omitempty"`
}

// ExportOptions 控制备份导出内容与加密保护方式
type ExportOptions struct {
	IncludeSettings    bool   `json:"include_settings"`
	IncludeUsers       bool   `json:"include_users"`
	IncludePortalPrefs bool   `json:"include_portal_prefs"`
	IncludeServices    bool   `json:"include_services"`
	IncludeInfra       bool   `json:"include_infra"`
	IncludeCertsFiles  bool   `json:"include_certs_files"`
	IncludeSecrets     bool   `json:"include_secrets"`
	IncludeAuditLogs   bool   `json:"include_audit_logs"`
	EncryptMode        string `json:"encrypt_mode"` // passphrase | master-key | none
	Passphrase         string `json:"passphrase"`
	Note               string `json:"note"`
}

// InspectPreview 展示已解锁备份的可读内容概览
type InspectPreview struct {
	SiteTitle    string   `json:"site_title,omitempty"`
	DDNSDomain   string   `json:"ddns_domain,omitempty"`
	ServiceNames []string `json:"service_names"`
	Usernames    []string `json:"usernames"`
	RouterNames  []string `json:"router_names"`
	CertNames    []string `json:"cert_names"`
	Warnings     []string `json:"warnings"`
}

// InspectResult 返回备份校验与预览结果
type InspectResult struct {
	Format      string          `json:"format"`
	Version     int             `json:"version"`
	ExportedAt  time.Time       `json:"exported_at"`
	Note        string          `json:"note,omitempty"`
	Encrypted   bool            `json:"encrypted"`
	EncryptMode string          `json:"encrypt_mode"`
	Unlocked    bool            `json:"unlocked"`
	Summary     Summary         `json:"summary"`
	Preview     *InspectPreview `json:"preview,omitempty"`
}

// RestoreOptions 控制导入恢复范围与行为
type RestoreOptions struct {
	Passphrase         string `json:"passphrase"`
	Mode               string `json:"mode"` // merge | replace
	RestoreSettings    bool   `json:"restore_settings"`
	RestoreUsers       bool   `json:"restore_users"`
	RestorePortalPrefs bool   `json:"restore_portal_prefs"`
	RestoreServices    bool   `json:"restore_services"`
	RestoreInfra       bool   `json:"restore_infra"`
	RestoreCertsFiles  bool   `json:"restore_certs_files"`
	RestoreAuditLogs   bool   `json:"restore_audit_logs"`
	OverwriteExisting  bool   `json:"overwrite_existing"`
	CreatePreBackup    bool   `json:"create_pre_backup"`
	RebuildNginx       bool   `json:"rebuild_nginx"`
}

// RestoreResult 返回一次恢复操作的完整报告
type RestoreResult struct {
	Mode              string              `json:"mode"`
	PreBackupFilename string              `json:"pre_backup_filename,omitempty"`
	Counts            store.RestoreCounts `json:"counts"`
	CertFilesRestored int                 `json:"cert_files_restored"`
	ACMEFilesRestored int                 `json:"acme_files_restored"`
	NginxApplied      int                 `json:"nginx_applied"`
	ReauthRequired    bool                `json:"reauth_required"`
	Warnings          []string            `json:"warnings"`
	Notices           []string            `json:"notices"`
}

// LocalSnapshotInfo 描述存储在服务器本地备份目录中的快照元数据
type LocalSnapshotInfo struct {
	Filename    string    `json:"filename"`
	SizeBytes   int64     `json:"size_bytes"`
	ExportedAt  time.Time `json:"exported_at"`
	Note        string    `json:"note,omitempty"`
	Encrypted   bool      `json:"encrypted"`
	EncryptMode string    `json:"encrypt_mode"`
	Summary     Summary   `json:"summary"`
}

// Manager 负责数据备份导出、解析预览、跨实例重加密导入与本地快照生命周期管理
type Manager struct {
	mu       sync.Mutex
	cfg      *config.Config
	store    *store.Store
	cipher   *appcrypto.Cipher
	nginxMgr *nginx.Manager
}

// NewManager 创建备份迁移管理器实例
func NewManager(cfg *config.Config, st *store.Store, cipher *appcrypto.Cipher, nginxMgr *nginx.Manager) *Manager {
	return &Manager{
		cfg:      cfg,
		store:    st,
		cipher:   cipher,
		nginxMgr: nginxMgr,
	}
}

// Export 按选项生成备份信封及格式化 JSON 字节流
func (m *Manager) Export(ctx context.Context, opts ExportOptions) (*Envelope, []byte, error) {
	if !opts.IncludeSettings && !opts.IncludeUsers && !opts.IncludePortalPrefs &&
		!opts.IncludeServices && !opts.IncludeInfra && !opts.IncludeAuditLogs {
		return nil, nil, errors.New("请至少选择一个需要导出的模块")
	}

	mode := normalizeEncryptMode(opts.EncryptMode, opts.IncludeSecrets || opts.IncludeUsers)
	if (opts.IncludeSecrets || opts.IncludeUsers) && mode == EncryptModeNone {
		return nil, nil, errors.New("包含敏感凭证或用户账号时必须启用加密保护")
	}
	if mode == EncryptModeMasterKey && m.cipher == nil {
		return nil, nil, errors.New("当前实例主密钥加密器未初始化")
	}

	snap, err := m.store.ExportRawSnapshot(ctx, opts.IncludeAuditLogs, 10000)
	if err != nil {
		return nil, nil, err
	}

	payload := Payload{}
	summary := Summary{
		IncludeSettings:    opts.IncludeSettings,
		IncludeUsers:       opts.IncludeUsers,
		IncludePortalPrefs: opts.IncludePortalPrefs,
		IncludeServices:    opts.IncludeServices,
		IncludeInfra:       opts.IncludeInfra,
		IncludeCertsFiles:  opts.IncludeCertsFiles,
		IncludeSecrets:     opts.IncludeSecrets,
		IncludeAuditLogs:   opts.IncludeAuditLogs,
	}

	if opts.IncludeSettings && snap.Settings != nil {
		settingsCopy := *snap.Settings
		if opts.IncludeSecrets && snap.Settings.SMTPPasswordEnc != "" && m.cipher != nil {
			if plain, dErr := m.cipher.Decrypt(snap.Settings.SMTPPasswordEnc); dErr == nil && plain != "" {
				payload.SMTPPasswordPlain = plain
			}
		}
		settingsCopy.SMTPPasswordEnc = ""
		settingsCopy.HasSMTPPassword = false
		payload.Settings = &settingsCopy
	}

	if opts.IncludeUsers {
		usersOut := make([]UserBackup, 0, len(snap.Users))
		for _, u := range snap.Users {
			ub := UserBackup{
				ID:                u.ID,
				Username:          u.Username,
				DisplayName:       u.DisplayName,
				Email:             u.Email,
				EmailVerified:     u.EmailVerified,
				PasswordHash:      u.PasswordHash,
				Role:              u.Role,
				TOTPEnabled:       u.TOTPEnabled,
				RecoveryCodesJSON: u.RecoveryCodesJSON,
				Enabled:           u.Enabled,
				CreatedAt:         u.CreatedAt,
				UpdatedAt:         u.UpdatedAt,
			}
			if opts.IncludeSecrets && u.TOTPSecretEnc != "" {
				if plain, dErr := m.cipher.Decrypt(u.TOTPSecretEnc); dErr == nil {
					ub.TOTPSecret = plain
				}
			}
			usersOut = append(usersOut, ub)
		}
		payload.Users = usersOut
		summary.Counts.Users = len(usersOut)
	}

	if opts.IncludePortalPrefs {
		prefsOut := make([]PortalPrefBackup, 0, len(snap.PortalPrefs))
		for _, p := range snap.PortalPrefs {
			prefsOut = append(prefsOut, PortalPrefBackup{
				UserID:    p.UserID,
				Username:  p.Username,
				DataJSON:  p.DataJSON,
				UpdatedAt: p.UpdatedAt,
			})
		}
		payload.PortalPrefs = prefsOut
		summary.Counts.PortalPrefs = len(prefsOut)
	}

	if opts.IncludeInfra {
		credsOut := make([]DNSCredentialBackup, 0, len(snap.DNSCredentials))
		for _, c := range snap.DNSCredentials {
			cb := DNSCredentialBackup{
				ID:           c.ID,
				Name:         c.Name,
				Provider:     c.Provider,
				ConfigMasked: c.ConfigMasked,
				CreatedAt:    c.CreatedAt,
				UpdatedAt:    c.UpdatedAt,
			}
			if opts.IncludeSecrets && c.ConfigEnc != "" {
				if plainJSON, dErr := m.cipher.Decrypt(c.ConfigEnc); dErr == nil {
					var cfgMap map[string]string
					if json.Unmarshal([]byte(plainJSON), &cfgMap) == nil && len(cfgMap) > 0 {
						cb.Config = cfgMap
						cb.HasSecret = true
					}
				}
			}
			credsOut = append(credsOut, cb)
		}
		payload.DNSCredentials = credsOut
		summary.Counts.DNSCredentials = len(credsOut)

		certsOut := make([]CertificateBackup, 0, len(snap.Certificates))
		for _, cert := range snap.Certificates {
			cb := CertificateBackup{
				Certificate: cert,
			}
			if opts.IncludeCertsFiles {
				if cert.CertPath != "" {
					if b, rErr := os.ReadFile(cert.CertPath); rErr == nil {
						cb.CertPEM = string(b)
					}
				}
				if opts.IncludeSecrets && cert.KeyPath != "" {
					if b, rErr := os.ReadFile(cert.KeyPath); rErr == nil {
						cb.KeyPEM = string(b)
						cb.HasKey = true
					}
				}
			}
			certsOut = append(certsOut, cb)
		}
		payload.Certificates = certsOut
		summary.Counts.Certificates = len(certsOut)

		routersOut := make([]RouterBackup, 0, len(snap.Routers))
		for _, r := range snap.Routers {
			rb := RouterBackup{
				ID:                 r.ID,
				Name:               r.Name,
				Type:               r.Type,
				Endpoint:           r.Endpoint,
				AuthMasked:         r.AuthMasked,
				WANInterface:       r.WANInterface,
				InsecureSkipVerify: r.InsecureSkipVerify,
				Enabled:            r.Enabled,
				IsDefault:          r.IsDefault,
				LastSyncAt:         r.LastSyncAt,
				CreatedAt:          r.CreatedAt,
				UpdatedAt:          r.UpdatedAt,
			}
			if opts.IncludeSecrets && r.AuthEnc != "" {
				if plain, dErr := m.cipher.Decrypt(r.AuthEnc); dErr == nil && plain != "" {
					rb.AuthPlain = plain
					rb.HasSecret = true
				}
			}
			routersOut = append(routersOut, rb)
		}
		payload.Routers = routersOut
		summary.Counts.Routers = len(routersOut)

		payload.ManagedRules = append([]models.ManagedRule(nil), snap.ManagedRules...)
		summary.Counts.ManagedRules = len(payload.ManagedRules)

		if opts.IncludeCertsFiles && m.cfg != nil && m.cfg.ACMEDir != "" {
			acmeFiles := readACMEFiles(m.cfg.ACMEDir, opts.IncludeSecrets)
			payload.ACMEFiles = acmeFiles
			summary.Counts.ACMEFiles = len(acmeFiles)
		}
	}

	if opts.IncludeServices {
		payload.Services = append([]models.Service(nil), snap.Services...)
		summary.Counts.Services = len(payload.Services)
	}

	if opts.IncludeAuditLogs {
		payload.AuditLogs = append([]models.AuditLog(nil), snap.AuditLogs...)
		summary.Counts.AuditLogs = len(payload.AuditLogs)
	}

	env := &Envelope{
		Format:      FormatID,
		Version:     CurrentVersion,
		ExportedAt:  time.Now().UTC(),
		Note:        strings.TrimSpace(opts.Note),
		EncryptMode: mode,
		Summary:     summary,
	}

	switch mode {
	case EncryptModePassphrase:
		plainBytes, err := json.Marshal(payload)
		if err != nil {
			return nil, nil, err
		}
		kdf, nonce, ct, err := appcrypto.EncryptWithPassphrase(plainBytes, opts.Passphrase)
		if err != nil {
			return nil, nil, err
		}
		env.Encrypted = true
		env.KDF = &kdf
		env.Nonce = nonce
		env.Ciphertext = ct
	case EncryptModeMasterKey:
		plainBytes, err := json.Marshal(payload)
		if err != nil {
			return nil, nil, err
		}
		ct, err := m.cipher.Encrypt(string(plainBytes))
		if err != nil {
			return nil, nil, err
		}
		env.Encrypted = true
		env.KDF = &appcrypto.KDFParams{Name: appcrypto.KDFNameMasterKey}
		env.Ciphertext = ct
	default:
		env.Encrypted = false
		env.Payload = &payload
	}

	raw, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	return env, raw, nil
}

// Inspect 解析备份文件并尝试解密，返回外层摘要与解锁后的内容预览
func (m *Manager) Inspect(raw []byte, passphrase string) (*InspectResult, error) {
	env, payload, unlocked, err := m.parseAndUnlock(raw, passphrase, false)
	if err != nil {
		return nil, err
	}
	res := &InspectResult{
		Format:      env.Format,
		Version:     env.Version,
		ExportedAt:  env.ExportedAt,
		Note:        env.Note,
		Encrypted:   env.Encrypted,
		EncryptMode: env.EncryptMode,
		Unlocked:    unlocked,
		Summary:     env.Summary,
	}
	if unlocked && payload != nil {
		res.Preview = buildInspectPreview(payload)
	}
	return res, nil
}

// Restore 解密备份文件并执行跨实例重加密、事务写库、证书/ACME 落盘及可选 Nginx 重建
func (m *Manager) Restore(ctx context.Context, raw []byte, opts RestoreOptions, currentUser *models.User, currentSession *models.Session) (*RestoreResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !opts.RestoreSettings && !opts.RestoreUsers && !opts.RestorePortalPrefs &&
		!opts.RestoreServices && !opts.RestoreInfra && !opts.RestoreAuditLogs {
		return nil, errors.New("请至少选择一个需要恢复的模块")
	}

	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode != RestoreModeReplace {
		mode = RestoreModeMerge
	}

	_, payload, unlocked, err := m.parseAndUnlock(raw, opts.Passphrase, true)
	if err != nil {
		return nil, err
	}
	if !unlocked || payload == nil {
		return nil, errors.New("未能解锁备份载荷")
	}

	if mode == RestoreModeReplace && opts.RestoreUsers {
		hasAdmin := false
		for _, u := range payload.Users {
			if strings.EqualFold(strings.TrimSpace(u.Role), models.RoleAdmin) && u.Enabled && strings.TrimSpace(u.PasswordHash) != "" {
				hasAdmin = true
				break
			}
		}
		if !hasAdmin {
			return nil, errors.New("全量还原用户账号失败：备份中至少需要包含 1 个已启用且含密码哈希的管理员账号（防自锁保护）")
		}
	}

	result := &RestoreResult{
		Mode:     mode,
		Warnings: []string{},
		Notices:  []string{},
	}

	// 导入前自动生成保护快照（失败直接中止，确保始终留有退路）
	if opts.CreatePreBackup && m.cfg != nil && m.cfg.BackupsDir != "" {
		info, snapErr := m.createLocalSnapshotLocked(ctx, ExportOptions{
			IncludeSettings:    true,
			IncludeUsers:       true,
			IncludePortalPrefs: true,
			IncludeServices:    true,
			IncludeInfra:       true,
			IncludeCertsFiles:  true,
			IncludeSecrets:     true,
			IncludeAuditLogs:   true,
			EncryptMode:        EncryptModeMasterKey,
			Note:               "导入前自动保护快照",
		}, "pre-restore")
		if snapErr != nil {
			return nil, fmt.Errorf("创建导入前保护快照失败，已中止导入: %w", snapErr)
		}
		result.PreBackupFilename = info.Filename
	}

	var restoredSettings *models.SystemSettings
	if opts.RestoreSettings && payload.Settings != nil {
		settingsCopy := *payload.Settings
		settingsCopy.SMTPPasswordEnc = ""
		if payload.SMTPPasswordPlain != "" {
			if m.cipher == nil {
				return nil, errors.New("当前实例加密器未初始化，无法重加密 SMTP 密码")
			}
			enc, eErr := m.cipher.Encrypt(payload.SMTPPasswordPlain)
			if eErr != nil {
				return nil, fmt.Errorf("重加密 SMTP 密码失败: %w", eErr)
			}
			settingsCopy.SMTPPasswordEnc = enc
		} else if settingsCopy.SMTPEnabled {
			result.Warnings = append(result.Warnings, "备份中的系统设置未包含 SMTP 明文密码，如需继续使用 SMTP 发信请在「系统设置」中重新填写授权码")
		}
		restoredSettings = &settingsCopy
	}

	txParams := store.RestoreTxParams{
		Mode:               mode,
		RestoreSettings:    opts.RestoreSettings && restoredSettings != nil,
		RestoreUsers:       opts.RestoreUsers,
		RestorePortalPrefs: opts.RestorePortalPrefs,
		RestoreServices:    opts.RestoreServices,
		RestoreInfra:       opts.RestoreInfra,
		RestoreAuditLogs:   opts.RestoreAuditLogs,
		OverwriteExisting:  opts.OverwriteExisting,
		Settings:           restoredSettings,
		Services:           payload.Services,
		ManagedRules:       payload.ManagedRules,
		AuditLogs:          payload.AuditLogs,
	}
	if currentUser != nil {
		txParams.CurrentUserID = currentUser.ID
		txParams.CurrentUsername = currentUser.Username
	}
	txParams.CurrentSession = currentSession

	if opts.RestoreSettings && payload.Settings == nil {
		result.Warnings = append(result.Warnings, "备份文件中不包含全局系统设置数据，已跳过")
	}

	if opts.RestoreUsers {
		usersIn := make([]models.User, 0, len(payload.Users))
		for _, u := range payload.Users {
			mu := models.User{
				ID:                u.ID,
				Username:          u.Username,
				DisplayName:       u.DisplayName,
				Email:             u.Email,
				EmailVerified:     u.EmailVerified,
				PasswordHash:      u.PasswordHash,
				Role:              u.Role,
				TOTPEnabled:       u.TOTPEnabled,
				RecoveryCodesJSON: u.RecoveryCodesJSON,
				Enabled:           u.Enabled,
				CreatedAt:         u.CreatedAt,
				UpdatedAt:         u.UpdatedAt,
			}
			if u.TOTPSecret != "" {
				enc, eErr := m.cipher.Encrypt(u.TOTPSecret)
				if eErr != nil {
					return nil, fmt.Errorf("重加密用户 %q 的 2FA 密钥失败: %w", u.Username, eErr)
				}
				mu.TOTPSecretEnc = enc
			} else if u.TOTPEnabled {
				mu.TOTPEnabled = false
				mu.RecoveryCodesJSON = "[]"
				result.Warnings = append(result.Warnings, fmt.Sprintf("用户「%s」的备份不含 2FA 明文密钥，已自动降级关闭其 2FA", u.Username))
			}
			usersIn = append(usersIn, mu)
		}
		txParams.Users = usersIn
	}

	if opts.RestorePortalPrefs {
		prefsIn := make([]store.PortalPrefRow, 0, len(payload.PortalPrefs))
		for _, p := range payload.PortalPrefs {
			prefsIn = append(prefsIn, store.PortalPrefRow{
				UserID:    p.UserID,
				Username:  p.Username,
				DataJSON:  p.DataJSON,
				UpdatedAt: p.UpdatedAt,
			})
		}
		txParams.PortalPrefs = prefsIn
	}

	if opts.RestoreInfra {
		credsIn := make([]store.RestoreDNSCredentialInput, 0, len(payload.DNSCredentials))
		for _, c := range payload.DNSCredentials {
			item := store.RestoreDNSCredentialInput{
				DNSCredential: models.DNSCredential{
					ID:           c.ID,
					Name:         c.Name,
					Provider:     c.Provider,
					ConfigMasked: c.ConfigMasked,
					CreatedAt:    c.CreatedAt,
					UpdatedAt:    c.UpdatedAt,
				},
			}
			if c.HasSecret && len(c.Config) > 0 {
				cfgBytes, err := json.Marshal(c.Config)
				if err != nil {
					return nil, err
				}
				enc, err := m.cipher.Encrypt(string(cfgBytes))
				if err != nil {
					return nil, fmt.Errorf("重加密 DNS 凭证「%s」失败: %w", c.Name, err)
				}
				item.ConfigEnc = enc
				item.HasSecret = true
				if len(item.ConfigMasked) == 0 {
					masked := make(map[string]string, len(c.Config))
					for k, v := range c.Config {
						masked[k] = appcrypto.MaskSecret(v)
					}
					item.ConfigMasked = masked
				}
			}
			credsIn = append(credsIn, item)
		}
		txParams.DNSCredentials = credsIn

		certsIn := make([]models.Certificate, 0, len(payload.Certificates))
		for _, cert := range payload.Certificates {
			certsIn = append(certsIn, cert.Certificate)
		}
		txParams.Certificates = certsIn

		routersIn := make([]store.RestoreRouterInput, 0, len(payload.Routers))
		for _, r := range payload.Routers {
			item := store.RestoreRouterInput{
				RouterConfig: models.RouterConfig{
					ID:                 r.ID,
					Name:               r.Name,
					Type:               r.Type,
					Endpoint:           r.Endpoint,
					AuthMasked:         r.AuthMasked,
					WANInterface:       r.WANInterface,
					InsecureSkipVerify: r.InsecureSkipVerify,
					Enabled:            r.Enabled,
					IsDefault:          r.IsDefault,
					LastSyncAt:         r.LastSyncAt,
					CreatedAt:          r.CreatedAt,
					UpdatedAt:          r.UpdatedAt,
				},
			}
			if r.HasSecret && r.AuthPlain != "" {
				enc, err := m.cipher.Encrypt(r.AuthPlain)
				if err != nil {
					return nil, fmt.Errorf("重加密路由器「%s」凭据失败: %w", r.Name, err)
				}
				item.AuthEnc = enc
				item.HasSecret = true
				if item.AuthMasked == "" {
					item.AuthMasked = appcrypto.MaskSecret(r.AuthPlain)
				}
			}
			routersIn = append(routersIn, item)
		}
		txParams.Routers = routersIn
	}

	txRes, err := m.store.RestoreSnapshot(ctx, txParams)
	if err != nil {
		return nil, err
	}
	result.Counts = txRes.Counts
	result.ReauthRequired = txRes.ReauthRequired
	result.Warnings = append(result.Warnings, txRes.Warnings...)

	// 落盘证书 PEM 文件并修正数据库中的文件路径为目标实例真实路径
	if opts.RestoreInfra && opts.RestoreCertsFiles && m.cfg != nil {
		if m.cfg.CertsDir != "" {
			for _, cert := range payload.Certificates {
				finalID, ok := txRes.CertIDMap[cert.ID]
				if !ok || finalID <= 0 {
					continue
				}
				if cert.CertPEM == "" && cert.KeyPEM == "" {
					continue
				}
				certDir := filepath.Join(m.cfg.CertsDir, fmt.Sprintf("cert_%d", finalID))
				if mkErr := os.MkdirAll(certDir, 0o750); mkErr != nil {
					result.Warnings = append(result.Warnings, fmt.Sprintf("创建证书 #%d 目录失败: %v", finalID, mkErr))
					continue
				}
				var newCertPath, newKeyPath string
				if cert.CertPEM != "" {
					p := filepath.Join(certDir, "fullchain.pem")
					if wErr := os.WriteFile(p, []byte(cert.CertPEM), 0o644); wErr != nil {
						result.Warnings = append(result.Warnings, fmt.Sprintf("写入证书 #%d 公钥文件失败: %v", finalID, wErr))
						continue
					}
					newCertPath = p
				}
				if cert.KeyPEM != "" {
					p := filepath.Join(certDir, "privkey.pem")
					if wErr := os.WriteFile(p, []byte(cert.KeyPEM), 0o600); wErr != nil {
						result.Warnings = append(result.Warnings, fmt.Sprintf("写入证书 #%d 私钥文件失败: %v", finalID, wErr))
						continue
					}
					newKeyPath = p
				} else if cert.CertPEM != "" {
					result.Warnings = append(result.Warnings, fmt.Sprintf("证书「%s」仅恢复了公钥，未包含私钥（脱敏导出不含私钥），需重新签发后方可用于 HTTPS 反代", cert.Name))
				}
				if uErr := m.store.UpdateCertificatePaths(ctx, finalID, newCertPath, newKeyPath); uErr != nil {
					result.Warnings = append(result.Warnings, fmt.Sprintf("更新证书 #%d 路径失败: %v", finalID, uErr))
				} else if newCertPath != "" || newKeyPath != "" {
					result.CertFilesRestored++
				}
			}
		}

		if m.cfg.ACMEDir != "" && len(payload.ACMEFiles) > 0 {
			if mkErr := os.MkdirAll(m.cfg.ACMEDir, 0o750); mkErr != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("创建 ACME 目录失败: %v", mkErr))
			} else {
				for _, af := range payload.ACMEFiles {
					if !acmeFilePattern.MatchString(af.Name) {
						result.Warnings = append(result.Warnings, fmt.Sprintf("跳过非法 ACME 文件名: %s", af.Name))
						continue
					}
					targetPath := filepath.Join(m.cfg.ACMEDir, af.Name)
					if wErr := os.WriteFile(targetPath, []byte(af.Content), 0o600); wErr != nil {
						result.Warnings = append(result.Warnings, fmt.Sprintf("恢复 ACME 文件 %s 失败: %v", af.Name, wErr))
						continue
					}
					result.ACMEFilesRestored++
				}
			}
		}
	}

	// 按恢复后的最新服务和证书状态重建 Nginx 配置
	if opts.RebuildNginx && m.nginxMgr != nil {
		services, sErr := m.store.ListServices(ctx)
		certs, cErr := m.store.ListCertificates(ctx)
		if sErr != nil || cErr != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("读取最新服务/证书以重建 Nginx 失败: %v %v", sErr, cErr))
		} else {
			certsByID := make(map[int64]*models.Certificate, len(certs))
			for i := range certs {
				certsByID[certs[i].ID] = &certs[i]
			}
			applied, nWarnings, nErr := m.nginxMgr.SyncAllServices(ctx, services, certsByID, mode == RestoreModeReplace)
			result.NginxApplied = applied
			result.Warnings = append(result.Warnings, nWarnings...)
			if nErr != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("数据已入库，但重建托管 Nginx 失败: %v", nErr))
			}
		}
	}

	if opts.RestoreServices || opts.RestoreInfra {
		result.Notices = append(result.Notices, "为避免误改动现有路由器端口转发，导入不会自动推送路由器规则；如需同步外网放行规则，请前往「路由联动与对账」执行漂移扫描与一键对账。")
	}

	return result, nil
}

// ListLocalSnapshots 列出服务器本地备份目录中的快照元数据（按时间倒序）
func (m *Manager) ListLocalSnapshots() ([]LocalSnapshotInfo, error) {
	if m.cfg == nil || m.cfg.BackupsDir == "" {
		return []LocalSnapshotInfo{}, nil
	}
	entries, err := os.ReadDir(m.cfg.BackupsDir)
	if errors.Is(err, os.ErrNotExist) {
		return []LocalSnapshotInfo{}, nil
	}
	if err != nil {
		return nil, err
	}

	list := make([]LocalSnapshotInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !snapshotFilenamePattern.MatchString(entry.Name()) {
			continue
		}
		fullPath := filepath.Join(m.cfg.BackupsDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		var env Envelope
		if err := json.Unmarshal(raw, &env); err != nil || env.Format != FormatID {
			continue
		}
		exportedAt := env.ExportedAt
		if exportedAt.IsZero() {
			exportedAt = info.ModTime().UTC()
		}
		list = append(list, LocalSnapshotInfo{
			Filename:    entry.Name(),
			SizeBytes:   info.Size(),
			ExportedAt:  exportedAt,
			Note:        env.Note,
			Encrypted:   env.Encrypted,
			EncryptMode: env.EncryptMode,
			Summary:     env.Summary,
		})
	}

	sort.Slice(list, func(i, j int) bool {
		if !list[i].ExportedAt.Equal(list[j].ExportedAt) {
			return list[i].ExportedAt.After(list[j].ExportedAt)
		}
		return list[i].Filename > list[j].Filename
	})
	return list, nil
}

// CreateLocalSnapshot 立即创建一条服务器本地备份快照
func (m *Manager) CreateLocalSnapshot(ctx context.Context, opts ExportOptions) (*LocalSnapshotInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.createLocalSnapshotLocked(ctx, opts, "backup")
}

func (m *Manager) createLocalSnapshotLocked(ctx context.Context, opts ExportOptions, prefix string) (*LocalSnapshotInfo, error) {
	if m.cfg == nil || m.cfg.BackupsDir == "" {
		return nil, errors.New("未配置本地备份存储目录")
	}
	if err := os.MkdirAll(m.cfg.BackupsDir, 0o750); err != nil {
		return nil, fmt.Errorf("创建本地备份目录失败: %w", err)
	}

	env, raw, err := m.Export(ctx, opts)
	if err != nil {
		return nil, err
	}

	filename := fmt.Sprintf("%s-%s.json", prefix, time.Now().UTC().Format("20060102-150405"))
	targetPath := filepath.Join(m.cfg.BackupsDir, filename)
	if _, err := os.Stat(targetPath); err == nil {
		suffixBytes := make([]byte, 3)
		_, _ = rand.Read(suffixBytes)
		filename = fmt.Sprintf("%s-%s-%s.json", prefix, time.Now().UTC().Format("20060102-150405"), hex.EncodeToString(suffixBytes))
		targetPath = filepath.Join(m.cfg.BackupsDir, filename)
	}

	tmpPath := targetPath + ".tmp"
	if err := os.WriteFile(tmpPath, raw, 0o600); err != nil {
		return nil, fmt.Errorf("写入本地快照临时文件失败: %w", err)
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("保存本地快照文件失败: %w", err)
	}

	return &LocalSnapshotInfo{
		Filename:    filename,
		SizeBytes:   int64(len(raw)),
		ExportedAt:  env.ExportedAt,
		Note:        env.Note,
		Encrypted:   env.Encrypted,
		EncryptMode: env.EncryptMode,
		Summary:     env.Summary,
	}, nil
}

// ReadLocalSnapshot 读取并校验指定服务器本地快照文件内容
func (m *Manager) ReadLocalSnapshot(filename string) ([]byte, error) {
	if err := ValidateSnapshotFilename(filename); err != nil {
		return nil, err
	}
	if m.cfg == nil || m.cfg.BackupsDir == "" {
		return nil, errors.New("未配置本地备份目录")
	}
	data, err := os.ReadFile(filepath.Join(m.cfg.BackupsDir, filename))
	if errors.Is(err, os.ErrNotExist) {
		return nil, os.ErrNotExist
	}
	return data, err
}

// DeleteLocalSnapshot 安全删除指定的服务器本地快照文件
func (m *Manager) DeleteLocalSnapshot(filename string) error {
	if err := ValidateSnapshotFilename(filename); err != nil {
		return err
	}
	if m.cfg == nil || m.cfg.BackupsDir == "" {
		return errors.New("未配置本地备份目录")
	}
	err := os.Remove(filepath.Join(m.cfg.BackupsDir, filename))
	if errors.Is(err, os.ErrNotExist) {
		return os.ErrNotExist
	}
	return err
}

// ValidateSnapshotFilename 严格校验本地快照文件名，杜绝路径穿越
func ValidateSnapshotFilename(filename string) error {
	if !snapshotFilenamePattern.MatchString(filename) || strings.Contains(filename, "..") {
		return errors.New("非法快照文件名")
	}
	return nil
}

func (m *Manager) parseAndUnlock(raw []byte, passphrase string, requireUnlock bool) (*Envelope, *Payload, bool, error) {
	if len(raw) == 0 {
		return nil, nil, false, errors.New("备份文件内容为空")
	}
	if len(raw) > MaxBackupFileSize {
		return nil, nil, false, fmt.Errorf("备份文件过大（最大支持 %d MiB）", MaxBackupFileSize>>20)
	}

	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, nil, false, fmt.Errorf("备份文件 JSON 格式无效: %w", err)
	}
	if env.Format != FormatID {
		return nil, nil, false, errors.New("不是有效的 HomeLab Portal 备份文件")
	}
	if env.Version != CurrentVersion {
		return nil, nil, false, fmt.Errorf("不支持的备份文件版本: v%d", env.Version)
	}

	if !env.Encrypted {
		if env.Payload == nil {
			return nil, nil, false, errors.New("未加密备份缺少 payload 数据")
		}
		return &env, env.Payload, true, nil
	}

	encMode := strings.ToLower(strings.TrimSpace(env.EncryptMode))
	if encMode == "" && env.KDF != nil {
		encMode = env.KDF.Name
	}

	switch encMode {
	case EncryptModeMasterKey:
		if m.cipher == nil {
			return nil, nil, false, errors.New("主密钥加密器未初始化")
		}
		plain, err := m.cipher.Decrypt(env.Ciphertext)
		if err != nil {
			return nil, nil, false, errors.New("该备份使用另一台实例的主密钥加密，无法在当前实例解密；跨机迁移请使用「备份密码加密」模式导出")
		}
		var payload Payload
		if err := json.Unmarshal([]byte(plain), &payload); err != nil {
			return nil, nil, false, fmt.Errorf("解析解密后的备份数据失败: %w", err)
		}
		return &env, &payload, true, nil

	case EncryptModePassphrase, appcrypto.KDFNameArgon2id:
		if passphrase == "" {
			if requireUnlock {
				return nil, nil, false, errors.New("该备份已加密，请输入备份密码")
			}
			return &env, nil, false, nil
		}
		if env.KDF == nil {
			return nil, nil, false, errors.New("加密备份缺少 KDF 参数")
		}
		plainBytes, err := appcrypto.DecryptWithPassphrase(*env.KDF, env.Nonce, env.Ciphertext, passphrase)
		if err != nil {
			return nil, nil, false, err
		}
		var payload Payload
		if err := json.Unmarshal(plainBytes, &payload); err != nil {
			return nil, nil, false, fmt.Errorf("解析解密后的备份数据失败: %w", err)
		}
		return &env, &payload, true, nil

	default:
		return nil, nil, false, fmt.Errorf("不支持的备份加密模式: %s", encMode)
	}
}

func buildInspectPreview(p *Payload) *InspectPreview {
	prev := &InspectPreview{
		ServiceNames: make([]string, 0, len(p.Services)),
		Usernames:    make([]string, 0, len(p.Users)),
		RouterNames:  make([]string, 0, len(p.Routers)),
		CertNames:    make([]string, 0, len(p.Certificates)),
		Warnings:     []string{},
	}
	if p.Settings != nil {
		prev.SiteTitle = p.Settings.SiteTitle
		prev.DDNSDomain = p.Settings.DDNSDomain
	}
	for _, s := range p.Services {
		prev.ServiceNames = append(prev.ServiceNames, s.Name)
	}
	for _, u := range p.Users {
		prev.Usernames = append(prev.Usernames, u.Username)
	}
	for _, r := range p.Routers {
		prev.RouterNames = append(prev.RouterNames, r.Name)
		if !r.HasSecret {
			prev.Warnings = append(prev.Warnings, fmt.Sprintf("路由器「%s」不含认证凭据（脱敏备份）", r.Name))
		}
	}
	for _, c := range p.DNSCredentials {
		if !c.HasSecret {
			prev.Warnings = append(prev.Warnings, fmt.Sprintf("DNS 凭证「%s」不含敏感密钥（脱敏备份）", c.Name))
		}
	}
	for _, cert := range p.Certificates {
		prev.CertNames = append(prev.CertNames, cert.Name)
		if cert.Status == "issued" && !cert.HasKey {
			prev.Warnings = append(prev.Warnings, fmt.Sprintf("证书「%s」不含私钥 PEM 文件", cert.Name))
		}
	}
	return prev
}

func readACMEFiles(acmeDir string, includeKeys bool) []ACMEFileBackup {
	entries, err := os.ReadDir(acmeDir)
	if err != nil {
		return nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var out []ACMEFileBackup
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !acmeFilePattern.MatchString(name) {
			continue
		}
		if strings.HasSuffix(name, ".key") && !includeKeys {
			continue
		}
		b, err := os.ReadFile(filepath.Join(acmeDir, name))
		if err != nil {
			continue
		}
		out = append(out, ACMEFileBackup{
			Name:    name,
			Content: string(b),
		})
	}
	return out
}

func normalizeEncryptMode(mode string, requireEncrypted bool) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case EncryptModePassphrase:
		return EncryptModePassphrase
	case EncryptModeMasterKey:
		return EncryptModeMasterKey
	case EncryptModeNone:
		return EncryptModeNone
	default:
		if requireEncrypted {
			return EncryptModePassphrase
		}
		return EncryptModeNone
	}
}
