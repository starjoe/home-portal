package api

import (
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/acme"
	"homelab-portal/internal/backup"
	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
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
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	if len(cfg.TrustedProxies) > 0 {
		_ = r.SetTrustedProxies(cfg.TrustedProxies)
	}

	authH := NewAuthHandler(st, cipher, cfg)
	portalH := NewPortalHandler(st, cfg)
	svcH := NewServiceHandler(st, orch, sched)
	infraH := NewInfraHandler(st, cipher, acmeMgr, nginxMgr, rf, orch)
	adminH := NewAdminHandler(st)
	backupMgr := backup.NewManager(cfg, st, cipher, nginxMgr)
	backupH := NewBackupHandler(cfg, backupMgr, st)

	lanGuard := middleware.LANGuard(st, cfg)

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
		apiGroup.GET("/portal/site-favicon", portalH.SiteFavicon)
		apiGroup.GET("/portal/site-meta", portalH.SiteMeta)

		// 个人导航与壁纸云同步（任意已认证成员）
		apiGroup.GET("/portal/prefs", middleware.RequireAuth(), portalH.GetPersonalPrefs)
		apiGroup.PUT("/portal/prefs", middleware.RequireAuth(), portalH.SavePersonalPrefs)

		// 认证与 2FA 接口
		apiGroup.GET("/auth/status", authH.Status)
		apiGroup.POST("/auth/setup", lanGuard, authH.Setup)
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
			adminGroup.GET("/default-portal", portalH.GetDefaultPortalNav)
			adminGroup.PUT("/default-portal", portalH.SaveDefaultPortalNav)
			adminGroup.DELETE("/default-portal", portalH.ResetDefaultPortalNav)

			adminGroup.GET("/users", adminH.ListUsers)
			adminGroup.POST("/users", adminH.CreateUser)
			adminGroup.PUT("/users/:id", adminH.UpdateUser)
			adminGroup.DELETE("/users/:id", adminH.DeleteUser)

			adminGroup.GET("/audit-logs", adminH.ListAuditLogs)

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
