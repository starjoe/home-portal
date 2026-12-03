package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"homelab-portal/internal/acme"
	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/mail"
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

func TestAdminPageLANGuardAndAccessLogEndpoints(t *testing.T) {
	h, st, _ := setupTestServer(t)

	// 1. 公网直接访问 /admin/dashboard 页面路由应被拦截，不能返回 200 SPA 空壳
	reqAdminWAN := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	reqAdminWAN.RemoteAddr = "203.0.113.55:44321"
	reqAdminWAN.Header.Set("Accept", "text/html")
	wAdminWAN := httptest.NewRecorder()
	h.ServeHTTP(wAdminWAN, reqAdminWAN)
	if wAdminWAN.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for WAN GET /admin/dashboard, got %d body=%s", wAdminWAN.Code, wAdminWAN.Body.String())
	}

	// 切换为 404 隐身模式时应返回 404
	settings, err := st.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	settings.AdminDenyStatus = http.StatusNotFound
	if err := st.SaveSettings(context.Background(), settings); err != nil {
		t.Fatal(err)
	}
	wAdminStealth := httptest.NewRecorder()
	h.ServeHTTP(wAdminStealth, reqAdminWAN)
	if wAdminStealth.Code != http.StatusNotFound {
		t.Fatalf("expected 404 stealth for WAN GET /admin/dashboard, got %d", wAdminStealth.Code)
	}

	// 恢复为 403 并验证局域网访问 /admin/dashboard 正常放行 (200)
	settings.AdminDenyStatus = http.StatusForbidden
	_ = st.SaveSettings(context.Background(), settings)

	reqAdminLAN := httptest.NewRequest(http.MethodGet, "/admin/dashboard", nil)
	reqAdminLAN.RemoteAddr = "192.168.1.50:12345"
	wAdminLAN := httptest.NewRecorder()
	h.ServeHTTP(wAdminLAN, reqAdminLAN)
	if wAdminLAN.Code != http.StatusOK {
		t.Fatalf("expected 200 for LAN GET /admin/dashboard, got %d", wAdminLAN.Code)
	}

	// 2. 验证 /api/auth/status 返回 admin_lan_only 与 admin_allowed
	reqStatusWAN := httptest.NewRequest(http.MethodGet, "/api/auth/status", nil)
	reqStatusWAN.RemoteAddr = "203.0.113.55:44321"
	wStatusWAN := httptest.NewRecorder()
	h.ServeHTTP(wStatusWAN, reqStatusWAN)
	var statusWAN struct {
		IsLAN        bool `json:"is_lan"`
		AdminLANOnly bool `json:"admin_lan_only"`
		AdminAllowed bool `json:"admin_allowed"`
	}
	if err := json.Unmarshal(wStatusWAN.Body.Bytes(), &statusWAN); err != nil {
		t.Fatal(err)
	}
	if statusWAN.IsLAN || !statusWAN.AdminLANOnly || statusWAN.AdminAllowed {
		t.Fatalf("unexpected WAN auth status: %+v", statusWAN)
	}

	// 3. 初始化管理员并测试访问日志与日志分析分页 API
	setupBody, _ := json.Marshal(map[string]any{
		"username": "admin",
		"password": "Secret#2026",
	})
	reqSetup := httptest.NewRequest(http.MethodPost, "/api/auth/setup", bytes.NewReader(setupBody))
	reqSetup.RemoteAddr = "192.168.1.50:12345"
	reqSetup.Header.Set("Content-Type", "application/json")
	wSetup := httptest.NewRecorder()
	h.ServeHTTP(wSetup, reqSetup)
	if wSetup.Code != http.StatusOK {
		t.Fatalf("setup failed: %d %s", wSetup.Code, wSetup.Body.String())
	}
	cookies := wSetup.Result().Cookies()

	_ = st.BatchInsertAccessLogs(context.Background(), []models.AccessLog{
		{
			Source:        models.AccessLogSourceNginx,
			Host:          "app.example.com",
			Scheme:        "https",
			ServerPort:    8443,
			Method:        "GET",
			Path:          "/index",
			QueryString:   "tab=home",
			Protocol:      "HTTP/2.0",
			TLSVersion:    "TLSv1.3",
			StatusCode:    200,
			BytesSent:     1024,
			LatencyMs:     12,
			ClientIP:      "203.0.113.88",
			IPCountry:     "Japan",
			IPCountryCode: "JP",
			IsLAN:         false,
			Referer:       "https://search.example.com/q?k=1",
			RefererHost:   "search.example.com",
			RiskLevel:     models.RiskLevelHigh,
			SecurityFlags: "sqli",
			CreatedAt:     time.Now().UTC(),
		},
		{
			Source:     models.AccessLogSourcePortal,
			Host:       "home.example.com",
			Method:     "GET",
			Path:       "/missing",
			StatusCode: 404,
			BytesSent:  128,
			LatencyMs:  4,
			ClientIP:   "192.168.1.50",
			IsLAN:      true,
			CreatedAt:  time.Now().UTC(),
		},
	})

	reqLogs := httptest.NewRequest(http.MethodGet, "/api/admin/access-logs?page=1&page_size=10&reff=search.example.com&risk_level=high&country=JP", nil)
	reqLogs.RemoteAddr = "192.168.1.50:12345"
	for _, ck := range cookies {
		reqLogs.AddCookie(ck)
	}
	wLogs := httptest.NewRecorder()
	h.ServeHTTP(wLogs, reqLogs)
	if wLogs.Code != http.StatusOK {
		t.Fatalf("access-logs list failed: %d %s", wLogs.Code, wLogs.Body.String())
	}
	var logsResp struct {
		Total int `json:"total"`
	}
	_ = json.Unmarshal(wLogs.Body.Bytes(), &logsResp)
	if logsResp.Total != 1 {
		t.Fatalf("expected 1 filtered access log, got %d", logsResp.Total)
	}

	reqAnalytics := httptest.NewRequest(http.MethodGet, "/api/admin/access-logs/analytics?range=24h", nil)
	reqAnalytics.RemoteAddr = "192.168.1.50:12345"
	for _, ck := range cookies {
		reqAnalytics.AddCookie(ck)
	}
	wAnalytics := httptest.NewRecorder()
	h.ServeHTTP(wAnalytics, reqAnalytics)
	if wAnalytics.Code != http.StatusOK {
		t.Fatalf("analytics failed: %d %s", wAnalytics.Code, wAnalytics.Body.String())
	}

	for _, dim := range []string{"hosts", "referers", "countries", "risks"} {
		reqRank := httptest.NewRequest(http.MethodGet, "/api/admin/access-logs/analytics/rankings?dimension="+dim+"&page=1&page_size=5", nil)
		reqRank.RemoteAddr = "192.168.1.50:12345"
		for _, ck := range cookies {
			reqRank.AddCookie(ck)
		}
		wRank := httptest.NewRecorder()
		h.ServeHTTP(wRank, reqRank)
		if wRank.Code != http.StatusOK {
			t.Fatalf("rankings(%s) failed: %d %s", dim, wRank.Code, wRank.Body.String())
		}
	}

	reqClear := httptest.NewRequest(http.MethodDelete, "/api/admin/access-logs?older_than_days=0", nil)
	reqClear.RemoteAddr = "192.168.1.50:12345"
	for _, ck := range cookies {
		reqClear.AddCookie(ck)
	}
	wClear := httptest.NewRecorder()
	h.ServeHTTP(wClear, reqClear)
	if wClear.Code != http.StatusOK {
		t.Fatalf("clear access logs failed: %d %s", wClear.Code, wClear.Body.String())
	}
}

