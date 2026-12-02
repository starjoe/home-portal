package orchestrator

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"homelab-portal/internal/acme"
	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/router"
	"homelab-portal/internal/store"
)

type fakeNginxExec struct{}

func (f *fakeNginxExec) Test(ctx context.Context) (string, error)   { return "ok", nil }
func (f *fakeNginxExec) Reload(ctx context.Context) (string, error) { return "reloaded", nil }

type fakeRouterProvider struct {
	createCalls int
	deleteCalls int
	applyCalls  int
	failCreate  bool
	failOnPort  int
	rules       map[string]router.RemoteRule
}

func newFakeRouterProvider() *fakeRouterProvider {
	return &fakeRouterProvider{rules: map[string]router.RemoteRule{}}
}

func (f *fakeRouterProvider) CreatePortForward(ctx context.Context, spec router.PortForwardSpec) (*router.ManagedRuleResult, error) {
	f.createCalls++
	if f.failCreate || (f.failOnPort > 0 && spec.WANPort == f.failOnPort) {
		return nil, errors.New("opnsense api unreachable")
	}
	dUUID := fmt.Sprintf("dnat-%s-%d", spec.Proto, spec.WANPort)
	fUUID := fmt.Sprintf("filter-%s-%d", spec.Proto, spec.WANPort)
	f.rules[dUUID] = router.RemoteRule{
		Kind: "dnat", UUID: dUUID, Enabled: true, Interface: spec.WANInterface,
		Proto: spec.Proto, WANPort: spec.WANPort, TargetIP: spec.TargetIP, TargetPort: spec.TargetPort, Description: spec.Description,
	}
	f.rules[fUUID] = router.RemoteRule{
		Kind: "filter", UUID: fUUID, Enabled: true, Interface: spec.WANInterface,
		Proto: spec.Proto, TargetIP: spec.TargetIP, TargetPort: spec.TargetPort, Description: spec.Description,
	}
	return &router.ManagedRuleResult{DNATRuleID: dUUID, FilterRuleID: fUUID, Description: spec.Description}, nil
}

func (f *fakeRouterProvider) DeletePortForward(ctx context.Context, ref router.ManagedRuleRef) error {
	f.deleteCalls++
	delete(f.rules, ref.DNATRuleID)
	delete(f.rules, ref.FilterRuleID)
	return nil
}

func (f *fakeRouterProvider) ListManagedRules(ctx context.Context) ([]router.RemoteRule, error) {
	var out []router.RemoteRule
	for _, r := range f.rules {
		r.Managed = true
		out = append(out, r)
	}
	return out, nil
}

