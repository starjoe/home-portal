package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRealClientIPWithCloudflareAndSpoofingGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)

	runProbe := func(remoteAddr string, headers map[string]string) string {
		r := gin.New()
		_ = r.SetTrustedProxies([]string{"127.0.0.1", "::1"})
		var gotIP string
		r.GET("/probe", func(c *gin.Context) {
			gotIP = RealClientIP(c)
			c.Status(http.StatusOK)
		})
		req := httptest.NewRequest(http.MethodGet, "/probe", nil)
		req.RemoteAddr = remoteAddr
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return gotIP
	}

	// 1. Cloudflare 边缘节点直连携带 CF-Connecting-IP
	if got := runProbe("172.68.164.28:443", map[string]string{
		"CF-Connecting-IP": "198.51.100.77",
		"X-Forwarded-For":  "198.51.100.77",
	}); got != "198.51.100.77" {
		t.Fatalf("expected visitor IP 198.51.100.77 from Cloudflare direct, got %s", got)
	}

	// 2. Cloudflare -> 本机 Nginx (127.0.0.1) -> Go
	if got := runProbe("127.0.0.1:50001", map[string]string{
		"CF-Connecting-IP": "198.51.100.88",
		"X-Forwarded-For":  "198.51.100.88, 172.68.164.28",
	}); got != "198.51.100.88" {
		t.Fatalf("expected visitor IP 198.51.100.88 behind Nginx+Cloudflare, got %s", got)
	}

	// 3. Cloudflare 仅带 X-Forwarded-For 无 CF-Connecting-IP 时跳过 Cloudflare 跳
	if got := runProbe("127.0.0.1:50001", map[string]string{
		"X-Forwarded-For": "198.51.100.99, 172.68.164.28",
	}); got != "198.51.100.99" {
		t.Fatalf("expected visitor IP 198.51.100.99 from XFF behind Cloudflare, got %s", got)
	}

	// 4. 非 Cloudflare 公网节点伪造 CF-Connecting-IP: 127.0.0.1 必须被忽略（防绕过 LAN Guard）
	if got := runProbe("203.0.113.10:12345", map[string]string{
		"CF-Connecting-IP": "127.0.0.1",
		"X-Forwarded-For":  "192.168.1.1",
	}); got != "203.0.113.10" {
		t.Fatalf("expected untrusted spoofing to keep 203.0.113.10, got %s", got)
	}

	// 5. 即使来自 Cloudflare IP，但 CF-Connecting-IP 是内网/回环 IP 也必须拒绝
	if got := runProbe("172.68.164.28:443", map[string]string{
		"CF-Connecting-IP": "192.168.1.10",
	}); got != "172.68.164.28" {
		t.Fatalf("expected private CF-Connecting-IP to be rejected, got %s", got)
	}
}
