package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
	"homelab-portal/internal/store"
)

func TestPersonalPrefsAuthAndRoundtrip(t *testing.T) {
	h, _, _ := setupTestServer(t)

	// 1. 未登录访问 /api/portal/prefs 必须返回 401
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/portal/prefs", nil)
	wUnauth := httptest.NewRecorder()
	h.ServeHTTP(wUnauth, reqUnauth)
	if wUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated prefs GET, got %d", wUnauth.Code)
	}

	// 2. 从局域网初始化管理员会话
	setupBody, _ := json.Marshal(map[string]any{
		"username":   "admin",
		"password":   "Secret#2026",
		"site_title": "MyLab",
	})
	reqSetup := httptest.NewRequest(http.MethodPost, "/api/auth/setup", bytes.NewReader(setupBody))
	reqSetup.RemoteAddr = "192.168.1.50:12345"
	reqSetup.Header.Set("Content-Type", "application/json")
	wSetup := httptest.NewRecorder()
	h.ServeHTTP(wSetup, reqSetup)
	if wSetup.Code != http.StatusOK {
		t.Fatalf("setup failed: %d body=%s", wSetup.Code, wSetup.Body.String())
	}
	cookies := wSetup.Result().Cookies()

	// 3. 初始读取返回 has_data=false
	reqEmpty := httptest.NewRequest(http.MethodGet, "/api/portal/prefs", nil)
	for _, ck := range cookies {
		reqEmpty.AddCookie(ck)
	}
	wEmpty := httptest.NewRecorder()
	h.ServeHTTP(wEmpty, reqEmpty)
	if wEmpty.Code != http.StatusOK {
		t.Fatalf("expected 200 for initial prefs GET, got %d", wEmpty.Code)
	}
	var emptyResp struct {
		HasData bool `json:"has_data"`
	}
	_ = json.Unmarshal(wEmpty.Body.Bytes(), &emptyResp)
	if emptyResp.HasData {
		t.Fatalf("expected has_data=false initially")
	}

	// 4. 非法 JSON 必须返回 400
	reqBad := httptest.NewRequest(http.MethodPut, "/api/portal/prefs", strings.NewReader("not-json"))
	reqBad.Header.Set("Content-Type", "application/json")
	for _, ck := range cookies {
		reqBad.AddCookie(ck)
	}
	wBad := httptest.NewRecorder()
	h.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid JSON prefs PUT, got %d", wBad.Code)
	}

	// 5. 超大体积（>512KB）必须返回 400
	oversized := `{"pad":"` + strings.Repeat("a", maxPersonalPrefsBytes+10) + `"}`
	reqBig := httptest.NewRequest(http.MethodPut, "/api/portal/prefs", strings.NewReader(oversized))
	reqBig.Header.Set("Content-Type", "application/json")
	for _, ck := range cookies {
		reqBig.AddCookie(ck)
	}
	wBig := httptest.NewRecorder()
	h.ServeHTTP(wBig, reqBig)
	if wBig.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized prefs PUT, got %d", wBig.Code)
	}

	// 6. 保存合法个人导航配置并读取验证一致
	payload := `{"version":1,"activeEngineId":"bing","bookmarks":[{"id":"b1","name":"GitHub","url":"https://github.com","group":"开发"}]}`
	reqPut := httptest.NewRequest(http.MethodPut, "/api/portal/prefs", strings.NewReader(payload))
	reqPut.Header.Set("Content-Type", "application/json")
	for _, ck := range cookies {
		reqPut.AddCookie(ck)
	}
	wPut := httptest.NewRecorder()
	h.ServeHTTP(wPut, reqPut)
	if wPut.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid prefs PUT, got %d body=%s", wPut.Code, wPut.Body.String())
	}

	reqGet := httptest.NewRequest(http.MethodGet, "/api/portal/prefs", nil)
	for _, ck := range cookies {
		reqGet.AddCookie(ck)
	}
	wGet := httptest.NewRecorder()
	h.ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusOK {
		t.Fatalf("expected 200 for prefs GET, got %d", wGet.Code)
	}
	var gotResp struct {
		HasData bool `json:"has_data"`
		Data    struct {
			ActiveEngineId string `json:"activeEngineId"`
			Bookmarks      []struct {
				Name string `json:"name"`
			} `json:"bookmarks"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wGet.Body.Bytes(), &gotResp); err != nil {
		t.Fatal(err)
	}
	if !gotResp.HasData || gotResp.Data.ActiveEngineId != "bing" || len(gotResp.Data.Bookmarks) != 1 || gotResp.Data.Bookmarks[0].Name != "GitHub" {
		t.Fatalf("unexpected prefs roundtrip result: %+v", gotResp)
	}
}

func TestSiteProbeSSRFProtection(t *testing.T) {
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	}
	internalTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Internal NAS</title><meta name="description" content="私有存储" /><link rel="icon" href="/icon.png" /></head><body>hi</body></html>`))
		case "/icon.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer internalTarget.Close()

	h, _, _ := setupTestServer(t)

	// 1. 未登录访客请求 127.0.0.1 内网服务必须被 publicHTTPClient SSRF 防护拦截
	q := url.QueryEscape(internalTarget.URL)
	reqGuestMeta := httptest.NewRequest(http.MethodGet, "/api/portal/site-meta?url="+q, nil)
	reqGuestMeta.RemoteAddr = "192.168.1.50:12345"
	wGuestMeta := httptest.NewRecorder()
	h.ServeHTTP(wGuestMeta, reqGuestMeta)
	if wGuestMeta.Code == http.StatusOK {
		t.Fatalf("expected SSRF block for guest site-meta to loopback, got 200 body=%s", wGuestMeta.Body.String())
	}

	reqGuestIcon := httptest.NewRequest(http.MethodGet, "/api/portal/site-favicon?url="+q, nil)
	reqGuestIcon.RemoteAddr = "192.168.1.50:12345"
	wGuestIcon := httptest.NewRecorder()
	h.ServeHTTP(wGuestIcon, reqGuestIcon)
	if wGuestIcon.Code == http.StatusOK {
		t.Fatalf("expected SSRF block for guest site-favicon to loopback, got 200")
	}

	// 2. 初始化并登录管理员后，局域网发起的请求允许抓取内网网站元数据与图标
	setupBody, _ := json.Marshal(map[string]any{
		"username":   "admin",
		"password":   "Secret#2026",
		"site_title": "MyLab",
	})
	reqSetup := httptest.NewRequest(http.MethodPost, "/api/auth/setup", bytes.NewReader(setupBody))
	reqSetup.RemoteAddr = "192.168.1.50:12345"
	reqSetup.Header.Set("Content-Type", "application/json")
	wSetup := httptest.NewRecorder()
	h.ServeHTTP(wSetup, reqSetup)
	cookies := wSetup.Result().Cookies()

	reqLanMeta := httptest.NewRequest(http.MethodGet, "/api/portal/site-meta?url="+q, nil)
	reqLanMeta.RemoteAddr = "192.168.1.50:12345"
	for _, ck := range cookies {
		reqLanMeta.AddCookie(ck)
	}
	wLanMeta := httptest.NewRecorder()
	h.ServeHTTP(wLanMeta, reqLanMeta)
	if wLanMeta.Code != http.StatusOK {
		t.Fatalf("expected 200 for authenticated LAN site-meta, got %d body=%s", wLanMeta.Code, wLanMeta.Body.String())
	}
	var meta SiteMetaResult
	_ = json.Unmarshal(wLanMeta.Body.Bytes(), &meta)
	if meta.Title != "Internal NAS" || meta.Description != "私有存储" {
		t.Fatalf("unexpected site meta: %+v", meta)
	}

	reqLanIcon := httptest.NewRequest(http.MethodGet, "/api/portal/site-favicon?url="+q, nil)
	reqLanIcon.RemoteAddr = "192.168.1.50:12345"
	for _, ck := range cookies {
		reqLanIcon.AddCookie(ck)
	}
	wLanIcon := httptest.NewRecorder()
	h.ServeHTTP(wLanIcon, reqLanIcon)
	if wLanIcon.Code != http.StatusOK || wLanIcon.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected 200 image/png for authenticated LAN site-favicon, got %d ct=%s", wLanIcon.Code, wLanIcon.Header().Get("Content-Type"))
	}

	// 3. 即使已登录，若从公网 IP 发起请求也必须走公网 SSRF 防护策略，禁止探测内网
	reqWanMeta := httptest.NewRequest(http.MethodGet, "/api/portal/site-meta?url="+q, nil)
	reqWanMeta.RemoteAddr = "203.0.113.10:12345"
	for _, ck := range cookies {
		reqWanMeta.AddCookie(ck)
	}
	wWanMeta := httptest.NewRecorder()
	h.ServeHTTP(wWanMeta, reqWanMeta)
	if wWanMeta.Code == http.StatusOK {
		t.Fatalf("expected SSRF block for public-IP request even when logged in, got 200")
	}
}

