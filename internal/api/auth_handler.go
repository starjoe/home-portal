package api

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/autoban"
	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/mail"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,32}$`)

type AuthHandler struct {
	store   *store.Store
	cipher  *appcrypto.Cipher
	cfg     *config.Config
	mailer  mail.Sender
	autoBan *autoban.Manager
}

func NewAuthHandler(st *store.Store, cipher *appcrypto.Cipher, cfg *config.Config, mailer mail.Sender) *AuthHandler {
	if mailer == nil {
		mailer = mail.NewSMTPSender()
	}
	return &AuthHandler{store: st, cipher: cipher, cfg: cfg, mailer: mailer}
}

func (h *AuthHandler) SetAutoBan(mgr *autoban.Manager) {
	h.autoBan = mgr
}

func (h *AuthHandler) Status(c *gin.Context) {
	ctx := c.Request.Context()
	cnt, err := h.store.CountUsers(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	settings, _ := h.store.GetSettings(ctx)
	siteTitle := "家庭网络门户"
	if settings != nil && settings.SiteTitle != "" {
		siteTitle = settings.SiteTitle
	}
	initialized := cnt > 0
	smtpReady := settings != nil && settings.IsSMTPReady()
	regEnabled := initialized && settings != nil && settings.RegistrationEnabled
	regRequireEmailVerify := settings != nil && settings.RegistrationRequireEmailVerify
	pwdResetEnabled := initialized && settings != nil && settings.PasswordResetEnabled && smtpReady

	user := middleware.CurrentUser(c)
	sess := middleware.CurrentSession(c)
	allowed, isLAN, lanOnly, _, _ := middleware.CheckAdminLANAccess(c, h.store, h.cfg)

	c.JSON(http.StatusOK, gin.H{
		"initialized":                      initialized,
		"authenticated":                    user != nil && sess != nil && !sess.Pending2FA,
		"pending_2fa":                      sess != nil && sess.Pending2FA,
		"user":                             user,
		"site_title":                       siteTitle,
		"is_lan":                           isLAN,
		"admin_lan_only":                   lanOnly,
		"admin_allowed":                    allowed,
		"registration_enabled":             regEnabled,
		"registration_require_email_verify": regRequireEmailVerify,
		"email_verification_enabled":       smtpReady,
		"password_reset_enabled":           pwdResetEnabled,
	})
}

// Setup 首次启动初始化首个管理员账号及基础网络参数
func (h *AuthHandler) Setup(c *gin.Context) {
	ctx := c.Request.Context()
	cnt, err := h.store.CountUsers(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if cnt > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "系统已完成初始化，请直接登录"})
		return
	}

	var req struct {
		Username            string `json:"username" binding:"required"`
		DisplayName         string `json:"display_name"`
		Email               string `json:"email"`
		Password            string `json:"password" binding:"required,min=6"`
		SiteTitle           string `json:"site_title"`
		DDNSDomain          string `json:"ddns_domain"`
		DefaultWANHTTPSPort int    `json:"default_wan_https_port"`
		HostLANIP           string `json:"host_lan_ip"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数格式错误: " + err.Error()})
		return
	}

	var normEmail string
	var emailVerified bool
	if strings.TrimSpace(req.Email) != "" {
		normEmail, err = mail.NormalizeAndValidateEmail(req.Email)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		emailVerified = true
	}

	hash, err := appcrypto.HashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	admin := &models.User{
		Username:      strings.TrimSpace(req.Username),
		DisplayName:   strings.TrimSpace(req.DisplayName),
		Email:         normEmail,
		EmailVerified: emailVerified,
		PasswordHash:  hash,
		Role:          models.RoleAdmin,
		Enabled:       true,
	}
	if err := h.store.CreateUser(ctx, admin); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建管理员失败: " + err.Error()})
		return
	}

	settings, err := h.store.GetSettings(ctx)
	if err == nil {
		if strings.TrimSpace(req.SiteTitle) != "" {
			settings.SiteTitle = strings.TrimSpace(req.SiteTitle)
		}
		settings.DDNSDomain = strings.TrimSpace(req.DDNSDomain)
		if req.DefaultWANHTTPSPort > 0 && req.DefaultWANHTTPSPort <= 65535 {
			settings.DefaultWANHTTPSPort = req.DefaultWANHTTPSPort
		}
		settings.HostLANIP = strings.TrimSpace(req.HostLANIP)
		_ = h.store.SaveSettings(ctx, settings)
	}

	if err := h.issueSessionCookie(c, admin.ID, false, 7*24*time.Hour); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "签发登录会话失败"})
		return
	}
	h.store.RecordAudit(ctx, admin.ID, admin.Username, "system.setup", "user", admin.Username, middleware.RealClientIP(c), models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{"user": admin})
}

// SendRegisterCode 发送注册邮箱 6 位验证码
func (h *AuthHandler) SendRegisterCode(c *gin.Context) {
	ctx := c.Request.Context()
	cnt, err := h.store.CountUsers(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if cnt == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "系统尚未完成初始化"})
		return
	}
	settings, err := h.store.GetSettings(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !settings.RegistrationEnabled {
		c.JSON(http.StatusForbidden, gin.H{"error": "管理员已关闭新用户注册"})
		return
	}
	if !settings.IsSMTPReady() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "系统尚未配置可用的 SMTP 邮件服务"})
		return
	}

	var req struct {
		Email string `json:"email" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的邮箱地址"})
		return
	}
	email, err := mail.NormalizeAndValidateEmail(req.Email)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if existing, err := h.store.GetUserByEmail(ctx, email); err == nil && existing != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "该邮箱已被其他账号使用"})
		return
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ip := middleware.RealClientIP(c)
	now := time.Now().UTC()
	if waitSec, reason, err := h.store.CheckEmailCodeRateLimit(ctx, email, models.VerifyPurposeRegister, ip, now); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	} else if waitSec > 0 {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": reason, "retry_after": waitSec})
		return
	}

	code, err := generate6DigitCode()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成验证码失败"})
		return
	}

	rec := &models.EmailVerificationCode{
		Email:     email,
		Purpose:   models.VerifyPurposeRegister,
		CodeHash:  emailCodeHash(models.VerifyPurposeRegister, email, code),
		ClientIP:  ip,
		ExpiresAt: now.Add(store.EmailCodeTTL),
	}
	if err := h.store.CreateEmailVerificationCode(ctx, rec); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	smtpCfg, err := h.buildSMTPConfig(settings)
	if err != nil {
		_ = h.store.DeleteEmailVerificationCode(ctx, rec.ID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	msg := mail.BuildVerificationEmail(settings.SiteTitle, models.VerifyPurposeRegister, code, int(store.EmailCodeTTL.Minutes()))
	msg.To = email
	if err := h.mailer.Send(ctx, smtpCfg, msg); err != nil {
		_ = h.store.DeleteEmailVerificationCode(ctx, rec.ID)
		h.store.RecordAudit(ctx, 0, email, "auth.register_code", "email", email, ip, models.AuditFailed, map[string]string{"error": err.Error()})
		c.JSON(http.StatusBadGateway, gin.H{"error": "验证码邮件发送失败: " + err.Error()})
		return
	}

	h.store.RecordAudit(ctx, 0, email, "auth.register_code", "email", email, ip, models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{
		"ok":         true,
		"expires_in": int(store.EmailCodeTTL.Seconds()),
		"cooldown":   int(store.EmailCodeCooldown.Seconds()),
	})
}

// Register 自助注册新成员账号（角色恒为 member）
func (h *AuthHandler) Register(c *gin.Context) {
	ctx := c.Request.Context()
	cnt, err := h.store.CountUsers(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if cnt == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "系统尚未完成初始化"})
		return
	}
	settings, err := h.store.GetSettings(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !settings.RegistrationEnabled {
		c.JSON(http.StatusForbidden, gin.H{"error": "管理员已关闭新用户注册"})
		return
	}

	var req struct {
		Username    string `json:"username" binding:"required"`
		DisplayName string `json:"display_name"`
		Email       string `json:"email"`
		Password    string `json:"password" binding:"required,min=6"`
		Code        string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数格式错误: " + err.Error()})
		return
	}

	username := strings.TrimSpace(req.Username)
	if !usernamePattern.MatchString(username) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "用户名需为 3~32 位字母、数字、点、下划线或短横线"})
		return
	}

	var normEmail string
	if settings.RegistrationRequireEmailVerify || strings.TrimSpace(req.Email) != "" {
		normEmail, err = mail.NormalizeAndValidateEmail(req.Email)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	if settings.RegistrationRequireEmailVerify {
		if !settings.IsSMTPReady() {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "系统开启了注册邮箱验证，但尚未配置可用的 SMTP 服务"})
			return
		}
		if strings.TrimSpace(req.Code) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "请输入 6 位邮箱验证码"})
			return
		}
	}

	// 先校验用户名与邮箱唯一性，避免因冲突导致有效验证码被提前消耗
	if existing, err := h.store.GetUserByUsername(ctx, username); err == nil && existing != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "用户名已存在"})
		return
	} else if err != nil && !errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if normEmail != "" {
		if existing, err := h.store.GetUserByEmail(ctx, normEmail); err == nil && existing != nil {
			c.JSON(http.StatusConflict, gin.H{"error": "该邮箱已被其他账号使用"})
			return
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	ip := middleware.RealClientIP(c)
	emailVerified := false
	if settings.RegistrationRequireEmailVerify {
		code := strings.TrimSpace(req.Code)
		if err := h.store.VerifyAndConsumeEmailCode(ctx, normEmail, models.VerifyPurposeRegister, emailCodeHash(models.VerifyPurposeRegister, normEmail, code), time.Now().UTC()); err != nil {
			h.store.RecordAudit(ctx, 0, username, "auth.register", "user", username, ip, models.AuditFailed, map[string]string{"reason": "invalid_email_code", "email": normEmail})
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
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
		Username:      username,
		DisplayName:   strings.TrimSpace(req.DisplayName),
		Email:         normEmail,
		EmailVerified: emailVerified,
		PasswordHash:  hash,
		Role:          models.RoleMember,
		Enabled:       true,
	}
	if err := h.store.CreateUser(ctx, user); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "注册失败，用户名或邮箱可能已被占用"})
		return
	}

	if err := h.issueSessionCookie(c, user.ID, false, 7*24*time.Hour); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建登录会话失败"})
		return
	}

	h.store.RecordAudit(ctx, user.ID, user.Username, "auth.register", "user", user.Username, ip, models.AuditSuccess, map[string]any{
		"email":          user.Email,
		"email_verified": user.EmailVerified,
	})
	c.JSON(http.StatusOK, gin.H{"user": user})
}

