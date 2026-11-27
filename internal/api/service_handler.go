package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/orchestrator"
	"homelab-portal/internal/scheduler"
	"homelab-portal/internal/store"
)

type ServiceHandler struct {
	store *store.Store
	orch  *orchestrator.Orchestrator
	sched *scheduler.Scheduler
}

func NewServiceHandler(st *store.Store, orch *orchestrator.Orchestrator, sched *scheduler.Scheduler) *ServiceHandler {
	return &ServiceHandler{store: st, orch: orch, sched: sched}
}

type serviceUpsertReq struct {
	models.Service
	AutoIssueCert bool `json:"auto_issue_cert"`
}

func (h *ServiceHandler) List(c *gin.Context) {
	list, err := h.store.ListServices(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"services": list})
}

func (h *ServiceHandler) Create(c *gin.Context) {
	var req serviceUpsertReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数不合法: " + err.Error()})
		return
	}
	req.ID = 0
	svc, err := h.orch.CreateOrUpdateService(c.Request.Context(), actorFromCtx(c), &req.Service, req.AutoIssueCert)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error(), "service": svc})
		return
	}
	if h.sched != nil && svc != nil {
		svcCopy := *svc
		go h.sched.CheckServiceNow(context.Background(), &svcCopy)
	}
	c.JSON(http.StatusOK, gin.H{"service": svc})
}

func (h *ServiceHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的服务 ID"})
		return
	}
	var req serviceUpsertReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数不合法: " + err.Error()})
		return
	}
	req.ID = id
	svc, err := h.orch.CreateOrUpdateService(c.Request.Context(), actorFromCtx(c), &req.Service, req.AutoIssueCert)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error(), "service": svc})
		return
	}
	if h.sched != nil && svc != nil {
		svcCopy := *svc
		go h.sched.CheckServiceNow(context.Background(), &svcCopy)
	}
	c.JSON(http.StatusOK, gin.H{"service": svc})
}

func (h *ServiceHandler) DisableWAN(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的服务 ID"})
		return
	}
	svc, err := h.orch.DisableExternal(c.Request.Context(), actorFromCtx(c), id)
	if err != nil && svc == nil {
		writeStoreErr(c, err)
		return
	}
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"service": svc, "warning": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"service": svc})
}

func (h *ServiceHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的服务 ID"})
		return
	}
	if err := h.orch.DeleteService(c.Request.Context(), actorFromCtx(c), id); err != nil {
		writeStoreErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *ServiceHandler) PreviewNginx(c *gin.Context) {
	var svc models.Service
	if err := c.ShouldBindJSON(&svc); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if svc.ID <= 0 {
		svc.ID = 999
	}
	if svc.Protocol == "" {
		svc.Protocol = models.ProtocolL7
	}
	if svc.Protocol == models.ProtocolL7 && svc.ListenPort <= 0 && h.orch != nil {
		svc.ListenPort = h.orch.ResolveL7ListenPort(c.Request.Context(), &svc)
	}
	var cert *models.Certificate
	if svc.Protocol == models.ProtocolL7 && svc.ForceHTTPS {
		if svc.CertID > 0 {
			cert, _ = h.store.GetCertificate(c.Request.Context(), svc.CertID)
		} else if svc.Domain != "" {
			cert, _ = h.store.FindMatchingCertificate(c.Request.Context(), svc.Domain)
		}
		if cert == nil {
			cert = &models.Certificate{
				CertPath: "/data/certs/preview/fullchain.pem",
				KeyPath:  "/data/certs/preview/privkey.pem",
			}
		}
	}
	rendered, err := nginx.RenderServiceConfig(&svc, cert)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"config": rendered})
}

func (h *ServiceHandler) CheckHealth(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的服务 ID"})
		return
	}
	svc, err := h.store.GetService(c.Request.Context(), id)
	if err != nil {
		writeStoreErr(c, err)
		return
	}
	status, latency := h.sched.CheckServiceNow(c.Request.Context(), svc)
	c.JSON(http.StatusOK, gin.H{
		"health_status":     status,
		"health_latency_ms": latency,
		"service":           svc,
	})
}

func actorFromCtx(c *gin.Context) orchestrator.Actor {
	u := middleware.CurrentUser(c)
	actor := orchestrator.Actor{ClientIP: middleware.RealClientIP(c)}
	if u != nil {
		actor.UserID = u.ID
		actor.Username = u.Username
	}
	return actor
}
