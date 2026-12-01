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
