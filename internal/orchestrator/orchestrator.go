package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"homelab-portal/internal/acme"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/router"
	"homelab-portal/internal/store"
)

// Actor 记录发起编排操作的用户与来源 IP
type Actor struct {
	UserID   int64
	Username string
	ClientIP string
}

// DriftItem 描述一条路由器配置漂移项
type DriftItem struct {
	Kind         string `json:"kind"` // missing_on_router | modified_on_router | orphan_on_router
	RuleID       int64  `json:"rule_id,omitempty"`
	RemoteUUID   string `json:"remote_uuid,omitempty"`
	RemoteKind   string `json:"remote_kind,omitempty"` // dnat | filter
	WANPort      int    `json:"wan_port"`
	Proto        string `json:"proto"`
	LocalTarget  string `json:"local_target"`
	RemoteTarget string `json:"remote_target"`
	Description  string `json:"description"`
	Reason       string `json:"reason"`
}

// DriftReport 路由器漂移检测报告
type DriftReport struct {
	RouterID   int64       `json:"router_id"`
	RouterName string      `json:"router_name"`
	CheckedAt  time.Time   `json:"checked_at"`
	Items      []DriftItem `json:"items"`
}

// Orchestrator 以“应用/服务”为中心协调 SSL 证书、托管 Nginx 与路由器端口放行，并保证失败逆序回滚
type Orchestrator struct {
	mu            sync.Mutex
	store         *store.Store
	nginxMgr      *nginx.Manager
	acmeMgr       *acme.Manager
	routerFactory router.Factory
}

// New 创建编排引擎实例
func New(st *store.Store, nginxMgr *nginx.Manager, acmeMgr *acme.Manager, rf router.Factory) *Orchestrator {
	return &Orchestrator{
		store:         st,
		nginxMgr:      nginxMgr,
		acmeMgr:       acmeMgr,
		routerFactory: rf,
	}
}