type sentMailRecord struct {
	cfg mail.SMTPConfig
	msg mail.Message
}

type mockMailSender struct {
	mu   sync.Mutex
	sent []sentMailRecord
}

func (m *mockMailSender) Send(_ context.Context, cfg mail.SMTPConfig, msg mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, sentMailRecord{cfg: cfg, msg: msg})
	return nil
}

func (m *mockMailSender) LastCode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		return ""
	}
	re := regexp.MustCompile(`\b(\d{6})\b`)
	matches := re.FindStringSubmatch(m.sent[len(m.sent)-1].msg.TextBody)
	if len(matches) < 2 {
		return ""
	}
	return matches[1]
}

func (m *mockMailSender) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

func setupTestServerWithMailer(t *testing.T) (http.Handler, *store.Store, *appcrypto.Cipher, *mockMailSender) {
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
	mailer := &mockMailSender{}

	handler := NewRouterWithMailer(cfg, st, cipher, nginxMgr, acmeMgr, rf, orch, sched, mailer)
	return handler, st, cipher, mailer
}

func doJSONReq(h http.Handler, method, target, remoteAddr string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, target, bytes.NewReader(raw))
	req.RemoteAddr = remoteAddr
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestRegistrationToggleEmailVerifyAndPasswordReset(t *testing.T) {
	h, st, _, mailer := setupTestServerWithMailer(t)
	lanIP := "192.168.1.50:12345"

	// 1. 初始化管理员
	wSetup := doJSONReq(h, http.MethodPost, "/api/auth/setup", lanIP, map[string]any{
		"username": "admin",
		"email":    "admin@example.com",
		"password": "Admin#2026",
	})
	if wSetup.Code != http.StatusOK {
		t.Fatalf("setup failed: %d %s", wSetup.Code, wSetup.Body.String())
	}
	adminCookies := wSetup.Result().Cookies()

	// 2. 默认关闭注册，/api/auth/status 与注册请求均应体现关闭状态
	wStatus := doJSONReq(h, http.MethodGet, "/api/auth/status", lanIP, nil)
	var statusResp struct {
		RegistrationEnabled            bool `json:"registration_enabled"`
		RegistrationRequireEmailVerify bool `json:"registration_require_email_verify"`
		PasswordResetEnabled           bool `json:"password_reset_enabled"`
	}
	_ = json.Unmarshal(wStatus.Body.Bytes(), &statusResp)
	if statusResp.RegistrationEnabled {
		t.Fatalf("expected registration disabled by default")
	}
	if wRegClosed := doJSONReq(h, http.MethodPost, "/api/auth/register", lanIP, map[string]any{
		"username": "bob", "password": "Bob#2026",
	}); wRegClosed.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when registration disabled, got %d", wRegClosed.Code)
	}

	// 3. 管理员开启注册（暂不强制邮箱验证），并保存 SMTP 配置
	wSave := doJSONReq(h, http.MethodPut, "/api/admin/settings", lanIP, map[string]any{
		"site_title":                       "HomeLab",
		"default_wan_https_port":           8443,
		"admin_lan_only":                   true,
		"admin_allow_cidrs":                "127.0.0.1/32,192.168.0.0/16",
		"admin_deny_status":                403,
		"registration_enabled":             true,
		"registration_require_email_verify": false,
		"password_reset_enabled":           true,
		"smtp_enabled":                     true,
		"smtp_host":                        "smtp.example.com",
		"smtp_port":                        587,
		"smtp_encryption":                  "starttls",
		"smtp_username":                    "noreply@example.com",
		"smtp_password":                    "SuperSecretSMTP#1",
		"smtp_from_email":                  "noreply@example.com",
	}, adminCookies...)
	if wSave.Code != http.StatusOK {
		t.Fatalf("save settings failed: %d %s", wSave.Code, wSave.Body.String())
	}

	// 验证审计日志绝不泄露明文 SMTP 密码
	logs, _, _ := st.QueryAuditLogs(context.Background(), store.AuditQueryFilter{Action: "settings.update", Page: 1, PageSize: 5})
	if len(logs) == 0 || strings.Contains(logs[0].DetailJSON, "SuperSecretSMTP#1") {
		t.Fatalf("audit log missing or leaked smtp_password: %+v", logs)
	}

	// 再次保存留空密码时不能覆盖旧密码，并测试 SMTP 测试接口
	wSaveKeep := doJSONReq(h, http.MethodPut, "/api/admin/settings", lanIP, map[string]any{
		"site_title":                       "HomeLab",
		"default_wan_https_port":           8443,
		"admin_lan_only":                   true,
		"admin_allow_cidrs":                "127.0.0.1/32,192.168.0.0/16",
		"admin_deny_status":                403,
		"registration_enabled":             true,
		"registration_require_email_verify": false,
		"password_reset_enabled":           true,
		"smtp_enabled":                     true,
		"smtp_host":                        "smtp.example.com",
		"smtp_port":                        587,
		"smtp_encryption":                  "starttls",
		"smtp_username":                    "noreply@example.com",
		"smtp_from_email":                  "noreply@example.com",
	}, adminCookies...)
	if wSaveKeep.Code != http.StatusOK {
		t.Fatalf("save settings keep password failed: %d", wSaveKeep.Code)
	}
	savedSettings, _ := st.GetSettings(context.Background())
	if !savedSettings.HasSMTPPassword {
		t.Fatalf("expected smtp password preserved when omitted")
	}

	wTestSMTP := doJSONReq(h, http.MethodPost, "/api/admin/settings/smtp-test", lanIP, map[string]any{
		"to_email": "admin@example.com",
	}, adminCookies...)
	if wTestSMTP.Code != http.StatusOK || mailer.Count() != 1 {
		t.Fatalf("smtp test failed: code=%d count=%d body=%s", wTestSMTP.Code, mailer.Count(), wTestSMTP.Body.String())
	}

	// 4. 开启注册（不要求邮箱验证）注册新用户 bob，角色必须为 member 且无权访问 admin
	wRegBob := doJSONReq(h, http.MethodPost, "/api/auth/register", lanIP, map[string]any{
		"username": "bob", "display_name": "Bob", "password": "Bob#2026",
	})
	if wRegBob.Code != http.StatusOK {
		t.Fatalf("register bob failed: %d %s", wRegBob.Code, wRegBob.Body.String())
	}
	bobCookies := wRegBob.Result().Cookies()
	wBobAdmin := doJSONReq(h, http.MethodGet, "/api/admin/dashboard", lanIP, nil, bobCookies...)
	if wBobAdmin.Code != http.StatusForbidden {
		t.Fatalf("expected member bob forbidden on admin endpoint, got %d", wBobAdmin.Code)
	}

	// 5. 开启强制邮箱验证注册，校验无码拒绝 -> 发码 -> 冷却限流 -> 注册成功 -> 邮箱登录
	savedSettings.RegistrationRequireEmailVerify = true
	_ = st.SaveSettings(context.Background(), savedSettings)

	if wNoCode := doJSONReq(h, http.MethodPost, "/api/auth/register", lanIP, map[string]any{
		"username": "alice", "email": "alice@example.com", "password": "Alice#2026",
	}); wNoCode.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 without email code, got %d", wNoCode.Code)
	}

	wSendCode := doJSONReq(h, http.MethodPost, "/api/auth/register/send-code", lanIP, map[string]any{
		"email": "alice@example.com",
	})
	if wSendCode.Code != http.StatusOK {
		t.Fatalf("send register code failed: %d %s", wSendCode.Code, wSendCode.Body.String())
	}
	code := mailer.LastCode()
	if len(code) != 6 {
		t.Fatalf("expected 6-digit code in email, got %q", code)
	}

	// 冷却期内再次发送应返回 429
	if wRate := doJSONReq(h, http.MethodPost, "/api/auth/register/send-code", lanIP, map[string]any{
		"email": "alice@example.com",
	}); wRate.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on immediate resend, got %d", wRate.Code)
	}

	// 提交正确验证码注册 alice
	wRegAlice := doJSONReq(h, http.MethodPost, "/api/auth/register", lanIP, map[string]any{
		"username": "alice", "email": "alice@example.com", "password": "Alice#2026", "code": code,
	})
	if wRegAlice.Code != http.StatusOK {
		t.Fatalf("register alice with code failed: %d %s", wRegAlice.Code, wRegAlice.Body.String())
	}
	aliceUser, _ := st.GetUserByUsername(context.Background(), "alice")
	if aliceUser == nil || !aliceUser.EmailVerified || aliceUser.Role != models.RoleMember {
		t.Fatalf("unexpected alice user: %+v", aliceUser)
	}
	aliceOldCookies := wRegAlice.Result().Cookies()

	// 支持使用邮箱登录
	wEmailLogin := doJSONReq(h, http.MethodPost, "/api/auth/login", lanIP, map[string]any{
		"username": "ALICE@EXAMPLE.COM", "password": "Alice#2026",
	})
	if wEmailLogin.Code != http.StatusOK {
		t.Fatalf("login by email failed: %d %s", wEmailLogin.Code, wEmailLogin.Body.String())
	}

	// 6. 忘记密码流程：不存在邮箱返回 200 且不发信（防枚举）
	beforeCount := mailer.Count()
	wGhost := doJSONReq(h, http.MethodPost, "/api/auth/password-reset/send-code", lanIP, map[string]any{
		"email": "nobody@example.com",
	})
	if wGhost.Code != http.StatusOK || mailer.Count() != beforeCount {
		t.Fatalf("expected 200 and no mail sent for unknown email, got code=%d mailCount=%d/%d", wGhost.Code, mailer.Count(), beforeCount)
	}

	// 为 alice 发送重置密码验证码
	wResetSend := doJSONReq(h, http.MethodPost, "/api/auth/password-reset/send-code", lanIP, map[string]any{
		"email": "alice@example.com",
	})
	if wResetSend.Code != http.StatusOK {
		t.Fatalf("send password reset code failed: %d %s", wResetSend.Code, wResetSend.Body.String())
	}
	resetCode := mailer.LastCode()

	wResetConfirm := doJSONReq(h, http.MethodPost, "/api/auth/password-reset/confirm", lanIP, map[string]any{
		"email":        "alice@example.com",
		"code":         resetCode,
		"new_password": "AliceNew#2026",
	})
	if wResetConfirm.Code != http.StatusOK {
		t.Fatalf("confirm password reset failed: %d %s", wResetConfirm.Code, wResetConfirm.Body.String())
	}

	// 旧会话应已被全部吊销
	wOldPref := doJSONReq(h, http.MethodGet, "/api/portal/prefs", lanIP, nil, aliceOldCookies...)
	if wOldPref.Code != http.StatusUnauthorized {
		t.Fatalf("expected old session revoked after password reset, got %d", wOldPref.Code)
	}
	// 旧密码失效，新密码生效
	if wOldLogin := doJSONReq(h, http.MethodPost, "/api/auth/login", lanIP, map[string]any{
		"username": "alice", "password": "Alice#2026",
	}); wOldLogin.Code != http.StatusUnauthorized {
		t.Fatalf("expected old password rejected, got %d", wOldLogin.Code)
	}
	if wNewLogin := doJSONReq(h, http.MethodPost, "/api/auth/login", lanIP, map[string]any{
		"username": "alice", "password": "AliceNew#2026",
	}); wNewLogin.Code != http.StatusOK {
		t.Fatalf("expected new password login success, got %d", wNewLogin.Code)
	}
}

