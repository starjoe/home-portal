package middleware

import (
	"context"
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
	"homelab-portal/internal/store"
)

// CheckAdminLANAccess 统一校验当前请求是否满足管理面内网/白名单隔离策略
func CheckAdminLANAccess(c *gin.Context, st *store.Store, cfg *config.Config) (allowed bool, isLAN bool, lanOnly bool, denyStatus int, clientIP string) {
	lanOnly = cfg.AdminLANOnly
	allowCSV := strings.Join(cfg.AdminAllowCIDRs, ",")
	denyStatus = cfg.AdminDenyStatus

	if st != nil {
		if settings, err := st.GetSettings(c.Request.Context()); err == nil && settings != nil {
			lanOnly = settings.AdminLANOnly
			if strings.TrimSpace(settings.AdminAllowCIDRs) != "" {
				allowCSV = settings.AdminAllowCIDRs
			}
			if settings.AdminDenyStatus == http.StatusNotFound || settings.AdminDenyStatus == http.StatusForbidden {
				denyStatus = settings.AdminDenyStatus
			}
		}
	}

	clientIP = RealClientIP(c)
	isLAN = IsIPInCIDRCSV(clientIP, allowCSV)
	allowed = !lanOnly || isLAN
	return allowed, isLAN, lanOnly, denyStatus, clientIP
}

// LANGuard 强制限制管理面接口只能从局域网或白名单 CIDR 访问，防止公网暴露运维后台
func LANGuard(st *store.Store, cfg *config.Config) gin.HandlerFunc {
	return LANGuardWithHook(st, cfg, nil)
}

// LANGuardWithHook 在拦截公网非法访问管理面时可选触发回调（如自动拉黑探测统计）
func LANGuardWithHook(st *store.Store, cfg *config.Config, onDenied func(ctx context.Context, clientIP, reqPath string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		allowed, _, _, denyStatus, clientIP := CheckAdminLANAccess(c, st, cfg)
		if allowed {
			c.Next()
			return
		}

		if onDenied != nil {
			onDenied(c.Request.Context(), clientIP, c.Request.URL.Path)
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