func (f *fakeRouterProvider) ListAllPortForwards(ctx context.Context) ([]router.RemoteRule, error) {
	var out []router.RemoteRule
	for _, r := range f.rules {
		if r.Kind == "dnat" {
			r.Managed = true
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRouterProvider) ApplyChanges(ctx context.Context) error {
	f.applyCalls++
	return nil
}

func (f *fakeRouterProvider) TestConnection(ctx context.Context) error { return nil }

type staticFactory struct {
	provider router.RouterProvider
}

func (s *staticFactory) Build(cfg *models.RouterConfig) (router.RouterProvider, error) {
	return s.provider, nil
}

func setupOrchestratorEnv(t *testing.T) (*Orchestrator, *store.Store, *fakeRouterProvider, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(":memory:", config.Load())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	_ = st.SaveSettings(context.Background(), &models.SystemSettings{
		SiteTitle:           "Home",
		DDNSDomain:          "home.example.com",
		DefaultWANHTTPSPort: 8443,
		HostLANIP:           "192.168.1.10",
		ACMEEmail:           "admin@example.com",
	})
	_ = st.CreateRouterConfig(context.Background(), &models.RouterConfig{
		Name: "OPNsense", Type: models.RouterTypeOPNsense, Endpoint: "https://192.168.1.1",
		AuthEnc: "enc", WANInterface: "wan", Enabled: true, IsDefault: true,
	})

	future := time.Now().Add(60 * 24 * time.Hour)
	certFile := filepath.Join(dir, "fullchain.pem")
	keyFile := filepath.Join(dir, "privkey.pem")
	_ = os.WriteFile(certFile, []byte("cert"), 0o644)
	_ = os.WriteFile(keyFile, []byte("key"), 0o600)
	_ = st.CreateCertificate(context.Background(), &models.Certificate{
		Name: "Wildcard", Domains: []string{"*.home.example.com"},
		CertPath: certFile, KeyPath: keyFile, ExpiresAt: &future, Status: "issued",
	})

	confDir := filepath.Join(dir, "conf.d")
	streamDir := filepath.Join(dir, "stream.d")
	nginxMgr := nginx.NewManager(confDir, streamDir, &fakeNginxExec{}, false)
	cipher, _ := appcrypto.NewCipher(make([]byte, 32))
	acmeMgr := acme.NewManager(st, cipher, filepath.Join(dir, "certs"), filepath.Join(dir, "acme"))
	fakeRouter := newFakeRouterProvider()

	orch := New(st, nginxMgr, acmeMgr, &staticFactory{provider: fakeRouter})
	return orch, st, fakeRouter, confDir
}

func TestOrchestratorPortRefCountAndRollback(t *testing.T) {
	orch, _, fakeRouter, confDir := setupOrchestratorEnv(t)
	ctx := context.Background()
	actor := Actor{UserID: 1, Username: "admin", ClientIP: "192.168.1.5"}

	// 1. 发布第 1 个 L7 服务（共用 8443）
	svc1, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name: "Jellyfin", ExposeWAN: true, Protocol: models.ProtocolL7, Domain: "jf.home.example.com",
		WANPort: 8443, ListenPort: 8443, UpstreamHost: "192.168.1.20", UpstreamPort: 8096, ForceHTTPS: true,
	}, false)
	if err != nil || svc1.Status != models.ServiceStatusRunning {
		t.Fatalf("publish svc1 failed: %+v err=%v", svc1, err)
	}
	if fakeRouter.createCalls != 1 {
		t.Fatalf("expected 1 router create call, got %d", fakeRouter.createCalls)
	}

	// 2. 发布第 2 个 L7 服务（同端口 8443，必须复用路由器规则不重复创建）
	svc2, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name: "Immich", ExposeWAN: true, Protocol: models.ProtocolL7, Domain: "photo.home.example.com",
		WANPort: 8443, ListenPort: 8443, UpstreamHost: "192.168.1.21", UpstreamPort: 2283, ForceHTTPS: true,
	}, false)
	if err != nil || svc2.Status != models.ServiceStatusRunning {
		t.Fatalf("publish svc2 failed: %+v err=%v", svc2, err)
	}
	if fakeRouter.createCalls != 1 {
		t.Fatalf("expected shared port 8443 not to trigger second router creation, got %d", fakeRouter.createCalls)
	}

	// 3. 停用 svc1：因为 svc2 还在用 8443，不能删除路由器规则，但应移除 svc1 Nginx 配置
	if _, err := orch.DisableExternal(ctx, actor, svc1.ID); err != nil {
		t.Fatalf("DisableExternal svc1 failed: %v", err)
	}
	if fakeRouter.deleteCalls != 0 {
		t.Fatalf("expected 0 router delete calls while svc2 still uses 8443, got %d", fakeRouter.deleteCalls)
	}
	if _, err := os.Stat(filepath.Join(confDir, "app_1.conf")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected svc1 nginx config to be deleted")
	}

	// 4. 删除 svc2：最后一个服务下线，必须删除路由器规则
	if err := orch.DeleteService(ctx, actor, svc2.ID); err != nil {
		t.Fatalf("DeleteService svc2 failed: %v", err)
	}
	if fakeRouter.deleteCalls != 1 {
		t.Fatalf("expected 1 router delete call when last service removed, got %d", fakeRouter.deleteCalls)
	}

	// 5. 路由创建失败时必须自动逆序回滚刚写入的 Nginx 配置
	fakeRouter.failCreate = true
	svc3, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name: "Vaultwarden", ExposeWAN: true, Protocol: models.ProtocolL7, Domain: "vault.home.example.com",
		WANPort: 9443, ListenPort: 9443, UpstreamHost: "192.168.1.22", UpstreamPort: 8000, ForceHTTPS: true,
	}, false)
	if err == nil || svc3.Status != models.ServiceStatusError {
		t.Fatalf("expected error status when router fails, got status=%s err=%v", svc3.Status, err)
	}
	if _, statErr := os.Stat(filepath.Join(confDir, "app_3.conf")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected nginx config for svc3 to be rolled back on router failure")
	}
}

func TestOrchestratorDriftDetectionAndReconcile(t *testing.T) {
	orch, _, fakeRouter, _ := setupOrchestratorEnv(t)
	ctx := context.Background()
	actor := Actor{UserID: 1, Username: "admin", ClientIP: "192.168.1.5"}

	_, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name: "SSH", ExposeWAN: true, Protocol: models.ProtocolL4, L4Proto: models.L4ProtoTCP,
		WANPort: 2222, ListenPort: 2222, UpstreamHost: "192.168.1.30", UpstreamPort: 22,
	}, false)
	if err != nil {
		t.Fatalf("publish L4 failed: %v", err)
	}

	// 模拟用户在 OPNsense 手动删除了 DNAT 规则
	delete(fakeRouter.rules, "dnat-tcp-2222")

	report, err := orch.DetectDrift(ctx, 1)
	if err != nil {
		t.Fatalf("DetectDrift failed: %v", err)
	}
	if len(report.Items) != 1 || report.Items[0].Kind != "missing_on_router" {
		t.Fatalf("expected 1 missing_on_router drift item, got %+v", report.Items)
	}

	reconciled, err := orch.ReconcileDrift(ctx, actor, 1)
	if err != nil {
		t.Fatalf("ReconcileDrift failed: %v", err)
	}
	if len(reconciled.Items) != 0 {
		t.Fatalf("expected 0 drift items after reconcile, got %+v", reconciled.Items)
	}
}

