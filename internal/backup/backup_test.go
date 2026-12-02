package backup

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/store"
)

type mockNginxExec struct {
	testErr error
}

func (m *mockNginxExec) Test(ctx context.Context) (string, error) {
	if m.testErr != nil {
		return "syntax error", m.testErr
	}
	return "syntax is ok", nil
}

func (m *mockNginxExec) Reload(ctx context.Context) (string, error) {
	return "reloaded", nil
}

type testEnv struct {
	cfg      *config.Config
	store    *store.Store
	cipher   *appcrypto.Cipher
	nginxMgr *nginx.Manager
	mgr      *Manager
	exec     *mockNginxExec
}

func newTestEnv(t *testing.T, masterSeed byte) *testEnv {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Load()
	cfg.DataDir = dir
	cfg.DBPath = filepath.Join(dir, "homelab.db")
	cfg.MasterKeyFile = filepath.Join(dir, "master.key")
	cfg.CertsDir = filepath.Join(dir, "certs")
	cfg.ACMEDir = filepath.Join(dir, "acme")
	cfg.BackupsDir = filepath.Join(dir, "backups")
	cfg.NginxConfDir = filepath.Join(dir, "conf.d")
	cfg.NginxStreamDir = filepath.Join(dir, "stream.d")
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}

	st, err := store.Open(cfg.DBPath, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	key := make([]byte, 32)
	for i := range key {
		key[i] = masterSeed + byte(i)
	}
	cipher, err := appcrypto.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	exec := &mockNginxExec{}
	nginxMgr := nginx.NewManager(cfg.NginxConfDir, cfg.NginxStreamDir, exec, false)
	mgr := NewManager(cfg, st, cipher, nginxMgr)
	return &testEnv{
		cfg:      cfg,
		store:    st,
		cipher:   cipher,
		nginxMgr: nginxMgr,
		mgr:      mgr,
		exec:     exec,
	}
}

