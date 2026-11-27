package middleware

import (
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
	"homelab-portal/internal/store"
)

// LANGuard 强制限制管理面接口只能从局域网或白名单 CIDR 访问，防止公网暴露运维后台
func LANGuard(st *store.Store, cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		lanOnly := cfg.AdminLANOnly
		allowCSV := strings.Join(cfg.AdminAllowCIDRs, ",")
		denyStatus := cfg.AdminDenyStatus

		if settings, err := st.GetSettings(c.Request.Context()); err == nil {
			lanOnly = settings.AdminLANOnly
			if strings.TrimSpace(settings.AdminAllowCIDRs) != "" {
				allowCSV = settings.AdminAllowCIDRs
			}
			if settings.AdminDenyStatus == http.StatusNotFound || settings.AdminDenyStatus == http.StatusForbidden {
				denyStatus = settings.AdminDenyStatus
			}
		}

		if !lanOnly {
			c.Next()
			return
		}

		clientIP := RealClientIP(c)
		if IsIPInCIDRCSV(clientIP, allowCSV) {
			c.Next()
			return
		}

		if denyStatus == http.StatusNotFound {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error":     "管理后台已启用内网隔离，仅允许局域网/白名单网段访问",
			"client_ip": clientIP,
		})
	}
}

// IsIPInCIDRCSV 判断给定 IP 是否命中逗号分隔的 CIDR 或单 IP 列表
func IsIPInCIDRCSV(ipStr, cidrsCSV string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
		return false
	}
	addr = addr.Unmap()

	for _, raw := range strings.Split(cidrsCSV, ",") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			prefix, pErr := netip.ParsePrefix(entry)
			if pErr == nil && prefix.Contains(addr) {
				return true
			}
		} else {
			single, aErr := netip.ParseAddr(entry)
			if aErr == nil && single.Unmap() == addr {
				return true
			}
		}
	}
	return false
}