// CreateOrUpdateService 保存服务并执行一键联动编排（含完整失败自动回滚）
func (o *Orchestrator) CreateOrUpdateService(ctx context.Context, actor Actor, req *models.Service, autoIssueCert bool) (*models.Service, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if req == nil {
		return nil, errors.New("服务请求不能为空")
	}
	if strings.TrimSpace(req.Name) == "" {
		return nil, errors.New("服务名称不能为空")
	}

	isUpdate := req.ID > 0
	var oldSvc *models.Service
	if isUpdate {
		existing, err := o.store.GetService(ctx, req.ID)
		if err != nil {
			return nil, err
		}
		oldSvc = existing
	}

	// 非外网暴露模式：仅保留内网卡片；若此前已暴露外网则先清理底层资源
	if !req.ExposeWAN {
		if oldSvc != nil && oldSvc.ExposeWAN {
			o.cleanupExternalResources(ctx, oldSvc, oldSvc.ID)
		}
		req.Status = models.ServiceStatusDisabled
		req.LastError = ""
		if isUpdate {
			if err := o.store.UpdateService(ctx, req); err != nil {
				return nil, err
			}
			o.store.RecordAudit(ctx, actor.UserID, actor.Username, "service.update", "service", fmt.Sprintf("%d", req.ID), actor.ClientIP, models.AuditSuccess, map[string]any{
				"name": req.Name, "expose_wan": false,
			})
		} else {
			if err := o.store.CreateService(ctx, req); err != nil {
				return nil, err
			}
			o.store.RecordAudit(ctx, actor.UserID, actor.Username, "service.create", "service", fmt.Sprintf("%d", req.ID), actor.ClientIP, models.AuditSuccess, map[string]any{
				"name": req.Name, "expose_wan": false,
			})
		}
		return req, nil
	}

	// --- 开启外网联动编排路径 ---
	settings, err := o.store.GetSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取系统设置失败: %w", err)
	}

	// 若未显式选择路由器，自动绑定默认启用路由器
	if req.RouterID <= 0 {
		if defRouter, rErr := o.store.GetDefaultEnabledRouter(ctx); rErr == nil {
			req.RouterID = defRouter.ID
		}
	}

	if req.Protocol == "" {
		req.Protocol = models.ProtocolL7
	}
	if req.Protocol == models.ProtocolL7 {
		if req.WANPort <= 0 {
			req.WANPort = settings.DefaultWANHTTPSPort
		}
		if req.WANPort <= 0 || req.WANPort > 65535 {
			return nil, fmt.Errorf("L7 外网入口端口 (%d) 必须在 1-65535 之间", req.WANPort)
		}
		if req.ListenPort <= 0 {
			req.ListenPort = o.ResolveL7ListenPort(ctx, req)
		}
		if req.ListenPort <= 0 || req.ListenPort > 65535 {
			return nil, fmt.Errorf("L7 本机监听端口 (%d) 必须在 1-65535 之间", req.ListenPort)
		}
		if strings.TrimSpace(req.Domain) == "" && settings.DDNSDomain != "" {
			return nil, errors.New("开启 L7 外网访问必须填写反代域名")
		}
	} else {
		if req.WANPort <= 0 || req.WANPort > 65535 {
			return nil, errors.New("开启 L4 外网访问必须填写 1-65535 之间的外网端口")
		}
		if req.ListenPort <= 0 {
			req.ListenPort = req.WANPort
		}
		if req.ListenPort <= 0 || req.ListenPort > 65535 {
			return nil, fmt.Errorf("L4 本机监听端口 (%d) 必须在 1-65535 之间", req.ListenPort)
		}
		if req.L4Proto == "" {
			req.L4Proto = models.L4ProtoTCP
		}
	}
	if err := normalizeAndValidateExtraPorts(req); err != nil {
		return nil, err
	}
	if err := normalizeAndValidatePathRoutes(req); err != nil {
		return nil, err
	}

	// 步骤 1：校验或自动匹配/申请 SSL 证书（仅 L7 且 ForceHTTPS）
	var cert *models.Certificate
	if req.Protocol == models.ProtocolL7 && req.ForceHTTPS {
		cert, err = o.resolveOrIssueCertificate(ctx, req, settings, autoIssueCert)
		if err != nil {
			o.recordOrchestrationFailure(ctx, actor, req, isUpdate, err)
			return req, err
		}
		req.CertID = cert.ID
	}

	// 先持久化服务基础记录，确保拥有稳定的 Service ID 用于 Nginx 配置文件名 app_<id>.conf
	req.Status = models.ServiceStatusDraft
	req.LastError = ""
	if isUpdate {
		if err := o.store.UpdateService(ctx, req); err != nil {
			return nil, err
		}
	} else {
		if err := o.store.CreateService(ctx, req); err != nil {
			return nil, err
		}
	}

	// 步骤 2：生成 Nginx 配置、预检并重载（获取回滚函数）
	rollbackNginx, err := o.nginxMgr.ApplyService(ctx, req, cert)
	if err != nil {
		o.recordOrchestrationFailure(ctx, actor, req, true, err)
		return req, err
	}

	// 步骤 3：路由器端口放行（支持单应用多端口、L4 路由器直通上游、端口引用计数与失败逆序回滚）
	directL4Required := hasDirectL4Endpoints(req)
	if req.RouterID > 0 {
		routerCfg, rErr := o.store.GetRouterConfig(ctx, req.RouterID)
		if rErr != nil && !errors.Is(rErr, store.ErrNotFound) {
			_ = rollbackNginx()
			o.recordOrchestrationFailure(ctx, actor, req, true, rErr)
			return req, rErr
		}
		if directL4Required && (routerCfg == nil || !routerCfg.Enabled) {
			_ = rollbackNginx()
			err := errors.New("启用 L4 路由器直通上游模式需要绑定一台已启用的路由器")
			o.recordOrchestrationFailure(ctx, actor, req, true, err)
			return req, err
		}
		if routerCfg != nil && routerCfg.Enabled {
			if err := o.ensureRouterPortForwards(ctx, routerCfg, settings, req); err != nil {
				// 逆序回滚 Nginx 配置并标记服务错误状态
				if rbErr := rollbackNginx(); rbErr != nil {
					err = fmt.Errorf("%w (同时 Nginx 回滚告警: %v)", err, rbErr)
				}
				o.recordOrchestrationFailure(ctx, actor, req, true, err)
				return req, err
			}
		}
	} else if directL4Required {
		_ = rollbackNginx()
		err := errors.New("启用 L4 路由器直通上游模式需要绑定一台已启用的路由器")
		o.recordOrchestrationFailure(ctx, actor, req, true, err)
		return req, err
	}

	// 步骤 4：若切换了路由器或移除/变更了部分对外端口，释放已不再被任何服务引用的旧端口规则
	if oldSvc != nil && oldSvc.ExposeWAN {
		oldEndpoints := oldSvc.ExposedPortEndpoints()
		if oldSvc.RouterID != req.RouterID {
			_ = o.cleanupRouterPortsIfUnused(ctx, oldSvc.RouterID, oldEndpoints, req.ID)
		} else {
			newSet := make(map[string]struct{}, len(req.ExtraPorts)+1)
			for _, ep := range req.ExposedPortEndpoints() {
				newSet[fmt.Sprintf("%s:%d", ep.Proto, ep.WANPort)] = struct{}{}
			}
			var removed []models.PortEndpoint
			for _, oldEp := range oldEndpoints {
				if _, ok := newSet[fmt.Sprintf("%s:%d", oldEp.Proto, oldEp.WANPort)]; !ok {
					removed = append(removed, oldEp)
				}
			}
			if len(removed) > 0 {
				_ = o.cleanupRouterPortsIfUnused(ctx, oldSvc.RouterID, removed, req.ID)
			}
		}
	}

	// 步骤 5：标记服务运行中并写审计日志
	req.Status = models.ServiceStatusRunning
	req.LastError = ""
	if err := o.store.UpdateService(ctx, req); err != nil {
		return req, err
	}

	action := "service.publish"
	if isUpdate {
		action = "service.update_publish"
	}
	o.store.RecordAudit(ctx, actor.UserID, actor.Username, action, "service", fmt.Sprintf("%d", req.ID), actor.ClientIP, models.AuditSuccess, map[string]any{
		"name": req.Name, "protocol": req.Protocol, "domain": req.Domain, "wan_port": req.WANPort, "listen_port": req.ListenPort, "cert_id": req.CertID, "l4_direct_forward": req.L4DirectForward,
	})
	return req, nil
}