func TestOrchestratorAutoIssueFallbackDNSCredential(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(":memory:", config.Load())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	cipher, _ := appcrypto.NewCipher(make([]byte, 32))
	enc, _ := cipher.Encrypt(`{"CF_DNS_API_TOKEN":"valid-token"}`)
	cred := &models.DNSCredential{Name: "ValidCF", Provider: "cloudflare", ConfigEnc: enc}
	if err := st.CreateDNSCredential(context.Background(), cred); err != nil {
		t.Fatal(err)
	}

	// 故意将 DefaultDNSCredentialID 设为已删除的脏 ID 999
	if err := st.SaveSettings(context.Background(), &models.SystemSettings{
		SiteTitle:              "Home",
		DDNSDomain:             "oxvip.vip",
		DefaultWANHTTPSPort:    8443,
		HostLANIP:              "192.168.10.10",
		ACMEEmail:              "admin@example.com",
		ACMECA:                 acme.CALetsEncrypt,
		DefaultDNSCredentialID: 999,
	}); err != nil {
		t.Fatal(err)
	}
	_ = st.CreateRouterConfig(context.Background(), &models.RouterConfig{
		Name: "OPNsense", Type: models.RouterTypeOPNsense, Endpoint: "http://192.168.10.1",
		AuthEnc: "enc", WANInterface: "wan", Enabled: true, IsDefault: true,
	})

	nginxMgr := nginx.NewManager(filepath.Join(dir, "conf.d"), filepath.Join(dir, "stream.d"), &fakeNginxExec{}, false)
	acmeMgr := acme.NewManager(st, cipher, filepath.Join(dir, "certs"), filepath.Join(dir, "acme"))
	acmeMgr.SetIssuer(func(ctx context.Context, email, caURL, providerName string, env map[string]string, domains []string) ([]byte, []byte, error) {
		priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(1),
			Subject:      pkix.Name{CommonName: domains[0]},
			Issuer:       pkix.Name{CommonName: "Test CA"},
			NotBefore:    time.Now().Add(-time.Hour),
			NotAfter:     time.Now().Add(90 * 24 * time.Hour),
			DNSNames:     domains,
		}
		der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
		kDer, _ := x509.MarshalECPrivateKey(priv)
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
			pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kDer}), nil
	})

	orch := New(st, nginxMgr, acmeMgr, &staticFactory{provider: newFakeRouterProvider()})
	svc, err := orch.CreateOrUpdateService(context.Background(), Actor{UserID: 1, Username: "admin"}, &models.Service{
		Name: "IPTV", ExposeWAN: true, Protocol: models.ProtocolL7, Domain: "iptv.oxvip.vip",
		WANPort: 8443, ListenPort: 8443, UpstreamScheme: "http", UpstreamHost: "192.168.10.186", UpstreamPort: 1905,
		ForceHTTPS: true,
	}, true)
	if err != nil {
		t.Fatalf("expected auto-issue with stale default credential ID to succeed via fallback, got err=%v", err)
	}
	if svc.Status != models.ServiceStatusRunning || svc.CertID <= 0 {
		t.Fatalf("expected running service with issued cert, got status=%s certID=%d", svc.Status, svc.CertID)
	}

	updatedSettings, err := st.GetSettings(context.Background())
	if err != nil || updatedSettings.DefaultDNSCredentialID != cred.ID {
		t.Fatalf("expected DefaultDNSCredentialID self-healed to %d, got %d (err=%v)", cred.ID, updatedSettings.DefaultDNSCredentialID, err)
	}
}

