package api

import (
	"context"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/acme"
	"homelab-portal/internal/autoban"
	"homelab-portal/internal/backup"
	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/mail"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/orchestrator"
	"homelab-portal/internal/router"
	"homelab-portal/internal/scheduler"
	"homelab-portal/internal/store"
	"homelab-portal/internal/webui"
)

// NewRouter 装配全部 HTTP API 路由、安全中间件与嵌入式 Vue SPA 静态托管
func NewRouter(
	cfg *config.Config,
	st *store.Store,
	cipher *appcrypto.Cipher,
	nginxMgr *nginx.Manager,
	acmeMgr *acme.Manager,
	rf router.Factory,
	orch *orchestrator.Orchestrator,
	sched *scheduler.Scheduler,
) *gin.Engine {
	return NewRouterWithMailer(cfg, st, cipher, nginxMgr, acmeMgr, rf, orch, sched, mail.NewSMTPSender())
}

// NewRouterWithMailer 允许注入自定义邮件发送器（主要用于测试）并装配全部 HTTP 路由
func NewRouterWithMailer(
	cfg *config.Config,
	st *store.Store,
	cipher *appcrypto.Cipher,
	nginxMgr *nginx.Manager,
	acmeMgr *acme.Manager,
	rf router.Factory,
	orch *orchestrator.Orchestrator,
	sched *scheduler.Scheduler,
	mailer mail.Sender,
) *gin.Engine {
	if mailer == nil {
		mailer = mail.NewSMTPSender()
	}
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	if len(cfg.TrustedProxies) > 0 {
		_ = r.SetTrustedProxies(cfg.TrustedProxies)
	}

	var autoBanMgr *autoban.Manager
	if sched != nil {
		autoBanMgr = sched.AutoBanManager()
	}
	if autoBanMgr == nil {
		autoBanMgr = autoban.NewManager(st, cfg, nginxMgr, rf)
		_ = autoBanMgr.LoadFromStore(context.Background())
		if st != nil {
			st.RegisterCloser(autoBanMgr.Close)
		}
	}

	r.Use(middleware.BlacklistGuard(autoBanMgr))
	accessRecorder := middleware.NewAccessLogRecorder(st, cfg)
	if sched != nil && sched.IPEnricher() != nil {
		accessRecorder.SetIPEnricher(sched.IPEnricher())
	}
	r.Use(accessRecorder.Middleware())

	authH := NewAuthHandler(st, cipher, cfg, mailer)
	authH.SetAutoBan(autoBanMgr)
	portalH := NewPortalHandler(st, cfg)
	svcH := NewServiceHandler(st, orch, sched)
	infraH := NewInfraHandler(st, cipher, acmeMgr, nginxMgr, rf, orch)
	adminH := NewAdminHandler(st, cipher, mailer)
	autoBanH := NewAutoBanHandler(st, autoBanMgr)
	var logIngestor *nginx.AccessLogIngestor
	if sched != nil {
		logIngestor = sched.AccessLogIngestor()
	}
	if logIngestor == nil {
		logIngestor = nginx.NewAccessLogIngestor(st, cfg)
	}
	if sched != nil && sched.IPEnricher() != nil {
		logIngestor.SetIPEnricher(sched.IPEnricher())
	}
	logIngestor.SetOnIngested(autoBanMgr.EvaluateAccessLogs)
	accessLogH := NewAccessLogHandler(st, logIngestor)
	backupMgr := backup.NewManager(cfg, st, cipher, nginxMgr)
	backupH := NewBackupHandler(cfg, backupMgr, st)

	lanGuard := middleware.LANGuardWithHook(st, cfg, func(ctx context.Context, clientIP, reqPath string) {
		autoBanMgr.RecordAdminProbe(ctx, clientIP, reqPath)
	})

	apiGroup := r.Group("/api")
	apiGroup.Use(middleware.OptionalAuth(st))
	{
		// 公开接口（前台引导页 & 内网探针）
		apiGroup.GET("/public/lan-probe", portalH.LANProbe)
		apiGroup.GET("/portal/ip-info", portalH.IPInfo)
		apiGroup.GET("/portal/default-nav", portalH.GetDefaultPortalNav)
		apiGroup.GET("/portal/services", portalH.ListPortalServices)
		apiGroup.GET("/portal/services/:id/favicon", portalH.ServiceFavicon)
		apiGroup.GET("/portal/services/:id/preview", portalH.ServicePreview)
		apiGroup.GET("/portal/wallpaper/bing", portalH.BingWallpapers)
		apiGroup.GET("/portal/wallpaper/bing/image", portalH.BingWallpaperImage)
		apiGroup.GET("/portal/wallpaper/discover", portalH.DiscoverWallpapers)
		apiGroup.GET("/portal/wallpaper/online/image", portalH.OnlineWallpaperImage)
		apiGroup.GET("/portal/site-favicon", portalH.SiteFavicon)
		apiGroup.GET("/portal/site-meta", portalH.SiteMeta)

		// 个人导航与壁纸云同步（任意已认证成员）
		apiGroup.GET("/portal/prefs", middleware.RequireAuth(), portalH.GetPersonalPrefs)
		apiGroup.PUT("/portal/prefs", middleware.RequireAuth(), portalH.SavePersonalPrefs)

		// 认证与 2FA 接口
		apiGroup.GET("/auth/status", authH.Status)
		apiGroup.POST("/auth/setup", lanGuard, authH.Setup)
		apiGroup.POST("/auth/register/send-code", authH.SendRegisterCode)
		apiGroup.POST("/auth/register", authH.Register)
		apiGroup.POST("/auth/password-reset/send-code", authH.SendPasswordResetCode)
		apiGroup.POST("/auth/password-reset/confirm", authH.ConfirmPasswordReset)
		apiGroup.POST("/auth/login", authH.Login)
		apiGroup.POST("/auth/verify-2fa", middleware.RequirePendingOrAuth(), authH.Verify2FA)
		apiGroup.POST("/auth/logout", authH.Logout)
		apiGroup.POST("/auth/password", middleware.RequireAuth(), authH.ChangePassword)
		apiGroup.POST("/auth/2fa/setup", middleware.RequireAuth(), lanGuard, authH.Setup2FA)
		apiGroup.POST("/auth/2fa/confirm", middleware.RequireAuth(), lanGuard, authH.Confirm2FA)
		apiGroup.POST("/auth/2fa/disable", middleware.RequireAuth(), lanGuard, authH.Disable2FA)

		// 管理后台接口（严格执行：LAN 隔离 + 已完整认证 + Admin 角色）
		adminGroup := apiGroup.Group("/admin")
		adminGroup.Use(lanGuard, middleware.RequireAdmin())
		{
			adminGroup.GET("/dashboard", adminH.Dashboard)
			adminGroup.GET("/settings", adminH.GetSettings)
			adminGroup.PUT("/settings", adminH.SaveSettings)
			adminGroup.POST("/settings/smtp-test", adminH.TestSMTP)
			adminGroup.GET("/default-portal", portalH.GetDefaultPortalNav)
			adminGroup.PUT("/default-portal", portalH.SaveDefaultPortalNav)
			adminGroup.DELETE("/default-portal", portalH.ResetDefaultPortalNav)

			adminGroup.GET("/users", adminH.ListUsers)
			adminGroup.POST("/users", adminH.CreateUser)
			adminGroup.PUT("/users/:id", adminH.UpdateUser)
			adminGroup.DELETE("/users/:id", adminH.DeleteUser)

			adminGroup.GET("/audit-logs", adminH.ListAuditLogs)
			adminGroup.GET("/access-logs", accessLogH.List)
			adminGroup.GET("/access-logs/analytics", accessLogH.Analytics)
			adminGroup.GET("/access-logs/analytics/rankings", accessLogH.Rankings)
			adminGroup.DELETE("/access-logs", accessLogH.Clear)

			adminGroup.GET("/autoban/overview", autoBanH.Overview)
			adminGroup.PUT("/autoban/policy", autoBanH.SavePolicy)
			adminGroup.GET("/autoban/bans", autoBanH.ListBans)
			adminGroup.POST("/autoban/bans", autoBanH.CreateBan)
			adminGroup.POST("/autoban/bans/:id/unban", autoBanH.Unban)
			adminGroup.DELETE("/autoban/bans/:id", autoBanH.DeleteBan)
			adminGroup.POST("/autoban/sync", autoBanH.SyncAll)
			adminGroup.POST("/autoban/router-test", autoBanH.TestRouter)

			adminGroup.GET("/services", svcH.List)
			adminGroup.POST("/services", svcH.Create)
			adminGroup.PUT("/services/:id", svcH.Update)
			adminGroup.POST("/services/:id/disable-wan", svcH.DisableWAN)
			adminGroup.DELETE("/services/:id", svcH.Delete)
			adminGroup.POST("/services/preview-nginx", svcH.PreviewNginx)
			adminGroup.POST("/services/:id/health-check", svcH.CheckHealth)

			adminGroup.GET("/dns-providers", infraH.ListDNSProviders)
			adminGroup.GET("/dns-credentials", infraH.ListDNSCredentials)
			adminGroup.POST("/dns-credentials", infraH.CreateDNSCredential)
			adminGroup.POST("/dns-credentials/test", infraH.TestDNSCredentialDraft)
			adminGroup.POST("/dns-credentials/:id/test", infraH.TestDNSCredential)
			adminGroup.DELETE("/dns-credentials/:id", infraH.DeleteDNSCredential)

			adminGroup.GET("/certificates", infraH.ListCertificates)
			adminGroup.POST("/certificates", infraH.IssueCertificate)
			adminGroup.POST("/certificates/:id/renew", infraH.RenewCertificate)
			adminGroup.DELETE("/certificates/:id", infraH.DeleteCertificate)

			adminGroup.GET("/routers", infraH.ListRouters)
			adminGroup.POST("/routers", infraH.SaveRouter)
			adminGroup.DELETE("/routers/:id", infraH.DeleteRouter)
			adminGroup.POST("/routers/:id/test", infraH.TestRouterConnection)
			adminGroup.GET("/routers/managed-rules", infraH.ListManagedRules)
			adminGroup.GET("/routers/:id/port-forwards", infraH.ListRouterPortForwards)
			adminGroup.DELETE("/routers/:id/port-forwards/:uuid", infraH.DeleteRouterPortForward)
			adminGroup.POST("/routers/:id/drift", infraH.DetectDrift)
			adminGroup.POST("/routers/:id/reconcile", infraH.ReconcileDrift)

			adminGroup.GET("/nginx/configs", infraH.NginxConfigs)
			adminGroup.PUT("/nginx/configs", infraH.SaveNginxConfig)
			adminGroup.DELETE("/nginx/configs", infraH.DeleteNginxConfig)
			adminGroup.POST("/nginx/test", infraH.NginxTest)
			adminGroup.POST("/nginx/reload", infraH.NginxReload)

			adminGroup.POST("/backup/export", backupH.Export)
			adminGroup.POST("/backup/inspect", backupH.Inspect)
			adminGroup.POST("/backup/import", backupH.Import)
			adminGroup.GET("/backups", backupH.ListLocal)
			adminGroup.POST("/backups", backupH.CreateLocal)
			adminGroup.GET("/backups/:filename/download", backupH.DownloadLocal)
			adminGroup.POST("/backups/:filename/restore", backupH.RestoreLocal)
			adminGroup.DELETE("/backups/:filename", backupH.DeleteLocal)
		}
	}

	// 内嵌前端 SPA 静态资源与 History Fallback
	distSub, err := fs.Sub(webui.DistFS, "dist")
	if err == nil {
		fileServer := http.FileServer(http.FS(distSub))
		r.NoRoute(func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				c.JSON(http.StatusNotFound, gin.H{"error": "API 接口不存在"})
				return
			}
			reqPath := strings.TrimPrefix(c.Request.URL.Path, "/")
			if reqPath != "" {
				if info, statErr := fs.Stat(distSub, reqPath); statErr == nil && !info.IsDir() {
					fileServer.ServeHTTP(c.Writer, c.Request)
					return
				}
			}
			cleanPath := path.Clean("/" + reqPath)
			if cleanPath == "/admin" || strings.HasPrefix(cleanPath, "/admin/") || cleanPath == "/setup" || strings.HasPrefix(cleanPath, "/setup/") {
				allowed, _, _, denyStatus, clientIP := middleware.CheckAdminLANAccess(c, st, cfg)
				if !allowed {
					autoBanMgr.RecordAdminProbe(c.Request.Context(), clientIP, c.Request.URL.Path)
					accept := strings.ToLower(c.GetHeader("Accept"))
					wantsJSON := strings.Contains(accept, "application/json") && !strings.Contains(accept, "text/html")
					if denyStatus == http.StatusNotFound {
						if wantsJSON {
							c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
						} else {
							c.String(http.StatusNotFound, "404 page not found")
						}
						return
					}
					if wantsJSON {
						c.JSON(http.StatusForbidden, gin.H{
							"error":     "管理后台已启用内网隔离，仅允许局域网/白名单网段访问",
							"client_ip": clientIP,
						})
						return
					}
					c.Data(http.StatusForbidden, "text/html; charset=utf-8", []byte(renderAdminLANBlockedHTML(clientIP)))
					return
				}
			}
			indexBytes, readErr := fs.ReadFile(distSub, "index.html")
			if readErr != nil {
				c.String(http.StatusOK, "HomeLab Portal API is running (frontend dist not built yet).")
				return
			}
			c.Data(http.StatusOK, "text/html; charset=utf-8", indexBytes)
		})
	}

	return r
}

func renderAdminLANBlockedHTML(clientIP string) string {
	escapedIP := html.EscapeString(clientIP)
	return fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>403 - 仅限局域网访问</title>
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
      color: #e4e4e7; background: #18181d; border: 1px solid rgba(255,255,255,.08);
      padding: 8px 12px; border-radius: 10px; margin-bottom: 18px;
    }
    a.btn {
      display: inline-block; padding: 9px 16px; border-radius: 10px; text-decoration: none;
      font-size: 13px; font-weight: 600; background: #38bdf8; color: #09090b;
    }
  </style>
</head>
<body>
  <main class="card">
    <span class="badge">403 Forbidden</span>
    <h1>管理后台仅限局域网/白名单访问</h1>
    <p>当前访问来源不在内网隔离白名单网段内，已拒绝加载基础设施管理控制台。</p>
    <div class="ip">来源 IP: %s</div>
    <a class="btn" href="/">返回门户首页</a>
  </main>
</body>
</html>`, escapedIP)
}