// DisableExternal 关闭服务的外网访问（保留内网引导页卡片）
func (o *Orchestrator) DisableExternal(ctx context.Context, actor Actor, serviceID int64) (*models.Service, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	svc, err := o.store.GetService(ctx, serviceID)
	if err != nil {
		return nil, err
	}

	var warnErr error
	if svc.ExposeWAN {
		if err := o.cleanupRouterPortsIfUnused(ctx, svc.RouterID, svc.ExposedPortEndpoints(), svc.ID); err != nil {
			warnErr = err
		}
		if err := o.nginxMgr.RemoveService(ctx, svc.ID); err != nil {
			if warnErr != nil {
				warnErr = fmt.Errorf("%v; 移除 Nginx 配置失败: %w", warnErr, err)
			} else {
				warnErr = fmt.Errorf("移除 Nginx 配置失败: %w", err)
			}
		}
	}

	svc.ExposeWAN = false
	svc.Status = models.ServiceStatusDisabled
	if warnErr != nil {
		svc.LastError = warnErr.Error()
	} else {
		svc.LastError = ""
	}
	if err := o.store.UpdateService(ctx, svc); err != nil {
		return nil, err
	}

	auditStatus := models.AuditSuccess
	if warnErr != nil {
		auditStatus = models.AuditFailed
	}
	o.store.RecordAudit(ctx, actor.UserID, actor.Username, "service.disable_wan", "service", fmt.Sprintf("%d", svc.ID), actor.ClientIP, auditStatus, map[string]any{
		"name": svc.Name, "warning": svc.LastError,
	})
	return svc, warnErr
}

// DeleteService 删除服务并清理不再被引用的路由器规则及 Nginx 配置
func (o *Orchestrator) DeleteService(ctx context.Context, actor Actor, serviceID int64) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	svc, err := o.store.GetService(ctx, serviceID)
	if err != nil {
		return err
	}
	if svc.ExposeWAN {
		o.cleanupExternalResources(ctx, svc, svc.ID)
	} else {
		_ = o.nginxMgr.RemoveService(ctx, svc.ID)
	}
	if err := o.store.DeleteService(ctx, serviceID); err != nil {
		return err
	}
	o.store.RecordAudit(ctx, actor.UserID, actor.Username, "service.delete", "service", fmt.Sprintf("%d", serviceID), actor.ClientIP, models.AuditSuccess, map[string]any{
		"name": svc.Name,
	})
	return nil
}

// DetectDrift 对指定路由器执行配置漂移扫描（只读比对带有 HomePortal 标识的规则）
func (o *Orchestrator) DetectDrift(ctx context.Context, routerID int64) (*DriftReport, error) {
	cfg, err := o.store.GetRouterConfig(ctx, routerID)
	if err != nil {
		return nil, err
	}
	provider, err := o.routerFactory.Build(cfg)
	if err != nil {
		return nil, err
	}
	remoteRules, err := provider.ListManagedRules(ctx)
	if err != nil {
		return nil, err
	}
	localRules, err := o.store.ListManagedRules(ctx, routerID)
	if err != nil {
		return nil, err
	}

	remoteByUUID := make(map[string]router.RemoteRule, len(remoteRules))
	for _, rr := range remoteRules {
		remoteByUUID[rr.UUID] = rr
	}

	report := &DriftReport{
		RouterID:   cfg.ID,
		RouterName: cfg.Name,
		CheckedAt:  time.Now().UTC(),
		Items:      []DriftItem{},
	}

	trackedUUIDs := make(map[string]struct{})
	now := time.Now().UTC()

	for i := range localRules {
		lr := localRules[i]
		localTarget := fmt.Sprintf("%s:%d", lr.TargetIP, lr.TargetPort)

		if lr.DNATRuleID != "" {
			trackedUUIDs[lr.DNATRuleID] = struct{}{}
		}
		if lr.FilterRuleID != "" {
			trackedUUIDs[lr.FilterRuleID] = struct{}{}
		}

		dnat, hasDNAT := remoteByUUID[lr.DNATRuleID]
		_, hasFilter := remoteByUUID[lr.FilterRuleID]

		if !hasDNAT || (lr.FilterRuleID != "" && !hasFilter) {
			report.Items = append(report.Items, DriftItem{
				Kind:        "missing_on_router",
				RuleID:      lr.ID,
				WANPort:     lr.WANPort,
				Proto:       lr.Proto,
				LocalTarget: localTarget,
				Description: lr.Description,
				Reason:      "路由器侧对应的 DNAT 或放行规则已被手动删除",
			})
			lr.SyncStatus = models.RuleSyncDrift
			lr.LastCheckedAt = &now
			lr.LastError = "路由器侧规则缺失"
			_ = o.store.UpsertManagedRule(ctx, &lr)
			continue
		}

		remoteTarget := fmt.Sprintf("%s:%d", dnat.TargetIP, dnat.TargetPort)
		if !dnat.Enabled || dnat.WANPort != lr.WANPort || dnat.TargetIP != lr.TargetIP || dnat.TargetPort != lr.TargetPort {
			report.Items = append(report.Items, DriftItem{
				Kind:         "modified_on_router",
				RuleID:       lr.ID,
				RemoteUUID:   dnat.UUID,
				RemoteKind:   "dnat",
				WANPort:      lr.WANPort,
				Proto:        lr.Proto,
				LocalTarget:  localTarget,
				RemoteTarget: remoteTarget,
				Description:  lr.Description,
				Reason:       "路由器侧规则目标或启用状态被手工修改",
			})
			lr.SyncStatus = models.RuleSyncDrift
			lr.LastCheckedAt = &now
			lr.LastError = "路由器侧规则与本地配置不一致"
			_ = o.store.UpsertManagedRule(ctx, &lr)
			continue
		}

		lr.SyncStatus = models.RuleSyncSynced
		lr.LastCheckedAt = &now
		lr.LastError = ""
		_ = o.store.UpsertManagedRule(ctx, &lr)
	}

	// 检查远端仍残留的带有 HomePortal 前缀但本地已无记录的孤立规则
	for _, rr := range remoteRules {
		if _, known := trackedUUIDs[rr.UUID]; !known {
			report.Items = append(report.Items, DriftItem{
				Kind:         "orphan_on_router",
				RemoteUUID:   rr.UUID,
				RemoteKind:   rr.Kind,
				WANPort:      rr.WANPort,
				Proto:        rr.Proto,
				RemoteTarget: fmt.Sprintf("%s:%d", rr.TargetIP, rr.TargetPort),
				Description:  rr.Description,
				Reason:       "路由器存在孤立的 HomePortal 托管规则（本地无关联服务）",
			})
		}
	}

	cfg.LastSyncAt = &now
	_ = o.store.UpdateRouterConfig(ctx, cfg)
	return report, nil
}

