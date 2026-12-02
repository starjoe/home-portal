package middleware

import (
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/models"
)

// BlacklistChecker 判断指定来源 IP 是否已被黑名单拦截
type BlacklistChecker interface {
	IsBlocked(ip string) (*models.BannedIP, bool)
}

// BlacklistGuard 在所有业务路由之前拦截已被拉黑的访客 IP
func BlacklistGuard(checker BlacklistChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		if checker == nil {
			c.Next()
			return
		}
		clientIP := RealClientIP(c)
		rec, blocked := checker.IsBlocked(clientIP)
		if !blocked {
			c.Next()
			return
		}

		accept := strings.ToLower(c.GetHeader("Accept"))
		wantsHTML := strings.Contains(accept, "text/html") && !strings.Contains(accept, "application/json") && !strings.HasPrefix(c.Request.URL.Path, "/api/")
		if wantsHTML {
			c.Data(http.StatusForbidden, "text/html; charset=utf-8", []byte(renderBlacklistBlockedHTML(clientIP, rec)))
			c.Abort()
			return
		}

		var expiresAt any
		if rec != nil && rec.ExpiresAt != nil {
			expiresAt = rec.ExpiresAt
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
			"error":       "您的 IP 已被安全防火墙暂时拦截",
			"client_ip":   clientIP,
			"reason_type": safeReasonType(rec),
			"expires_at":  expiresAt,
		})
	}
}

func safeReasonType(rec *models.BannedIP) string {
	if rec == nil {
		return models.BanReasonManual
	}
	return rec.ReasonType
}

func renderBlacklistBlockedHTML(clientIP string, rec *models.BannedIP) string {
	escapedIP := html.EscapeString(clientIP)
	reason := "安全策略拦截"
	if rec != nil && strings.TrimSpace(rec.ReasonDetail) != "" {
		reason = html.EscapeString(rec.ReasonDetail)
	}
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>403 - 访问已被拦截</title>
  <style>
    :root { color-scheme: dark; }
    body {
      margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 24px;
      background: #09090b; color: #f4f4f5;
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", sans-serif;
    }
    .card {
      max-width: 440px; width: 100%%; padding: 28px; border-radius: 16px;
      background: #111114; border: 1px solid rgba(255,255,255,.09);
      box-shadow: 0 20px 50px rgba(0,0,0,.45);
    }
    .badge {
      display: inline-block; padding: 4px 10px; border-radius: 999px; font-size: 12px; font-weight: 600;
      background: rgba(244,63,94,.14); color: #fda4af; border: 1px solid rgba(244,63,94,.3);
    }
    h1 { margin: 14px 0 8px; font-size: 19px; font-weight: 700; }
    p { margin: 0 0 14px; font-size: 14px; line-height: 1.6; color: #a1a1aa; }
    .ip {
      font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 12px;
      color: #e4e4f7; background: #18181d; border: 1px solid rgba(255,255,255,.08);
      padding: 8px 12px; border-radius: 10px;
    }
  </style>
</head>
<body>
  <main class="card">
    <span class="badge">403 Blocked</span>
    <h1>访问请求已被防火墙拦截</h1>
    <p>%s</p>
    <div class="ip">来源 IP: %s</div>
  </main>
</body>
</html>`, reason, escapedIP)
}