func TestOrchestratorMultiPortCreateUpdateRollbackAndDelete(t *testing.T) {
	orch, st, fakeRouter, _ := setupOrchestratorEnv(t)
	ctx := context.Background()
	actor := Actor{UserID: 1, Username: "admin", ClientIP: "192.168.1.5"}

	// 1. 单应用配置 5 个端口（RustDesk 21115-21119）：应一次性创建 5 条规则且仅触发 1 次 ApplyChanges
	svc, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name: "RustDesk", ExposeWAN: true, Protocol: models.ProtocolL4, L4Proto: models.L4ProtoTCP,
		WANPort: 21115, ListenPort: 21115, UpstreamHost: "192.168.10.186", UpstreamPort: 21115,
		ExtraPorts: []models.ServicePortMapping{
			{Label: "ID", Proto: models.L4ProtoTCPUDP, WANPort: 21116, UpstreamPort: 21116},
			{Label: "Relay", Proto: models.L4ProtoTCP, WANPort: 21117, UpstreamPort: 21117},
			{Label: "Web", Proto: models.L4ProtoTCP, WANPort: 21118, UpstreamPort: 21118},
			{Label: "WS", Proto: models.L4ProtoTCP, WANPort: 21119, UpstreamPort: 21119},
		},
	}, false)
	if err != nil || svc.Status != models.ServiceStatusRunning {
		t.Fatalf("create multi-port failed: %+v err=%v", svc, err)
	}
	if fakeRouter.createCalls != 5 || fakeRouter.applyCalls != 1 {
		t.Fatalf("expected 5 createCalls and 1 applyCall, got create=%d apply=%d", fakeRouter.createCalls, fakeRouter.applyCalls)
	}
	rules, _ := st.ListManagedRules(ctx, 1)
	if len(rules) != 5 {
		t.Fatalf("expected 5 managed rules stored, got %d", len(rules))
	}

	// 2. 编辑服务移除 21119 端口：只应清理 21119，保留其余 4 个端口
	svc.ExtraPorts = svc.ExtraPorts[:3]
	if _, err := orch.CreateOrUpdateService(ctx, actor, svc, false); err != nil {
		t.Fatalf("update multi-port failed: %v", err)
	}
	if fakeRouter.deleteCalls != 1 {
		t.Fatalf("expected 1 delete call for removed port 21119, got %d", fakeRouter.deleteCalls)
	}
	if _, exists := fakeRouter.rules["dnat-tcp-21119"]; exists {
		t.Fatalf("expected port 21119 rule removed from router")
	}
	rulesAfterUpdate, _ := st.ListManagedRules(ctx, 1)
	if len(rulesAfterUpdate) != 4 {
		t.Fatalf("expected 4 managed rules left, got %d", len(rulesAfterUpdate))
	}

	// 3. 新建多端口服务时若第 2 个端口失败，必须回滚同批次第 1 个已建端口规则
	fakeRouter.failOnPort = 30002
	_, err = orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name: "PartialFail", ExposeWAN: true, Protocol: models.ProtocolL4, L4Proto: models.L4ProtoTCP,
		WANPort: 30001, ListenPort: 30001, UpstreamHost: "192.168.10.200", UpstreamPort: 30001,
		ExtraPorts: []models.ServicePortMapping{
			{Proto: models.L4ProtoTCP, WANPort: 30002, UpstreamPort: 30002},
		},
	}, false)
	if err == nil {
		t.Fatalf("expected partial create failure")
	}
	if _, exists := fakeRouter.rules["dnat-tcp-30001"]; exists {
		t.Fatalf("expected port 30001 rolled back on 30002 failure")
	}
	fakeRouter.failOnPort = 0

	// 4. 删除 RustDesk：应清理剩余全部 4 个端口（1 次 ApplyChanges）
	applyBeforeDel := fakeRouter.applyCalls
	if err := orch.DeleteService(ctx, actor, svc.ID); err != nil {
		t.Fatalf("delete multi-port service failed: %v", err)
	}
	rulesAfterDel, _ := st.ListManagedRules(ctx, 1)
	if len(rulesAfterDel) != 0 {
		t.Fatalf("expected all managed rules cleaned after delete, got %d", len(rulesAfterDel))
	}
	if fakeRouter.applyCalls-applyBeforeDel != 1 {
		t.Fatalf("expected 1 ApplyChanges for batch cleanup, got %d", fakeRouter.applyCalls-applyBeforeDel)
	}
}