// ReconcileDrift 一键修复所有检测到的路由器配置漂移并 Apply
func (o *Orchestrator) ReconcileDrift(ctx context.Context, actor Actor, routerID int64) (*DriftReport, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	report, err := o.DetectDrift(ctx, routerID)
	if err != nil {
		return nil, err
	}
	if len(report.Items) == 0 {
		return report, nil
	}

	cfg, err := o.store.GetRouterConfig(ctx, routerID)
	if err != nil {
		return nil, err
	}
	provider, err := o.routerFactory.Build(cfg)
	if err != nil {
		return nil, err
	}

	localRules, err := o.store.ListManagedRules(ctx, routerID)
	if err != nil {
		return nil, err
	}
	localByID := make(map[int64]models.ManagedRule, len(localRules))
	for _, lr := range localRules {
		localByID[lr.ID] = lr
	}

	for _, item := range report.Items {
		switch item.Kind {
		case "missing_on_router", "modified_on_router":
			lr, ok := localByID[item.RuleID]
			if !ok {
				continue
			}
			// 若仍残留旧的半套规则，先清理
			_ = provider.DeletePortForward(ctx, router.ManagedRuleRef{
				DNATRuleID:   lr.DNATRuleID,
				FilterRuleID: lr.FilterRuleID,
			})
			res, cErr := provider.CreatePortForward(ctx, router.PortForwardSpec{
				WANInterface: cfg.WANInterface,
				Proto:        lr.Proto,
				WANPort:      lr.WANPort,
				TargetIP:     lr.TargetIP,
				TargetPort:   lr.TargetPort,
				Description:  lr.Description,
			})
			if cErr != nil {
				return report, fmt.Errorf("重建端口 %d/%s 规则失败: %w", lr.WANPort, lr.Proto, cErr)
			}
			now := time.Now().UTC()
			lr.DNATRuleID = res.DNATRuleID
			lr.FilterRuleID = res.FilterRuleID
			lr.SyncStatus = models.RuleSyncSynced
			lr.LastCheckedAt = &now
			lr.LastError = ""
			_ = o.store.UpsertManagedRule(ctx, &lr)

		case "orphan_on_router":
			ref := router.ManagedRuleRef{}
			if item.RemoteKind == "filter" {
				ref.FilterRuleID = item.RemoteUUID
			} else {
				ref.DNATRuleID = item.RemoteUUID
			}
			if dErr := provider.DeletePortForward(ctx, ref); dErr != nil {
				return report, fmt.Errorf("清理孤立远端规则 %s 失败: %w", item.RemoteUUID, dErr)
			}
		}
	}

	if err := provider.ApplyChanges(ctx); err != nil {
		return report, fmt.Errorf("应用路由器变更失败: %w", err)
	}

	o.store.RecordAudit(ctx, actor.UserID, actor.Username, "router.reconcile", "router", fmt.Sprintf("%d", routerID), actor.ClientIP, models.AuditSuccess, map[string]any{
		"fixed_items": len(report.Items),
	})
	return o.DetectDrift(ctx, routerID)
}

