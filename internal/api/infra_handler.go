package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/acme"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/orchestrator"
	"homelab-portal/internal/router"
	"homelab-portal/internal/store"
)

type InfraHandler struct {
	store         *store.Store
	cipher        *appcrypto.Cipher
	acmeMgr       *acme.Manager
	nginxMgr      *nginx.Manager
	routerFactory router.Factory
	orch          *orchestrator.Orchestrator
}

func NewInfraHandler(
	st *store.Store,
	cipher *appcrypto.Cipher,
	acmeMgr *acme.Manager,
	nginxMgr *nginx.Manager,
	rf router.Factory,
	orch *orchestrator.Orchestrator,
) *InfraHandler {
	return &InfraHandler{
		store:         st,
		cipher:        cipher,
		acmeMgr:       acmeMgr,
		nginxMgr:      nginxMgr,
		routerFactory: rf,
		orch:          orch,
	}
}

func (h *InfraHandler) ListDNSProviders(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"providers": acme.SupportedDNSProviders()})
}

func (h *InfraHandler) ListDNSCredentials(c *gin.Context) {
	list, err := h.store.ListDNSCredentials(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"credentials": list})
}

func (h *InfraHandler) CreateDNSCredential(c *gin.Context) {
	var req struct {
		Name     string            `json:"name" binding:"required"`
		Provider string            `json:"provider" binding:"required"`
		Config   map[string]string `json:"config" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}
	rawJSON, _ := json.Marshal(req.Config)
	enc, err := h.cipher.Encrypt(string(rawJSON))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "加密 DNS 凭证失败"})
		return
	}

	masked := make(map[string]string, len(req.Config))
	for k, v := range req.Config {
		if acme.IsSecretField(req.Provider, k) {
			masked[k] = appcrypto.MaskSecret(v)
		} else {
			masked[k] = v
		}
	}

	cred := &models.DNSCredential{
		Name:         strings.TrimSpace(req.Name),
		Provider:     strings.TrimSpace(req.Provider),
		ConfigEnc:    enc,
		ConfigMasked: masked,
	}
	if err := h.store.CreateDNSCredential(c.Request.Context(), cred); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if settings, sErr := h.store.GetSettings(c.Request.Context()); sErr == nil {
		needDefault := settings.DefaultDNSCredentialID <= 0
		if !needDefault {
			if _, gErr := h.store.GetDNSCredential(c.Request.Context(), settings.DefaultDNSCredentialID); errors.Is(gErr, store.ErrNotFound) {
				needDefault = true
			}
		}
		if needDefault {
			settings.DefaultDNSCredentialID = cred.ID
			_ = h.store.SaveSettings(c.Request.Context(), settings)
		}
	}
	u := middleware.CurrentUser(c)
	h.store.RecordAudit(c.Request.Context(), u.ID, u.Username, "dns_credential.create", "dns_credential", strconv.FormatInt(cred.ID, 10), middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"name": cred.Name, "provider": cred.Provider})
	c.JSON(http.StatusOK, gin.H{"credential": cred})
}

func (h *InfraHandler) TestDNSCredentialDraft(c *gin.Context) {
	var req struct {
		Provider string            `json:"provider" binding:"required"`
		Config   map[string]string `json:"config" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}
	res, err := h.acmeMgr.TestDNSCredential(c.Request.Context(), req.Provider, req.Config)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *InfraHandler) TestDNSCredential(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的凭证 ID"})
		return
	}
	cred, err := h.store.GetDNSCredential(c.Request.Context(), id)
	if err != nil {
		writeStoreErr(c, err)
		return
	}
	plainJSON, err := h.cipher.Decrypt(cred.ConfigEnc)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "解密凭证失败"})
		return
	}
	var envMap map[string]string
	if err := json.Unmarshal([]byte(plainJSON), &envMap); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "解析凭证失败"})
		return
	}
	res, err := h.acmeMgr.TestDNSCredential(c.Request.Context(), cred.Provider, envMap)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *InfraHandler) DeleteDNSCredential(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的凭证 ID"})
		return
	}
	if err := h.store.DeleteDNSCredential(c.Request.Context(), id); err != nil {
		writeStoreErr(c, err)
		return
	}
	if settings, sErr := h.store.GetSettings(c.Request.Context()); sErr == nil && settings.DefaultDNSCredentialID == id {
		var nextID int64
		if creds, lErr := h.store.ListDNSCredentials(c.Request.Context()); lErr == nil && len(creds) > 0 {
			nextID = creds[0].ID
		}
		settings.DefaultDNSCredentialID = nextID
		_ = h.store.SaveSettings(c.Request.Context(), settings)
	}
	u := middleware.CurrentUser(c)
	h.store.RecordAudit(c.Request.Context(), u.ID, u.Username, "dns_credential.delete", "dns_credential", strconv.FormatInt(id, 10), middleware.RealClientIP(c), models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *InfraHandler) ListCertificates(c *gin.Context) {
	list, err := h.store.ListCertificates(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"certificates": list})
}