func seedFullInstance(t *testing.T, env *testEnv) (*models.User, *models.Session) {
	t.Helper()
	ctx := context.Background()

	hash, err := appcrypto.HashPassword("Admin#2026")
	if err != nil {
		t.Fatal(err)
	}
	totpEnc, err := env.cipher.Encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	admin := &models.User{
		Username:          "admin",
		DisplayName:       "主管理员",
		PasswordHash:      hash,
		Role:              models.RoleAdmin,
		TOTPSecretEnc:     totpEnc,
		TOTPEnabled:       true,
		RecoveryCodesJSON: `["rec1"]`,
		Enabled:           true,
	}
	if err := env.store.CreateUser(ctx, admin); err != nil {
		t.Fatal(err)
	}
	memberHash, _ := appcrypto.HashPassword("Member#2026")
	member := &models.User{
		Username:     "alice",
		DisplayName:  "Alice",
		PasswordHash: memberHash,
		Role:         models.RoleMember,
		Enabled:      true,
	}
	if err := env.store.CreateUser(ctx, member); err != nil {
		t.Fatal(err)
	}

	sess := &models.Session{
		TokenHash:  appcrypto.HashSessionToken("tok-admin"),
		UserID:     admin.ID,
		Pending2FA: false,
		ClientIP:   "192.168.1.50",
		ExpiresAt:  time.Now().UTC().Add(24 * time.Hour),
	}
	if err := env.store.CreateSession(ctx, sess); err != nil {
		t.Fatal(err)
	}

	if _, err := env.store.SaveUserPortalPrefs(ctx, admin.ID, `{"theme":"aurora","bookmarks":[{"id":"b1","title":"Router"}]}`); err != nil {
		t.Fatal(err)
	}

	dnsEnc, _ := env.cipher.Encrypt(`{"CF_DNS_API_TOKEN":"cf-secret-token-xyz"}`)
	cred := &models.DNSCredential{
		Name:         "Cloudflare主账号",
		Provider:     "cloudflare",
		ConfigEnc:    dnsEnc,
		ConfigMasked: map[string]string{"CF_DNS_API_TOKEN": "cf-******xyz"},
	}
	if err := env.store.CreateDNSCredential(ctx, cred); err != nil {
		t.Fatal(err)
	}

	certDir := filepath.Join(env.cfg.CertsDir, "cert_1")
	_ = os.MkdirAll(certDir, 0o750)
	certPath := filepath.Join(certDir, "fullchain.pem")
	keyPath := filepath.Join(certDir, "privkey.pem")
	_ = os.WriteFile(certPath, []byte("-----BEGIN CERTIFICATE-----\nCERTDATA\n-----END CERTIFICATE-----\n"), 0o644)
	_ = os.WriteFile(keyPath, []byte("-----BEGIN EC PRIVATE KEY-----\nKEYDATA\n-----END EC PRIVATE KEY-----\n"), 0o600)

	exp := time.Now().UTC().Add(60 * 24 * time.Hour)
	cert := &models.Certificate{
		Name:            "泛域名证书",
		Domains:         []string{"*.home.example.com"},
		DNSCredentialID: cred.ID,
		CAProvider:      "letsencrypt",
		CertPath:        certPath,
		KeyPath:         keyPath,
		Issuer:          "Let's Encrypt",
		ExpiresAt:       &exp,
		AutoRenew:       true,
		Status:          "issued",
	}
	if err := env.store.CreateCertificate(ctx, cert); err != nil {
		t.Fatal(err)
	}

	_ = os.WriteFile(filepath.Join(env.cfg.ACMEDir, "account_a1b2c3.json"), []byte(`{"email":"admin@example.com"}`), 0o600)
	_ = os.WriteFile(filepath.Join(env.cfg.ACMEDir, "account_a1b2c3.key"), []byte("ACME-KEY-DATA"), 0o600)

	routerEnc, _ := env.cipher.Encrypt("opn-key:opn-secret")
	rc := &models.RouterConfig{
		Name:         "主路由 OPNsense",
		Type:         models.RouterTypeOPNsense,
		Endpoint:     "https://192.168.1.1",
		AuthEnc:      routerEnc,
		AuthMasked:   "opn******ret",
		WANInterface: "wan",
		Enabled:      true,
		IsDefault:    true,
	}
	if err := env.store.CreateRouterConfig(ctx, rc); err != nil {
		t.Fatal(err)
	}

	settings := &models.SystemSettings{
		SiteTitle:              "星海实验室",
		DDNSDomain:             "home.example.com",
		DefaultWANHTTPSPort:    8443,
		HostLANIP:              "192.168.1.10",
		LANProbeEnabled:        true,
		AdminLANOnly:           true,
		AdminAllowCIDRs:        "127.0.0.1/32,192.168.0.0/16",
		AdminDenyStatus:        403,
		ACMEEmail:              "admin@example.com",
		ACMECA:                 "letsencrypt",
		DefaultDNSCredentialID: cred.ID,
	}
	if err := env.store.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}

	svc := &models.Service{
		Name:             "Jellyfin",
		GroupName:        "影音",
		Visibility:       models.VisibilityMember,
		LANURL:           "http://192.168.1.20:8096",
		ExposeWAN:        true,
		Protocol:         models.ProtocolL7,
		Domain:           "jf.home.example.com",
		WANPort:          8443,
		ListenPort:       8443,
		UpstreamHost:     "192.168.1.20",
		UpstreamPort:     8096,
		UpstreamScheme:   "http",
		CertID:           cert.ID,
		ForceHTTPS:       true,
		WebSocketEnabled: true,
		RealIPEnabled:    true,
		RouterID:         rc.ID,
		Status:           models.ServiceStatusRunning,
	}
	if err := env.store.CreateService(ctx, svc); err != nil {
		t.Fatal(err)
	}

	_ = env.store.UpsertManagedRule(ctx, &models.ManagedRule{
		RouterID:   rc.ID,
		WANPort:    8443,
		Proto:      models.L4ProtoTCP,
		TargetIP:   "192.168.1.10",
		TargetPort: 8443,
		DNATRuleID: "uuid-1",
		SyncStatus: models.RuleSyncSynced,
	})

	env.store.RecordAudit(ctx, admin.ID, admin.Username, "service.publish", "service", "1", "192.168.1.50", models.AuditSuccess, nil)

	return admin, sess
}