func (o *Orchestrator) resolveOrIssueCertificate(ctx context.Context, svc *models.Service, settings *models.SystemSettings, autoIssue bool) (*models.Certificate, error) {
	if svc.CertID > 0 {
		c, err := o.store.GetCertificate(ctx, svc.CertID)
		if err != nil {
			return nil, fmt.Errorf("指定的 SSL 证书不存在: %w", err)
		}
		if c.Status != "issued" || c.CertPath == "" || c.KeyPath == "" {
			return nil, errors.New("指定的 SSL 证书尚未签发成功")
		}
		return c, nil
	}

	if matched, err := o.store.FindMatchingCertificate(ctx, svc.Domain); err == nil {
		return matched, nil
	}

	if !autoIssue {
		return nil, fmt.Errorf("未找到匹配域名 %q 的有效 SSL 证书（请先申请泛域名证书或开启自动签发）", svc.Domain)
	}
	if strings.TrimSpace(settings.ACMEEmail) == "" {
		return nil, errors.New("自动签发证书失败：请先在「全局设置」中配置 ACME 联系邮箱")
	}
	dnsCredID, err := o.resolveDefaultDNSCredentialID(ctx, settings)
	if err != nil {
		return nil, err
	}
	return o.acmeMgr.ObtainCertificate(ctx, acme.IssueRequest{
		Name:            svc.Domain,
		Domains:         []string{svc.Domain},
		DNSCredentialID: dnsCredID,
		Email:           settings.ACMEEmail,
		CAProvider:      settings.ACMECA,
		AutoRenew:       true,
	})
}

func (o *Orchestrator) resolveDefaultDNSCredentialID(ctx context.Context, settings *models.SystemSettings) (int64, error) {
	if settings.DefaultDNSCredentialID > 0 {
		if _, err := o.store.GetDNSCredential(ctx, settings.DefaultDNSCredentialID); err == nil {
			return settings.DefaultDNSCredentialID, nil
		} else if !errors.Is(err, store.ErrNotFound) {
			return 0, fmt.Errorf("查询默认 DNS 凭证失败: %w", err)
		}
	}

	creds, err := o.store.ListDNSCredentials(ctx)
	if err != nil {
		return 0, fmt.Errorf("查询可用 DNS 凭证失败: %w", err)
	}
	if len(creds) == 0 {
		return 0, errors.New("自动签发证书失败：尚未配置任何 DNS-01 凭证，请先在「SSL 证书」页面添加 DNS 凭证")
	}

	// 自动选用最新有效 DNS 凭证并自愈修复全局默认指针
	settings.DefaultDNSCredentialID = creds[0].ID
	_ = o.store.SaveSettings(ctx, settings)
	return creds[0].ID, nil
}

func normalizeAndValidateExtraPorts(req *models.Service) error {
	if !req.ExposeWAN {
		return nil
	}
	usedWAN := make(map[string]struct{})
	reserveWAN := func(port int, proto string) error {
		p := models.NormalizeTransportProto(proto)
		check := func(sub string) error {
			key := fmt.Sprintf("%s:%d", sub, port)
			if _, exists := usedWAN[key]; exists {
				return fmt.Errorf("外网端口冲突：%d/%s 在同一应用内重复配置", port, strings.ToUpper(sub))
			}
			usedWAN[key] = struct{}{}
			return nil
		}
		if p == models.L4ProtoTCP || p == models.L4ProtoTCPUDP {
			if err := check(models.L4ProtoTCP); err != nil {
				return err
			}
		}
		if p == models.L4ProtoUDP || p == models.L4ProtoTCPUDP {
			if err := check(models.L4ProtoUDP); err != nil {
				return err
			}
		}
		return nil
	}

	mainProto := models.L4ProtoTCP
	if req.Protocol == models.ProtocolL4 {
		mainProto = models.NormalizeTransportProto(req.L4Proto)
	}
	if req.WANPort > 0 {
		if err := reserveWAN(req.WANPort, mainProto); err != nil {
			return err
		}
	}

	cleaned := make([]models.ServicePortMapping, 0, len(req.ExtraPorts))
	for _, ep := range req.ExtraPorts {
		if ep.WANPort <= 0 && ep.UpstreamPort <= 0 {
			continue
		}
		if ep.WANPort <= 0 || ep.WANPort > 65535 {
			return fmt.Errorf("附加外网端口 (%d) 必须在 1-65535 之间", ep.WANPort)
		}
		ep.Proto = models.NormalizeTransportProto(ep.Proto)
		if ep.ListenPort <= 0 {
			ep.ListenPort = ep.WANPort
		}
		if ep.ListenPort <= 0 || ep.ListenPort > 65535 {
			return fmt.Errorf("附加监听端口 (%d) 必须在 1-65535 之间", ep.ListenPort)
		}
		if ep.UpstreamPort <= 0 {
			ep.UpstreamPort = ep.WANPort
		}
		if ep.UpstreamPort <= 0 || ep.UpstreamPort > 65535 {
			return fmt.Errorf("附加上游端口 (%d) 必须在 1-65535 之间", ep.UpstreamPort)
		}
		ep.Label = strings.TrimSpace(ep.Label)
		ep.UpstreamHost = strings.TrimSpace(ep.UpstreamHost)
		if strings.ContainsAny(ep.UpstreamHost, " \t\r\n;{}") {
			return errors.New("附加上游主机包含非法字符")
		}
		if err := reserveWAN(ep.WANPort, ep.Proto); err != nil {
			return err
		}
		cleaned = append(cleaned, ep)
	}
	req.ExtraPorts = cleaned
	if req.L4DirectForward {
		mainHost := strings.TrimSpace(req.UpstreamHost)
		if req.Protocol == models.ProtocolL4 && net.ParseIP(mainHost) == nil {
			return fmt.Errorf("L4 路由器直通模式下，上游主机 %q 必须是有效的内网 IP 地址", req.UpstreamHost)
		}
		for _, ep := range req.ExtraPorts {
			host := ep.UpstreamHost
			if host == "" {
				host = mainHost
			}
			if net.ParseIP(host) == nil {
				return fmt.Errorf("L4 路由器直通模式下，端口 %d/%s 的上游主机 %q 必须是有效的内网 IP 地址", ep.WANPort, strings.ToUpper(ep.Proto), host)
			}
		}
	}
	return nil
}