func TestOrchestratorL4DirectForwardAndModeSwitch(t *testing.T) {
	orch, st, fakeRouter, confDir := setupOrchestratorEnv(t)
	streamDir := filepath.Join(filepath.Dir(confDir), "stream.d")
	ctx := context.Background()
	actor := Actor{UserID: 1, Username: "admin", ClientIP: "192.168.10.5"}

	// 清空 HostLANIP，验证纯 L4 直通模式不依赖 HostLANIP 也可正常编排
	settings, err := st.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.HostLANIP = ""
	if err := st.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}

	// 1. 纯 L4 多端口直通（支持子端口覆写不同上游 IP）
	directSvc, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:            "RustDeskDirect",
		ExposeWAN:       true,
		Protocol:        models.ProtocolL4,
		L4Proto:         models.L4ProtoTCP,
		L4DirectForward: true,
		WANPort:         21115,
		ListenPort:      21115,
		UpstreamHost:    "192.168.10.186",
		UpstreamPort:    21115,
		ExtraPorts: []models.ServicePortMapping{
			{Label: "ID", Proto: models.L4ProtoTCPUDP, WANPort: 21116, UpstreamPort: 21116},
			{Label: "Relay", Proto: models.L4ProtoTCP, WANPort: 21117, UpstreamHost: "192.168.10.188", UpstreamPort: 31117},
		},
	}, false)
	if err != nil || directSvc.Status != models.ServiceStatusRunning {
		t.Fatalf("publish direct L4 failed: %+v err=%v", directSvc, err)
	}
	if _, statErr := os.Stat(filepath.Join(streamDir, fmt.Sprintf("app_%d.conf", directSvc.ID))); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected no stream.d file generated for direct L4")
	}
	if r := fakeRouter.rules["dnat-tcp-21115"]; r.TargetIP != "192.168.10.186" || r.TargetPort != 21115 {
		t.Fatalf("unexpected 21115 rule target: %+v", r)
	}
	if r := fakeRouter.rules["dnat-tcp/udp-21116"]; r.TargetIP != "192.168.10.186" || r.TargetPort != 21116 {
		t.Fatalf("unexpected 21116 rule target: %+v", r)
	}
	if r := fakeRouter.rules["dnat-tcp-21117"]; r.TargetIP != "192.168.10.188" || r.TargetPort != 31117 {
		t.Fatalf("unexpected 21117 override rule target: %+v", r)
	}

	// 2. 恢复 HostLANIP，测试 L7 + 附加 L4 从 Nginx Stream 切换为直通上游
	settings.HostLANIP = "192.168.10.10"
	if err := st.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}

	hybrid, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:         "HybridApp",
		ExposeWAN:    true,
		Protocol:     models.ProtocolL7,
		Domain:       "app.home.example.com",
		WANPort:      443,
		ListenPort:   443,
		UpstreamHost: "192.168.10.186",
		UpstreamPort: 21121,
		ForceHTTPS:   true,
		ExtraPorts: []models.ServicePortMapping{
			{Label: "Web", Proto: models.L4ProtoTCP, WANPort: 21118, UpstreamPort: 21118},
		},
	}, false)
	if err != nil {
		t.Fatalf("publish hybrid stream failed: %v", err)
	}
	hybridStreamFile := filepath.Join(streamDir, fmt.Sprintf("app_%d.conf", hybrid.ID))
	if _, err := os.Stat(hybridStreamFile); err != nil {
		t.Fatalf("expected hybrid stream file before switch: %v", err)
	}
	if r := fakeRouter.rules["dnat-tcp-21118"]; r.TargetIP != "192.168.10.10" {
		t.Fatalf("expected 21118 initially pointed to HostLANIP 192.168.10.10, got %+v", r)
	}

	// 切换为直通上游：443 仍指向 HostLANIP，21118 改指向 192.168.10.186，且旧 stream 文件被删除
	hybrid.L4DirectForward = true
	if _, err := orch.CreateOrUpdateService(ctx, actor, hybrid, false); err != nil {
		t.Fatalf("switch hybrid to direct L4 failed: %v", err)
	}
	if _, statErr := os.Stat(hybridStreamFile); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected hybrid stream file removed after switching to direct L4")
	}
	if r := fakeRouter.rules["dnat-tcp-443"]; r.TargetIP != "192.168.10.10" || r.TargetPort != 443 {
		t.Fatalf("expected L7 443 to stay on HostLANIP 192.168.10.10:443, got %+v", r)
	}
	if r := fakeRouter.rules["dnat-tcp-21118"]; r.TargetIP != "192.168.10.186" || r.TargetPort != 21118 {
		t.Fatalf("expected 21118 switched to direct target 192.168.10.186:21118, got %+v", r)
	}
	drift, err := orch.DetectDrift(ctx, 1)
	if err != nil {
		t.Fatalf("DetectDrift failed: %v", err)
	}
	if len(drift.Items) != 0 {
		t.Fatalf("expected 0 drift items after mode switch, got %+v", drift.Items)
	}

	// 3. 端口冲突保护：若某端口正被其他服务共用，试图变更其转发目标必须拒绝
	if _, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:         "OtherL7",
		ExposeWAN:    true,
		Protocol:     models.ProtocolL7,
		Domain:       "other.home.example.com",
		WANPort:      443,
		ListenPort:   443,
		UpstreamHost: "192.168.10.99",
		UpstreamPort: 8080,
		ForceHTTPS:   true,
	}, false); err != nil {
		t.Fatalf("publish OtherL7 sharing 443 failed: %v", err)
	}
	if _, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:            "Conflict443",
		ExposeWAN:       true,
		Protocol:        models.ProtocolL4,
		L4Proto:         models.L4ProtoTCP,
		L4DirectForward: true,
		WANPort:         443,
		ListenPort:      443,
		UpstreamHost:    "192.168.10.200",
		UpstreamPort:    443,
	}, false); err == nil {
		t.Fatalf("expected port conflict error when modifying shared 443 target")
	}

	// 4. 校验失败：直通模式填写非 IP 域名必须报错
	if _, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:            "InvalidHost",
		ExposeWAN:       true,
		Protocol:        models.ProtocolL4,
		L4Proto:         models.L4ProtoTCP,
		L4DirectForward: true,
		WANPort:         22000,
		ListenPort:      22000,
		UpstreamHost:    "nas.local",
		UpstreamPort:    22000,
	}, false); err == nil {
		t.Fatalf("expected validation error for non-IP host in direct mode")
	}

	// 5. 校验失败：无可用路由器时开启直通必须报错
	routerCfg, _ := st.GetRouterConfig(ctx, 1)
	routerCfg.Enabled = false
	_ = st.UpdateRouterConfig(ctx, routerCfg)
	if _, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:            "NoRouter",
		ExposeWAN:       true,
		Protocol:        models.ProtocolL4,
		L4Proto:         models.L4ProtoTCP,
		L4DirectForward: true,
		WANPort:         22001,
		ListenPort:      22001,
		UpstreamHost:    "192.168.10.186",
		UpstreamPort:    22001,
	}, false); err == nil {
		t.Fatalf("expected error when no enabled router is bound for direct L4")
	}
}