// SendPasswordResetCode 发送重置密码邮箱验证码（对不存在邮箱保持相同响应防止枚举）
func (h *AuthHandler) SendPasswordResetCode(c *gin.Context) {
	ctx := c.Request.Context()
	cnt, err := h.store.CountUsers(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if cnt == 0 {
		c.JSON(http.StatusForbidden, gin.H{"error": "系统尚未完成初始化"})
		return
	}
	settings, err := h.store.GetSettings(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !settings.PasswordResetEnabled {
		c.JSON(http.StatusForbidden, gin.H{"error": "管理员未开启邮箱找回密码功能"})
		return
	}
	if !settings.IsSMTPReady() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "系统尚未配置可用的 SMTP 邮件服务"})
		return
	}

	var req struct {
		Email string `json:"email" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的邮箱地址"})
		return
	}
	email, err := mail.NormalizeAndValidateEmail(req.Email)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ip := middleware.RealClientIP(c)
	now := time.Now().UTC()
	if waitSec, reason, err := h.store.CheckEmailCodeRateLimit(ctx, email, models.VerifyPurposeResetPassword, ip, now); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	} else if waitSec > 0 {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": reason, "retry_after": waitSec})
		return
	}

	const genericMsg = "如果该邮箱已绑定可用账号，重置密码验证码已发送至您的邮箱，请注意查收"

	user, err := h.store.GetUserByEmail(ctx, email)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !user.Enabled) {
		reason := "email_not_found"
		var uid int64
		uname := email
		if user != nil && !user.Enabled {
			reason = "user_disabled"
			uid = user.ID
			uname = user.Username
		}
		h.store.RecordAudit(ctx, uid, uname, "auth.password_reset_code", "email", email, ip, models.AuditFailed, map[string]string{"reason": reason})
		c.JSON(http.StatusOK, gin.H{
			"ok":         true,
			"message":    genericMsg,
			"expires_in": int(store.EmailCodeTTL.Seconds()),
			"cooldown":   int(store.EmailCodeCooldown.Seconds()),
		})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	code, err := generate6DigitCode()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成验证码失败"})
		return
	}
	rec := &models.EmailVerificationCode{
		Email:     email,
		Purpose:   models.VerifyPurposeResetPassword,
		CodeHash:  emailCodeHash(models.VerifyPurposeResetPassword, email, code),
		ClientIP:  ip,
		ExpiresAt: now.Add(store.EmailCodeTTL),
	}
	if err := h.store.CreateEmailVerificationCode(ctx, rec); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	smtpCfg, err := h.buildSMTPConfig(settings)
	if err != nil {
		_ = h.store.DeleteEmailVerificationCode(ctx, rec.ID)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	msg := mail.BuildVerificationEmail(settings.SiteTitle, models.VerifyPurposeResetPassword, code, int(store.EmailCodeTTL.Minutes()))
	msg.To = email
	if err := h.mailer.Send(ctx, smtpCfg, msg); err != nil {
		_ = h.store.DeleteEmailVerificationCode(ctx, rec.ID)
		h.store.RecordAudit(ctx, user.ID, user.Username, "auth.password_reset_code", "email", email, ip, models.AuditFailed, map[string]string{"error": err.Error()})
		c.JSON(http.StatusBadGateway, gin.H{"error": "重置密码邮件发送失败: " + err.Error()})
		return
	}

	h.store.RecordAudit(ctx, user.ID, user.Username, "auth.password_reset_code", "email", email, ip, models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{
		"ok":         true,
		"message":    genericMsg,
		"expires_in": int(store.EmailCodeTTL.Seconds()),
		"cooldown":   int(store.EmailCodeCooldown.Seconds()),
	})
}

// ConfirmPasswordReset 校验邮箱验证码并重置登录密码，吊销旧会话
func (h *AuthHandler) ConfirmPasswordReset(c *gin.Context) {
	ctx := c.Request.Context()
	settings, err := h.store.GetSettings(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !settings.PasswordResetEnabled {
		c.JSON(http.StatusForbidden, gin.H{"error": "管理员未开启邮箱找回密码功能"})
		return
	}
	if !settings.IsSMTPReady() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "系统尚未配置可用的 SMTP 邮件服务"})
		return
	}

	var req struct {
		Email       string `json:"email" binding:"required"`
		Code        string `json:"code" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写邮箱、验证码及至少 6 位新密码"})
		return
	}
	email, err := mail.NormalizeAndValidateEmail(req.Email)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ip := middleware.RealClientIP(c)
	user, err := h.store.GetUserByEmail(ctx, email)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !user.Enabled) {
		h.store.RecordAudit(ctx, 0, email, "auth.password_reset", "email", email, ip, models.AuditFailed, map[string]string{"reason": "user_unavailable"})
		c.JSON(http.StatusBadRequest, gin.H{"error": store.ErrInvalidVerificationCode.Error()})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	code := strings.TrimSpace(req.Code)
	if err := h.store.VerifyAndConsumeEmailCode(ctx, email, models.VerifyPurposeResetPassword, emailCodeHash(models.VerifyPurposeResetPassword, email, code), time.Now().UTC()); err != nil {
		h.store.RecordAudit(ctx, user.ID, user.Username, "auth.password_reset", "user", user.Username, ip, models.AuditFailed, map[string]string{"reason": "invalid_code"})
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	newHash, err := appcrypto.HashPassword(req.NewPassword)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.store.UpdateUserPassword(ctx, user.ID, newHash); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	_ = h.store.SetUserEmailVerified(ctx, user.ID, true)
	_ = h.store.DeleteUserSessions(ctx, user.ID)

	h.store.RecordAudit(ctx, user.ID, user.Username, "auth.password_reset", "user", user.Username, ip, models.AuditSuccess, map[string]string{"email": email})
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入用户名和密码"})
		return
	}

	ctx := c.Request.Context()
	ip := middleware.RealClientIP(c)
	ident := strings.TrimSpace(req.Username)
	user, err := h.store.GetUserByUsername(ctx, ident)
	if errors.Is(err, store.ErrNotFound) && strings.Contains(ident, "@") {
		user, err = h.store.GetUserByEmail(ctx, ident)
	}
	if err != nil {
		h.store.RecordAudit(ctx, 0, ident, "auth.login", "user", ident, ip, models.AuditFailed, map[string]string{"reason": "user_not_found"})
		if h.autoBan != nil {
			h.autoBan.RecordAuthFailure(ctx, ip, ident, "user_not_found")
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户名或密码错误"})
		return
	}
	if !user.Enabled {
		h.store.RecordAudit(ctx, user.ID, user.Username, "auth.login", "user", user.Username, ip, models.AuditFailed, map[string]string{"reason": "disabled"})
		c.JSON(http.StatusForbidden, gin.H{"error": "账号已被禁用"})
		return
	}

	ok, err := appcrypto.VerifyPassword(req.Password, user.PasswordHash)
	if err != nil || !ok {
		h.store.RecordAudit(ctx, user.ID, user.Username, "auth.login", "user", user.Username, ip, models.AuditFailed, map[string]string{"reason": "bad_password"})
		if h.autoBan != nil {
			h.autoBan.RecordAuthFailure(ctx, ip, user.Username, "bad_password")
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户名或密码错误"})
		return
	}

	if user.TOTPEnabled {
		if err := h.issueSessionCookie(c, user.ID, true, 10*time.Minute); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "创建临时 2FA 会话失败"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"require_2fa": true})
		return
	}

	if err := h.issueSessionCookie(c, user.ID, false, 7*24*time.Hour); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建登录会话失败"})
		return
	}
	h.store.RecordAudit(ctx, user.ID, user.Username, "auth.login", "user", user.Username, ip, models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{"require_2fa": false, "user": user})
}