func hasDirectL4Endpoints(svc *models.Service) bool {
	return svc != nil && svc.ExposeWAN && svc.L4DirectForward && (svc.Protocol == models.ProtocolL4 || len(svc.ExtraPorts) > 0)
}

func normalizeAndValidatePathRoutes(req *models.Service) error {
	if !req.ExposeWAN {
		return nil
	}
	if req.Protocol != models.ProtocolL7 {
		req.PathRoutes = []models.ServicePathRoute{}
		return nil
	}
	seen := make(map[string]struct{}, len(req.PathRoutes))
	cleaned := make([]models.ServicePathRoute, 0, len(req.PathRoutes))
	for _, pr := range req.PathRoutes {
		if strings.TrimSpace(pr.Path) == "" && pr.UpstreamPort <= 0 {
			continue
		}
		p, err := nginx.ValidatePathRoutePath(pr.Path)
		if err != nil {
			return err
		}
		matchType := models.NormalizePathMatchType(pr.MatchType)
		key := matchType + ":" + p
		if _, exists := seen[key]; exists {
			return fmt.Errorf("子路径路由冲突：路径 %q（匹配方式 %s）重复配置", p, matchType)
		}
		seen[key] = struct{}{}

		pr.Path = p
		pr.MatchType = matchType
		pr.Label = strings.TrimSpace(pr.Label)
		pr.UpstreamHost = strings.TrimSpace(pr.UpstreamHost)
		if strings.ContainsAny(pr.UpstreamHost, " \t\r\n;{}") {
			return fmt.Errorf("子路径 %q 的上游主机包含非法字符", p)
		}
		if pr.UpstreamPort <= 0 || pr.UpstreamPort > 65535 {
			return fmt.Errorf("子路径 %q 的上游端口 (%d) 必须在 1-65535 之间", p, pr.UpstreamPort)
		}
		scheme := strings.ToLower(strings.TrimSpace(pr.UpstreamScheme))
		if scheme != "" && scheme != "https" {
			scheme = "http"
		}
		pr.UpstreamScheme = scheme
		if pr.ReadTimeoutSec < 0 || (pr.ReadTimeoutSec > 0 && pr.ReadTimeoutSec < 5) || pr.ReadTimeoutSec > 86400 {
			return fmt.Errorf("子路径 %q 的读取超时 (%d) 须留空（默认 300s）或在 5-86400 秒之间", p, pr.ReadTimeoutSec)
		}
		if pr.MatchType == models.PathMatchExact {
			pr.StripPrefix = false
		}
		cleaned = append(cleaned, pr)
	}
	req.PathRoutes = cleaned
	return nil
}