func TestOrchestratorL7PathRoutesPersistenceAndValidation(t *testing.T) {
	orch, st, _, confDir := setupOrchestratorEnv(t)
	streamDir := filepath.Join(filepath.Dir(confDir), "stream.d")
	ctx := context.Background()
	actor := Actor{UserID: 1, Username: "admin", ClientIP: "192.168.1.5"}

	svc, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:             "RustDeskFull",
		ExposeWAN:        true,
		Protocol:         models.ProtocolL7,
		L4DirectForward:  true,
		Domain:           "rd.home.example.com",
		WANPort:          443,
		ListenPort:       443,
		UpstreamScheme:   "http",
		UpstreamHost:     "192.168.10.186",
		UpstreamPort:     21121,
		ForceHTTPS:       true,
		WebSocketEnabled: true,
		RealIPEnabled:    true,
		PathRoutes: []models.ServicePathRoute{
			{
				Label:            "ID WS",
				Path:             "/ws/id",
				MatchType:        models.PathMatchPrefix,
				UpstreamPort:     21118,
				WebSocketEnabled: true,
				ReadTimeoutSec:   120,
			},
			{
				Label:            "Relay WS",
				Path:             "/ws/relay",
				MatchType:        models.PathMatchPrefix,
				UpstreamPort:     21119,
				WebSocketEnabled: true,
				ReadTimeoutSec:   120,
			},
		},
		ExtraPorts: []models.ServicePortMapping{
			{Label: "ID", Proto: models.L4ProtoTCPUDP, WANPort: 21116, UpstreamPort: 21116},
		},
	}, false)
	if err != nil || svc.Status != models.ServiceStatusRunning {
		t.Fatalf("publish L7 + PathRoutes + Direct L4 failed: %+v err=%v", svc, err)
	}

	stored, err := st.GetService(ctx, svc.ID)
	if err != nil {
		t.Fatalf("GetService failed: %v", err)
	}
	if len(stored.PathRoutes) != 2 || stored.PathRoutes[0].Path != "/ws/id" || stored.PathRoutes[1].UpstreamPort != 21119 {
		t.Fatalf("expected 2 persisted path routes, got %+v", stored.PathRoutes)
	}

	confBytes, err := os.ReadFile(filepath.Join(confDir, fmt.Sprintf("app_%d.conf", svc.ID)))
	if err != nil {
		t.Fatalf("read app conf failed: %v", err)
	}
	confText := string(confBytes)
	if !strings.Contains(confText, "location /ws/id") || !strings.Contains(confText, "location /ws/relay") {
		t.Fatalf("expected app conf to contain /ws/id and /ws/relay locations, got:\n%s", confText)
	}
	if _, statErr := os.Stat(filepath.Join(streamDir, fmt.Sprintf("app_%d.conf", svc.ID))); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected no stream.d file when L4DirectForward is true")
	}

	// 非法路径应被编排器拦截
	_, err = orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:         "BadPath",
		ExposeWAN:    true,
		Protocol:     models.ProtocolL7,
		Domain:       "bad.home.example.com",
		WANPort:      8443,
		ListenPort:   8443,
		UpstreamHost: "192.168.10.186",
		UpstreamPort: 8080,
		ForceHTTPS:   true,
		PathRoutes: []models.ServicePathRoute{
			{Path: "not-leading-slash", UpstreamPort: 8081},
		},
	}, false)
	if err == nil {
		t.Fatalf("expected validation error for path without leading slash")
	}
}

