package middleware

import (
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
)

var (
	cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

	// Cloudflare 官方公开 IPv4 / IPv6 边缘节点网段（https://www.cloudflare.com/ips/）
	cloudflarePrefixes = []netip.Prefix{
		netip.MustParsePrefix("173.245.48.0/20"),
		netip.MustParsePrefix("103.21.244.0/22"),
		netip.MustParsePrefix("103.22.200.0/22"),
		netip.MustParsePrefix("103.31.4.0/22"),
		netip.MustParsePrefix("141.101.64.0/18"),
		netip.MustParsePrefix("108.162.192.0/18"),
		netip.MustParsePrefix("190.93.240.0/20"),
		netip.MustParsePrefix("188.114.96.0/20"),
		netip.MustParsePrefix("197.234.240.0/22"),
		netip.MustParsePrefix("198.41.128.0/17"),
		netip.MustParsePrefix("162.158.0.0/15"),
		netip.MustParsePrefix("104.16.0.0/13"),
		netip.MustParsePrefix("104.24.0.0/14"),
		netip.MustParsePrefix("172.64.0.0/13"),
		netip.MustParsePrefix("131.0.72.0/22"),
		netip.MustParsePrefix("2400:cb00::/32"),
		netip.MustParsePrefix("2606:4700::/32"),
		netip.MustParsePrefix("2803:f800::/32"),
		netip.MustParsePrefix("2405:b500::/32"),
		netip.MustParsePrefix("2405:8100::/32"),
		netip.MustParsePrefix("2a06:98c0::/29"),
		netip.MustParsePrefix("2c0f:f248::/32"),
	}
)

// IsCloudflareIP 判断给定 IP 是否属于 Cloudflare 边缘节点网段
func IsCloudflareIP(ipStr string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
		return false
	}
	return isCloudflareAddr(addr.Unmap())
}

func isCloudflareAddr(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}
	for _, p := range cloudflarePrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func isPublicUnicastAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() {
		return false
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	if addr.Is4() && cgnatPrefix.Contains(addr) {
		return false
	}
	return true
}

func parsePublicUnicastIP(raw string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	addr = addr.Unmap()
	if !isPublicUnicastAddr(addr) {
		return "", false
	}
	return addr.String(), true
}

// resolveRealClientIP 在 Gin TrustedProxies 解析的基础上安全识别 Cloudflare 边缘回源的访客公网 IP
func resolveRealClientIP(c *gin.Context) string {
	baseIP := strings.TrimSpace(c.ClientIP())
	if !IsCloudflareIP(baseIP) {
		return baseIP
	}

	// 1. 优先读取 Cloudflare 标准访客 IP 头（仅允许合法公网单播 IP，严防伪造内网 IP 绕过 LAN Guard）
	for _, header := range []string{"CF-Connecting-IP", "True-Client-IP"} {
		if ip, ok := parsePublicUnicastIP(c.GetHeader(header)); ok {
			return ip
		}
	}

	// 2. 回退检查 X-Forwarded-For，自右向左跳过 Cloudflare 节点跳
	xff := c.GetHeader("X-Forwarded-For")
	if xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			addr, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
			if err != nil {
				continue
			}
			addr = addr.Unmap()
			if isCloudflareAddr(addr) {
				continue
			}
			if isPublicUnicastAddr(addr) {
				return addr.String()
			}
			break
		}
	}

	return baseIP
}