func (o *Orchestrator) ensureRouterPortForwards(ctx context.Context, cfg *models.RouterConfig, settings *models.SystemSettings, svc *models.Service) error {
	endpoints := svc.ExposedPortEndpoints()
	if len(endpoints) == 0 {
		return nil
	}

	type pendingItem struct {
		ep         models.PortEndpoint
		targetIP   string
		targetPort int
		replaceOld *models.ManagedRule
	}

	hostLANIP := strings.TrimSpace(settings.HostLANIP)
	needHostLANIP := false
	var pending []pendingItem

	for _, ep := range endpoints {
		var tIP string
		var tPort int
		if ep.Direct {
			tIP = strings.TrimSpace(ep.TargetIP)
			tPort = ep.TargetPort
			if tPort <= 0 {
				tPort = ep.WANPort
			}
			if net.ParseIP(tIP) == nil {
				return fmt.Errorf("L4 路由器直通模式下，端口 %d/%s 的上游主机 %q 必须是有效的内网 IP 地址", ep.WANPort, strings.ToUpper(ep.Proto), tIP)
			}
		} else {
			needHostLANIP = true
			tIP = hostLANIP
			tPort = ep.ListenPort
			if tPort <= 0 {
				tPort = ep.WANPort
			}
		}

		existing, err := o.store.GetManagedRuleByPort(ctx, cfg.ID, ep.Proto, ep.WANPort)
		if err == nil && existing.SyncStatus == models.RuleSyncSynced && existing.DNATRuleID != "" {
			if existing.TargetIP == tIP && existing.TargetPort == tPort {
				continue
			}
			refs, rErr := o.store.CountActiveServicesByPort(ctx, cfg.ID, ep.Proto, ep.WANPort, svc.ID)
			if rErr != nil {
				return rErr
			}
			if refs > 0 {
				if existing.TargetIP == tIP {
					return fmt.Errorf("外网端口 %d/%s 正被其他 %d 个服务共用（当前指向 %s:%d），无法修改为 %s:%d（请将本机监听端口设为 %d 以共用该入口，或先迁移其他共用服务）",
						ep.WANPort, strings.ToUpper(ep.Proto), refs, existing.TargetIP, existing.TargetPort, tIP, tPort, existing.TargetPort)
				}
				return fmt.Errorf("外网端口 %d/%s 正被其他 %d 个服务共用（当前指向 %s:%d），无法修改为 %s:%d",
					ep.WANPort, strings.ToUpper(ep.Proto), refs, existing.TargetIP, existing.TargetPort, tIP, tPort)
			}
			pending = append(pending, pendingItem{
				ep:         ep,
				targetIP:   tIP,
				targetPort: tPort,
				replaceOld: existing,
			})
			continue
		}

		var oldRule *models.ManagedRule
		if err == nil && (existing.DNATRuleID != "" || existing.FilterRuleID != "") {
			oldRule = existing
		}
		pending = append(pending, pendingItem{
			ep:         ep,
			targetIP:   tIP,
			targetPort: tPort,
			replaceOld: oldRule,
		})
	}
	if len(pending) == 0 {
		return nil
	}
	if needHostLANIP && hostLANIP == "" {
		return errors.New("路由器联动需要明确宿主机内网 IP，请先在「全局设置」中填写宿主机内网 IP")
	}

	provider, err := o.routerFactory.Build(cfg)
	if err != nil {
		return err
	}

	type createdItem struct {
		ep         models.PortEndpoint
		targetIP   string
		targetPort int
		res        *router.ManagedRuleResult
	}
	created := make([]createdItem, 0, len(pending))
	replacedOld := make([]*models.ManagedRule, 0)

	rollbackBatch := func() {
		for i := len(created) - 1; i >= 0; i-- {
			item := created[i]
			_ = provider.DeletePortForward(ctx, router.ManagedRuleRef{
				DNATRuleID:   item.res.DNATRuleID,
				FilterRuleID: item.res.FilterRuleID,
			})
		}
		for i := len(replacedOld) - 1; i >= 0; i-- {
			old := replacedOld[i]
			if restored, rErr := provider.CreatePortForward(ctx, router.PortForwardSpec{
				WANInterface: cfg.WANInterface,
				Proto:        old.Proto,
				WANPort:      old.WANPort,
				TargetIP:     old.TargetIP,
				TargetPort:   old.TargetPort,
				Description:  old.Description,
			}); rErr == nil && restored != nil {
				old.DNATRuleID = restored.DNATRuleID
				old.FilterRuleID = restored.FilterRuleID
				_ = o.store.UpsertManagedRule(ctx, old)
			}
		}
		if len(replacedOld) > 0 {
			_ = provider.ApplyChanges(ctx)
		}
	}

	for _, item := range pending {
		if item.replaceOld != nil {
			dErr := provider.DeletePortForward(ctx, router.ManagedRuleRef{
				DNATRuleID:   item.replaceOld.DNATRuleID,
				FilterRuleID: item.replaceOld.FilterRuleID,
			})
			if dErr != nil && item.replaceOld.SyncStatus == models.RuleSyncSynced {
				rollbackBatch()
				return fmt.Errorf("删除旧端口转发规则 %d/%s 失败（已回滚同批次变更）: %w", item.ep.WANPort, item.ep.Proto, dErr)
			}
			if dErr == nil && item.replaceOld.SyncStatus == models.RuleSyncSynced {
				replacedOld = append(replacedOld, item.replaceOld)
			}
		}

		desc := router.BuildManagedDescription(item.ep.Proto, item.ep.WANPort)
		res, cErr := provider.CreatePortForward(ctx, router.PortForwardSpec{
			WANInterface: cfg.WANInterface,
			Proto:        item.ep.Proto,
			WANPort:      item.ep.WANPort,
			TargetIP:     item.targetIP,
			TargetPort:   item.targetPort,
			Description:  desc,
		})
		if cErr != nil {
			rollbackBatch()
			return fmt.Errorf("放行端口 %d/%s 失败（已回滚同批次已建规则）: %w", item.ep.WANPort, item.ep.Proto, cErr)
		}
		created = append(created, createdItem{
			ep:         item.ep,
			targetIP:   item.targetIP,
			targetPort: item.targetPort,
			res:        res,
		})
	}

	if err := provider.ApplyChanges(ctx); err != nil {
		rollbackBatch()
		return fmt.Errorf("应用路由器规则变更失败（已回滚 %d 条规则）: %w", len(created), err)
	}

	now := time.Now().UTC()
	for _, item := range created {
		if uErr := o.store.UpsertManagedRule(ctx, &models.ManagedRule{
			RouterID:      cfg.ID,
			WANPort:       item.ep.WANPort,
			Proto:         item.ep.Proto,
			TargetIP:      item.targetIP,
			TargetPort:    item.targetPort,
			DNATRuleID:    item.res.DNATRuleID,
			FilterRuleID:  item.res.FilterRuleID,
			Description:   item.res.Description,
			SyncStatus:    models.RuleSyncSynced,
			LastCheckedAt: &now,
		}); uErr != nil {
			return uErr
		}
	}
	return nil
}

func (o *Orchestrator) cleanupExternalResources(ctx context.Context, svc *models.Service, excludeServiceID int64) {
	_ = o.cleanupRouterPortsIfUnused(ctx, svc.RouterID, svc.ExposedPortEndpoints(), excludeServiceID)
	_ = o.nginxMgr.RemoveService(ctx, svc.ID)
}