func TestOrchestratorL7CrossPortMappingAndSharedReuse(t *testing.T) {
	orch, st, fakeRouter, confDir := setupOrchestratorEnv(t)
	ctx := context.Background()
	actor := Actor{UserID: 1, Username: "admin", ClientIP: "192.168.1.5"}

	// 1. 首个 L7 服务将 WAN 443 映射到本机 Nginx 8443
	svc1, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:          "JellyfinCross",
		ExposeWAN:     true,
		Protocol:      models.ProtocolL7,
		Domain:        "jf.home.example.com",
		WANPort:       443,
		ListenPort:    8443,
		UpstreamHost:  "192.168.1.20",
		UpstreamPort:  8096,
		ForceHTTPS:    true,
		RealIPEnabled: true,
	}, false)
	if err != nil || svc1.Status != models.ServiceStatusRunning {
		t.Fatalf("publish cross-port svc1 failed: %+v err=%v", svc1, err)
	}
	if svc1.WANPort != 443 || svc1.ListenPort != 8443 {
		t.Fatalf("expected svc1 WANPort=443 ListenPort=8443, got wan=%d listen=%d", svc1.WANPort, svc1.ListenPort)
	}
	if dnat := fakeRouter.rules["dnat-tcp-443"]; dnat.WANPort != 443 || dnat.TargetIP != "192.168.1.10" || dnat.TargetPort != 8443 {
		t.Fatalf("unexpected DNAT rule for WAN 443 -> 8443: %+v", dnat)
	}
	if flt := fakeRouter.rules["filter-tcp-443"]; flt.TargetIP != "192.168.1.10" || flt.TargetPort != 8443 {
		t.Fatalf("unexpected Filter rule for WAN 443 -> 8443: %+v", flt)
	}
	managedRule, err := st.GetManagedRuleByPort(ctx, 1, models.L4ProtoTCP, 443)
	if err != nil || managedRule.TargetIP != "192.168.1.10" || managedRule.TargetPort != 8443 {
		t.Fatalf("unexpected managed_rules record: %+v err=%v", managedRule, err)
	}
	confBytes, err := os.ReadFile(filepath.Join(confDir, fmt.Sprintf("app_%d.conf", svc1.ID)))
	if err != nil {
		t.Fatalf("read svc1 nginx conf failed: %v", err)
	}
	confStr := string(confBytes)
	if !strings.Contains(confStr, "listen 8443 ssl;") || !strings.Contains(confStr, "X-Forwarded-Port 443;") {
		t.Fatalf("expected nginx conf to listen on 8443 and forward port 443, got:\n%s", confStr)
	}
	drift, err := orch.DetectDrift(ctx, 1)
	if err != nil || len(drift.Items) != 0 {
		t.Fatalf("expected 0 drift items for cross-port rule, got drift=%+v err=%v", drift, err)
	}

	// 2. 第二个 L7 服务同走 WAN 443，ListenPort 留空(0) 时应自动继承 8443 并复用路由器规则
	svc2, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:         "ImmichCross",
		ExposeWAN:    true,
		Protocol:     models.ProtocolL7,
		Domain:       "photo.home.example.com",
		WANPort:      443,
		ListenPort:   0,
		UpstreamHost: "192.168.1.21",
		UpstreamPort: 2283,
		ForceHTTPS:   true,
	}, false)
	if err != nil || svc2.Status != models.ServiceStatusRunning {
		t.Fatalf("publish shared cross-port svc2 failed: %+v err=%v", svc2, err)
	}
	if svc2.ListenPort != 8443 {
		t.Fatalf("expected svc2 to inherit ListenPort=8443, got %d", svc2.ListenPort)
	}
	if fakeRouter.createCalls != 1 {
		t.Fatalf("expected router rule reuse without extra CreatePortForward call, got createCalls=%d", fakeRouter.createCalls)
	}

	// 3. 第三个 L7 服务显式指定 WAN 443 -> ListenPort 443 必须触发冲突保护并提示目标端口 8443
	_, err = orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:         "ConflictSamePort",
		ExposeWAN:    true,
		Protocol:     models.ProtocolL7,
		Domain:       "conflict.home.example.com",
		WANPort:      443,
		ListenPort:   443,
		UpstreamHost: "192.168.1.22",
		UpstreamPort: 8080,
		ForceHTTPS:   true,
	}, false)
	if err == nil || !strings.Contains(err.Error(), "8443") {
		t.Fatalf("expected conflict error mentioning existing target port 8443, got %v", err)
	}

	// 4. 删除 svc2 后，将唯一占用的 svc1 监听端口清空(0)，应能顺利切回 443 -> 443
	if err := orch.DeleteService(ctx, actor, svc2.ID); err != nil {
		t.Fatalf("DeleteService svc2 failed: %v", err)
	}
	svc1.ListenPort = 0
	updatedSvc1, err := orch.CreateOrUpdateService(ctx, actor, svc1, false)
	if err != nil || updatedSvc1.ListenPort != 443 {
		t.Fatalf("expected sole svc1 with ListenPort=0 to revert to 443, got %+v err=%v", updatedSvc1, err)
	}
	if dnat := fakeRouter.rules["dnat-tcp-443"]; dnat.TargetPort != 443 {
		t.Fatalf("expected router DNAT rule updated to TargetPort=443, got %+v", dnat)
	}
	confBytesAfter, err := os.ReadFile(filepath.Join(confDir, fmt.Sprintf("app_%d.conf", svc1.ID)))
	if err != nil {
		t.Fatalf("read updated svc1 nginx conf failed: %v", err)
	}
	if !strings.Contains(string(confBytesAfter), "listen 443 ssl;") {
		t.Fatalf("expected reverted nginx conf to listen on 443, got:\n%s", string(confBytesAfter))
	}
}