func TestNginxManualConfigAndMultiEndpointPreviewAPI(t *testing.T) {
	h, _, _, _ := setupTestServerWithMailer(t)
	lanIP := "192.168.1.50:12345"

	wSetup := doJSONReq(h, http.MethodPost, "/api/auth/setup", lanIP, map[string]any{
		"username": "admin",
		"password": "Admin#2026",
	})
	if wSetup.Code != http.StatusOK {
		t.Fatalf("setup failed: %d", wSetup.Code)
	}
	adminCookies := wSetup.Result().Cookies()

	// 1. 测试多业务组 PreviewNginx
	wPrev := doJSONReq(h, http.MethodPost, "/api/admin/services/preview-nginx", lanIP, map[string]any{
		"name":       "MailSuite",
		"expose_wan": true,
		"endpoints": []map[string]any{
			{
				"name":           "Webmail",
				"is_primary":     true,
				"protocol":       "l7",
				"domain":         "mail.home.example.com",
				"wan_port":       443,
				"listen_port":    8443,
				"upstream_host":  "192.168.1.80",
				"upstream_port":  8080,
				"force_https":    true,
				"real_ip_enabled": true,
			},
			{
				"name":          "MailL4",
				"protocol":      "l4",
				"l4_proto":      "tcp",
				"wan_port":      25,
				"listen_port":   25,
				"upstream_host": "192.168.1.80",
				"upstream_port": 25,
			},
		},
	}, adminCookies...)
	if wPrev.Code != http.StatusOK {
		t.Fatalf("preview multi-endpoint failed: %d %s", wPrev.Code, wPrev.Body.String())
	}
	var prevResp struct {
		Config string `json:"config"`
	}
	_ = json.Unmarshal(wPrev.Body.Bytes(), &prevResp)
	if !strings.Contains(prevResp.Config, "mail.home.example.com") || !strings.Contains(prevResp.Config, "listen 25;") {
		t.Fatalf("unexpected multi-endpoint preview:\n%s", prevResp.Config)
	}

	// 2. 测试手动创建、修改、查询与删除自定义 Nginx 配置
	wCreate := doJSONReq(h, http.MethodPut, "/api/admin/nginx/configs", lanIP, map[string]any{
		"layer":   "l7",
		"name":    "custom_api.conf",
		"content": "server {\n    listen 8089;\n}\n",
		"create":  true,
	}, adminCookies...)
	if wCreate.Code != http.StatusOK {
		t.Fatalf("create custom nginx config failed: %d %s", wCreate.Code, wCreate.Body.String())
	}

	wList := doJSONReq(h, http.MethodGet, "/api/admin/nginx/configs", lanIP, nil, adminCookies...)
	if wList.Code != http.StatusOK || !strings.Contains(wList.Body.String(), "custom_api.conf") {
		t.Fatalf("expected custom_api.conf in list: %d %s", wList.Code, wList.Body.String())
	}

	wDel := doJSONReq(h, http.MethodDelete, "/api/admin/nginx/configs?layer=l7&name=custom_api.conf", lanIP, nil, adminCookies...)
	if wDel.Code != http.StatusOK {
		t.Fatalf("delete custom nginx config failed: %d %s", wDel.Code, wDel.Body.String())
	}
}

