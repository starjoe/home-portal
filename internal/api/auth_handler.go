package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

type AuthHandler struct {
	store  *store.Store
	cipher *appcrypto.Cipher
	cfg    *config.Config
}

func NewAuthHandler(st *store.Store, cipher *appcrypto.Cipher, cfg *config.Config) *AuthHandler {
	return &AuthHandler{store: st, cipher: cipher, cfg: cfg}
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

	user := middleware.CurrentUser(c)
	sess := middleware.CurrentSession(c)
	isLAN := true
	if settings != nil && settings.AdminAllowCIDRs != "" {
		isLAN = middleware.IsIPInCIDRCSV(middleware.RealClientIP(c), settings.AdminAllowCIDRs)
	}

	c.JSON(http.StatusOK, gin.H{
		"initialized":   cnt > 0,
		"authenticated": user != nil && sess != nil && !sess.Pending2FA,
		"pending_2fa":   sess != nil && sess.Pending2FA,
		"user":          user,
		"site_title":    siteTitle,
		"is_lan":        isLAN,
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

	hash, err := appcrypto.HashPassword(req.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	admin := &models.User{
		Username:     strings.TrimSpace(req.Username),
		DisplayName:  strings.TrimSpace(req.DisplayName),
		PasswordHash: hash,
		Role:         models.RoleAdmin,
		Enabled:      true,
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
	user, err := h.store.GetUserByUsername(ctx, strings.TrimSpace(req.Username))
	if err != nil {
		h.store.RecordAudit(ctx, 0, req.Username, "auth.login", "user", req.Username, ip, models.AuditFailed, map[string]string{"reason": "user_not_found"})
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