func (h *AuthHandler) Verify2FA(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入 6 位动态验证码或恢复码"})
		return
	}

	ctx := c.Request.Context()
	user := middleware.CurrentUser(c)
	sess := middleware.CurrentSession(c)
	ip := middleware.RealClientIP(c)

	secret, err := h.cipher.Decrypt(user.TOTPSecretEnc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "解密 2FA 密钥失败"})
		return
	}

	code := strings.TrimSpace(req.Code)
	valid := appcrypto.ValidateTOTP(secret, code, time.Now().UTC())
	usedRecovery := false

	if !valid {
		var hashes []string
		_ = json.Unmarshal([]byte(user.RecoveryCodesJSON), &hashes)
		targetHash := appcrypto.HashToken(code)
		remaining := make([]string, 0, len(hashes))
		for _, hVal := range hashes {
			if !usedRecovery && hVal == targetHash {
				usedRecovery = true
				valid = true
				continue
			}
			remaining = append(remaining, hVal)
		}
		if usedRecovery {
			b, _ := json.Marshal(remaining)
			_ = h.store.UpdateUserTOTP(ctx, user.ID, user.TOTPSecretEnc, true, string(b))
		}
	}

	if !valid {
		h.store.RecordAudit(ctx, user.ID, user.Username, "auth.verify_2fa", "user", user.Username, ip, models.AuditFailed, nil)
		if h.autoBan != nil {
			h.autoBan.RecordAuthFailure(ctx, ip, user.Username, "bad_2fa_code")
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": "验证码或恢复码无效"})
		return
	}

	if err := h.store.CompleteSession2FA(ctx, sess.TokenHash, time.Now().UTC().Add(7*24*time.Hour)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "完成 2FA 验证失败"})
		return
	}
	h.store.RecordAudit(ctx, user.ID, user.Username, "auth.verify_2fa", "user", user.Username, ip, models.AuditSuccess, map[string]any{"used_recovery": usedRecovery})
	c.JSON(http.StatusOK, gin.H{"user": user, "used_recovery": usedRecovery})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	if sess := middleware.CurrentSession(c); sess != nil {
		_ = h.store.DeleteSession(c.Request.Context(), sess.TokenHash)
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(middleware.SessionCookieName, "", -1, "/", "", h.cfg.CookieSecure, true)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var req struct {
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password" binding:"required,min=6"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "密码至少 6 位"})
		return
	}
	user := middleware.CurrentUser(c)
	ok, err := appcrypto.VerifyPassword(req.OldPassword, user.PasswordHash)
	if err != nil || !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前密码不正确"})
		return
	}
	newHash, err := appcrypto.HashPassword(req.NewPassword)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.store.UpdateUserPassword(c.Request.Context(), user.ID, newHash); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	h.store.RecordAudit(c.Request.Context(), user.ID, user.Username, "auth.password_change", "user", user.Username, middleware.RealClientIP(c), models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Setup2FA 生成临时 TOTP 密钥与 otpauth URI（尚未正式开启，需通过 Confirm2FA 验证首枚动态口令）
func (h *AuthHandler) Setup2FA(c *gin.Context) {
	user := middleware.CurrentUser(c)
	secret, err := appcrypto.GenerateTOTPSecret()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	enc, err := h.cipher.Encrypt(secret)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err := h.store.UpdateUserTOTP(c.Request.Context(), user.ID, enc, user.TOTPEnabled, user.RecoveryCodesJSON); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	otpURL := appcrypto.BuildOTPAuthURL("HomeLab Portal", user.Username, secret)
	c.JSON(http.StatusOK, gin.H{
		"secret":      secret,
		"otpauth_url": otpURL,
	})
}

// Confirm2FA 验证 6 位 TOTP 验证码后正式开启 2FA，并返回明文一次性恢复码（仅此一次展示）
func (h *AuthHandler) Confirm2FA(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入验证码"})
		return
	}
	ctx := c.Request.Context()
	user := middleware.CurrentUser(c)
	if user.TOTPSecretEnc == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请先初始化 2FA 密钥"})
		return
	}
	secret, err := h.cipher.Decrypt(user.TOTPSecretEnc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取 2FA 密钥失败"})
		return
	}
	if !appcrypto.ValidateTOTP(secret, req.Code, time.Now().UTC()) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "动态验证码不匹配，请检查系统时间或重新扫码"})
		return
	}

	plainCodes, hashes, err := appcrypto.GenerateRecoveryCodes(8)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	hashesJSON, _ := json.Marshal(hashes)
	if err := h.store.UpdateUserTOTP(ctx, user.ID, user.TOTPSecretEnc, true, string(hashesJSON)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	h.store.RecordAudit(ctx, user.ID, user.Username, "auth.2fa_enable", "user", user.Username, middleware.RealClientIP(c), models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{
		"totp_enabled":   true,
		"recovery_codes": plainCodes,
	})
}