func TestAutoBanEndToEndProtectionAndAPIs(t *testing.T) {
	h, st, _ := setupTestServer(t)
	lanIP := "192.168.1.50:12345"

	// 1. 初始化管理员
	wSetup := doJSONReq(h, http.MethodPost, "/api/auth/setup", lanIP, map[string]any{
		"username": "admin",
		"password": "Secret#2026",
	})
	if wSetup.Code != http.StatusOK {
		t.Fatalf("setup failed: %d %s", wSetup.Code, wSetup.Body.String())
	}
	adminCookies := wSetup.Result().Cookies()

	// 2. 读取策略并将登录爆破、管理探针阈值调小以验证端到端自动拉黑
	wOver := doJSONReq(h, http.MethodGet, "/api/admin/autoban/overview", lanIP, nil, adminCookies...)
	if wOver.Code != http.StatusOK {
		t.Fatalf("autoban overview failed: %d %s", wOver.Code, wOver.Body.String())
	}
	var overResp struct {
		Policy models.AutoBanPolicy `json:"policy"`
	}
	if err := json.Unmarshal(wOver.Body.Bytes(), &overResp); err != nil {
		t.Fatal(err)
	}
	overResp.Policy.AuthBruteThreshold = 3
	overResp.Policy.AdminProbeThreshold = 2

	wSavePol := doJSONReq(h, http.MethodPut, "/api/admin/autoban/policy", lanIP, overResp.Policy, adminCookies...)
	if wSavePol.Code != http.StatusOK {
		t.Fatalf("save autoban policy failed: %d %s", wSavePol.Code, wSavePol.Body.String())
	}

	// 3. 公网越权试探 /api/admin/dashboard 达到 2 次后触发自动拉黑，随后连公开接口 /api/portal/services 也被 403 拦截
	wanAttacker := "203.0.113.66:44444"
	for i := 0; i < 2; i++ {
		wProbe := doJSONReq(h, http.MethodGet, "/api/admin/dashboard", wanAttacker, nil)
		if wProbe.Code != http.StatusForbidden {
			t.Fatalf("expected 403 on admin probe, got %d", wProbe.Code)
		}
	}
	wBlockedPortal := doJSONReq(h, http.MethodGet, "/api/portal/services", wanAttacker, nil)
	if wBlockedPortal.Code != http.StatusForbidden {
		t.Fatalf("expected attacker IP to be blocked at portal level (403), got %d body=%s", wBlockedPortal.Code, wBlockedPortal.Body.String())
	}

	// 4. 管理员从局域网查询黑名单并解封该 IP，之后访客恢复正常访问
	wBans := doJSONReq(h, http.MethodGet, "/api/admin/autoban/bans?status=active", lanIP, nil, adminCookies...)
	if wBans.Code != http.StatusOK {
		t.Fatalf("list bans failed: %d %s", wBans.Code, wBans.Body.String())
	}
	var bansResp struct {
		Items []models.BannedIP `json:"items"`
	}
	_ = json.Unmarshal(wBans.Body.Bytes(), &bansResp)
	if len(bansResp.Items) != 1 || bansResp.Items[0].IP != "203.0.113.66" {
		t.Fatalf("expected 203.0.113.66 in active bans, got %+v", bansResp.Items)
	}

	banID := bansResp.Items[0].ID
	wUnban := doJSONReq(h, http.MethodPost, "/api/admin/autoban/bans/"+strconvItoa(banID)+"/unban", lanIP, nil, adminCookies...)
	if wUnban.Code != http.StatusOK {
		t.Fatalf("unban failed: %d %s", wUnban.Code, wUnban.Body.String())
	}

	wRestored := doJSONReq(h, http.MethodGet, "/api/portal/services", wanAttacker, nil)
	if wRestored.Code != http.StatusOK {
		t.Fatalf("expected unbanned IP to access portal (200), got %d", wRestored.Code)
	}

	// 5. 登录连续失败 3 次触发 auth_bruteforce 自动拉黑
	bruteAttacker := "198.51.100.77:33333"
	for i := 0; i < 3; i++ {
		wFail := doJSONReq(h, http.MethodPost, "/api/auth/login", bruteAttacker, map[string]string{
			"username": "admin",
			"password": "WrongPassword!",
		})
		if wFail.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on wrong login, got %d", wFail.Code)
		}
	}
	wBruteBlocked := doJSONReq(h, http.MethodGet, "/api/portal/services", bruteAttacker, nil)
	if wBruteBlocked.Code != http.StatusForbidden {
		t.Fatalf("expected brute attacker IP to be blocked (403), got %d", wBruteBlocked.Code)
	}

	// 6. 拒绝拉黑受保护的 LAN IP 与 Cloudflare IP
	for _, protected := range []string{"192.168.1.99", "104.16.1.1"} {
		wBad := doJSONReq(h, http.MethodPost, "/api/admin/autoban/bans", lanIP, map[string]any{
			"ip":               protected,
			"duration_minutes": 60,
		}, adminCookies...)
		if wBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 when trying to ban protected IP %s, got %d", protected, wBad.Code)
		}
	}

	// 7. 手动拉黑 + 立即同步
	wManual := doJSONReq(h, http.MethodPost, "/api/admin/autoban/bans", lanIP, map[string]any{
		"ip":               "203.0.113.250",
		"duration_minutes": 30,
		"reason_detail":    "手工测试封禁",
	}, adminCookies...)
	if wManual.Code != http.StatusOK {
		t.Fatalf("manual ban failed: %d %s", wManual.Code, wManual.Body.String())
	}

	wSync := doJSONReq(h, http.MethodPost, "/api/admin/autoban/sync", lanIP, nil, adminCookies...)
	if wSync.Code != http.StatusOK {
		t.Fatalf("sync failed: %d %s", wSync.Code, wSync.Body.String())
	}
	_ = st
}

func strconvItoa(v int64) string {
	return strings.TrimSpace(func() string {
		b, _ := json.Marshal(v)
		return string(b)
	}())
}