func TestExportSecurityGuardAndCrossInstanceMigration(t *testing.T) {
	ctx := context.Background()
	src := newTestEnv(t, 1)
	seedFullInstance(t, src)

	// 1. 包含敏感凭证或用户时禁止明文导出
	if _, _, err := src.mgr.Export(ctx, ExportOptions{
		IncludeServices: true,
		IncludeSecrets:  true,
		EncryptMode:     EncryptModeNone,
	}); err == nil {
		t.Fatalf("expected plain export with secrets to be rejected")
	}
	if _, _, err := src.mgr.Export(ctx, ExportOptions{
		IncludeUsers: true,
		EncryptMode:  EncryptModeNone,
	}); err == nil {
		t.Fatalf("expected plain export with users to be rejected")
	}

	// 2. 仅导出服务和设置为明文脱敏 JSON 应当允许
	envPlain, rawPlain, err := src.mgr.Export(ctx, ExportOptions{
		IncludeSettings: true,
		IncludeServices: true,
		EncryptMode:     EncryptModeNone,
		Note:            "明文服务清单",
	})
	if err != nil {
		t.Fatalf("plain export without secrets/users failed: %v", err)
	}
	if envPlain.Encrypted || envPlain.Summary.Counts.Services != 1 {
		t.Fatalf("unexpected plain envelope: %+v", envPlain)
	}
	_ = rawPlain

	// 3. 使用密码加密导出全量数据（含密钥与证书文件）
	_, rawEncrypted, err := src.mgr.Export(ctx, ExportOptions{
		IncludeSettings:    true,
		IncludeUsers:       true,
		IncludePortalPrefs: true,
		IncludeServices:    true,
		IncludeInfra:       true,
		IncludeCertsFiles:  true,
		IncludeSecrets:     true,
		IncludeAuditLogs:   true,
		EncryptMode:        EncryptModePassphrase,
		Passphrase:         "Migrate#2026",
		Note:               "全量跨机迁移包",
	})
	if err != nil {
		t.Fatalf("encrypted export failed: %v", err)
	}

	// 4. 在另一台拥有全新主密钥和独立路径的实例 B 上预览与全量恢复
	dst := newTestEnv(t, 99)

	// 不传密码预览应返回 unlocked=false 但包含外层摘要
	inspectLocked, err := dst.mgr.Inspect(rawEncrypted, "")
	if err != nil {
		t.Fatalf("Inspect locked failed: %v", err)
	}
	if inspectLocked.Unlocked || inspectLocked.Summary.Counts.Services != 1 || inspectLocked.Note != "全量跨机迁移包" {
		t.Fatalf("unexpected locked inspect: %+v", inspectLocked)
	}

	// 传错密码应报错
	if _, err := dst.mgr.Inspect(rawEncrypted, "WrongPass"); err == nil {
		t.Fatalf("expected wrong passphrase inspect to fail")
	}

	// 传正确密码预览成功
	inspectUnlocked, err := dst.mgr.Inspect(rawEncrypted, "Migrate#2026")
	if err != nil || !inspectUnlocked.Unlocked || inspectUnlocked.Preview == nil {
		t.Fatalf("Inspect unlocked failed: res=%+v err=%v", inspectUnlocked, err)
	}
	if inspectUnlocked.Preview.SiteTitle != "星海实验室" || len(inspectUnlocked.Preview.ServiceNames) != 1 {
		t.Fatalf("unexpected preview: %+v", inspectUnlocked.Preview)
	}

	// 在实例 B 初始化一个新管理员并保持登录会话
	dstHash, _ := appcrypto.HashPassword("Temp#2026")
	dstAdmin := &models.User{
		Username: "admin", DisplayName: "目标管理员", PasswordHash: dstHash, Role: models.RoleAdmin, Enabled: true,
	}
	if err := dst.store.CreateUser(ctx, dstAdmin); err != nil {
		t.Fatal(err)
	}
	dstSess := &models.Session{
		TokenHash: appcrypto.HashSessionToken("dst-token"),
		UserID:    dstAdmin.ID,
		ClientIP:  "127.0.0.1",
		ExpiresAt: time.Now().UTC().Add(12 * time.Hour),
	}
	if err := dst.store.CreateSession(ctx, dstSess); err != nil {
		t.Fatal(err)
	}

	// 预置一个旧 Nginx 孤立文件，验证 replace 模式会清理它并重建 Jellyfin 配置
	orphanConf := filepath.Join(dst.cfg.NginxConfDir, "app_888.conf")
	_ = os.WriteFile(orphanConf, []byte("# old orphan"), 0o644)

	restoreRes, err := dst.mgr.Restore(ctx, rawEncrypted, RestoreOptions{
		Passphrase:         "Migrate#2026",
		Mode:               RestoreModeReplace,
		RestoreSettings:    true,
		RestoreUsers:       true,
		RestorePortalPrefs: true,
		RestoreServices:    true,
		RestoreInfra:       true,
		RestoreCertsFiles:  true,
		RestoreAuditLogs:   true,
		CreatePreBackup:    true,
		RebuildNginx:       true,
	}, dstAdmin, dstSess)
	if err != nil {
		t.Fatalf("cross-instance restore failed: %v", err)
	}
	if restoreRes.ReauthRequired {
		t.Fatalf("expected current admin session to be preserved when matching admin username exists")
	}
	if restoreRes.PreBackupFilename == "" || restoreRes.CertFilesRestored != 1 || restoreRes.ACMEFilesRestored != 2 || restoreRes.NginxApplied != 1 {
		t.Fatalf("unexpected restore result: %+v", restoreRes)
	}

	// 验证目标实例会话依然有效
	if _, _, err := dst.store.GetSession(ctx, dstSess.TokenHash); err != nil {
		t.Fatalf("expected admin session to survive replace restore, err=%v", err)
	}

	// 验证 DNS 凭证与路由器凭据已在目标实例用新 master.key 重加密，可正常解密
	creds, _ := dst.store.ListDNSCredentials(ctx)
	if len(creds) != 1 {
		t.Fatalf("expected 1 DNS cred, got %d", len(creds))
	}
	plainDNS, err := dst.cipher.Decrypt(creds[0].ConfigEnc)
	if err != nil || !strings.Contains(plainDNS, "cf-secret-token-xyz") {
		t.Fatalf("expected re-encrypted DNS credential to decrypt in dst instance, got %q err=%v", plainDNS, err)
	}

	routers, _ := dst.store.ListRouterConfigs(ctx)
	if len(routers) != 1 {
		t.Fatalf("expected 1 router, got %d", len(routers))
	}
	plainRouter, err := dst.cipher.Decrypt(routers[0].AuthEnc)
	if err != nil || plainRouter != "opn-key:opn-secret" {
		t.Fatalf("expected re-encrypted router auth to decrypt in dst instance, got %q err=%v", plainRouter, err)
	}

	// 验证 TOTP 密钥可用新主密钥解密
	restoredAdmin, _ := dst.store.GetUserByUsername(ctx, "admin")
	plainTOTP, err := dst.cipher.Decrypt(restoredAdmin.TOTPSecretEnc)
	if err != nil || plainTOTP != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("expected re-encrypted TOTP secret, got %q err=%v", plainTOTP, err)
	}

	// 验证个人偏好与证书路径已指向实例 B 的 CertsDir
	prefsJSON, _, err := dst.store.GetUserPortalPrefs(ctx, restoredAdmin.ID)
	if err != nil || !strings.Contains(prefsJSON, "aurora") {
		t.Fatalf("expected restored portal prefs, got %q err=%v", prefsJSON, err)
	}
	certs, _ := dst.store.ListCertificates(ctx)
	if len(certs) != 1 || !strings.HasPrefix(certs[0].CertPath, dst.cfg.CertsDir) {
		t.Fatalf("expected cert path rewritten to dst CertsDir (%s), got %+v", dst.cfg.CertsDir, certs)
	}
	if _, err := os.Stat(certs[0].KeyPath); err != nil {
		t.Fatalf("expected restored private key file at %s: %v", certs[0].KeyPath, err)
	}
	if _, err := os.Stat(filepath.Join(dst.cfg.ACMEDir, "account_a1b2c3.key")); err != nil {
		t.Fatalf("expected restored ACME account key file: %v", err)
	}

	// 验证 Nginx 孤立文件被清理且 app_1.conf 已用目标证书路径重建
	if _, err := os.Stat(orphanConf); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected orphan nginx conf removed on replace restore")
	}
	jfConfBytes, err := os.ReadFile(filepath.Join(dst.cfg.NginxConfDir, "app_1.conf"))
	if err != nil || !strings.Contains(string(jfConfBytes), certs[0].CertPath) {
		t.Fatalf("expected rebuilt nginx conf using dst cert path, err=%v", err)
	}

	// 验证导入前自动保护快照可用，且可通过本地快照回滚恢复到导入前状态（只有 admin 用户）
	snapshots, err := dst.mgr.ListLocalSnapshots()
	if err != nil || len(snapshots) != 1 || snapshots[0].Filename != restoreRes.PreBackupFilename {
		t.Fatalf("expected 1 pre-restore snapshot, got %+v err=%v", snapshots, err)
	}
	snapRaw, err := dst.mgr.ReadLocalSnapshot(restoreRes.PreBackupFilename)
	if err != nil {
		t.Fatal(err)
	}
	// 使用另一台实例主密钥加密的 master-key 快照必须在跨实例时友好报错
	if _, err := src.mgr.Inspect(snapRaw, ""); err == nil || !strings.Contains(err.Error(), "主密钥") {
		t.Fatalf("expected master-key snapshot from dst to fail on src with clear error, got %v", err)
	}
	// 在 dst 本机直接免密回滚到 pre-restore 快照
	if _, err := dst.mgr.Restore(ctx, snapRaw, RestoreOptions{
		Mode:               RestoreModeReplace,
		RestoreSettings:    true,
		RestoreUsers:       true,
		RestorePortalPrefs: true,
		RestoreServices:    true,
		RestoreInfra:       true,
		RestoreCertsFiles:  true,
		RebuildNginx:       true,
	}, restoredAdmin, dstSess); err != nil {
		t.Fatalf("rollback from pre-restore snapshot failed: %v", err)
	}
	usersAfterRollback, _ := dst.store.ListUsers(ctx)
	if len(usersAfterRollback) != 1 {
		t.Fatalf("expected 1 user after rollback to pre-restore snapshot, got %d", len(usersAfterRollback))
	}
}

