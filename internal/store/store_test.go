package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"homelab-portal/internal/config"
	"homelab-portal/internal/models"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:", config.Load())
	if err != nil {
		t.Fatalf("open memory store failed: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestStoreUsersSessionsAndSettings(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	cnt, err := s.CountUsers(ctx)
	if err != nil || cnt != 0 {
		t.Fatalf("expected 0 users initially, got %d err=%v", cnt, err)
	}

	u := &models.User{
		Username:     "admin",
		DisplayName:  "管理员",
		PasswordHash: "$argon2id$v=19$m=65536,t=3,p=2$abc$def",
		Role:         models.RoleAdmin,
		Enabled:      true,
	}
	if err := s.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	sess := &models.Session{
		TokenHash:  "hash123",
		UserID:     u.ID,
		Pending2FA: true,
		ClientIP:   "192.168.1.5",
		ExpiresAt:  time.Now().Add(10 * time.Minute),
	}
	if err := s.CreateSession(ctx, sess); err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	gotSess, gotUser, err := s.GetSession(ctx, "hash123")
	if err != nil || !gotSess.Pending2FA || gotUser.Username != "admin" {
		t.Fatalf("GetSession failed: sess=%+v user=%+v err=%v", gotSess, gotUser, err)
	}
	if err := s.CompleteSession2FA(ctx, "hash123", time.Now().Add(24*time.Hour)); err != nil {
		t.Fatalf("CompleteSession2FA failed: %v", err)
	}
	gotSess, _, err = s.GetSession(ctx, "hash123")
	if err != nil || gotSess.Pending2FA {
		t.Fatalf("expected Pending2FA=false after completion, got %v err=%v", gotSess.Pending2FA, err)
	}

	settings, err := s.GetSettings(ctx)
	if err != nil || settings.DefaultWANHTTPSPort != 8443 {
		t.Fatalf("GetSettings unexpected: %+v err=%v", settings, err)
	}
}

func TestStoreCertMatchingAndPortRefCount(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	future := time.Now().Add(60 * 24 * time.Hour)
	cert := &models.Certificate{
		Name:       "泛域名证书",
		Domains:    []string{"*.home.example.com", "home.example.com"},
		CAProvider: "letsencrypt",
		CertPath:   "/tmp/fullchain.pem",
		KeyPath:    "/tmp/privkey.pem",
		ExpiresAt:  &future,
		AutoRenew:  true,
		Status:     "issued",
	}
	if err := s.CreateCertificate(ctx, cert); err != nil {
		t.Fatalf("CreateCertificate failed: %v", err)
	}

	matched, err := s.FindMatchingCertificate(ctx, "nas.home.example.com")
	if err != nil || matched.ID != cert.ID {
		t.Fatalf("expected wildcard match, got %+v err=%v", matched, err)
	}
	if _, err := s.FindMatchingCertificate(ctx, "a.b.home.example.com"); err != ErrNotFound {
		t.Fatalf("expected multi-level subdomain not to match single wildcard, got err=%v", err)
	}

	svc1 := &models.Service{
		Name: "Jellyfin", ExposeWAN: true, Protocol: models.ProtocolL7,
		WANPort: 8443, ListenPort: 8443, RouterID: 1, UpstreamHost: "192.168.1.10", UpstreamPort: 8096, Status: models.ServiceStatusRunning,
	}
	svc2 := &models.Service{
		Name: "Immich", ExposeWAN: true, Protocol: models.ProtocolL7,
		WANPort: 8443, ListenPort: 8443, RouterID: 1, UpstreamHost: "192.168.1.11", UpstreamPort: 2283, Status: models.ServiceStatusRunning,
		ExtraPorts: []models.ServicePortMapping{
			{Label: "Stream", Proto: models.L4ProtoTCPUDP, WANPort: 21116, ListenPort: 21116, UpstreamPort: 21116},
		},
	}
	if err := s.CreateService(ctx, svc1); err != nil {
		t.Fatalf("CreateService 1 failed: %v", err)
	}
	if err := s.CreateService(ctx, svc2); err != nil {
		t.Fatalf("CreateService 2 failed: %v", err)
	}
	errSvc := &models.Service{
		Name: "FailedApp", ExposeWAN: true, Protocol: models.ProtocolL7,
		WANPort: 8443, ListenPort: 8443, RouterID: 1, UpstreamHost: "192.168.1.12", UpstreamPort: 8080, Status: models.ServiceStatusError,
	}
	if err := s.CreateService(ctx, errSvc); err != nil {
		t.Fatalf("CreateService error svc failed: %v", err)
	}

	got2, err := s.GetService(ctx, svc2.ID)
	if err != nil || len(got2.ExtraPorts) != 1 || got2.ExtraPorts[0].WANPort != 21116 || got2.ExtraPorts[0].Proto != models.L4ProtoTCPUDP {
		t.Fatalf("expected persisted ExtraPorts, got %+v err=%v", got2.ExtraPorts, err)
	}

	refs, err := s.CountActiveServicesByPort(ctx, 1, models.L4ProtoTCP, 8443, svc1.ID)
	if err != nil || refs != 1 {
		t.Fatalf("expected 1 other service referencing port 8443, got %d err=%v", refs, err)
	}
	extraRefs, err := s.CountActiveServicesByPort(ctx, 1, models.L4ProtoUDP, 21116, svc1.ID)
	if err != nil || extraRefs != 1 {
		t.Fatalf("expected 1 other service referencing extra udp port 21116, got %d err=%v", extraRefs, err)
	}
}

func TestStoreAuditPagination(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	s.RecordAudit(ctx, 1, "admin", "service.create", "service", "1", "192.168.1.2", models.AuditSuccess, map[string]string{"name": "NAS"})
	s.RecordAudit(ctx, 1, "admin", "auth.login", "user", "1", "192.168.1.2", models.AuditFailed, map[string]string{"reason": "bad"})

	logs, total, err := s.QueryAuditLogs(ctx, AuditQueryFilter{Status: models.AuditFailed, Page: 1, PageSize: 10})
	if err != nil || total != 1 || len(logs) != 1 || logs[0].Action != "auth.login" {
		t.Fatalf("QueryAuditLogs unexpected: total=%d len=%d err=%v", total, len(logs), err)
	}
}

func TestStoreEmailUniquenessAndVerificationCodes(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	// 多个空邮箱用户互不冲突
	for _, uname := range []string{"u1", "u2"} {
		if err := s.CreateUser(ctx, &models.User{
			Username:     uname,
			PasswordHash: "$argon2id$v=19$m=65536,t=3,p=2$abc$def",
			Role:         models.RoleMember,
			Enabled:      true,
		}); err != nil {
			t.Fatalf("expected empty email users to succeed, got %v", err)
		}
	}

	// 非空邮箱唯一性约束（不区分大小写）
	if err := s.CreateUser(ctx, &models.User{
		Username:      "u3",
		Email:         "Alice@Example.COM",
		EmailVerified: true,
		PasswordHash:  "$argon2id$v=19$m=65536,t=3,p=2$abc$def",
		Role:          models.RoleMember,
		Enabled:       true,
	}); err != nil {
		t.Fatalf("create user with email failed: %v", err)
	}
	if err := s.CreateUser(ctx, &models.User{
		Username:     "u4",
		Email:        "alice@example.com",
		PasswordHash: "$argon2id$v=19$m=65536,t=3,p=2$abc$def",
		Role:         models.RoleMember,
		Enabled:      true,
	}); err == nil {
		t.Fatalf("expected duplicate email error")
	}

	gotByEmail, err := s.GetUserByEmail(ctx, " ALICE@example.com ")
	if err != nil || gotByEmail.Username != "u3" || !gotByEmail.EmailVerified {
		t.Fatalf("GetUserByEmail failed: user=%+v err=%v", gotByEmail, err)
	}

	hashStr := func(raw string) string {
		sum := sha256.Sum256([]byte(raw))
		return hex.EncodeToString(sum[:])
	}

	now := time.Now().UTC()
	rec := &models.EmailVerificationCode{
		Email:     "bob@example.com",
		Purpose:   models.VerifyPurposeRegister,
		CodeHash:  hashStr("123456"),
		ClientIP:  "192.168.1.50",
		ExpiresAt: now.Add(10 * time.Minute),
	}
	if err := s.CreateEmailVerificationCode(ctx, rec); err != nil {
		t.Fatalf("CreateEmailVerificationCode failed: %v", err)
	}

	// 60s 内再次申请应被限流
	if wait, _, rErr := s.CheckEmailCodeRateLimit(ctx, "bob@example.com", models.VerifyPurposeRegister, "192.168.1.50", now.Add(10*time.Second)); rErr != nil || wait <= 0 {
		t.Fatalf("expected cooldown rate limit, got wait=%d err=%v", wait, rErr)
	}

	// 错误验证码累计 5 次后失效锁定
	for i := 0; i < 5; i++ {
		if err := s.VerifyAndConsumeEmailCode(ctx, "bob@example.com", models.VerifyPurposeRegister, hashStr("000000"), now.Add(time.Minute)); err == nil {
			t.Fatalf("expected error on wrong code attempt %d", i+1)
		}
	}
	// 即使第 6 次输入正确也应因超限锁死失败
	if err := s.VerifyAndConsumeEmailCode(ctx, "bob@example.com", models.VerifyPurposeRegister, hashStr("123456"), now.Add(time.Minute)); err == nil {
		t.Fatalf("expected locked out verification code to fail")
	}

	// 重新签发新码并成功单次消费
	rec2 := &models.EmailVerificationCode{
		Email:     "bob@example.com",
		Purpose:   models.VerifyPurposeRegister,
		CodeHash:  hashStr("654321"),
		ClientIP:  "192.168.1.50",
		ExpiresAt: now.Add(10 * time.Minute),
	}
	if err := s.CreateEmailVerificationCode(ctx, rec2); err != nil {
		t.Fatalf("CreateEmailVerificationCode 2 failed: %v", err)
	}
	if err := s.VerifyAndConsumeEmailCode(ctx, "bob@example.com", models.VerifyPurposeRegister, hashStr("654321"), now.Add(time.Minute)); err != nil {
		t.Fatalf("expected valid code to pass, got %v", err)
	}
	if err := s.VerifyAndConsumeEmailCode(ctx, "bob@example.com", models.VerifyPurposeRegister, hashStr("654321"), now.Add(time.Minute)); err == nil {
		t.Fatalf("expected single-use code reuse to fail")
	}
}
