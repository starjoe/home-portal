package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/mail"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

type AdminHandler struct {
	store  *store.Store
	cipher *appcrypto.Cipher
	mailer mail.Sender
}

func NewAdminHandler(st *store.Store, cipher *appcrypto.Cipher, mailer mail.Sender) *AdminHandler {
	if mailer == nil {
		mailer = mail.NewSMTPSender()
	}
	return &AdminHandler{store: st, cipher: cipher, mailer: mailer}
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

type saveSettingsRequest struct {
	models.SystemSettings
	SMTPPassword      string `json:"smtp_password"`
	ClearSMTPPassword bool   `json:"clear_smtp_password"`
}

func (h *AdminHandler) SaveSettings(c *gin.Context) {
	var req saveSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ctx := c.Request.Context()
	existing, err := h.store.GetSettings(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	next := req.SystemSettings
	next.SMTPPasswordEnc = existing.SMTPPasswordEnc
	if req.ClearSMTPPassword {
		next.SMTPPasswordEnc = ""
	} else if req.SMTPPassword != "" {
		if h.cipher == nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "加密器未初始化"})
			return
		}
		enc, err := h.cipher.Encrypt(req.SMTPPassword)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "加密 SMTP 密码失败: " + err.Error()})
			return
		}
		next.SMTPPasswordEnc = enc
	}

	if strings.TrimSpace(next.SMTPFromEmail) != "" {
		normFrom, err := mail.NormalizeAndValidateEmail(next.SMTPFromEmail)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "发件人邮箱格式不正确: " + err.Error()})
			return
		}
		next.SMTPFromEmail = normFrom
	}

	if err := h.store.SaveSettings(ctx, &next); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	u := middleware.CurrentUser(c)
	// 审计日志仅记录脱敏后的 SystemSettings（SMTPPasswordEnc 已标 json:"-"）
	h.store.RecordAudit(ctx, u.ID, u.Username, "settings.update", "settings", "1", middleware.RealClientIP(c), models.AuditSuccess, next)
	c.JSON(http.StatusOK, gin.H{"settings": next})
}