func TestMergeModeIDRemappingAndReplaceLockoutGuard(t *testing.T) {
	ctx := context.Background()
	src := newTestEnv(t, 10)
	seedFullInstance(t, src)

	_, rawEnc, err := src.mgr.Export(ctx, ExportOptions{
		IncludeSettings:    true,
		IncludeUsers:       true,
		IncludePortalPrefs: true,
		IncludeServices:    true,
		IncludeInfra:       true,
		IncludeCertsFiles:  true,
		IncludeSecrets:     true,
		EncryptMode:        EncryptModePassphrase,
		Passphrase:         "MergePass#1",
	})
	if err != nil {
		t.Fatal(err)
	}

	dst := newTestEnv(t, 20)
	// 在目标库预先制造错位 ID，测试 merge 模式的重映射
	dstHash, _ := appcrypto.HashPassword("DstAdmin#1")
	dstAdmin := &models.User{
		Username: "admin", DisplayName: "本地管理员", PasswordHash: dstHash, Role: models.RoleAdmin, Enabled: true,
	}
	if err := dst.store.CreateUser(ctx, dstAdmin); err != nil {
		t.Fatal(err)
	}
	otherCredEnc, _ := dst.cipher.Encrypt(`{"CF_DNS_API_TOKEN":"existing"}`)
	_ = dst.store.CreateDNSCredential(ctx, &models.DNSCredential{
		Name: "已有凭证", Provider: "cloudflare", ConfigEnc: otherCredEnc,
	})
	existingRouterEnc, _ := dst.cipher.Encrypt("existing")
	_ = dst.store.CreateRouterConfig(ctx, &models.RouterConfig{
		Name: "已有路由", Type: models.RouterTypeOpenWrt, Endpoint: "http://192.168.1.2", AuthEnc: existingRouterEnc, Enabled: true, IsDefault: true,
	})
	_ = dst.store.CreateCertificate(ctx, &models.Certificate{
		Name: "已有证书", Domains: []string{"other.example.com"}, Status: "issued",
	})

	res, err := dst.mgr.Restore(ctx, rawEnc, RestoreOptions{
		Passphrase:         "MergePass#1",
		Mode:               RestoreModeMerge,
		RestoreSettings:    true,
		RestoreUsers:       true,
		RestorePortalPrefs: true,
		RestoreServices:    true,
		RestoreInfra:       true,
		RestoreCertsFiles:  true,
		OverwriteExisting:  false,
		RebuildNginx:       true,
	}, dstAdmin, nil)
	if err != nil {
		t.Fatalf("merge restore failed: %v", err)
	}
	// 当前管理员 admin 应被跳过不覆写，alice 应新增
	if res.Counts.Users.Created != 1 || res.Counts.Users.Skipped != 1 {
		t.Fatalf("unexpected user merge counts: %+v", res.Counts.Users)
	}
	gotAdmin, _ := dst.store.GetUserByUsername(ctx, "admin")
	if gotAdmin.DisplayName != "本地管理员" {
		t.Fatalf("expected current admin display name preserved in merge mode, got %q", gotAdmin.DisplayName)
	}

	// 新建的 Jellyfin 的 cert_id 与 router_id 必须指向目标库重映射后的第 2 条记录
	svcs, _ := dst.store.ListServices(ctx)
	if len(svcs) != 1 || svcs[0].CertID != 2 || svcs[0].RouterID != 2 {
		t.Fatalf("expected remapped CertID=2 and RouterID=2, got %+v", svcs)
	}

	// 测试防自锁：构造不含启用管理员的备份，在 replace 模式下必须拒绝
	noAdminEnv := Envelope{
		Format:      FormatID,
		Version:     CurrentVersion,
		ExportedAt:  time.Now().UTC(),
		EncryptMode: EncryptModeNone,
		Payload: &Payload{
			Users: []UserBackup{
				{ID: 1, Username: "member", PasswordHash: dstHash, Role: models.RoleMember, Enabled: true},
			},
		},
	}
	noAdminRaw, _ := json.Marshal(noAdminEnv)
	if _, err := dst.mgr.Restore(ctx, noAdminRaw, RestoreOptions{
		Mode:         RestoreModeReplace,
		RestoreUsers: true,
	}, dstAdmin, nil); err == nil || !strings.Contains(err.Error(), "防自锁") {
		t.Fatalf("expected lockout guard error, got %v", err)
	}

	// 测试非法路径穿越快照名拒绝
	for _, badName := range []string{"../evil.json", "a/b.json", "foo.txt", "..\\evil.json"} {
		if _, err := dst.mgr.ReadLocalSnapshot(badName); err == nil {
			t.Fatalf("expected invalid snapshot name %q to be rejected", badName)
		}
		if err := dst.mgr.DeleteLocalSnapshot(badName); err == nil {
			t.Fatalf("expected invalid snapshot delete name %q to be rejected", badName)
		}
	}
}

