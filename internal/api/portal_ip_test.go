package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
	"homelab-portal/internal/store"
)

func TestPortalIPInfoFallbackCacheAndScopes(t *testing.T) {
	var primaryHits atomic.Int32
	var fallbackHits atomic.Int32

	// 模拟失败的主数据源
	failingPrimary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryHits.Add(1)
		http.Error(w, "upstream down", http.StatusBadGateway)
	}))
	defer failingPrimary.Close()

	// 模拟回退成功的 ipwhois 数据源
	mockFallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallbackHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "198.51.100.77") {
			_, _ = w.Write([]byte(`{
				"success": true,
				"ip": "198.51.100.77",
				"country": "United States",
				"region": "California",
				"city": "San Jose",
				"connection": {"asn": 64512, "org": "Example Fiber", "isp": "Example ISP"},
				"timezone": {"id": "America/Los_Angeles"}
			}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"success": true,
			"ip": "203.0.113.88",
			"country": "中国",
			"region": "浙江",
			"city": "杭州",
			"connection": {"asn": 4134, "org": "ChinaNet", "isp": "中国电信"},
			"timezone": {"id": "Asia/Shanghai"}
		}`))
	}))
	defer mockFallback.Close()

	cfg := config.Load()
	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	portalH := NewPortalHandler(st, cfg)
	portalH.ipLookupClient = mockFallback.Client()
	portalH.ipLookupBaseURLs = []ipLookupProvider{
		{kind: "ip-api", baseURL: failingPrimary.URL},
		{kind: "ipwhois", baseURL: mockFallback.URL},
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/portal/ip-info", portalH.IPInfo)

	// 1. 局域网访问：识别为 lan / IPv4，回退命中 mockFallback 返回家庭公网出口 IP，且不泄露内网宿主机地址
	reqLan := httptest.NewRequest(http.MethodGet, "/api/portal/ip-info?lang=zh-CN", nil)
	reqLan.RemoteAddr = "192.168.1.25:43210"
	wLan := httptest.NewRecorder()
	r.ServeHTTP(wLan, reqLan)
	if wLan.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", wLan.Code)
	}
	var lanInfo PortalIPInfo
	if err := json.Unmarshal(wLan.Body.Bytes(), &lanInfo); err != nil {
		t.Fatal(err)
	}
	if !lanInfo.IsLAN || lanInfo.NetworkScope != "lan" || lanInfo.IPVersion != "IPv4" || lanInfo.ClientIP != "192.168.1.25" {
		t.Fatalf("unexpected LAN classification: %+v", lanInfo)
	}
	if !lanInfo.LookupOK || lanInfo.PublicIP != "203.0.113.88" || lanInfo.City != "杭州" || lanInfo.ISP != "中国电信" || lanInfo.ASN != "AS4134" {
		t.Fatalf("unexpected LAN geo lookup: %+v", lanInfo)
	}
	if primaryHits.Load() != 1 || fallbackHits.Load() != 1 {
		t.Fatalf("expected 1 primary and 1 fallback hit, got %d / %d", primaryHits.Load(), fallbackHits.Load())
	}

	// 2. 再次请求同参数应命中内存缓存，不重复请求外部接口
	reqLanCached := httptest.NewRequest(http.MethodGet, "/api/portal/ip-info?lang=zh-CN", nil)
	reqLanCached.RemoteAddr = "192.168.1.30:43210"
	wLanCached := httptest.NewRecorder()
	r.ServeHTTP(wLanCached, reqLanCached)
	if wLanCached.Code != http.StatusOK {
		t.Fatalf("expected 200 on cached request, got %d", wLanCached.Code)
	}
	if fallbackHits.Load() != 1 {
		t.Fatalf("expected cache hit (fallbackHits=1), got %d", fallbackHits.Load())
	}

	// 3. 公网访问：识别为 wan，并查询访问者自身公网 IP
	reqWan := httptest.NewRequest(http.MethodGet, "/api/portal/ip-info?lang=en-US", nil)
	reqWan.RemoteAddr = "198.51.100.77:51000"
	wWan := httptest.NewRecorder()
	r.ServeHTTP(wWan, reqWan)
	if wWan.Code != http.StatusOK {
		t.Fatalf("expected 200 for WAN request, got %d", wWan.Code)
	}
	var wanInfo PortalIPInfo
	_ = json.Unmarshal(wWan.Body.Bytes(), &wanInfo)
	if wanInfo.IsLAN || wanInfo.NetworkScope != "wan" || wanInfo.ClientIP != "198.51.100.77" || wanInfo.PublicIP != "198.51.100.77" || wanInfo.City != "San Jose" {
		t.Fatalf("unexpected WAN info: %+v", wanInfo)
	}

	// 4. 离线降级：全部数据源失败时仍返回 200 OK 且保留准确的本地探针状态
	portalH.ipLookupBaseURLs = []ipLookupProvider{{kind: "ip-api", baseURL: failingPrimary.URL}}
	reqOffline := httptest.NewRequest(http.MethodGet, "/api/portal/ip-info?lang=zh-CN&refresh=1", nil)
	reqOffline.RemoteAddr = "127.0.0.1:12345"
	wOffline := httptest.NewRecorder()
	r.ServeHTTP(wOffline, reqOffline)
	if wOffline.Code != http.StatusOK {
		t.Fatalf("expected 200 on offline graceful fallback, got %d", wOffline.Code)
	}
	var offlineInfo PortalIPInfo
	_ = json.Unmarshal(wOffline.Body.Bytes(), &offlineInfo)
	if !offlineInfo.IsLAN || offlineInfo.NetworkScope != "loopback" || offlineInfo.LookupOK {
		t.Fatalf("unexpected offline loopback info: %+v", offlineInfo)
	}
}