func (h *InfraHandler) IssueCertificate(c *gin.Context) {
	var req struct {
		Name            string   `json:"name"`
		Domains         []string `json:"domains" binding:"required"`
		DNSCredentialID int64    `json:"dns_credential_id" binding:"required"`
		Email           string   `json:"email"`
		CAProvider      string   `json:"ca_provider"`
		AutoRenew       bool     `json:"auto_renew"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}
	ctx := c.Request.Context()
	email := strings.TrimSpace(req.Email)
	ca := strings.TrimSpace(req.CAProvider)
	if email == "" || ca == "" {
		if settings, sErr := h.store.GetSettings(ctx); sErr == nil {
			if email == "" {
				email = settings.ACMEEmail
			}
			if ca == "" {
				ca = settings.ACMECA
			}
		}
	}

	cert, err := h.acmeMgr.ObtainCertificate(ctx, acme.IssueRequest{
		Name:            req.Name,
		Domains:         req.Domains,
		DNSCredentialID: req.DNSCredentialID,
		Email:           email,
		CAProvider:      ca,
		AutoRenew:       req.AutoRenew,
	})
	u := middleware.CurrentUser(c)
	if err != nil {
		h.store.RecordAudit(ctx, u.ID, u.Username, "cert.issue", "certificate", strings.Join(req.Domains, ","), middleware.RealClientIP(c), models.AuditFailed, map[string]any{"error": err.Error()})
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error(), "certificate": cert})
		return
	}
	h.store.RecordAudit(ctx, u.ID, u.Username, "cert.issue", "certificate", strconv.FormatInt(cert.ID, 10), middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"domains": cert.Domains})
	c.JSON(http.StatusOK, gin.H{"certificate": cert})
}

func (h *InfraHandler) RenewCertificate(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的证书 ID"})
		return
	}
	ctx := c.Request.Context()
	cert, err := h.acmeMgr.RenewCertificate(ctx, id, "")
	u := middleware.CurrentUser(c)
	if err != nil {
		h.store.RecordAudit(ctx, u.ID, u.Username, "cert.renew", "certificate", strconv.FormatInt(id, 10), middleware.RealClientIP(c), models.AuditFailed, map[string]any{"error": err.Error()})
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error(), "certificate": cert})
		return
	}
	_, _ = h.nginxMgr.Reload(ctx)
	h.store.RecordAudit(ctx, u.ID, u.Username, "cert.renew", "certificate", strconv.FormatInt(id, 10), middleware.RealClientIP(c), models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{"certificate": cert})
}

func (h *InfraHandler) DeleteCertificate(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的证书 ID"})
		return
	}
	if err := h.store.DeleteCertificate(c.Request.Context(), id); err != nil {
		writeStoreErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *InfraHandler) ListRouters(c *gin.Context) {
	list, err := h.store.ListRouterConfigs(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"routers": list})
}

func (h *InfraHandler) SaveRouter(c *gin.Context) {
	var req struct {
		ID                 int64  `json:"id"`
		Name               string `json:"name" binding:"required"`
		Type               string `json:"type"`
		Endpoint           string `json:"endpoint" binding:"required"`
		APIKey             string `json:"api_key"`
		APISecret          string `json:"api_secret"`
		WANInterface       string `json:"wan_interface"`
		InsecureSkipVerify bool   `json:"insecure_skip_verify"`
		Enabled            bool   `json:"enabled"`
		IsDefault          bool   `json:"is_default"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	ctx := c.Request.Context()
	if req.Type == "" {
		req.Type = models.RouterTypeOPNsense
	}
	if req.WANInterface == "" {
		req.WANInterface = "wan"
	}

	var authEnc, authMasked string
	if req.ID > 0 {
		existing, err := h.store.GetRouterConfig(ctx, req.ID)
		if err != nil {
			writeStoreErr(c, err)
			return
		}
		authEnc = existing.AuthEnc
		authMasked = existing.AuthMasked
	}
	if req.APIKey != "" || req.APISecret != "" {
		b, _ := json.Marshal(router.OPNsenseCredentials{
			APIKey:    strings.TrimSpace(req.APIKey),
			APISecret: strings.TrimSpace(req.APISecret),
		})
		enc, err := h.cipher.Encrypt(string(b))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "加密路由器凭证失败"})
			return
		}
		authEnc = enc
		authMasked = appcrypto.MaskSecret(req.APIKey)
	}
	if authEnc == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写 API Key 和 API Secret"})
		return
	}

	cfg := &models.RouterConfig{
		ID:                 req.ID,
		Name:               strings.TrimSpace(req.Name),
		Type:               req.Type,
		Endpoint:           strings.TrimRight(strings.TrimSpace(req.Endpoint), "/"),
		AuthEnc:            authEnc,
		AuthMasked:         authMasked,
		WANInterface:       strings.TrimSpace(req.WANInterface),
		InsecureSkipVerify: req.InsecureSkipVerify,
		Enabled:            req.Enabled,
		IsDefault:          req.IsDefault,
	}

	if cfg.ID > 0 {
		if err := h.store.UpdateRouterConfig(ctx, cfg); err != nil {
			writeStoreErr(c, err)
			return
		}
	} else {
		if err := h.store.CreateRouterConfig(ctx, cfg); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	u := middleware.CurrentUser(c)
	h.store.RecordAudit(ctx, u.ID, u.Username, "router.save", "router", strconv.FormatInt(cfg.ID, 10), middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"name": cfg.Name, "endpoint": cfg.Endpoint})
	c.JSON(http.StatusOK, gin.H{"router": cfg})
}