func (h *AdminHandler) TestSMTP(c *gin.Context) {
	var req struct {
		SiteTitle         string `json:"site_title"`
		SMTPHost          string `json:"smtp_host"`
		SMTPPort          int    `json:"smtp_port"`
		SMTPEncryption    string `json:"smtp_encryption"`
		SMTPUsername      string `json:"smtp_username"`
		SMTPPassword      string `json:"smtp_password"`
		ClearSMTPPassword bool   `json:"clear_smtp_password"`
		SMTPFromEmail     string `json:"smtp_from_email"`
		SMTPFromName      string `json:"smtp_from_name"`
		SMTPSkipTLSVerify bool   `json:"smtp_skip_tls_verify"`
		ToEmail           string `json:"to_email" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写有效的测试收件人邮箱"})
		return
	}
	toEmail, err := mail.NormalizeAndValidateEmail(req.ToEmail)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "收件人邮箱无效: " + err.Error()})
		return
	}

	ctx := c.Request.Context()
	existing, err := h.store.GetSettings(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	host := strings.TrimSpace(req.SMTPHost)
	if host == "" {
		host = strings.TrimSpace(existing.SMTPHost)
	}
	if host == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请先填写 SMTP 服务器地址"})
		return
	}

	password := req.SMTPPassword
	if password == "" && !req.ClearSMTPPassword && existing.SMTPPasswordEnc != "" && h.cipher != nil {
		decrypted, dErr := h.cipher.Decrypt(existing.SMTPPasswordEnc)
		if dErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "解密已保存的 SMTP 密码失败"})
			return
		}
		password = decrypted
	}

	fromEmail := strings.TrimSpace(req.SMTPFromEmail)
	if fromEmail == "" {
		fromEmail = strings.TrimSpace(req.SMTPUsername)
	}
	if fromEmail != "" {
		normFrom, fErr := mail.NormalizeAndValidateEmail(fromEmail)
		if fErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "发件人邮箱格式不正确: " + fErr.Error()})
			return
		}
		fromEmail = normFrom
	}

	siteTitle := strings.TrimSpace(req.SiteTitle)
	if siteTitle == "" {
		siteTitle = existing.SiteTitle
	}
	enc := req.SMTPEncryption
	if enc == "" {
		enc = existing.SMTPEncryption
	}
	port := req.SMTPPort
	if port <= 0 {
		port = existing.SMTPPort
	}

	smtpCfg := mail.SMTPConfig{
		Host:          host,
		Port:          port,
		Encryption:    enc,
		Username:      strings.TrimSpace(req.SMTPUsername),
		Password:      password,
		FromEmail:     fromEmail,
		FromName:      strings.TrimSpace(req.SMTPFromName),
		SkipTLSVerify: req.SMTPSkipTLSVerify,
	}
	msg := mail.BuildTestEmail(siteTitle)
	msg.To = toEmail

	actor := middleware.CurrentUser(c)
	ip := middleware.RealClientIP(c)
	if err := h.mailer.Send(ctx, smtpCfg, msg); err != nil {
		h.store.RecordAudit(ctx, actor.ID, actor.Username, "settings.smtp_test", "settings", toEmail, ip, models.AuditFailed, map[string]any{
			"host":  host,
			"port":  port,
			"error": err.Error(),
		})
		c.JSON(http.StatusBadGateway, gin.H{"error": "发送测试邮件失败: " + err.Error()})
		return
	}

	h.store.RecordAudit(ctx, actor.ID, actor.Username, "settings.smtp_test", "settings", toEmail, ip, models.AuditSuccess, map[string]any{
		"host": host,
		"port": port,
	})
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "测试邮件已发送至 " + toEmail})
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
		Email       string `json:"email"`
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

	ctx := c.Request.Context()
	var normEmail string
	var emailVerified bool
	if strings.TrimSpace(req.Email) != "" {
		var err error
		normEmail, err = mail.NormalizeAndValidateEmail(req.Email)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if existing, err := h.store.GetUserByEmail(ctx, normEmail); err == nil && existing != nil {
			c.JSON(http.StatusConflict, gin.H{"error": "该邮箱已被其他账号绑定"})
			return
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		emailVerified = true
	}

	hash, err := appcrypto.HashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	user := &models.User{
		Username:      strings.TrimSpace(req.Username),
		DisplayName:   strings.TrimSpace(req.DisplayName),
		Email:         normEmail,
		EmailVerified: emailVerified,
		PasswordHash:  hash,
		Role:          req.Role,
		Enabled:       req.Enabled,
	}
	if err := h.store.CreateUser(ctx, user); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "创建用户失败（用户名可能已存在）: " + err.Error()})
		return
	}
	actor := middleware.CurrentUser(c)
	h.store.RecordAudit(ctx, actor.ID, actor.Username, "user.create", "user", user.Username, middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"role": user.Role, "email": user.Email})
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (h *AdminHandler) UpdateUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的用户 ID"})
		return
	}
	var req struct {
		DisplayName string  `json:"display_name"`
		Email       *string `json:"email"`
		Role        string  `json:"role"`
		Enabled     bool    `json:"enabled"`
		NewPassword string  `json:"new_password"`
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
	if req.Email != nil {
		rawEmail := strings.TrimSpace(*req.Email)
		if rawEmail == "" {
			target.Email = ""
			target.EmailVerified = false
		} else {
			normEmail, eErr := mail.NormalizeAndValidateEmail(rawEmail)
			if eErr != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": eErr.Error()})
				return
			}
			if existing, gErr := h.store.GetUserByEmail(ctx, normEmail); gErr == nil && existing != nil && existing.ID != target.ID {
				c.JSON(http.StatusConflict, gin.H{"error": "该邮箱已被其他账号绑定"})
				return
			} else if gErr != nil && !errors.Is(gErr, store.ErrNotFound) {
				c.JSON(http.StatusInternalServerError, gin.H{"error": gErr.Error()})
				return
			}
			if normEmail != target.Email {
				target.Email = normEmail
				target.EmailVerified = true
			}
		}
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
	h.store.RecordAudit(ctx, actor.ID, actor.Username, "user.update", "user", target.Username, middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"role": target.Role, "enabled": target.Enabled, "email": target.Email})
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