func (o *Orchestrator) cleanupRouterPortsIfUnused(ctx context.Context, routerID int64, endpoints []models.PortEndpoint, excludeServiceID int64) error {
	if routerID <= 0 || len(endpoints) == 0 {
		return nil
	}

	var unusedRules []models.ManagedRule
	for _, ep := range endpoints {
		if ep.WANPort <= 0 {
			continue
		}
		refs, err := o.store.CountActiveServicesByPort(ctx, routerID, ep.Proto, ep.WANPort, excludeServiceID)
		if err != nil {
			return err
		}
		if refs > 0 {
			continue
		}
		rule, err := o.store.GetManagedRuleByPort(ctx, routerID, ep.Proto, ep.WANPort)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				continue
			}
			return err
		}
		unusedRules = append(unusedRules, *rule)
	}
	if len(unusedRules) == 0 {
		return nil
	}

	cfg, err := o.store.GetRouterConfig(ctx, routerID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			for _, rule := range unusedRules {
				_ = o.store.DeleteManagedRule(ctx, rule.ID)
			}
			return nil
		}
		return err
	}
	if !cfg.Enabled {
		for _, rule := range unusedRules {
			rule.SyncStatus = models.RuleSyncPendingCleanup
			rule.LastError = "路由器已禁用，规则待清理"
			_ = o.store.UpsertManagedRule(ctx, &rule)
		}
		return nil
	}

	provider, err := o.routerFactory.Build(cfg)
	if err != nil {
		return err
	}

	var deleted []models.ManagedRule
	var errs []error
	for _, rule := range unusedRules {
		if dErr := provider.DeletePortForward(ctx, router.ManagedRuleRef{
			DNATRuleID:   rule.DNATRuleID,
			FilterRuleID: rule.FilterRuleID,
		}); dErr != nil {
			rule.SyncStatus = models.RuleSyncDrift
			rule.LastError = fmt.Sprintf("清理路由器规则失败（配置漂移）: %v", dErr)
			_ = o.store.UpsertManagedRule(ctx, &rule)
			errs = append(errs, dErr)
			continue
		}
		deleted = append(deleted, rule)
	}

	if len(deleted) > 0 {
		if aErr := provider.ApplyChanges(ctx); aErr != nil {
			for _, rule := range deleted {
				rule.SyncStatus = models.RuleSyncDrift
				rule.LastError = fmt.Sprintf("应用路由器删除变更失败: %v", aErr)
				_ = o.store.UpsertManagedRule(ctx, &rule)
			}
			errs = append(errs, aErr)
			return errors.Join(errs...)
		}
		for _, rule := range deleted {
			_ = o.store.DeleteManagedRule(ctx, rule.ID)
		}
	}
	return errors.Join(errs...)
}

func (o *Orchestrator) recordOrchestrationFailure(ctx context.Context, actor Actor, svc *models.Service, alreadyCreated bool, cause error) {
	svc.Status = models.ServiceStatusError
	svc.LastError = cause.Error()
	if alreadyCreated && svc.ID > 0 {
		_ = o.store.UpdateService(ctx, svc)
	}
	o.store.RecordAudit(ctx, actor.UserID, actor.Username, "service.orchestrate", "service", fmt.Sprintf("%d", svc.ID), actor.ClientIP, models.AuditFailed, map[string]any{
		"name":  svc.Name,
		"error": cause.Error(),
	})
}

// ResolveL7ListenPort 解析 L7 服务的有效 Nginx 监听端口；当未显式指定时，优先复用同 WAN 端口既有共用服务的映射端口，否则回退为 WANPort
func (o *Orchestrator) ResolveL7ListenPort(ctx context.Context, req *models.Service) int {
	if req == nil {
		return 0
	}
	if req.ListenPort > 0 {
		return req.ListenPort
	}
	settings, _ := o.store.GetSettings(ctx)
	wanPort := req.WANPort
	if wanPort <= 0 && settings != nil {
		wanPort = settings.DefaultWANHTTPSPort
	}
	routerID := req.RouterID
	if routerID <= 0 {
		if defRouter, err := o.store.GetDefaultEnabledRouter(ctx); err == nil {
			routerID = defRouter.ID
		}
	}
	if routerID > 0 && wanPort > 0 && settings != nil {
		hostLANIP := strings.TrimSpace(settings.HostLANIP)
		if hostLANIP != "" {
			if existing, err := o.store.GetManagedRuleByPort(ctx, routerID, models.L4ProtoTCP, wanPort); err == nil &&
				existing.SyncStatus == models.RuleSyncSynced &&
				existing.TargetPort > 0 &&
				existing.TargetIP == hostLANIP {
				if refs, rErr := o.store.CountActiveServicesByPort(ctx, routerID, models.L4ProtoTCP, wanPort, req.ID); rErr == nil && refs > 0 {
					return existing.TargetPort
				}
			}
		}
	}
	return wanPort
}

func effectiveProto(svc *models.Service) string {
	if svc.Protocol == models.ProtocolL4 && svc.L4Proto != "" {
		return svc.L4Proto
	}
	return models.L4ProtoTCP
}