func TestPortalIPInfoBehindCDNAndProxies(t *testing.T) {
	mockGeo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "198.51.100.77") {
			_, _ = w.Write([]byte(`{
				"success": true,
				"ip": "198.51.100.77",
				"country": "日本",
				"region": "东京都",
				"city": "东京",
				"connection": {"asn": 2516, "org": "KDDI", "isp": "KDDI"},
				"timezone": {"id": "Asia/Tokyo"}
			}`))
			return
		}
		_, _ = w.Write([]byte(`{
			"success": true,
			"ip": "203.0.113.88",
			"country": "中国",
			"region": "浙江",
			"city": "杭州",
			"connection": {"asn": 4134, "org": "ChinaNet", "isp": "中国电信"},
			"timezone": {"id": "Asia/Shanghai"}
		}`))
	}))
	defer mockGeo.Close()

	cfg := config.Load()
	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	portalH := NewPortalHandler(st, cfg)
	portalH.ipLookupClient = mockGeo.Client()
	portalH.ipLookupBaseURLs = []ipLookupProvider{
		{kind: "ipwhois", baseURL: mockGeo.URL},
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	_ = r.SetTrustedProxies([]string{"127.0.0.1", "::1"})
	r.GET("/api/portal/ip-info", portalH.IPInfo)

	// 1. Cloudflare (172.68.164.28) -> 本机 Nginx (127.0.0.1) -> Go
	reqCF := httptest.NewRequest(http.MethodGet, "/api/portal/ip-info?lang=zh-CN", nil)
	reqCF.RemoteAddr = "127.0.0.1:45678"
	reqCF.Header.Set("CF-Connecting-IP", "198.51.100.77")
	reqCF.Header.Set("X-Forwarded-For", "198.51.100.77, 172.68.164.28")
	wCF := httptest.NewRecorder()
	r.ServeHTTP(wCF, reqCF)
	var cfInfo PortalIPInfo
	_ = json.Unmarshal(wCF.Body.Bytes(), &cfInfo)
	if cfInfo.IsLAN || cfInfo.NetworkScope != "wan" || cfInfo.ClientIP != "198.51.100.77" || cfInfo.PublicIP != "198.51.100.77" || cfInfo.City != "东京" {
		t.Fatalf("expected visitor IP 198.51.100.77 behind Cloudflare, got %+v", cfInfo)
	}

	// 2. 其他 CDN (例如腾讯云 EdgeOne EO-Connecting-IP) -> Nginx
	reqEO := httptest.NewRequest(http.MethodGet, "/api/portal/ip-info?lang=zh-CN", nil)
	reqEO.RemoteAddr = "127.0.0.1:45678"
	reqEO.Header.Set("EO-Connecting-IP", "198.51.100.77")
	reqEO.Header.Set("X-Forwarded-For", "198.51.100.77, 172.68.164.28")
	wEO := httptest.NewRecorder()
	r.ServeHTTP(wEO, reqEO)
	var eoInfo PortalIPInfo
	_ = json.Unmarshal(wEO.Body.Bytes(), &eoInfo)
	if eoInfo.IsLAN || eoInfo.ClientIP != "198.51.100.77" || eoInfo.PublicIP != "198.51.100.77" {
		t.Fatalf("expected visitor IP 198.51.100.77 behind EdgeOne, got %+v", eoInfo)
	}

	// 3. Docker 网桥反代 / Cloudflare Tunnel (RemoteAddr=172.18.0.2 未加入 TrustedProxies) + CF-Connecting-IP
	reqTunnel := httptest.NewRequest(http.MethodGet, "/api/portal/ip-info?lang=zh-CN", nil)
	reqTunnel.RemoteAddr = "172.18.0.2:40000"
	reqTunnel.Header.Set("CF-Connecting-IP", "198.51.100.77")
	wTunnel := httptest.NewRecorder()
	r.ServeHTTP(wTunnel, reqTunnel)
	var tunnelInfo PortalIPInfo
	_ = json.Unmarshal(wTunnel.Body.Bytes(), &tunnelInfo)
	if tunnelInfo.IsLAN || tunnelInfo.NetworkScope != "wan" || tunnelInfo.ClientIP != "198.51.100.77" || tunnelInfo.PublicIP != "198.51.100.77" {
		t.Fatalf("expected visitor IP 198.51.100.77 behind Docker/Tunnel, got %+v", tunnelInfo)
	}

	// 4. 外网直连伪造内网头绝不能被识别为 LAN
	reqSpoof := httptest.NewRequest(http.MethodGet, "/api/portal/ip-info?lang=zh-CN", nil)
	reqSpoof.RemoteAddr = "198.51.100.77:51000"
	reqSpoof.Header.Set("CF-Connecting-IP", "192.168.1.10")
	reqSpoof.Header.Set("X-Forwarded-For", "127.0.0.1")
	wSpoof := httptest.NewRecorder()
	r.ServeHTTP(wSpoof, reqSpoof)
	var spoofInfo PortalIPInfo
	_ = json.Unmarshal(wSpoof.Body.Bytes(), &spoofInfo)
	if spoofInfo.IsLAN || spoofInfo.NetworkScope != "wan" || spoofInfo.ClientIP != "198.51.100.77" {
		t.Fatalf("expected spoofed private headers to be ignored, got %+v", spoofInfo)
	}
}
