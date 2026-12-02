package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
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

	// 若未显式选择默认路由器，自动绑定默认启用路由器
	var defaultRouterID int64
	if defRouter, rErr := o.store.GetDefaultEnabledRouter(ctx); rErr == nil {
		defaultRouterID = defRouter.ID
	}
	if req.RouterID <= 0 && defaultRouterID > 0 {
		req.RouterID = defaultRouterID
	}

	if err := o.normalizeAndValidateService(ctx, req, settings, defaultRouterID); err != nil {
		return nil, err
	}

	// 步骤 1：校验或自动匹配/申请 SSL 证书（按业务支持多域名、多证书及本轮同域名去重签发）
	certsByID := make(map[int64]*models.Certificate)
	issuedByDomain := make(map[string]*models.Certificate)
	resolveEndpointCert := func(domain string, certID int64, epAutoIssue *bool) (*models.Certificate, error) {
		issueAllowed := autoIssueCert
		if epAutoIssue != nil {
			issueAllowed = *epAutoIssue
		}
		if certID > 0 {
			if cached, ok := certsByID[certID]; ok {
				return cached, nil
			}
			c, cErr := o.store.GetCertificate(ctx, certID)
			if cErr != nil {
				return nil, fmt.Errorf("指定的 SSL 证书不存在: %w", cErr)
			}
			if c.Status != "issued" || c.CertPath == "" || c.KeyPath == "" {
				return nil, errors.New("指定的 SSL 证书尚未签发成功")
			}
			certsByID[c.ID] = c
			return c, nil
		}
		domKey := strings.ToLower(strings.TrimSpace(domain))
		if domKey != "" {
			if cached, ok := issuedByDomain[domKey]; ok {
				return cached, nil
			}
		}
		tmpSvc := &models.Service{Domain: domain, CertID: certID}
		c, cErr := o.resolveOrIssueCertificate(ctx, tmpSvc, settings, issueAllowed)
		if cErr != nil {
			return nil, cErr
		}
		certsByID[c.ID] = c
		if domKey != "" {
			issuedByDomain[domKey] = c
		}
		return c, nil
	}

	if len(req.Endpoints) > 0 {
		for i := range req.Endpoints {
			ep := &req.Endpoints[i]
			if ep.Protocol != models.ProtocolL7 || !ep.ForceHTTPS {
				continue
			}
			cert, cErr := resolveEndpointCert(ep.Domain, ep.CertID, ep.AutoIssueCert)
			if cErr != nil {
				o.recordOrchestrationFailure(ctx, actor, req, isUpdate, cErr)
				return req, cErr
			}
			ep.CertID = cert.ID
		}
		req.SyncLegacyFieldsFromEndpoints()
	} else if req.Protocol == models.ProtocolL7 && req.ForceHTTPS {
		cert, cErr := resolveEndpointCert(req.Domain, req.CertID, nil)
		if cErr != nil {
			o.recordOrchestrationFailure(ctx, actor, req, isUpdate, cErr)
			return req, cErr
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
	rollbackNginx, err := o.nginxMgr.ApplyServiceWithCerts(ctx, req, certsByID)
	if err != nil {
		o.recordOrchestrationFailure(ctx, actor, req, true, err)
		return req, err
	}

	// 步骤 3：路由器端口放行（支持多业务组绑定不同路由器、端口引用计数与全批次逆序回滚）
	endpointsByRouter := groupPortEndpointsByRouter(req.ExposedPortEndpoints(), req.RouterID)
	routerIDs := make([]int64, 0, len(endpointsByRouter))
	for rid := range endpointsByRouter {
		routerIDs = append(routerIDs, rid)
	}
	sort.Slice(routerIDs, func(i, j int) bool { return routerIDs[i] < routerIDs[j] })

	var routerRollbacks []func()
	rollbackAll := func() error {
		for i := len(routerRollbacks) - 1; i >= 0; i-- {
			routerRollbacks[i]()
		}
		return rollbackNginx()
	}

	for _, rid := range routerIDs {
		eps := endpointsByRouter[rid]
		hasDirect := false
		for _, ep := range eps {
			if ep.Direct {
				hasDirect = true
				break
			}
		}
		if rid <= 0 {
			if hasDirect {
				_ = rollbackAll()
				err := errors.New("启用 L4 路由器直通上游模式需要绑定一台已启用的路由器")
				o.recordOrchestrationFailure(ctx, actor, req, true, err)
				return req, err
			}
			continue
		}
		routerCfg, rErr := o.store.GetRouterConfig(ctx, rid)
		if rErr != nil && !errors.Is(rErr, store.ErrNotFound) {
			_ = rollbackAll()
			o.recordOrchestrationFailure(ctx, actor, req, true, rErr)
			return req, rErr
		}
		if hasDirect && (routerCfg == nil || !routerCfg.Enabled) {
			_ = rollbackAll()
			err := errors.New("启用 L4 路由器直通上游模式需要绑定一台已启用的路由器")
			o.recordOrchestrationFailure(ctx, actor, req, true, err)
			return req, err
		}
		if routerCfg != nil && routerCfg.Enabled {
			rbRouter, fErr := o.ensureRouterPortForwardsForRouter(ctx, routerCfg, settings, req.ID, eps)
			if fErr != nil {
				if rbErr := rollbackAll(); rbErr != nil {
					fErr = fmt.Errorf("%w (同时 Nginx 回滚告警: %v)", fErr, rbErr)
				}
				o.recordOrchestrationFailure(ctx, actor, req, true, fErr)
				return req, fErr
			}
			if rbRouter != nil {
				routerRollbacks = append(routerRollbacks, rbRouter)
			}
		}
	}

	// 步骤 4：若切换了路由器或移除/变更了部分对外端口，释放已不再被任何服务引用的旧端口规则
	if oldSvc != nil && oldSvc.ExposeWAN {
		oldEndpoints := oldSvc.ExposedPortEndpoints()
		newEndpoints := req.ExposedPortEndpoints()
		newSet := make(map[string]struct{}, len(newEndpoints))
		for _, ep := range newEndpoints {
			rid := ep.RouterID
			if rid <= 0 {
				rid = req.RouterID
			}
			newSet[fmt.Sprintf("%d:%s:%d", rid, ep.Proto, ep.WANPort)] = struct{}{}
		}
		removedByRouter := make(map[int64][]models.PortEndpoint)
		for _, oldEp := range oldEndpoints {
			rid := oldEp.RouterID
			if rid <= 0 {
				rid = oldSvc.RouterID
			}
			if _, ok := newSet[fmt.Sprintf("%d:%s:%d", rid, oldEp.Proto, oldEp.WANPort)]; !ok {
				removedByRouter[rid] = append(removedByRouter[rid], oldEp)
			}
		}
		for rid, eps := range removedByRouter {
			_ = o.cleanupRouterPortsIfUnused(ctx, rid, eps, req.ID)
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
		var errs []error
		for rid, eps := range groupPortEndpointsByRouter(svc.ExposedPortEndpoints(), svc.RouterID) {
			if cErr := o.cleanupRouterPortsIfUnused(ctx, rid, eps, svc.ID); cErr != nil {
				errs = append(errs, cErr)
			}
		}
		if len(errs) > 0 {
			warnErr = errors.Join(errs...)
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

func (o *Orchestrator) normalizeAndValidateService(ctx context.Context, req *models.Service, settings *models.SystemSettings, defaultRouterID int64) error {
	if len(req.Endpoints) == 0 {
		if req.Protocol == "" {
			req.Protocol = models.ProtocolL7
		}
		if req.Protocol == models.ProtocolL7 {
			if req.WANPort <= 0 {
				req.WANPort = settings.DefaultWANHTTPSPort
			}
			if req.WANPort <= 0 || req.WANPort > 65535 {
				return fmt.Errorf("L7 外网入口端口 (%d) 必须在 1-65535 之间", req.WANPort)
			}
			if req.ListenPort <= 0 {
				req.ListenPort = o.ResolveL7ListenPort(ctx, req)
			}
			if req.ListenPort <= 0 || req.ListenPort > 65535 {
				return fmt.Errorf("L7 本机监听端口 (%d) 必须在 1-65535 之间", req.ListenPort)
			}
			if strings.TrimSpace(req.Domain) == "" && settings.DDNSDomain != "" {
				return errors.New("开启 L7 外网访问必须填写反代域名")
			}
		} else {
			if req.WANPort <= 0 || req.WANPort > 65535 {
				return errors.New("开启 L4 外网访问必须填写 1-65535 之间的外网端口")
			}
			if req.ListenPort <= 0 {
				req.ListenPort = req.WANPort
			}
			if req.ListenPort <= 0 || req.ListenPort > 65535 {
				return fmt.Errorf("L4 本机监听端口 (%d) 必须在 1-65535 之间", req.ListenPort)
			}
			if req.L4Proto == "" {
				req.L4Proto = models.L4ProtoTCP
			}
		}
		if err := normalizeAndValidateExtraPorts(req); err != nil {
			return err
		}
		return normalizeAndValidatePathRoutes(req)
	}

	groupL7ListenByRouterWAN := make(map[string]int)
	usedL7Server := make(map[string]struct{})
	usedL7RouterWAN := make(map[string]int)
	usedL4RouterWAN := make(map[string]struct{})
	usedL7ListenPorts := make(map[int]bool)
	usedL4Listen := make(map[string]struct{})

	reserveL4RouterWAN := func(rid int64, port int, proto, label string) error {
		p := models.NormalizeTransportProto(proto)
		check := func(sub string) error {
			key := fmt.Sprintf("%d:%s:%d", rid, sub, port)
			if _, exists := usedL4RouterWAN[key]; exists {
				return fmt.Errorf("外网端口冲突：%d/%s 在同一应用组内重复配置（%s）", port, strings.ToUpper(sub), label)
			}
			if sub == models.L4ProtoTCP {
				if _, l7Used := usedL7RouterWAN[fmt.Sprintf("%d:%d", rid, port)]; l7Used {
					return fmt.Errorf("外网端口冲突：%d/TCP 同时被应用组内的 L7 反代与 L4 转发占用（%s）", port, label)
				}
			}
			usedL4RouterWAN[key] = struct{}{}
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
	reserveL4Listen := func(port int, proto, label string) error {
		p := models.NormalizeTransportProto(proto)
		check := func(sub string) error {
			key := fmt.Sprintf("%s:%d", sub, port)
			if _, exists := usedL4Listen[key]; exists {
				return fmt.Errorf("Nginx 监听端口冲突：%d/%s 在同一应用组内重复绑定（%s）", port, strings.ToUpper(sub), label)
			}
			usedL4Listen[key] = struct{}{}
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

	// 第一遍：基础默认值填充与显式 L7 监听端口登记
	for i := range req.Endpoints {
		ep := &req.Endpoints[i]
		if strings.ToLower(strings.TrimSpace(ep.Protocol)) == models.ProtocolL4 {
			ep.Protocol = models.ProtocolL4
		} else {
			ep.Protocol = models.ProtocolL7
		}
		if ep.RouterID <= 0 {
			ep.RouterID = req.RouterID
		}
		if ep.RouterID <= 0 {
			ep.RouterID = defaultRouterID
		}
		ep.Name = strings.TrimSpace(ep.Name)
		ep.UpstreamHost = strings.TrimSpace(ep.UpstreamHost)
		ep.Domain = strings.TrimSpace(ep.Domain)

		if ep.Protocol == models.ProtocolL7 {
			if ep.WANPort <= 0 {
				ep.WANPort = settings.DefaultWANHTTPSPort
			}
			if ep.WANPort <= 0 || ep.WANPort > 65535 {
				return fmt.Errorf("L7 外网入口端口 (%d) 必须在 1-65535 之间", ep.WANPort)
			}
			if ep.ListenPort > 0 {
				if ep.ListenPort > 65535 {
					return fmt.Errorf("L7 本机监听端口 (%d) 必须在 1-65535 之间", ep.ListenPort)
				}
				rwKey := fmt.Sprintf("%d:%d", ep.RouterID, ep.WANPort)
				if prev, exists := groupL7ListenByRouterWAN[rwKey]; exists && prev != ep.ListenPort {
					return fmt.Errorf("同路由器同 WAN 端口 (%d) 下的 L7 业务监听端口必须一致（当前冲突: %d 与 %d）", ep.WANPort, prev, ep.ListenPort)
				}
				groupL7ListenByRouterWAN[rwKey] = ep.ListenPort
			}
		} else {
			if ep.WANPort <= 0 && len(ep.ExtraPorts) > 0 {
				first := ep.ExtraPorts[0]
				ep.L4Proto = first.Proto
				ep.WANPort = first.WANPort
				ep.ListenPort = first.ListenPort
				if strings.TrimSpace(first.UpstreamHost) != "" {
					ep.UpstreamHost = strings.TrimSpace(first.UpstreamHost)
				}
				if first.UpstreamPort > 0 {
					ep.UpstreamPort = first.UpstreamPort
				}
				ep.ExtraPorts = ep.ExtraPorts[1:]
			}
			if ep.WANPort <= 0 || ep.WANPort > 65535 {
				return errors.New("开启 L4 外网访问必须填写 1-65535 之间的外网端口")
			}
			if ep.ListenPort <= 0 {
				ep.ListenPort = ep.WANPort
			}
			if ep.ListenPort <= 0 || ep.ListenPort > 65535 {
				return fmt.Errorf("L4 本机监听端口 (%d) 必须在 1-65535 之间", ep.ListenPort)
			}
			ep.L4Proto = models.NormalizeTransportProto(ep.L4Proto)
		}
	}

	// 第二遍：补齐未指定 ListenPort 的 L7 业务、校验每条业务的 ExtraPorts/PathRoutes 与组内冲突
	for i := range req.Endpoints {
		ep := &req.Endpoints[i]
		label := ep.Name
		if label == "" {
			label = fmt.Sprintf("业务 #%d", i+1)
		}
		if ep.Protocol == models.ProtocolL7 {
			if ep.ListenPort <= 0 {
				rwKey := fmt.Sprintf("%d:%d", ep.RouterID, ep.WANPort)
				if prev, ok := groupL7ListenByRouterWAN[rwKey]; ok && prev > 0 {
					ep.ListenPort = prev
				} else {
					ep.ListenPort = o.ResolveL7ListenPortFor(ctx, ep.RouterID, ep.WANPort, req.ID)
					groupL7ListenByRouterWAN[rwKey] = ep.ListenPort
				}
			}
			if ep.ListenPort <= 0 || ep.ListenPort > 65535 {
				return fmt.Errorf("业务「%s」L7 本机监听端口 (%d) 必须在 1-65535 之间", label, ep.ListenPort)
			}
			if ep.Domain == "" {
				return fmt.Errorf("业务「%s」开启 L7 外网访问必须填写反代域名", label)
			}
			if strings.TrimSpace(ep.UpstreamHost) == "" || ep.UpstreamPort <= 0 || ep.UpstreamPort > 65535 {
				return fmt.Errorf("业务「%s」上游内网 IP 或端口不合法", label)
			}
			if strings.ToLower(strings.TrimSpace(ep.UpstreamScheme)) == "https" {
				ep.UpstreamScheme = "https"
			} else {
				ep.UpstreamScheme = "http"
			}
			if strings.TrimSpace(ep.ClientMaxBodySize) == "" {
				ep.ClientMaxBodySize = "100m"
			}
			sKey := fmt.Sprintf("%d:%s", ep.ListenPort, strings.ToLower(ep.Domain))
			if _, exists := usedL7Server[sKey]; exists {
				return fmt.Errorf("域名冲突：监听端口 %d 下重复配置了域名 %q", ep.ListenPort, ep.Domain)
			}
			usedL7Server[sKey] = struct{}{}
			usedL7ListenPorts[ep.ListenPort] = true

			rwKey := fmt.Sprintf("%d:%d", ep.RouterID, ep.WANPort)
			if prev, exists := usedL7RouterWAN[rwKey]; exists && prev != ep.ListenPort {
				return fmt.Errorf("同路由器同 WAN 端口 (%d) 下的 L7 业务监听端口必须一致", ep.WANPort)
			}
			usedL7RouterWAN[rwKey] = ep.ListenPort
			if _, l4Used := usedL4RouterWAN[fmt.Sprintf("%d:%s:%d", ep.RouterID, models.L4ProtoTCP, ep.WANPort)]; l4Used {
				return fmt.Errorf("外网端口冲突：%d/TCP 同时被应用组内的 L7 反代与 L4 转发占用（%s）", ep.WANPort, label)
			}
		} else {
			if strings.TrimSpace(ep.UpstreamHost) == "" || ep.UpstreamPort <= 0 || ep.UpstreamPort > 65535 {
				return fmt.Errorf("业务「%s」L4 上游主机或端口不合法", label)
			}
			if ep.L4DirectForward && net.ParseIP(ep.UpstreamHost) == nil {
				return fmt.Errorf("业务「%s」L4 路由器直通模式下，上游主机 %q 必须是有效的内网 IP 地址", label, ep.UpstreamHost)
			}
			if err := reserveL4RouterWAN(ep.RouterID, ep.WANPort, ep.L4Proto, label); err != nil {
				return err
			}
			if !ep.L4DirectForward {
				if err := reserveL4Listen(ep.ListenPort, ep.L4Proto, label); err != nil {
					return err
				}
			}
			ep.PathRoutes = []models.ServicePathRoute{}
		}

		// 校验该业务附加端口与子路径
		tmp := models.Service{
			ExposeWAN:       true,
			Protocol:        ep.Protocol,
			L4Proto:         ep.L4Proto,
			L4DirectForward: ep.L4DirectForward,
			WANPort:         ep.WANPort,
			ListenPort:      ep.ListenPort,
			UpstreamHost:    ep.UpstreamHost,
			UpstreamPort:    ep.UpstreamPort,
			ExtraPorts:      ep.ExtraPorts,
			PathRoutes:      ep.PathRoutes,
		}
		if err := normalizeAndValidateExtraPorts(&tmp); err != nil {
			return fmt.Errorf("业务「%s」%w", label, err)
		}
		if err := normalizeAndValidatePathRoutes(&tmp); err != nil {
			return fmt.Errorf("业务「%s」%w", label, err)
		}
		ep.ExtraPorts = tmp.ExtraPorts
		ep.PathRoutes = tmp.PathRoutes

		for _, extra := range ep.ExtraPorts {
			if err := reserveL4RouterWAN(ep.RouterID, extra.WANPort, extra.Proto, label); err != nil {
				return err
			}
			if !ep.L4DirectForward {
				if err := reserveL4Listen(extra.ListenPort, extra.Proto, label); err != nil {
					return err
				}
			}
		}
	}

	for p := range usedL7ListenPorts {
		if _, conflict := usedL4Listen[fmt.Sprintf("%s:%d", models.L4ProtoTCP, p)]; conflict {
			return fmt.Errorf("Nginx 监听端口冲突：%d/TCP 同时被应用组内 L7 反代与 L4 Stream 占用", p)
		}
	}

	req.SyncLegacyFieldsFromEndpoints()
	return nil
}

func groupPortEndpointsByRouter(endpoints []models.PortEndpoint, fallbackRouterID int64) map[int64][]models.PortEndpoint {
	out := make(map[int64][]models.PortEndpoint)
	for _, ep := range endpoints {
		rid := ep.RouterID
		if rid <= 0 {
			rid = fallbackRouterID
		}
		out[rid] = append(out[rid], ep)
	}
	return out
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

func (o *Orchestrator) ensureRouterPortForwardsForRouter(ctx context.Context, cfg *models.RouterConfig, settings *models.SystemSettings, svcID int64, endpoints []models.PortEndpoint) (func(), error) {
	if len(endpoints) == 0 {
		return nil, nil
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
				return nil, fmt.Errorf("L4 路由器直通模式下，端口 %d/%s 的上游主机 %q 必须是有效的内网 IP 地址", ep.WANPort, strings.ToUpper(ep.Proto), tIP)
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
			refs, rErr := o.store.CountActiveServicesByPort(ctx, cfg.ID, ep.Proto, ep.WANPort, svcID)
			if rErr != nil {
				return nil, rErr
			}
			if refs > 0 {
				if existing.TargetIP == tIP {
					return nil, fmt.Errorf("外网端口 %d/%s 正被其他 %d 个服务共用（当前指向 %s:%d），无法修改为 %s:%d（请将本机监听端口设为 %d 以共用该入口，或先迁移其他共用服务）",
						ep.WANPort, strings.ToUpper(ep.Proto), refs, existing.TargetIP, existing.TargetPort, tIP, tPort, existing.TargetPort)
				}
				return nil, fmt.Errorf("外网端口 %d/%s 正被其他 %d 个服务共用（当前指向 %s:%d），无法修改为 %s:%d",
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
		return nil, nil
	}
	if needHostLANIP && hostLANIP == "" {
		return nil, errors.New("路由器联动需要明确宿主机内网 IP，请先在「全局设置」中填写宿主机内网 IP")
	}

	provider, err := o.routerFactory.Build(cfg)
	if err != nil {
		return nil, err
	}

	type createdItem struct {
		ep         models.PortEndpoint
		targetIP   string
		targetPort int
		replaceOld bool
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
			if !item.replaceOld {
				if existingRule, gErr := o.store.GetManagedRuleByPort(ctx, cfg.ID, item.ep.Proto, item.ep.WANPort); gErr == nil {
					_ = o.store.DeleteManagedRule(ctx, existingRule.ID)
				}
			}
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
		if len(created) > 0 || len(replacedOld) > 0 {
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
				return nil, fmt.Errorf("删除旧端口转发规则 %d/%s 失败（已回滚同批次变更）: %w", item.ep.WANPort, item.ep.Proto, dErr)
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
			return nil, fmt.Errorf("放行端口 %d/%s 失败（已回滚同批次已建规则）: %w", item.ep.WANPort, item.ep.Proto, cErr)
		}
		created = append(created, createdItem{
			ep:         item.ep,
			targetIP:   item.targetIP,
			targetPort: item.targetPort,
			replaceOld: item.replaceOld != nil,
			res:        res,
		})
	}

	if err := provider.ApplyChanges(ctx); err != nil {
		rollbackBatch()
		return nil, fmt.Errorf("应用路由器规则变更失败（已回滚 %d 条规则）: %w", len(created), err)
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
			rollbackBatch()
			return nil, uErr
		}
	}
	return rollbackBatch, nil
}

func (o *Orchestrator) cleanupExternalResources(ctx context.Context, svc *models.Service, excludeServiceID int64) {
	for rid, eps := range groupPortEndpointsByRouter(svc.ExposedPortEndpoints(), svc.RouterID) {
		_ = o.cleanupRouterPortsIfUnused(ctx, rid, eps, excludeServiceID)
	}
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
	return o.ResolveL7ListenPortFor(ctx, req.RouterID, req.WANPort, req.ID)
}

// ResolveL7ListenPortFor 按指定路由器 ID 与 WAN 端口解析有效 L7 本机监听端口（未配置复用时回退为 WANPort）
func (o *Orchestrator) ResolveL7ListenPortFor(ctx context.Context, routerID int64, wanPort int, excludeServiceID int64) int {
	settings, _ := o.store.GetSettings(ctx)
	if wanPort <= 0 && settings != nil {
		wanPort = settings.DefaultWANHTTPSPort
	}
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
				if refs, rErr := o.store.CountActiveServicesByPort(ctx, routerID, models.L4ProtoTCP, wanPort, excludeServiceID); rErr == nil && refs > 0 {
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
