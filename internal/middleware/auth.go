package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

const (
	SessionCookieName = "homelab_session"
	ctxUserKey        = "homelab_current_user"
	ctxSessionKey     = "homelab_current_session"
)

// OptionalAuth 尝试解析 Cookie 会话并挂载用户到上下文（不强制拦截未登录）
func OptionalAuth(st *store.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken, err := c.Cookie(SessionCookieName)
		if err != nil || rawToken == "" {
			c.Next()
			return
		}
		tokenHash := appcrypto.HashSessionToken(rawToken)
		sess, user, err := st.GetSession(c.Request.Context(), tokenHash)
		if err != nil || !user.Enabled {
			c.Next()
			return
		}
		c.Set(ctxSessionKey, sess)
		c.Set(ctxUserKey, user)
		c.Next()
	}
}

// RequireAuth 要求用户已登录且已完成 2FA 二次验证
func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		sess := CurrentSession(c)
		user := CurrentUser(c)
		if sess == nil || user == nil || !user.Enabled {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
			return
		}
		if sess.Pending2FA {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请完成双因素认证 (2FA) 验证", "require_2fa": true})
			return
		}
		c.Next()
	}
}

// RequirePendingOrAuth 允许处于 2FA 待验证阶段的会话访问（用于提交 2FA 验证码）
func RequirePendingOrAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		sess := CurrentSession(c)
		user := CurrentUser(c)
		if sess == nil || user == nil || !user.Enabled {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "登录会话已失效，请重新登录"})
			return
		}
		c.Next()
	}
}

// RequireAdmin 要求当前已认证用户具备管理员角色
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := CurrentUser(c)
		sess := CurrentSession(c)
		if sess == nil || user == nil || !user.Enabled || sess.Pending2FA {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未授权访问"})
			return
		}
		if user.Role != models.RoleAdmin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "需要管理员权限"})
			return
		}
		c.Next()
	}
}

// CurrentUser 获取上下文中的当前登录用户
func CurrentUser(c *gin.Context) *models.User {
	v, ok := c.Get(ctxUserKey)
	if !ok {
		return nil
	}
	u, _ := v.(*models.User)
	return u
}

// CurrentSession 获取上下文中的当前会话
func CurrentSession(c *gin.Context) *models.Session {
	v, ok := c.Get(ctxSessionKey)
	if !ok {
		return nil
	}
	s, _ := v.(*models.Session)
	return s
}

// RealClientIP 返回经 Gin TrustedProxies 校验及可信 CDN（如 Cloudflare）还原后的客户端真实 IP
func RealClientIP(c *gin.Context) string {
	return resolveRealClientIP(c)
}