func (h *InfraHandler) DeleteRouter(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的路由器 ID"})
		return
	}
	if err := h.store.DeleteRouterConfig(c.Request.Context(), id); err != nil {
		writeStoreErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *InfraHandler) TestRouterConnection(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的路由器 ID"})
		return
	}
	cfg, err := h.store.GetRouterConfig(c.Request.Context(), id)
	if err != nil {
		writeStoreErr(c, err)
		return
	}
	provider, err := h.routerFactory.Build(cfg)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := provider.TestConnection(c.Request.Context()); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "message": "连接与 API 权限校验通过"})
}

func (h *InfraHandler) ListManagedRules(c *gin.Context) {
	routerID, _ := strconv.ParseInt(c.Query("router_id"), 10, 64)
	rules, err := h.store.ListManagedRules(c.Request.Context(), routerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"rules": rules})
}

// ListRouterPortForwards 实时获取路由器上的全部端口转发（含非本程序创建的外部只读规则）
func (h *InfraHandler) ListRouterPortForwards(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的路由器 ID"})
		return
	}
	cfg, err := h.store.GetRouterConfig(c.Request.Context(), id)
	if err != nil {
		writeStoreErr(c, err)
		return
	}
	provider, err := h.routerFactory.Build(cfg)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rules, err := provider.ListAllPortForwards(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	var managedCount, externalCount int
	for _, r := range rules {
		if r.Managed {
			managedCount++
		} else {
			externalCount++
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"router_id":      cfg.ID,
		"router_name":    cfg.Name,
		"rules":          rules,
		"managed_count":  managedCount,
		"external_count": externalCount,
	})
}

// DeleteRouterPortForward 仅允许删除本系统创建的托管端口转发，严禁删除外部手工规则
func (h *InfraHandler) DeleteRouterPortForward(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	uuid := strings.TrimSpace(c.Param("uuid"))
	if err != nil || id <= 0 || uuid == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数不合法"})
		return
	}
	ctx := c.Request.Context()
	cfg, err := h.store.GetRouterConfig(ctx, id)
	if err != nil {
		writeStoreErr(c, err)
		return
	}
	provider, err := h.routerFactory.Build(cfg)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ref := router.ManagedRuleRef{DNATRuleID: uuid}
	var matchedLocal *models.ManagedRule
	if localRules, lErr := h.store.ListManagedRules(ctx, id); lErr == nil {
		for i := range localRules {
			if localRules[i].DNATRuleID == uuid {
				matchedLocal = &localRules[i]
				ref.FilterRuleID = localRules[i].FilterRuleID
				break
			}
		}
	}

	if err := provider.DeletePortForward(ctx, ref); err != nil {
		if errors.Is(err, router.ErrUnmanagedRule) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	if err := provider.ApplyChanges(ctx); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "规则已删除但应用防火墙变更失败: " + err.Error()})
		return
	}
	if matchedLocal != nil {
		_ = h.store.DeleteManagedRule(ctx, matchedLocal.ID)
	}
	u := middleware.CurrentUser(c)
	h.store.RecordAudit(ctx, u.ID, u.Username, "router.delete_port_forward", "router", uuid, middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"router_id": id})
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *InfraHandler) DetectDrift(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的路由器 ID"})
		return
	}
	report, err := h.orch.DetectDrift(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, report)
}