func TestBackupPreservesEmailAndReencryptsSMTPPassword(t *testing.T) {
	ctx := context.Background()
	src := newTestEnv(t, 1)

	hash, _ := appcrypto.HashPassword("Admin#2026")
	admin := &models.User{
		Username:      "admin",
		DisplayName:   "Admin",
		Email:         "admin@example.com",
		EmailVerified: true,
		PasswordHash:  hash,
		Role:          models.RoleAdmin,
		Enabled:       true,
	}
	if err := src.store.CreateUser(ctx, admin); err != nil {
		t.Fatal(err)
	}

	settings, _ := src.store.GetSettings(ctx)
	settings.RegistrationEnabled = true
	settings.RegistrationRequireEmailVerify = true
	settings.SMTPEnabled = true
	settings.SMTPHost = "smtp.example.com"
	settings.SMTPPort = 465
	settings.SMTPEncryption = "ssl"
	settings.SMTPUsername = "mailer@example.com"
	settings.SMTPFromEmail = "mailer@example.com"
	settings.SMTPPasswordEnc, _ = src.cipher.Encrypt("smtp-token-secret")
	if err := src.store.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}

	_, raw, err := src.mgr.Export(ctx, ExportOptions{
		IncludeSettings: true,
		IncludeUsers:    true,
		IncludeSecrets:  true,
		EncryptMode:     EncryptModePassphrase,
		Passphrase:      "Backup#2026",
	})
	if err != nil {
		t.Fatal(err)
	}

	dst := newTestEnv(t, 99)
	if _, err := dst.mgr.Restore(ctx, raw, RestoreOptions{
		Passphrase:      "Backup#2026",
		Mode:            RestoreModeReplace,
		RestoreSettings: true,
		RestoreUsers:    true,
	}, admin, nil); err != nil {
		t.Fatalf("restore failed: %v", err)
	}

	gotAdmin, err := dst.store.GetUserByUsername(ctx, "admin")
	if err != nil || gotAdmin.Email != "admin@example.com" || !gotAdmin.EmailVerified {
		t.Fatalf("expected restored email & verified flag, got %+v err=%v", gotAdmin, err)
	}
	gotSettings, err := dst.store.GetSettings(ctx)
	if err != nil || !gotSettings.RegistrationEnabled || !gotSettings.RegistrationRequireEmailVerify || !gotSettings.SMTPEnabled {
		t.Fatalf("expected restored registration & smtp settings, got %+v err=%v", gotSettings, err)
	}
	plainPass, err := dst.cipher.Decrypt(gotSettings.SMTPPasswordEnc)
	if err != nil || plainPass != "smtp-token-secret" {
		t.Fatalf("expected re-encrypted smtp password decryptable on dst, got %q err=%v", plainPass, err)
	}
}

