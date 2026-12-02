package autoban

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/router"
	"homelab-portal/internal/store"
)

type noopExec struct{}

func (n *noopExec) Test(ctx context.Context) (string, error)   { return "ok", nil }
func (n *noopExec) Reload(ctx context.Context) (string, error) { return "ok", nil }

type mockBlacklistRouter struct {
	mu      sync.Mutex
	ensured int
	ips     map[string]bool
}

func (r *mockBlacklistRouter) CreatePortForward(ctx context.Context, spec router.PortForwardSpec) (*router.ManagedRuleResult, error) {
	return nil, nil
}
func (r *mockBlacklistRouter) DeletePortForward(ctx context.Context, ref router.ManagedRuleRef) error {
	return nil
}
func (r *mockBlacklistRouter) ListManagedRules(ctx context.Context) ([]router.RemoteRule, error) {
	return nil, nil
}
func (r *mockBlacklistRouter) ListAllPortForwards(ctx context.Context) ([]router.RemoteRule, error) {
	return nil, nil
}
func (r *mockBlacklistRouter) ApplyChanges(ctx context.Context) error  { return nil }
func (r *mockBlacklistRouter) TestConnection(ctx context.Context) error { return nil }
func (r *mockBlacklistRouter) EnsureBlacklistRule(ctx context.Context, aliasName, wanInterface string) (string, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ensured++
	return "alias-1", "rule-1", nil
}
func (r *mockBlacklistRouter) AddBlacklistIP(ctx context.Context, aliasName, ip string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ips[ip] = true
	return nil
}
func (r *mockBlacklistRouter) RemoveBlacklistIP(ctx context.Context, aliasName, ip string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.ips, ip)
	return nil
}
func (r *mockBlacklistRouter) ListBlacklistIPs(ctx context.Context, aliasName string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.ips))
	for ip := range r.ips {
		out = append(out, ip)
	}
	return out, nil
}
func (r *mockBlacklistRouter) SyncBlacklistIPs(ctx context.Context, aliasName, wanInterface string, desiredIPs []string) (*router.BlacklistSyncReport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ensured++
	desired := make(map[string]bool, len(desiredIPs))
	added, removed := 0, 0
	for _, ip := range desiredIPs {
		desired[ip] = true
		if !r.ips[ip] {
			r.ips[ip] = true
			added++
		}
	}
	for ip := range r.ips {
		if !desired[ip] {
			delete(r.ips, ip)
			removed++
		}
	}
	return &router.BlacklistSyncReport{
		AliasName: aliasName,
		AliasUUID: "alias-1",
		RuleUUID:  "rule-1",
		Added:     added,
		Removed:   removed,
		Total:     len(desired),
	}, nil
}

type mockRouterFactory struct {
	provider router.RouterProvider
}

func (f *mockRouterFactory) Build(cfg *models.RouterConfig) (router.RouterProvider, error) {
	return f.provider, nil
}

func newTestAutoBanEnv(t *testing.T) (*Manager, *store.Store, *config.Config, *mockBlacklistRouter) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Load()
	cfg.NginxConfDir = filepath.Join(dir, "conf.d")
	cfg.NginxStreamDir = filepath.Join(dir, "stream.d")
	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	nginxMgr := nginx.NewManager(cfg.NginxConfDir, cfg.NginxStreamDir, &noopExec{}, false)
	mockRouter := &mockBlacklistRouter{ips: make(map[string]bool)}
	rf := &mockRouterFactory{provider: mockRouter}

	cipher, _ := appcrypto.NewCipher(make([]byte, 32))
	encAuth, _ := cipher.Encrypt(`{"api_key":"k","api_secret":"s"}`)
	_ = st.CreateRouterConfig(context.Background(), &models.RouterConfig{
		Name:         "MainOPNsense",
		Type:         models.RouterTypeOPNsense,
		Endpoint:     "https://192.168.1.1",
		AuthEnc:      encAuth,
		WANInterface: "wan",
		Enabled:      true,
		IsDefault:    true,
	})

	mgr := NewManager(st, cfg, nginxMgr, rf)
	if err := mgr.LoadFromStore(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mgr.Close)
	return mgr, st, cfg, mockRouter
}