func TestOrchestratorMailSuiteMultiEndpointsLifecycle(t *testing.T) {
	orch, st, fakeRouter, confDir := setupOrchestratorEnv(t)
	ctx := context.Background()
	actor := Actor{UserID: 1, Username: "admin", ClientIP: "192.168.1.5"}

	// 创建复合 Mail 应用：2 个 L7 反代业务共用 WAN 443->8443 + 1 个多端口 L4 转发业务 (25, 465, 993)
	mailSvc, err := orch.CreateOrUpdateService(ctx, actor, &models.Service{
		Name:      "MailServer",
		ExposeWAN: true,
		RouterID:  1,
		Endpoints: []models.ServiceEndpoint{
			{
				ID:            "webmail",
				Name:          "Webmail",
				IsPrimary:     true,
				Protocol:      models.ProtocolL7,
				Domain:        "mail.home.example.com",
				WANPort:       443,
				ListenPort:    8443,
				UpstreamHost:  "192.168.1.60",
				UpstreamPort:  8080,
				ForceHTTPS:    true,
				RealIPEnabled: true,
			},
			{
				ID:            "admin",
				Name:          "MailAdmin",
				Protocol:      models.ProtocolL7,
				Domain:        "mail-admin.home.example.com",
				WANPort:       443,
				ListenPort:    0, // 自动继承同应用同 WAN 443 的 8443
				UpstreamHost:  "192.168.1.60",
				UpstreamPort:  8443,
				ForceHTTPS:    true,
				RealIPEnabled: true,
			},
			{
				ID:           "mail-ports",
				Name:         "MailL4",
				Protocol:     models.ProtocolL4,
				L4Proto:      models.L4ProtoTCP,
				WANPort:      25,
				ListenPort:   25,
				UpstreamHost: "192.168.1.60",
				UpstreamPort: 25,
				ExtraPorts: []models.ServicePortMapping{
					{Label: "SMTPS", Proto: models.L4ProtoTCP, WANPort: 465, ListenPort: 465, UpstreamPort: 465},
					{Label: "IMAPS", Proto: models.L4ProtoTCP, WANPort: 993, ListenPort: 993, UpstreamPort: 993},
				},
			},
		},
	}, false)
	if err != nil || mailSvc.Status != models.ServiceStatusRunning {
		t.Fatalf("create MailServer failed: %+v err=%v", mailSvc, err)
	}
	if len(mailSvc.Endpoints) != 3 || mailSvc.Endpoints[1].ListenPort != 8443 {
		t.Fatalf("expected 3 endpoints with inherited ListenPort 8443, got %+v", mailSvc.Endpoints)
	}
	// 4 个外网端口规则：443(复用一次), 25, 465, 993
	for _, port := range []int{443, 25, 465, 993} {
		key := fmt.Sprintf("dnat-tcp-%d", port)
		if _, ok := fakeRouter.rules[key]; !ok {
			t.Fatalf("expected router rule %s created", key)
		}
	}
	l7Conf, err := os.ReadFile(filepath.Join(confDir, fmt.Sprintf("app_%d.conf", mailSvc.ID)))
	if err != nil {
		t.Fatalf("read mail l7 conf failed: %v", err)
	}
	if !strings.Contains(string(l7Conf), "mail.home.example.com") || !strings.Contains(string(l7Conf), "mail-admin.home.example.com") {
		t.Fatalf("expected both L7 domains in nginx config, got:\n%s", string(l7Conf))
	}

	// 编辑移除 993 端口后，旧的 993 路由规则应自动释放
	mailSvc.Endpoints[2].ExtraPorts = mailSvc.Endpoints[2].ExtraPorts[:1]
	updated, err := orch.CreateOrUpdateService(ctx, actor, mailSvc, false)
	if err != nil {
		t.Fatalf("update MailServer failed: %v", err)
	}
	if _, exists := fakeRouter.rules["dnat-tcp-993"]; exists {
		t.Fatalf("expected removed port 993 rule to be cleaned up")
	}
	if _, err := st.GetManagedRuleByPort(ctx, 1, models.L4ProtoTCP, 993); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("expected managed_rule for 993 deleted, got err=%v", err)
	}
	_ = updated
}