func TestBingWallpaperProxyAndCache(t *testing.T) {
	jpgBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 0x4A, 0x46, 0x49, 0x46}
	mockBing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/HPImageArchive.aspx":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"images": [
					{
						"startdate": "20261127",
						"url": "/th?id=OHR.Test0_1920x1080.jpg",
						"urlbase": "/th?id=OHR.Test0",
						"copyright": "雪山极光 (© Bing)",
						"title": "雪山极光"
					}
				]
			}`))
		case "/th":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpgBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockBing.Close()

	cfg := config.Load()
	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	portalH := NewPortalHandler(st, cfg)
	portalH.bingBaseURL = mockBing.URL

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/portal/wallpaper/bing", portalH.BingWallpapers)
	r.GET("/api/portal/wallpaper/bing/image", portalH.BingWallpaperImage)

	reqList := httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/bing", nil)
	wList := httptest.NewRecorder()
	r.ServeHTTP(wList, reqList)
	if wList.Code != http.StatusOK {
		t.Fatalf("expected 200 from bing list, got %d", wList.Code)
	}
	var listResp struct {
		Items   []BingWallpaperItem `json:"items"`
		Offline bool                `json:"offline"`
	}
	if err := json.Unmarshal(wList.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp.Offline || len(listResp.Items) != 1 || listResp.Items[0].Title != "雪山极光" {
		t.Fatalf("unexpected bing list response: %+v", listResp)
	}

	reqImg := httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/bing/image?idx=0", nil)
	wImg := httptest.NewRecorder()
	r.ServeHTTP(wImg, reqImg)
	if wImg.Code != http.StatusOK || wImg.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("expected 200 image/jpeg, got %d ct=%s", wImg.Code, wImg.Header().Get("Content-Type"))
	}
	if wImg.Body.Len() != len(jpgBytes) {
		t.Fatalf("expected %d bytes jpeg, got %d", len(jpgBytes), wImg.Body.Len())
	}
}

func TestDefaultPortalNavAdminAndPublicFlow(t *testing.T) {
	h, _, _ := setupTestServer(t)

	// 1. 初始未配置时公开读取返回 has_data=false
	reqInit := httptest.NewRequest(http.MethodGet, "/api/portal/default-nav", nil)
	wInit := httptest.NewRecorder()
	h.ServeHTTP(wInit, reqInit)
	if wInit.Code != http.StatusOK {
		t.Fatalf("expected 200 for initial public default-nav, got %d", wInit.Code)
	}
	var initResp struct {
		HasData bool `json:"has_data"`
	}
	_ = json.Unmarshal(wInit.Body.Bytes(), &initResp)
	if initResp.HasData {
		t.Fatalf("expected has_data=false initially")
	}

	// 2. 未登录或公网访问管理端配置接口必须被拒绝
	reqUnauth := httptest.NewRequest(http.MethodPut, "/api/admin/default-portal", strings.NewReader(`{"bookmarks":[]}`))
	reqUnauth.RemoteAddr = "192.168.1.50:12345"
	reqUnauth.Header.Set("Content-Type", "application/json")
	wUnauth := httptest.NewRecorder()
	h.ServeHTTP(wUnauth, reqUnauth)
	if wUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for unauthenticated admin default-portal PUT, got %d", wUnauth.Code)
	}

	reqWan := httptest.NewRequest(http.MethodGet, "/api/admin/default-portal", nil)
	reqWan.RemoteAddr = "203.0.113.10:12345"
	wWan := httptest.NewRecorder()
	h.ServeHTTP(wWan, reqWan)
	if wWan.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for public IP on admin default-portal, got %d", wWan.Code)
	}

	// 3. 初始化管理员并保存默认导航配置
	setupBody, _ := json.Marshal(map[string]any{
		"username":   "admin",
		"password":   "Secret#2026",
		"site_title": "MyLab",
	})
	reqSetup := httptest.NewRequest(http.MethodPost, "/api/auth/setup", bytes.NewReader(setupBody))
	reqSetup.RemoteAddr = "192.168.1.50:12345"
	reqSetup.Header.Set("Content-Type", "application/json")
	wSetup := httptest.NewRecorder()
	h.ServeHTTP(wSetup, reqSetup)
	if wSetup.Code != http.StatusOK {
		t.Fatalf("setup failed: %d body=%s", wSetup.Code, wSetup.Body.String())
	}
	cookies := wSetup.Result().Cookies()

	// 非法 JSON 返回 400
	reqBad := httptest.NewRequest(http.MethodPut, "/api/admin/default-portal", strings.NewReader("not-json"))
	reqBad.RemoteAddr = "192.168.1.50:12345"
	reqBad.Header.Set("Content-Type", "application/json")
	for _, ck := range cookies {
		reqBad.AddCookie(ck)
	}
	wBad := httptest.NewRecorder()
	h.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid JSON default-portal PUT, got %d", wBad.Code)
	}

	// 合法默认配置保存
	defaultPayload := `{
		"version": 1,
		"activeEngineId": "google",
		"showClock": false,
		"bookmarks": [{"id":"b1","name":"Home","url":"https://example.com","group":"常用导航"}],
		"appearance": {"theme":"daylight","viewMode":"compact","columns":4,"enableLiveIframe":false}
	}`
	reqSave := httptest.NewRequest(http.MethodPut, "/api/admin/default-portal", strings.NewReader(defaultPayload))
	reqSave.RemoteAddr = "192.168.1.50:12345"
	reqSave.Header.Set("Content-Type", "application/json")
	for _, ck := range cookies {
		reqSave.AddCookie(ck)
	}
	wSave := httptest.NewRecorder()
	h.ServeHTTP(wSave, reqSave)
	if wSave.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid default-portal PUT, got %d body=%s", wSave.Code, wSave.Body.String())
	}

	// 4. 公开读取默认导航应返回管理员配置内容
	reqPublic := httptest.NewRequest(http.MethodGet, "/api/portal/default-nav", nil)
	wPublic := httptest.NewRecorder()
	h.ServeHTTP(wPublic, reqPublic)
	if wPublic.Code != http.StatusOK {
		t.Fatalf("expected 200 for public default-nav GET, got %d", wPublic.Code)
	}
	var pubResp struct {
		HasData bool `json:"has_data"`
		Data    struct {
			ActiveEngineId string `json:"activeEngineId"`
			ShowClock      bool   `json:"showClock"`
			Appearance     struct {
				Theme   string `json:"theme"`
				Columns int    `json:"columns"`
			} `json:"appearance"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wPublic.Body.Bytes(), &pubResp); err != nil {
		t.Fatal(err)
	}
	if !pubResp.HasData || pubResp.Data.ActiveEngineId != "google" || pubResp.Data.ShowClock || pubResp.Data.Appearance.Theme != "daylight" || pubResp.Data.Appearance.Columns != 4 {
		t.Fatalf("unexpected public default-nav response: %+v", pubResp)
	}

	// 5. 全局系统设置保存不得覆盖 default_portal_nav_json
	settingsPayload, _ := json.Marshal(map[string]any{
		"site_title":             "MyLab Updated",
		"ddns_domain":            "home.example.com",
		"default_wan_https_port": 8443,
		"host_lan_ip":            "192.168.1.10",
		"lan_probe_enabled":      true,
		"admin_lan_only":         true,
		"admin_allow_cidrs":      "192.168.0.0/16",
		"admin_deny_status":      403,
	})
	reqSet := httptest.NewRequest(http.MethodPut, "/api/admin/settings", bytes.NewReader(settingsPayload))
	reqSet.RemoteAddr = "192.168.1.50:12345"
	reqSet.Header.Set("Content-Type", "application/json")
	for _, ck := range cookies {
		reqSet.AddCookie(ck)
	}
	wSet := httptest.NewRecorder()
	h.ServeHTTP(wSet, reqSet)
	if wSet.Code != http.StatusOK {
		t.Fatalf("settings update failed: %d body=%s", wSet.Code, wSet.Body.String())
	}

	reqPublicAfter := httptest.NewRequest(http.MethodGet, "/api/portal/default-nav", nil)
	wPublicAfter := httptest.NewRecorder()
	h.ServeHTTP(wPublicAfter, reqPublicAfter)
	var afterResp struct {
		HasData bool `json:"has_data"`
	}
	_ = json.Unmarshal(wPublicAfter.Body.Bytes(), &afterResp)
	if !afterResp.HasData {
		t.Fatalf("expected default-nav to remain intact after saving system settings")
	}

	// 6. 重置默认导航应清空自定义配置
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/admin/default-portal", nil)
	reqDel.RemoteAddr = "192.168.1.50:12345"
	for _, ck := range cookies {
		reqDel.AddCookie(ck)
	}
	wDel := httptest.NewRecorder()
	h.ServeHTTP(wDel, reqDel)
	if wDel.Code != http.StatusOK {
		t.Fatalf("expected 200 for default-portal DELETE, got %d", wDel.Code)
	}

	reqResetCheck := httptest.NewRequest(http.MethodGet, "/api/portal/default-nav", nil)
	wResetCheck := httptest.NewRecorder()
	h.ServeHTTP(wResetCheck, reqResetCheck)
	var resetResp struct {
		HasData bool `json:"has_data"`
	}
	_ = json.Unmarshal(wResetCheck.Body.Bytes(), &resetResp)
	if resetResp.HasData {
		t.Fatalf("expected has_data=false after DELETE reset")
	}
}