func TestBackupPreservesMultiEndpointServicesAndRemaps(t *testing.T) {
	ctx := context.Background()
	src := newTestEnv(t, 1)
	seedFullInstance(t, src)

	if err := src.store.CreateService(ctx, &models.Service{
		Name:       "MailGroup",
		ExposeWAN:  true,
		Protocol:   models.ProtocolL7,
		Domain:     "mail.home.example.com",
		WANPort:    443,
		ListenPort: 8443,
		CertID:     1,
		RouterID:   1,
		Status:     models.ServiceStatusRunning,
		Endpoints: []models.ServiceEndpoint{
			{
				ID:           "webmail",
				Name:         "Webmail",
				IsPrimary:    true,
				Protocol:     models.ProtocolL7,
				RouterID:     1,
				CertID:       1,
				Domain:       "mail.home.example.com",
				WANPort:      443,
				ListenPort:   8443,
				UpstreamHost: "192.168.1.90",
				UpstreamPort: 8080,
				ForceHTTPS:   true,
			},
			{
				ID:           "smtp",
				Name:         "SMTP",
				Protocol:     models.ProtocolL4,
				RouterID:     1,
				L4Proto:      models.L4ProtoTCP,
				WANPort:      25,
				ListenPort:   25,
				UpstreamHost: "192.168.1.90",
				UpstreamPort: 25,
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	_, raw, err := src.mgr.Export(ctx, ExportOptions{
		IncludeServices: true,
		IncludeInfra:    true,
		IncludeUsers:    true,
		IncludeSecrets:  true,
		EncryptMode:     EncryptModePassphrase,
		Passphrase:      "MultiPass#1",
	})
	if err != nil {
		t.Fatal(err)
	}

	dst := newTestEnv(t, 2)
	dstHash, _ := appcrypto.HashPassword("DstAdmin#1")
	dstAdmin := &models.User{Username: "admin", PasswordHash: dstHash, Role: models.RoleAdmin, Enabled: true}
	_ = dst.store.CreateUser(ctx, dstAdmin)
	_ = dst.store.CreateCertificate(ctx, &models.Certificate{Name: "占位证书", Domains: []string{"z.example.com"}, Status: "issued"})
	rEnc, _ := dst.cipher.Encrypt("r")
	_ = dst.store.CreateRouterConfig(ctx, &models.RouterConfig{Name: "占位路由", Type: models.RouterTypeOPNsense, Endpoint: "http://192.168.1.2", AuthEnc: rEnc})

	if _, err := dst.mgr.Restore(ctx, raw, RestoreOptions{
		Passphrase:      "MultiPass#1",
		Mode:            RestoreModeMerge,
		RestoreServices: true,
		RestoreInfra:    true,
	}, dstAdmin, nil); err != nil {
		t.Fatalf("restore merge failed: %v", err)
	}

	svcs, _ := dst.store.ListServices(ctx)
	var mail *models.Service
	for i := range svcs {
		if svcs[i].Name == "MailGroup" {
			mail = &svcs[i]
			break
		}
	}
	if mail == nil || len(mail.Endpoints) != 2 {
		t.Fatalf("expected MailGroup with 2 restored endpoints, got %+v", mail)
	}
	if mail.Endpoints[0].CertID != 2 || mail.Endpoints[0].RouterID != 2 || mail.Endpoints[1].RouterID != 2 {
		t.Fatalf("expected endpoint cert_id and router_id remapped to 2, got %+v", mail.Endpoints)
	}
}