func (h *InfraHandler) ReconcileDrift(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的路由器 ID"})
		return
	}
	report, err := h.orch.ReconcileDrift(c.Request.Context(), actorFromCtx(c), id)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "report": report})
		return
	}
	c.JSON(http.StatusOK, report)
}

func (h *InfraHandler) NginxConfigs(c *gin.Context) {
	files, err := h.nginxMgr.ListConfigs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"dry_run": h.nginxMgr.DryRun(),
		"files":   files,
	})
}

func (h *InfraHandler) NginxTest(c *gin.Context) {
	out, err := h.nginxMgr.TestConfig(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"ok": false, "output": out, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "output": out})
}

func (h *InfraHandler) NginxReload(c *gin.Context) {
	out, err := h.nginxMgr.Reload(c.Request.Context())
	u := middleware.CurrentUser(c)
	if err != nil {
		h.store.RecordAudit(c.Request.Context(), u.ID, u.Username, "nginx.reload", "nginx", "main", middleware.RealClientIP(c), models.AuditFailed, map[string]any{"output": out, "error": err.Error()})
		c.JSON(http.StatusUnprocessableEntity, gin.H{"ok": false, "output": out, "error": err.Error()})
		return
	}
	h.store.RecordAudit(c.Request.Context(), u.ID, u.Username, "nginx.reload", "nginx", "main", middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"output": out})
	c.JSON(http.StatusOK, gin.H{"ok": true, "output": out})
}

func (h *InfraHandler) SaveNginxConfig(c *gin.Context) {
	var req struct {
		Layer   string `json:"layer" binding:"required"`
		Name    string `json:"name" binding:"required"`
		Content string `json:"content" binding:"required"`
		Create  bool   `json:"create"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}
	ctx := c.Request.Context()
	file, err := h.nginxMgr.SaveRawConfig(ctx, req.Layer, req.Name, req.Content, req.Create)
	u := middleware.CurrentUser(c)
	if err != nil {
		var rawErr *nginx.RawConfigError
		output := ""
		if errors.As(err, &rawErr) {
			output = rawErr.Output
		}
		h.store.RecordAudit(ctx, u.ID, u.Username, "nginx.config_save", "nginx", req.Layer+"/"+req.Name, middleware.RealClientIP(c), models.AuditFailed, map[string]any{
			"create": req.Create,
			"error":  err.Error(),
			"output": output,
		})
		c.JSON(http.StatusUnprocessableEntity, gin.H{"ok": false, "error": err.Error(), "output": output})
		return
	}
	h.store.RecordAudit(ctx, u.ID, u.Username, "nginx.config_save", "nginx", file.Layer+"/"+file.Name, middleware.RealClientIP(c), models.AuditSuccess, map[string]any{
		"create": req.Create,
		"path":   file.Path,
	})
	c.JSON(http.StatusOK, gin.H{"ok": true, "file": file})
}

func (h *InfraHandler) DeleteNginxConfig(c *gin.Context) {
	layer := c.Query("layer")
	name := c.Query("name")
	if strings.TrimSpace(layer) == "" || strings.TrimSpace(name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供 layer 与 name 参数"})
		return
	}
	ctx := c.Request.Context()
	u := middleware.CurrentUser(c)
	if err := h.nginxMgr.DeleteRawConfig(ctx, layer, name); err != nil {
		var rawErr *nginx.RawConfigError
		output := ""
		if errors.As(err, &rawErr) {
			output = rawErr.Output
		}
		h.store.RecordAudit(ctx, u.ID, u.Username, "nginx.config_delete", "nginx", layer+"/"+name, middleware.RealClientIP(c), models.AuditFailed, map[string]any{
			"error":  err.Error(),
			"output": output,
		})
		if errors.Is(err, os.ErrNotExist) {
			c.JSON(http.StatusNotFound, gin.H{"ok": false, "error": "配置文件不存在"})
			return
		}
		c.JSON(http.StatusUnprocessableEntity, gin.H{"ok": false, "error": err.Error(), "output": output})
		return
	}
	h.store.RecordAudit(ctx, u.ID, u.Username, "nginx.config_delete", "nginx", layer+"/"+name, middleware.RealClientIP(c), models.AuditSuccess, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