func (h *AuthHandler) Disable2FA(c *gin.Context) {
	var req struct {
		Password string `json:"password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入登录密码确认关闭 2FA"})
		return
	}
	user := middleware.CurrentUser(c)
	ok, err := appcrypto.VerifyPassword(req.Password, user.PasswordHash)
	if err != nil || !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "密码校验失败"})
		return
	}
	if err := h.store.UpdateUserTOTP(c.Request.Context(), user.ID, "", false, "[]"); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	h.store.RecordAudit(c.Request.Context(), user.ID, user.Username, "auth.2fa_disable", "user", user.Username, middleware.RealClientIP(c), models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{"totp_enabled": false})
}

func (h *AuthHandler) buildSMTPConfig(settings *models.SystemSettings) (mail.SMTPConfig, error) {
	var password string
	if settings.SMTPPasswordEnc != "" {
		var err error
		password, err = h.cipher.Decrypt(settings.SMTPPasswordEnc)
		if err != nil {
			return mail.SMTPConfig{}, fmt.Errorf("解密 SMTP 密码失败: %w", err)
		}
	}
	return mail.SMTPConfig{
		Host:          settings.SMTPHost,
		Port:          settings.SMTPPort,
		Encryption:    settings.SMTPEncryption,
		Username:      settings.SMTPUsername,
		Password:      password,
		FromEmail:     settings.SMTPFromEmail,
		FromName:      settings.SMTPFromName,
		SkipTLSVerify: settings.SMTPSkipTLSVerify,
	}, nil
}

func generate6DigitCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func emailCodeHash(purpose, email, code string) string {
	return appcrypto.HashToken(purpose + ":" + strings.ToLower(strings.TrimSpace(email)) + ":" + strings.TrimSpace(code))
}

func (h *AuthHandler) issueSessionCookie(c *gin.Context, userID int64, pending2FA bool, ttl time.Duration) error {
	rawToken, err := appcrypto.GenerateRandomToken(32)
	if err != nil {
		return err
	}
	sess := &models.Session{
		TokenHash:  appcrypto.HashSessionToken(rawToken),
		UserID:     userID,
		Pending2FA: pending2FA,
		ClientIP:   middleware.RealClientIP(c),
		UserAgent:  c.Request.UserAgent(),
		ExpiresAt:  time.Now().UTC().Add(ttl),
	}
	if err := h.store.CreateSession(c.Request.Context(), sess); err != nil {
		return err
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(middleware.SessionCookieName, rawToken, int(ttl.Seconds()), "/", "", h.cfg.CookieSecure, true)
	return nil
}

func writeStoreErr(c *gin.Context, err error) {
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "资源不存在"})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
}
