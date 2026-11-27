package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

type AdminHandler struct {
	store *store.Store
}

func NewAdminHandler(st *store.Store) *AdminHandler {
	return &AdminHandler{store: st}
}

func (h *AdminHandler) Dashboard(c *gin.Context) {
	ctx := c.Request.Context()
	services, _ := h.store.ListServices(ctx)
	certs, _ := h.store.ListCertificates(ctx)
	rules, _ := h.store.ListManagedRules(ctx, 0)
	logs, _, _ := h.store.QueryAuditLogs(ctx, store.AuditQueryFilter{Page: 1, PageSize: 8})

	var onlineCount, wanCount int
	for _, s := range services {
		if s.HealthStatus == models.HealthOnline {
			onlineCount++
		}
		if s.ExposeWAN && s.Status == models.ServiceStatusRunning {
			wanCount++
		}
	}

	var expiringSoonCount int
	soonThreshold := time.Now().UTC().Add(30 * 24 * time.Hour)
	for _, cert := range certs {
		if cert.ExpiresAt != nil && cert.ExpiresAt.Before(soonThreshold) {
			expiringSoonCount++
		}
	}

	var driftCount int
	for _, r := range rules {
		if r.SyncStatus != models.RuleSyncSynced {
			driftCount++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"stats": gin.H{
			"total_services":    len(services),
			"online_services":   onlineCount,
			"wan_services":      wanCount,
			"total_certs":       len(certs),
			"expiring_certs":    expiringSoonCount,
			"total_rules":       len(rules),
			"drift_rules_count": driftCount,
		},
		"recent_audits": logs,
	})
}

func (h *AdminHandler) GetSettings(c *gin.Context) {
	settings, err := h.store.GetSettings(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"settings": settings})
}

func (h *AdminHandler) SaveSettings(c *gin.Context) {
	var req models.SystemSettings
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx := c.Request.Context()
	if err := h.store.SaveSettings(ctx, &req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	u := middleware.CurrentUser(c)
	h.store.RecordAudit(ctx, u.ID, u.Username, "settings.update", "settings", "1", middleware.RealClientIP(c), models.AuditSuccess, req)
	c.JSON(http.StatusOK, gin.H{"settings": req})
}

func (h *AdminHandler) ListUsers(c *gin.Context) {
	users, err := h.store.ListUsers(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"users": users})
}

func (h *AdminHandler) CreateUser(c *gin.Context) {
	var req struct {
		Username    string `json:"username" binding:"required"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password" binding:"required,min=6"`
		Role        string `json:"role"`
		Enabled     bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数格式错误: " + err.Error()})
		return
	}
	if req.Role != models.RoleAdmin {
		req.Role = models.RoleMember
	}
	hash, err := appcrypto.HashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	user := &models.User{
		Username:     strings.TrimSpace(req.Username),
		DisplayName:  strings.TrimSpace(req.DisplayName),
		PasswordHash: hash,
		Role:         req.Role,
		Enabled:      req.Enabled,
	}
	ctx := c.Request.Context()
	if err := h.store.CreateUser(ctx, user); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "创建用户失败（用户名可能已存在）: " + err.Error()})
		return
	}
	actor := middleware.CurrentUser(c)
	h.store.RecordAudit(ctx, actor.ID, actor.Username, "user.create", "user", user.Username, middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"role": user.Role})
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (h *AdminHandler) UpdateUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的用户 ID"})
		return
	}
	var req struct {
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
		Enabled     bool   `json:"enabled"`
		NewPassword string `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := c.Request.Context()
	target, err := h.store.GetUserByID(ctx, id)
	if err != nil {
		writeStoreErr(c, err)
		return
	}
	if req.DisplayName != "" {
		target.DisplayName = strings.TrimSpace(req.DisplayName)
	}
	if req.Role == models.RoleAdmin || req.Role == models.RoleMember {
		target.Role = req.Role
	}
	target.Enabled = req.Enabled
	if err := h.store.UpdateUser(ctx, target); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !target.Enabled {
		_ = h.store.DeleteUserSessions(ctx, target.ID)
	}
	if strings.TrimSpace(req.NewPassword) != "" {
		hash, pErr := appcrypto.HashPassword(req.NewPassword)
		if pErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": pErr.Error()})
			return
		}
		_ = h.store.UpdateUserPassword(ctx, target.ID, hash)
		_ = h.store.DeleteUserSessions(ctx, target.ID)
	}

	actor := middleware.CurrentUser(c)
	h.store.RecordAudit(ctx, actor.ID, actor.Username, "user.update", "user", target.Username, middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"role": target.Role, "enabled": target.Enabled})
	c.JSON(http.StatusOK, gin.H{"user": target})
}

func (h *AdminHandler) DeleteUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的用户 ID"})
		return
	}
	actor := middleware.CurrentUser(c)
	if actor.ID == id {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不能删除当前正在登录的管理员账号"})
		return
	}
	if err := h.store.DeleteUser(c.Request.Context(), id); err != nil {
		writeStoreErr(c, err)
		return
	}
	h.store.RecordAudit(c.Request.Context(), actor.ID, actor.Username, "user.delete", "user", strconv.FormatInt(id, 10), middleware.RealClientIP(c), models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AdminHandler) ListAuditLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	logs, total, err := h.store.QueryAuditLogs(c.Request.Context(), store.AuditQueryFilter{
		Action:   c.Query("action"),
		Status:   c.Query("status"),
		Keyword:  c.Query("keyword"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"logs": logs, "total": total})
}