func TestProtectedIPsCannotBeBanned(t *testing.T) {
	mgr, _, _, _ := newTestAutoBanEnv(t)
	ctx := context.Background()

	// 注入自定义白名单
	pol, _ := mgr.GetPolicy(ctx)
	pol.WhitelistCIDRs = "198.51.100.0/24"
	if _, err := mgr.UpdatePolicy(ctx, pol, "admin", "192.168.1.10"); err != nil {
		t.Fatal(err)
	}

	protectedTargets := []string{
		"127.0.0.1",
		"192.168.1.50",
		"10.0.0.8",
		"100.64.10.1",
		"104.16.1.1",       // Cloudflare 边缘网段
		"198.51.100.55",    // 自定义白名单
		"203.0.113.0/8",    // 过宽 CIDR
		"203.0.113.77",     // 与操作者自身相同
	}
	for _, target := range protectedTargets {
		if _, err := mgr.BanIP(ctx, BanRequest{
			Target:    target,
			ActorName: "admin",
			ActorIP:   "203.0.113.77",
			Immediate: true,
		}); err == nil {
			t.Fatalf("expected protected/unsafe target %q to be rejected", target)
		}
	}
}

func TestAllFourDetectionRulesAndEscalationAndSync(t *testing.T) {
	mgr, st, cfg, mockRouter := newTestAutoBanEnv(t)
	ctx := context.Background()

	now := time.Date(2026, 12, 3, 2, 0, 0, 0, time.UTC)
	mgr.nowFn = func() time.Time { return now }

	// 开启 OPNsense 双层联动并调小阈值便于测试
	pol, _ := mgr.GetPolicy(ctx)
	pol.EnforceRouter = true
	pol.AuthBruteThreshold = 3
	pol.AdminProbeThreshold = 2
	pol.VulnScanThreshold = 2
	pol.ErrorBurstThreshold = 4
	if _, err := mgr.UpdatePolicy(ctx, pol, "admin", "192.168.1.10"); err != nil {
		t.Fatal(err)
	}

	// 1. 登录爆破检测
	for i := 0; i < 3; i++ {
		mgr.RecordAuthFailure(ctx, "203.0.113.11", "admin", "bad_password")
	}
	if rec, blocked := mgr.IsBlocked("203.0.113.11"); !blocked || rec.ReasonType != models.BanReasonAuthBrute {
		t.Fatalf("expected 203.0.113.11 blocked by auth_bruteforce, got blocked=%v rec=%+v", blocked, rec)
	}

	// 2. 管理面公网探针检测
	mgr.RecordAdminProbe(ctx, "203.0.113.12", "/api/admin/dashboard")
	mgr.RecordAdminProbe(ctx, "203.0.113.12", "/admin/settings")
	if rec, blocked := mgr.IsBlocked("203.0.113.12"); !blocked || rec.ReasonType != models.BanReasonAdminProbe {
		t.Fatalf("expected 203.0.113.12 blocked by admin_probe, got blocked=%v rec=%+v", blocked, rec)
	}

	// 3. Nginx 漏洞路径扫描检测
	mgr.EvaluateAccessLogs(ctx, []models.AccessLog{
		{Source: models.AccessLogSourceNginx, ClientIP: "203.0.113.13", IsLAN: false, Path: "/.env", StatusCode: 404, CreatedAt: now},
		{Source: models.AccessLogSourceNginx, ClientIP: "203.0.113.13", IsLAN: false, Path: "/wp-login.php", StatusCode: 404, CreatedAt: now},
		// LAN 来源的 404 不应被拉黑
		{Source: models.AccessLogSourceNginx, ClientIP: "192.168.1.99", IsLAN: true, Path: "/.env", StatusCode: 404, CreatedAt: now},
		{Source: models.AccessLogSourceNginx, ClientIP: "192.168.1.99", IsLAN: true, Path: "/wp-login.php", StatusCode: 404, CreatedAt: now},
	})
	if rec, blocked := mgr.IsBlocked("203.0.113.13"); !blocked || rec.ReasonType != models.BanReasonVulnScan {
		t.Fatalf("expected 203.0.113.13 blocked by vuln_scan, got blocked=%v rec=%+v", blocked, rec)
	}
	if _, blocked := mgr.IsBlocked("192.168.1.99"); blocked {
		t.Fatalf("LAN IP 192.168.1.99 must not be blocked")
	}

	// 4. 高频异常请求检测
	var burst []models.AccessLog
	for i := 0; i < 4; i++ {
		burst = append(burst, models.AccessLog{
			Source: models.AccessLogSourceNginx, ClientIP: "203.0.113.14", IsLAN: false, Path: "/api/random", StatusCode: 404, CreatedAt: now,
		})
	}
	mgr.EvaluateAccessLogs(ctx, burst)
	if rec, blocked := mgr.IsBlocked("203.0.113.14"); !blocked || rec.ReasonType != models.BanReasonErrorBurst {
		t.Fatalf("expected 203.0.113.14 blocked by error_burst, got blocked=%v rec=%+v", blocked, rec)
	}

	// 5. 全量同步验证 Nginx 配置文件与 mock OPNsense Alias Table 均生效
	syncRes, err := mgr.SyncAll(ctx, "admin", "192.168.1.10")
	if err != nil {
		t.Fatalf("SyncAll failed: %v", err)
	}
	if !syncRes.NginxSynced || !syncRes.RouterSynced || syncRes.ActiveCount != 4 {
		t.Fatalf("unexpected sync result: %+v", syncRes)
	}
	l7Conf, err := os.ReadFile(filepath.Join(cfg.NginxConfDir, nginx.BlacklistFileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(l7Conf), "deny 203.0.113.11;") || !strings.Contains(string(l7Conf), "deny 203.0.113.14;") {
		t.Fatalf("expected all blocked IPs in nginx blacklist:\n%s", string(l7Conf))
	}
	mockRouter.mu.Lock()
	routerHas11 := mockRouter.ips["203.0.113.11"]
	mockRouter.mu.Unlock()
	if !routerHas11 {
		t.Fatalf("expected 203.0.113.11 in mock OPNsense alias table")
	}

	// 6. 解封后再犯验证累犯时长翻倍（60m -> 120m）
	rec11, _ := st.GetBannedIPByIP(ctx, "203.0.113.11")
	if _, err := mgr.UnbanIP(ctx, rec11.ID, "admin", "192.168.1.10"); err != nil {
		t.Fatal(err)
	}
	if _, blocked := mgr.IsBlocked("203.0.113.11"); blocked {
		t.Fatalf("expected 203.0.113.11 unblocked immediately")
	}
	for i := 0; i < 3; i++ {
		mgr.RecordAuthFailure(ctx, "203.0.113.11", "admin", "bad_password")
	}
	rec11Again, _ := st.GetBannedIPByIP(ctx, "203.0.113.11")
	if rec11Again.OffenseCount != 2 {
		t.Fatalf("expected offense_count=2 on repeat offense, got %d", rec11Again.OffenseCount)
	}
	if rec11Again.ExpiresAt == nil || rec11Again.ExpiresAt.Sub(now) != 120*time.Minute {
		t.Fatalf("expected escalated ban duration 120m, got expiresAt=%v", rec11Again.ExpiresAt)
	}

	// 7. 时间推进后到期自动解封
	now = now.Add(121 * time.Minute)
	expiredCnt := mgr.ExpireAndCleanup(ctx)
	if expiredCnt < 2 {
		t.Fatalf("expected at least 2 bans expired, got %d", expiredCnt)
	}
	if _, blocked := mgr.IsBlocked("203.0.113.11"); blocked {
		t.Fatalf("expected 203.0.113.11 unblocked after expiry")
	}
}
