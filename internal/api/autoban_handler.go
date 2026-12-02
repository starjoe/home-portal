package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/autoban"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

// AutoBanHandler 提供黑名单与自动拉黑策略管理 REST API
type AutoBanHandler struct {
	store   *store.Store
	manager *autoban.Manager
}

func NewAutoBanHandler(st *store.Store, mgr *autoban.Manager) *AutoBanHandler {
	return &AutoBanHandler{store: st, manager: mgr}
}

func (h *AutoBanHandler) Overview(c *gin.Context) {
	ctx := c.Request.Context()
	policy, err := h.manager.GetPolicy(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	stats, err := h.store.GetBlacklistStats(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	routers, _ := h.store.ListRouterConfigs(ctx)
	if routers == nil {
		routers = []models.RouterConfig{}
	}
	c.JSON(http.StatusOK, gin.H{
		"policy":  policy,
		"stats":   stats,
		"routers": routers,
	})
}

func (h *AutoBanHandler) SavePolicy(c *gin.Context) {
	var req models.AutoBanPolicy
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数格式错误: " + err.Error()})
		return
	}
	actor := middleware.CurrentUser(c)
	actorName := "admin"
	if actor != nil {
		actorName = actor.Username
	}
	saved, err := h.manager.UpdatePolicy(c.Request.Context(), &req, actorName, middleware.RealClientIP(c))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"policy": saved})
}

func (h *AutoBanHandler) ListBans(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	if page <= 0 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}

	items, total, err := h.store.QueryBannedIPs(c.Request.Context(), store.BannedIPQueryFilter{
		Status:     c.Query("status"),
		ReasonType: c.Query("reason_type"),
		Keyword:    c.Query("keyword"),
		Page:       page,
		PageSize:   pageSize,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	stats, _ := h.store.GetBlacklistStats(c.Request.Context())
	c.JSON(http.StatusOK, gin.H{
		"items":     items,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
		"stats":     stats,
	})
}

func (h *AutoBanHandler) CreateBan(c *gin.Context) {
	var req struct {
		IP              string `json:"ip" binding:"required"`
		DurationMinutes int    `json:"duration_minutes"`
		Permanent       bool   `json:"permanent"`
		ReasonDetail    string `json:"reason_detail"`
		SamplePath      string `json:"sample_path"`
		Source          string `json:"source"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写有效的 IP 或 CIDR 网段"})
		return
	}
	actor := middleware.CurrentUser(c)
	actorName := "admin"
	if actor != nil {
		actorName = actor.Username
	}
	detail := strings.TrimSpace(req.ReasonDetail)
	if detail == "" {
		detail = "管理员手动拉黑"
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "manual"
	}
	rec, err := h.manager.BanIP(c.Request.Context(), autoban.BanRequest{
		Target:       req.IP,
		ReasonType:   models.BanReasonManual,
		ReasonDetail: detail,
		Source:       source,
		SamplePath:   req.SamplePath,
		DurationMin:  req.DurationMinutes,
		Permanent:    req.Permanent,
		ActorName:    actorName,
		ActorIP:      middleware.RealClientIP(c),
		Immediate:    true,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"item": rec})
}

func (h *AutoBanHandler) Unban(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的记录 ID"})
		return
	}
	actor := middleware.CurrentUser(c)
	actorName := "admin"
	if actor != nil {
		actorName = actor.Username
	}
	rec, err := h.manager.UnbanIP(c.Request.Context(), id, actorName, middleware.RealClientIP(c))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "黑名单记录不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"item": rec})
}

func (h *AutoBanHandler) DeleteBan(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的记录 ID"})
		return
	}
	actor := middleware.CurrentUser(c)
	actorName := "admin"
	if actor != nil {
		actorName = actor.Username
	}
	err = h.manager.DeleteBan(c.Request.Context(), id, actorName, middleware.RealClientIP(c))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "黑名单记录不存在"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AutoBanHandler) SyncAll(c *gin.Context) {
	actor := middleware.CurrentUser(c)
	actorName := "admin"
	if actor != nil {
		actorName = actor.Username
	}
	res, err := h.manager.SyncAll(c.Request.Context(), actorName, middleware.RealClientIP(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"result": res})
}

func (h *AutoBanHandler) TestRouter(c *gin.Context) {
	var req struct {
		RouterID  int64  `json:"router_id"`
		AliasName string `json:"alias_name"`
	}
	_ = c.ShouldBindJSON(&req)
	aliasUUID, ruleUUID, err := h.manager.TestAndInitRouter(c.Request.Context(), req.RouterID, req.AliasName)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":         true,
		"alias_uuid": aliasUUID,
		"rule_uuid":  ruleUUID,
	})
}
