package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"homelab-portal/internal/acme"
	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/orchestrator"
	"homelab-portal/internal/router"
	"homelab-portal/internal/scheduler"
	"homelab-portal/internal/store"
)

type noopNginxExec struct{}

func (n *noopNginxExec) Test(ctx context.Context) (string, error)   { return "ok", nil }
func (n *noopNginxExec) Reload(ctx context.Context) (string, error) { return "ok", nil }

func setupTestServer(t *testing.T) (http.Handler, *store.Store, *appcrypto.Cipher) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Load()
	cfg.NginxConfDir = filepath.Join(dir, "conf.d")
	cfg.NginxStreamDir = filepath.Join(dir, "stream.d")
	cfg.TrustedProxies = []string{"127.0.0.1"}

	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	cipher, _ := appcrypto.NewCipher(make([]byte, 32))
	nginxMgr := nginx.NewManager(cfg.NginxConfDir, cfg.NginxStreamDir, &noopNginxExec{}, true)
	acmeMgr := acme.NewManager(st, cipher, filepath.Join(dir, "certs"), filepath.Join(dir, "acme"))
	rf := &router.DefaultFactory{Cipher: cipher}
	orch := orchestrator.New(st, nginxMgr, acmeMgr, rf)
	sched := scheduler.New(st, acmeMgr, nginxMgr, orch)

	handler := NewRouter(cfg, st, cipher, nginxMgr, acmeMgr, rf, orch, sched)
	return handler, st, cipher
}

func TestAPISetupLogin2FALANGuardAndVisibility(t *testing.T) {
	h, st, cipher := setupTestServer(t)

	// 1. 模拟公网 IP 访问管理面接口必须被 LAN Guard 拦截 (403)
	reqPublic := httptest.NewRequest(http.MethodGet, "/api/admin/dashboard", nil)
	reqPublic.RemoteAddr = "203.0.113.10:55555"
	wPublic := httptest.NewRecorder()
	h.ServeHTTP(wPublic, reqPublic)
	if wPublic.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for public IP on admin endpoint, got %d body=%s", wPublic.Code, wPublic.Body.String())
	}

	// 2. 从局域网 IP 初始化管理员账号
	setupBody, _ := json.Marshal(map[string]any{
		"username":               "admin",
		"password":               "Secret#2026",
		"site_title":             "MyLab",
		"ddns_domain":            "home.example.com",
		"default_wan_https_port": 8443,
		"host_lan_ip":            "192.168.1.10",
	})
	reqSetup := httptest.NewRequest(http.MethodPost, "/api/auth/setup", bytes.NewReader(setupBody))
	reqSetup.RemoteAddr = "192.168.1.50:12345"
	reqSetup.Header.Set("Content-Type", "application/json")
	wSetup := httptest.NewRecorder()
	h.ServeHTTP(wSetup, reqSetup)
	if wSetup.Code != http.StatusOK {
		t.Fatalf("setup failed: code=%d body=%s", wSetup.Code, wSetup.Body.String())
	}
	cookies := wSetup.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie after setup")
	}

	// 3. 创建不同可见性服务：public, member, admin
	for _, item := range []models.Service{
		{Name: "PublicSite", Visibility: models.VisibilityPublic, LANURL: "http://192.168.1.2"},
		{Name: "FamilyNAS", Visibility: models.VisibilityMember, LANURL: "http://192.168.1.3"},
		{Name: "OPNsenseUI", Visibility: models.VisibilityAdmin, LANURL: "https://192.168.1.1"},
	} {
		svc := item
		if err := st.CreateService(context.Background(), &svc); err != nil {
			t.Fatal(err)
		}
	}

	// 未登录访客仅可见 public
	reqGuest := httptest.NewRequest(http.MethodGet, "/api/portal/services", nil)
	reqGuest.RemoteAddr = "192.168.1.50:12345"
	wGuest := httptest.NewRecorder()
	h.ServeHTTP(wGuest, reqGuest)
	var guestResp struct {
		Services []PortalServiceDTO `json:"services"`
	}
	_ = json.Unmarshal(wGuest.Body.Bytes(), &guestResp)
	if len(guestResp.Services) != 1 || guestResp.Services[0].Name != "PublicSite" {
		t.Fatalf("expected guest to see only PublicSite, got %+v", guestResp.Services)
	}

	// 管理员开启 2FA 并验证第二步登录流程
	secret, _ := appcrypto.GenerateTOTPSecret()
	encSecret, _ := cipher.Encrypt(secret)
	_ = st.UpdateUserTOTP(context.Background(), 1, encSecret, true, "[]")

	loginBody, _ := json.Marshal(map[string]string{"username": "admin", "password": "Secret#2026"})
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(loginBody))
	reqLogin.RemoteAddr = "192.168.1.50:12345"
	reqLogin.Header.Set("Content-Type", "application/json")
	wLogin := httptest.NewRecorder()
	h.ServeHTTP(wLogin, reqLogin)
	if wLogin.Code != http.StatusOK {
		t.Fatalf("login failed: %d", wLogin.Code)
	}
	pendingCookies := wLogin.Result().Cookies()

	// pending_2fa 状态访问 admin 接口必须被 401 拒绝
	reqDashBlocked := httptest.NewRequest(http.MethodGet, "/api/admin/dashboard", nil)
	reqDashBlocked.RemoteAddr = "192.168.1.50:12345"
	for _, ck := range pendingCookies {
		reqDashBlocked.AddCookie(ck)
	}
	wDashBlocked := httptest.NewRecorder()
	h.ServeHTTP(wDashBlocked, reqDashBlocked)
	if wDashBlocked.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for pending 2FA session, got %d", wDashBlocked.Code)
	}

	// 提交有效 TOTP 验证码升级会话后放行
	code, _ := appcrypto.GenerateTOTPCodeAt(secret, time.Now().UTC())
	verifyBody, _ := json.Marshal(map[string]string{"code": code})
	reqVerify := httptest.NewRequest(http.MethodPost, "/api/auth/verify-2fa", bytes.NewReader(verifyBody))
	reqVerify.RemoteAddr = "192.168.1.50:12345"
	reqVerify.Header.Set("Content-Type", "application/json")
	for _, ck := range pendingCookies {
		reqVerify.AddCookie(ck)
	}
	wVerify := httptest.NewRecorder()
	h.ServeHTTP(wVerify, reqVerify)
	if wVerify.Code != http.StatusOK {
		t.Fatalf("verify 2FA failed: %d body=%s", wVerify.Code, wVerify.Body.String())
	}

	reqDashOK := httptest.NewRequest(http.MethodGet, "/api/admin/dashboard", nil)
	reqDashOK.RemoteAddr = "192.168.1.50:12345"
	for _, ck := range pendingCookies {
		reqDashOK.AddCookie(ck)
	}
	wDashOK := httptest.NewRecorder()
	h.ServeHTTP(wDashOK, reqDashOK)
	if wDashOK.Code != http.StatusOK {
		t.Fatalf("expected 200 after 2FA verification, got %d body=%s", wDashOK.Code, wDashOK.Body.String())
	}
}
