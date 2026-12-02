package autoban

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"

	"homelab-portal/internal/config"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/router"
	"homelab-portal/internal/store"
)

const (
	nginxDebounceDelay = 1500 * time.Millisecond
	maxTrackerKeys     = 10000
	maxBanDuration     = 7 * 24 * time.Hour
)

// BanRequest 描述一次手动或自动触发的 IP 拉黑请求
type BanRequest struct {
	Target       string
	ReasonType   string
	ReasonDetail string
	Source       string
	TriggerCount int
	SamplePath   string
	DurationMin  int // <=0 时使用策略默认或规则默认时长
	Permanent    bool
	ActorName    string
	ActorIP      string
	Immediate    bool // true 时立即同步 Nginx（手动拉黑/解封），false 时走防抖合并（自动高频触发）
}

// SyncResult 描述一次全量双层防火墙同步对账结果
type SyncResult struct {
	ActiveCount  int                         `json:"active_count"`
	NginxSynced  bool                        `json:"nginx_synced"`
	NginxError   string                      `json:"nginx_error,omitempty"`
	RouterSynced bool                        `json:"router_synced"`
	RouterError  string                      `json:"router_error,omitempty"`
	RouterReport *router.BlacklistSyncReport `json:"router_report,omitempty"`
}

type prefixBan struct {
	prefix netip.Prefix
	record *models.BannedIP
}

type trackerBucket struct {
	hits []time.Time
}

// Manager 是自动拉黑核心引擎：负责行为评估、防误封保护、内存封禁表以及 Nginx / OPNsense 双层同步
type Manager struct {
	store         *store.Store
	cfg           *config.Config
	nginxMgr      *nginx.Manager
	routerFactory router.Factory

	mu             sync.RWMutex
	policy         *models.AutoBanPolicy
	activeExact    map[string]*models.BannedIP
	activePrefixes []prefixBan
	trackers       map[string]*trackerBucket
	nowFn          func() time.Time

	debounceMu    sync.Mutex
	debounceTimer *time.Timer
	closed        bool
}

// NewManager 创建自动拉黑引擎实例
func NewManager(st *store.Store, cfg *config.Config, nginxMgr *nginx.Manager, rf router.Factory) *Manager {
	return &Manager{
		store:         st,
		cfg:           cfg,
		nginxMgr:      nginxMgr,
		routerFactory: rf,
		policy:        models.DefaultAutoBanPolicy(),
		activeExact:   make(map[string]*models.BannedIP),
		trackers:      make(map[string]*trackerBucket),
		nowFn:         func() time.Time { return time.Now().UTC() },
	}
}

func (m *Manager) now() time.Time {
	if m != nil && m.nowFn != nil {
		return m.nowFn().UTC()
	}
	return time.Now().UTC()
}

// Close 停止防抖定时器，必要时在关闭前刷出待同步的 Nginx 黑名单
func (m *Manager) Close() {
	if m == nil {
		return
	}
	m.debounceMu.Lock()
	m.closed = true
	hadPending := false
	if m.debounceTimer != nil {
		hadPending = m.debounceTimer.Stop()
		m.debounceTimer = nil
	}
	m.debounceMu.Unlock()

	if hadPending {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = m.syncNginxOnly(ctx)
	}
}

// LoadFromStore 启动时从数据库加载策略与活跃黑名单并同步至内存和 Nginx
func (m *Manager) LoadFromStore(ctx context.Context) error {
	if m == nil || m.store == nil {
		return nil
	}
	policy, err := m.store.GetAutoBanPolicy(ctx)
	if err != nil {
		return err
	}
	_, _ = m.store.ExpireDueBans(ctx, m.now())
	active, err := m.store.ListActiveBannedIPs(ctx)
	if err != nil {
		return err
	}

	m.mu.Lock()
	m.policy = policy
	m.rebuildMemoryIndexLocked(active)
	m.mu.Unlock()

	if policy.EnforceNginx && m.nginxMgr != nil {
		_ = m.syncNginxOnly(ctx)
	}
	return nil
}

func (m *Manager) rebuildMemoryIndexLocked(active []models.BannedIP) {
	exact := make(map[string]*models.BannedIP, len(active))
	var prefixes []prefixBan
	for i := range active {
		rec := active[i]
		copied := rec
		if strings.Contains(rec.IP, "/") {
			if p, err := netip.ParsePrefix(rec.IP); err == nil && p.IsValid() {
				prefixes = append(prefixes, prefixBan{prefix: p.Masked(), record: &copied})
			}
		} else if a, err := netip.ParseAddr(rec.IP); err == nil && a.IsValid() {
			exact[a.Unmap().String()] = &copied
		}
	}
	m.activeExact = exact
	m.activePrefixes = prefixes
}

// GetPolicy 返回当前策略副本
func (m *Manager) GetPolicy(ctx context.Context) (*models.AutoBanPolicy, error) {
	if m.store != nil {
		p, err := m.store.GetAutoBanPolicy(ctx)
		if err == nil && p != nil {
			m.mu.Lock()
			m.policy = p
			m.mu.Unlock()
			copyP := *p
			return &copyP, nil
		}
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	copyP := *m.policy
	return &copyP, nil
}

// IsBlocked 判断指定 IP 是否被 Portal 黑名单层拦截（供最外层 Gin 中间件实时调用）
func (m *Manager) IsBlocked(ip string) (*models.BannedIP, bool) {
	if m == nil {
		return nil, false
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil || !addr.IsValid() {
		return nil, false
	}
	addr = addr.Unmap()
	now := m.now()

	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.policy == nil || !m.policy.Enabled || !m.policy.EnforcePortal {
		return nil, false
	}
	if rec, ok := m.activeExact[addr.String()]; ok {
		if rec.Permanent || rec.ExpiresAt == nil || rec.ExpiresAt.After(now) {
			cp := *rec
			return &cp, true
		}
	}
	for _, pb := range m.activePrefixes {
		if pb.prefix.Contains(addr) {
			if pb.record.Permanent || pb.record.ExpiresAt == nil || pb.record.ExpiresAt.After(now) {
				cp := *pb.record
				return &cp, true
			}
		}
	}
	return nil, false
}

// NormalizeBanTarget 校验并规范化单 IP 或 CIDR；同时限制过宽网段避免误杀公网大段地址
func NormalizeBanTarget(raw string) (normalized string, isCIDR bool, addr netip.Addr, prefix netip.Prefix, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false, netip.Addr{}, netip.Prefix{}, errors.New("IP 或 CIDR 不能为空")
	}
	if strings.Contains(s, "/") {
		p, pErr := netip.ParsePrefix(s)
		if pErr != nil || !p.IsValid() {
			return "", false, netip.Addr{}, netip.Prefix{}, fmt.Errorf("无效的 CIDR 网段 %q", raw)
		}
		a := p.Addr().Unmap()
		bits := p.Bits()
		if p.Addr().Is4In6() {
			bits -= 96
			if bits < 0 {
				bits = 0
			}
		}
		p = netip.PrefixFrom(a, bits).Masked()
		if a.Is4() && p.Bits() < 16 {
			return "", false, netip.Addr{}, netip.Prefix{}, errors.New("为防止误杀过大公网地址段，IPv4 CIDR 掩码不能宽于 /16")
		}
		if a.Is6() && p.Bits() < 48 {
			return "", false, netip.Addr{}, netip.Prefix{}, errors.New("为防止误杀过大公网地址段，IPv6 CIDR 掩码不能宽于 /48")
		}
		return p.String(), true, a, p, nil
	}
	a, aErr := netip.ParseAddr(s)
	if aErr != nil || !a.IsValid() {
		return "", false, netip.Addr{}, netip.Prefix{}, fmt.Errorf("无效的 IP 地址 %q", raw)
	}
	a = a.Unmap()
	return a.String(), false, a, netip.Prefix{}, nil
}

// IsProtectedIP 检查目标 IP/CIDR 是否受系统硬性防误封红线保护（LAN、白名单、Cloudflare、操作者自身等）
func (m *Manager) IsProtectedIP(ctx context.Context, target, actorIP string) (bool, string) {
	norm, isCIDR, addr, prefix, err := NormalizeBanTarget(target)
	if err != nil {
		return true, err.Error()
	}

	var allowCSV string
	if m.cfg != nil && len(m.cfg.AdminAllowCIDRs) > 0 {
		allowCSV = strings.Join(m.cfg.AdminAllowCIDRs, ",")
	}
	if m.store != nil {
		if settings, sErr := m.store.GetSettings(ctx); sErr == nil && settings != nil && strings.TrimSpace(settings.AdminAllowCIDRs) != "" {
			allowCSV = settings.AdminAllowCIDRs
		}
	}

	policy := m.currentPolicySnapshot()
	protectLAN := policy == nil || policy.ProtectLAN

	checkAddr := func(a netip.Addr) (bool, string) {
		a = a.Unmap()
		if a.IsLoopback() || a.IsUnspecified() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsMulticast() {
			return true, "禁止拉黑回环、链路本地或特殊保留地址"
		}
		if middleware.IsCloudflareIP(a.String()) {
			return true, "禁止拉黑 Cloudflare 边缘回源节点 IP，避免影响 CDN 正常回源"
		}
		if actorAddr, aErr := netip.ParseAddr(strings.TrimSpace(actorIP)); aErr == nil && actorAddr.Unmap() == a {
			return true, "禁止拉黑当前操作者自身 IP"
		}
		if protectLAN {
			if a.IsPrivate() || isCGNATAddr(a) || (allowCSV != "" && middleware.IsIPInCIDRCSV(a.String(), allowCSV)) {
				return true, "目标属于受保护的局域网或管理白名单网段"
			}
		}
		if policy != nil && strings.TrimSpace(policy.WhitelistCIDRs) != "" {
			if middleware.IsIPInCIDRCSV(a.String(), policy.WhitelistCIDRs) {
				return true, "目标命中全局自定义白名单"
			}
		}
		return false, ""
	}

	if !isCIDR {
		return checkAddr(addr)
	}

	// CIDR 场景：先检查代表地址，再检查是否与受保护网段重叠
	if protected, reason := checkAddr(prefix.Addr()); protected {
		return true, reason
	}
	if actorAddr, aErr := netip.ParseAddr(strings.TrimSpace(actorIP)); aErr == nil && prefix.Contains(actorAddr.Unmap()) {
		return true, "禁止拉黑包含当前操作者 IP 的网段"
	}
	if protectLAN {
		for _, pStr := range []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "::1/128", "fc00::/7"} {
			if ref, pErr := netip.ParsePrefix(pStr); pErr == nil && prefix.Overlaps(ref) {
				return true, "目标网段与受保护局域网网段重叠"
			}
		}
		if overlapsCSV(prefix, allowCSV) {
			return true, "目标网段与管理白名单网段重叠"
		}
	}
	if policy != nil && overlapsCSV(prefix, policy.WhitelistCIDRs) {
		return true, "目标网段与自定义白名单网段重叠"
	}
	_ = norm
	return false, ""
}

func overlapsCSV(target netip.Prefix, csv string) bool {
	for _, raw := range strings.Split(csv, ",") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if p, err := netip.ParsePrefix(entry); err == nil && target.Overlaps(p) {
				return true
			}
		} else if a, err := netip.ParseAddr(entry); err == nil && target.Contains(a.Unmap()) {
			return true
		}
	}
	return false
}

func isCGNATAddr(addr netip.Addr) bool {
	if !addr.Is4() {
		return false
	}
	return netip.MustParsePrefix("100.64.0.0/10").Contains(addr)
}

func (m *Manager) currentPolicySnapshot() *models.AutoBanPolicy {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.policy == nil {
		return models.DefaultAutoBanPolicy()
	}
	cp := *m.policy
	return &cp
}

// BanIP 执行单 IP / CIDR 拉黑：校验、防误封、累犯加倍、落库、刷新内存、同步 Nginx 与路由器
func (m *Manager) BanIP(ctx context.Context, req BanRequest) (*models.BannedIP, error) {
	normIP, _, _, _, err := NormalizeBanTarget(req.Target)
	if err != nil {
		return nil, err
	}
	if protected, reason := m.IsProtectedIP(ctx, normIP, req.ActorIP); protected {
		return nil, errors.New(reason)
	}

	policy := m.currentPolicySnapshot()
	now := m.now()

	var existing *models.BannedIP
	if m.store != nil {
		if rec, gErr := m.store.GetBannedIPByIP(ctx, normIP); gErr == nil {
			existing = rec
		}
	}

	offenseCount := 1
	if existing != nil {
		if existing.Status == models.BanStatusActive {
			offenseCount = existing.OffenseCount
			if offenseCount <= 0 {
				offenseCount = 1
			}
		} else if existing.UpdatedAt.After(now.Add(-24 * time.Hour)) {
			offenseCount = existing.OffenseCount + 1
		} else {
			offenseCount = 1
		}
	}

	durationMin := req.DurationMin
	if !req.Permanent && durationMin <= 0 {
		durationMin = policy.DefaultBanMinutes
		if durationMin <= 0 {
			durationMin = 60
		}
	}

	var expiresAt *time.Time
	if !req.Permanent {
		dur := time.Duration(durationMin) * time.Minute
		if req.ReasonType != models.BanReasonManual && policy.EscalationEnabled && offenseCount > 1 {
			shift := offenseCount - 1
			if shift > 4 {
				shift = 4
			}
			dur = dur * (1 << shift)
			if dur > maxBanDuration {
				dur = maxBanDuration
			}
		}
		exp := now.Add(dur)
		expiresAt = &exp
	}

	reasonType := strings.TrimSpace(req.ReasonType)
	if reasonType == "" {
		reasonType = models.BanReasonManual
	}
	source := strings.TrimSpace(req.Source)
	if source == "" {
		source = "portal"
	}
	bannedBy := strings.TrimSpace(req.ActorName)
	if bannedBy == "" {
		bannedBy = "auto-ban"
	}
	triggerCnt := req.TriggerCount
	if triggerCnt <= 0 {
		triggerCnt = 1
	}

	rec := &models.BannedIP{
		IP:           normIP,
		Status:       models.BanStatusActive,
		ReasonType:   reasonType,
		ReasonDetail: strings.TrimSpace(req.ReasonDetail),
		Source:       source,
		TriggerCount: triggerCnt,
		OffenseCount: offenseCount,
		SamplePath:   strings.TrimSpace(req.SamplePath),
		Permanent:    req.Permanent,
		ExpiresAt:    expiresAt,
		BannedBy:     bannedBy,
	}

	if m.store != nil {
		if err := m.store.UpsertBannedIP(ctx, rec); err != nil {
			return nil, err
		}
		m.store.RecordAudit(ctx, 0, bannedBy, "autoban.ban", "ip", normIP, req.ActorIP, models.AuditSuccess, map[string]any{
			"reason_type":   rec.ReasonType,
			"reason_detail": rec.ReasonDetail,
			"permanent":     rec.Permanent,
			"expires_at":    rec.ExpiresAt,
			"offense_count": rec.OffenseCount,
		})
	}

	m.refreshMemoryFromStoreOrAdd(ctx, rec)

	if policy.EnforceNginx && m.nginxMgr != nil {
		if req.Immediate {
			if err := m.syncNginxOnly(ctx); err == nil {
				rec.NginxSynced = true
			}
		} else {
			m.scheduleNginxSync()
		}
	}

	if policy.EnforceRouter && m.routerFactory != nil {
		if req.Immediate {
			m.syncRouterAddSingle(ctx, policy, rec)
		} else {
			recCopy := *rec
			go func() {
				bgCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				m.syncRouterAddSingle(bgCtx, policy, &recCopy)
			}()
		}
	}

	return rec, nil
}

func (m *Manager) refreshMemoryFromStoreOrAdd(ctx context.Context, added *models.BannedIP) {
	if m.store != nil {
		if active, err := m.store.ListActiveBannedIPs(ctx); err == nil {
			m.mu.Lock()
			m.rebuildMemoryIndexLocked(active)
			m.mu.Unlock()
			return
		}
	}
	if added == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	copied := *added
	if strings.Contains(added.IP, "/") {
		if p, err := netip.ParsePrefix(added.IP); err == nil {
			m.activePrefixes = append(m.activePrefixes, prefixBan{prefix: p.Masked(), record: &copied})
		}
	} else {
		m.activeExact[added.IP] = &copied
	}
}

// UnbanIP 手动解封指定记录并同步移除 Portal、Nginx 与路由器拦截
func (m *Manager) UnbanIP(ctx context.Context, id int64, actorName, actorIP string) (*models.BannedIP, error) {
	if m.store == nil {
		return nil, errors.New("存储未初始化")
	}
	rec, err := m.store.UnbanIP(ctx, id, actorName)
	if err != nil {
		return nil, err
	}
	if active, lErr := m.store.ListActiveBannedIPs(ctx); lErr == nil {
		m.mu.Lock()
		m.rebuildMemoryIndexLocked(active)
		m.mu.Unlock()
	}

	policy := m.currentPolicySnapshot()
	if policy.EnforceNginx && m.nginxMgr != nil {
		_ = m.syncNginxOnly(ctx)
	}
	if policy.EnforceRouter && m.routerFactory != nil {
		_ = m.syncRouterRemoveSingle(ctx, policy, rec.IP)
	}

	m.store.RecordAudit(ctx, 0, actorName, "autoban.unban", "ip", rec.IP, actorIP, models.AuditSuccess, nil)
	return rec, nil
}

// DeleteBan 删除指定历史记录；若原为 active，同步撤除各层拦截
func (m *Manager) DeleteBan(ctx context.Context, id int64, actorName, actorIP string) error {
	if m.store == nil {
		return errors.New("存储未初始化")
	}
	existing, err := m.store.GetBannedIPByID(ctx, id)
	if err != nil {
		return err
	}
	if err := m.store.DeleteBannedIP(ctx, id); err != nil {
		return err
	}

	if active, lErr := m.store.ListActiveBannedIPs(ctx); lErr == nil {
		m.mu.Lock()
		m.rebuildMemoryIndexLocked(active)
		m.mu.Unlock()
	}

	policy := m.currentPolicySnapshot()
	if existing.Status == models.BanStatusActive {
		if policy.EnforceNginx && m.nginxMgr != nil {
			_ = m.syncNginxOnly(ctx)
		}
		if policy.EnforceRouter && m.routerFactory != nil {
			_ = m.syncRouterRemoveSingle(ctx, policy, existing.IP)
		}
	}

	m.store.RecordAudit(ctx, 0, actorName, "autoban.delete", "ip", existing.IP, actorIP, models.AuditSuccess, nil)
	return nil
}

// UpdatePolicy 校验并更新全局自动拉黑与联动策略，同时按需生效 Nginx / 路由器配置
func (m *Manager) UpdatePolicy(ctx context.Context, next *models.AutoBanPolicy, actorName, actorIP string) (*models.AutoBanPolicy, error) {
	if next == nil {
		return nil, errors.New("策略配置不能为空")
	}
	aliasName, err := router.ValidateAliasName(next.RouterAliasName)
	if err != nil {
		return nil, err
	}
	next.RouterAliasName = aliasName

	if next.DefaultBanMinutes <= 0 {
		next.DefaultBanMinutes = 60
	}
	normalizeRule := func(winSec, thresh, banMin *int, defWin, defThresh, defBan int) {
		if *winSec < 10 {
			*winSec = defWin
		}
		if *thresh < 1 {
			*thresh = defThresh
		}
		if *banMin < 1 {
			*banMin = defBan
		}
	}
	normalizeRule(&next.AuthBruteWindowSec, &next.AuthBruteThreshold, &next.AuthBruteBanMinutes, 300, 8, 60)
	normalizeRule(&next.AdminProbeWindowSec, &next.AdminProbeThreshold, &next.AdminProbeBanMinutes, 300, 5, 180)
	normalizeRule(&next.VulnScanWindowSec, &next.VulnScanThreshold, &next.VulnScanBanMinutes, 300, 5, 720)
	normalizeRule(&next.ErrorBurstWindowSec, &next.ErrorBurstThreshold, &next.ErrorBurstBanMinutes, 60, 40, 60)

	if strings.TrimSpace(next.VulnScanPatterns) == "" {
		next.VulnScanPatterns = models.DefaultVulnScanPatterns
	}

	// 校验自定义白名单 CIDR 格式
	if strings.TrimSpace(next.WhitelistCIDRs) != "" {
		for _, raw := range strings.Split(next.WhitelistCIDRs, ",") {
			item := strings.TrimSpace(raw)
			if item == "" {
				continue
			}
			if strings.Contains(item, "/") {
				if _, pErr := netip.ParsePrefix(item); pErr != nil {
					return nil, fmt.Errorf("自定义白名单网段 %q 格式无效", item)
				}
			} else if _, aErr := netip.ParseAddr(item); aErr != nil {
				return nil, fmt.Errorf("自定义白名单 IP %q 格式无效", item)
			}
		}
	}

	if m.store != nil {
		if err := m.store.SaveAutoBanPolicy(ctx, next); err != nil {
			return nil, err
		}
		m.store.RecordAudit(ctx, 0, actorName, "autoban.policy_update", "auto_ban_policy", "1", actorIP, models.AuditSuccess, next)
	}

	m.mu.Lock()
	m.policy = next
	m.mu.Unlock()

	if m.nginxMgr != nil {
		if next.Enabled && next.EnforceNginx {
			_ = m.syncNginxOnly(ctx)
		} else {
			_ = m.nginxMgr.RemoveBlacklist(ctx)
			if m.store != nil {
				_ = m.store.UpdateAllActiveNginxSyncState(ctx, false)
			}
		}
	}
	return next, nil
}

// RecordAuthFailure 记录一次登录或 2FA 失败事件，达到阈值则触发自动拉黑
func (m *Manager) RecordAuthFailure(ctx context.Context, ip, username, detail string) {
	if m == nil {
		return
	}
	policy := m.currentPolicySnapshot()
	if !policy.Enabled || !policy.AuthBruteEnabled {
		return
	}
	norm, isCIDR, _, _, err := NormalizeBanTarget(ip)
	if err != nil || isCIDR {
		return
	}
	if protected, _ := m.IsProtectedIP(ctx, norm, ""); protected {
		return
	}

	count := m.recordHit("auth:"+norm, m.now(), time.Duration(policy.AuthBruteWindowSec)*time.Second)
	if count < policy.AuthBruteThreshold {
		return
	}
	m.clearTracker("auth:" + norm)
	msg := fmt.Sprintf("登录/2FA 在 %d 秒内连续失败 %d 次", policy.AuthBruteWindowSec, count)
	if strings.TrimSpace(detail) != "" {
		msg += "（" + detail + "）"
	}
	_, _ = m.BanIP(ctx, BanRequest{
		Target:       norm,
		ReasonType:   models.BanReasonAuthBrute,
		ReasonDetail: msg,
		Source:       models.AccessLogSourcePortal,
		TriggerCount: count,
		SamplePath:   "/api/auth/login (" + strings.TrimSpace(username) + ")",
		DurationMin:  policy.AuthBruteBanMinutes,
		ActorName:    "auto-ban",
		Immediate:    false,
	})
}

// RecordAdminProbe 记录公网 IP 越权试探管理后台事件（触发 LAN Guard 403/404）
func (m *Manager) RecordAdminProbe(ctx context.Context, ip, reqPath string) {
	if m == nil {
		return
	}
	policy := m.currentPolicySnapshot()
	if !policy.Enabled || !policy.AdminProbeEnabled {
		return
	}
	norm, isCIDR, _, _, err := NormalizeBanTarget(ip)
	if err != nil || isCIDR {
		return
	}
	if protected, _ := m.IsProtectedIP(ctx, norm, ""); protected {
		return
	}

	count := m.recordHit("probe:"+norm, m.now(), time.Duration(policy.AdminProbeWindowSec)*time.Second)
	if count < policy.AdminProbeThreshold {
		return
	}
	m.clearTracker("probe:" + norm)
	_, _ = m.BanIP(ctx, BanRequest{
		Target:       norm,
		ReasonType:   models.BanReasonAdminProbe,
		ReasonDetail: fmt.Sprintf("公网来源在 %d 秒内越权探测管理面 %d 次", policy.AdminProbeWindowSec, count),
		Source:       models.AccessLogSourcePortal,
		TriggerCount: count,
		SamplePath:   reqPath,
		DurationMin:  policy.AdminProbeBanMinutes,
		ActorName:    "auto-ban",
		Immediate:    false,
	})
}

// EvaluateAccessLogs 评估刚采集入库的 Nginx 访问日志，识别漏洞路径扫描与高频异常请求
func (m *Manager) EvaluateAccessLogs(ctx context.Context, entries []models.AccessLog) {
	if m == nil || len(entries) == 0 {
		return
	}
	policy := m.currentPolicySnapshot()
	if !policy.Enabled || (!policy.VulnScanEnabled && !policy.ErrorBurstEnabled) {
		return
	}

	now := m.now()
	maxWinSec := policy.VulnScanWindowSec
	if policy.ErrorBurstWindowSec > maxWinSec {
		maxWinSec = policy.ErrorBurstWindowSec
	}
	staleCutoff := now.Add(-time.Duration(maxWinSec)*time.Second - 2*time.Minute)

	patterns := parseVulnPatterns(policy.VulnScanPatterns)
	vulnTriggered := make(map[string]struct{})
	burstTriggered := make(map[string]struct{})

	for _, e := range entries {
		if e.Source != models.AccessLogSourceNginx || e.IsLAN {
			continue
		}
		ts := e.CreatedAt.UTC()
		if ts.IsZero() {
			ts = now
		}
		if ts.Before(staleCutoff) {
			continue
		}
		if e.StatusCode < 400 {
			continue
		}

		norm, isCIDR, _, _, err := NormalizeBanTarget(e.ClientIP)
		if err != nil || isCIDR {
			continue
		}
		if _, blocked := m.IsBlocked(norm); blocked {
			continue
		}

		// 1. 漏洞路径扫描检测（4xx + 命中高危扫描路径）
		if policy.VulnScanEnabled && e.StatusCode >= 400 && e.StatusCode < 500 && matchesVulnPattern(e.Path, patterns) {
			if _, done := vulnTriggered[norm]; !done {
				if protected, _ := m.IsProtectedIP(ctx, norm, ""); !protected {
					cnt := m.recordHit("vuln:"+norm, ts, time.Duration(policy.VulnScanWindowSec)*time.Second)
					if cnt >= policy.VulnScanThreshold {
						vulnTriggered[norm] = struct{}{}
						m.clearTracker("vuln:" + norm)
						_, _ = m.BanIP(ctx, BanRequest{
							Target:       norm,
							ReasonType:   models.BanReasonVulnScan,
							ReasonDetail: fmt.Sprintf("在 %d 秒内命中高危漏洞路径扫描 %d 次", policy.VulnScanWindowSec, cnt),
							Source:       models.AccessLogSourceNginx,
							TriggerCount: cnt,
							SamplePath:   e.Path,
							DurationMin:  policy.VulnScanBanMinutes,
							ActorName:    "auto-ban",
							Immediate:    false,
						})
						continue
					}
				}
			}
		}

		// 2. 单 IP 高频 4xx/5xx 异常请求检测
		if policy.ErrorBurstEnabled {
			if _, done := burstTriggered[norm]; !done {
				if protected, _ := m.IsProtectedIP(ctx, norm, ""); !protected {
					cnt := m.recordHit("burst:"+norm, ts, time.Duration(policy.ErrorBurstWindowSec)*time.Second)
					if cnt >= policy.ErrorBurstThreshold {
						burstTriggered[norm] = struct{}{}
						m.clearTracker("burst:" + norm)
						_, _ = m.BanIP(ctx, BanRequest{
							Target:       norm,
							ReasonType:   models.BanReasonErrorBurst,
							ReasonDetail: fmt.Sprintf("在 %d 秒内产生 %d 次异常状态请求 (HTTP %d)", policy.ErrorBurstWindowSec, cnt, e.StatusCode),
							Source:       models.AccessLogSourceNginx,
							TriggerCount: cnt,
							SamplePath:   e.Path,
							DurationMin:  policy.ErrorBurstBanMinutes,
							ActorName:    "auto-ban",
							Immediate:    false,
						})
					}
				}
			}
		}
	}
}

func parseVulnPatterns(csv string) []string {
	parts := strings.Split(csv, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		s := strings.ToLower(strings.TrimSpace(p))
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func matchesVulnPattern(reqPath string, patterns []string) bool {
	lower := strings.ToLower(strings.TrimSpace(reqPath))
	if lower == "" {
		return false
	}
	for _, pat := range patterns {
		if strings.Contains(lower, pat) {
			return true
		}
	}
	return false
}

func (m *Manager) recordHit(key string, ts time.Time, window time.Duration) int {
	if window <= 0 {
		window = 60 * time.Second
	}
	cutoff := ts.Add(-window)

	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.trackers) >= maxTrackerKeys {
		// 容量保护：清理已空或最老桶
		for k, b := range m.trackers {
			pruned := pruneHits(b.hits, m.now().Add(-15*time.Minute))
			if len(pruned) == 0 {
				delete(m.trackers, k)
			} else {
				b.hits = pruned
			}
		}
		if len(m.trackers) >= maxTrackerKeys {
			for k := range m.trackers {
				delete(m.trackers, k)
				break
			}
		}
	}

	b, ok := m.trackers[key]
	if !ok {
		b = &trackerBucket{}
		m.trackers[key] = b
	}
	b.hits = append(pruneHits(b.hits, cutoff), ts)
	return len(b.hits)
}

func (m *Manager) clearTracker(key string) {
	m.mu.Lock()
	delete(m.trackers, key)
	m.mu.Unlock()
}

func pruneHits(hits []time.Time, cutoff time.Time) []time.Time {
	if len(hits) == 0 {
		return hits
	}
	kept := hits[:0]
	for _, t := range hits {
		if !t.Before(cutoff) {
			kept = append(kept, t)
		}
	}
	return kept
}

// ExpireAndCleanup 到期自动解封并清理过期追踪桶
func (m *Manager) ExpireAndCleanup(ctx context.Context) int {
	if m == nil || m.store == nil {
		return 0
	}
	expired, err := m.store.ExpireDueBans(ctx, m.now())
	if err == nil && len(expired) > 0 {
		if active, lErr := m.store.ListActiveBannedIPs(ctx); lErr == nil {
			m.mu.Lock()
			m.rebuildMemoryIndexLocked(active)
			m.mu.Unlock()
		}
		policy := m.currentPolicySnapshot()
		if policy.EnforceNginx && m.nginxMgr != nil {
			_ = m.syncNginxOnly(ctx)
		}
		if policy.EnforceRouter && m.routerFactory != nil {
			for _, item := range expired {
				_ = m.syncRouterRemoveSingle(ctx, policy, item.IP)
			}
		}
	}

	// 顺带清理 30 分钟内无活动的时间窗口桶
	staleCutoff := m.now().Add(-30 * time.Minute)
	m.mu.Lock()
	for k, b := range m.trackers {
		pruned := pruneHits(b.hits, staleCutoff)
		if len(pruned) == 0 {
			delete(m.trackers, k)
		} else {
			b.hits = pruned
		}
	}
	m.mu.Unlock()

	return len(expired)
}

func (m *Manager) scheduleNginxSync() {
	m.debounceMu.Lock()
	defer m.debounceMu.Unlock()
	if m.closed {
		return
	}
	if m.debounceTimer != nil {
		return
	}
	m.debounceTimer = time.AfterFunc(nginxDebounceDelay, func() {
		m.debounceMu.Lock()
		m.debounceTimer = nil
		closed := m.closed
		m.debounceMu.Unlock()
		if closed {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = m.syncNginxOnly(ctx)
	})
}

func (m *Manager) activeIPStrings(ctx context.Context) ([]string, error) {
	if m.store != nil {
		active, err := m.store.ListActiveBannedIPs(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(active))
		for _, item := range active {
			out = append(out, item.IP)
		}
		return out, nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]string, 0, len(m.activeExact)+len(m.activePrefixes))
	for ip := range m.activeExact {
		out = append(out, ip)
	}
	for _, p := range m.activePrefixes {
		out = append(out, p.prefix.String())
	}
	return out, nil
}

func (m *Manager) syncNginxOnly(ctx context.Context) error {
	if m.nginxMgr == nil {
		return nil
	}
	policy := m.currentPolicySnapshot()
	if !policy.Enabled || !policy.EnforceNginx {
		return m.nginxMgr.RemoveBlacklist(ctx)
	}
	ips, err := m.activeIPStrings(ctx)
	if err != nil {
		return err
	}
	if err := m.nginxMgr.SyncBlacklist(ctx, ips); err != nil {
		return err
	}
	if m.store != nil {
		_ = m.store.UpdateAllActiveNginxSyncState(ctx, true)
	}
	return nil
}

func (m *Manager) resolveBlacklistRouter(ctx context.Context, routerID int64) (*models.RouterConfig, router.BlacklistProvider, error) {
	if m.store == nil || m.routerFactory == nil {
		return nil, nil, errors.New("路由器联动模块未初始化")
	}
	var cfg *models.RouterConfig
	var err error
	if routerID > 0 {
		cfg, err = m.store.GetRouterConfig(ctx, routerID)
	} else {
		cfg, err = m.store.GetDefaultEnabledRouter(ctx)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("未找到可用的路由器配置: %w", err)
	}
	if !cfg.Enabled {
		return nil, nil, fmt.Errorf("路由器「%s」未启用", cfg.Name)
	}
	prov, err := m.routerFactory.Build(cfg)
	if err != nil {
		return nil, nil, err
	}
	bp, ok := prov.(router.BlacklistProvider)
	if !ok {
		return nil, nil, fmt.Errorf("路由器驱动 %q 暂不支持防火墙黑名单联动", cfg.Type)
	}
	return cfg, bp, nil
}

func (m *Manager) syncRouterAddSingle(ctx context.Context, policy *models.AutoBanPolicy, rec *models.BannedIP) {
	if rec == nil || !policy.Enabled || !policy.EnforceRouter {
		return
	}
	cfg, bp, err := m.resolveBlacklistRouter(ctx, policy.RouterID)
	if err != nil {
		if m.store != nil {
			_ = m.store.UpdateBanSyncState(ctx, rec.ID, rec.NginxSynced, false, err.Error())
		}
		rec.RouterSyncError = err.Error()
		return
	}
	aliasName := policy.RouterAliasName
	if _, _, err := bp.EnsureBlacklistRule(ctx, aliasName, cfg.WANInterface); err != nil {
		if m.store != nil {
			_ = m.store.UpdateBanSyncState(ctx, rec.ID, rec.NginxSynced, false, err.Error())
		}
		rec.RouterSyncError = err.Error()
		return
	}
	if err := bp.AddBlacklistIP(ctx, aliasName, rec.IP); err != nil {
		if m.store != nil {
			_ = m.store.UpdateBanSyncState(ctx, rec.ID, rec.NginxSynced, false, err.Error())
		}
		rec.RouterSyncError = err.Error()
		return
	}
	rec.RouterSynced = true
	rec.RouterSyncError = ""
	if m.store != nil {
		_ = m.store.UpdateBanSyncState(ctx, rec.ID, rec.NginxSynced, true, "")
	}
}

func (m *Manager) syncRouterRemoveSingle(ctx context.Context, policy *models.AutoBanPolicy, ip string) error {
	if !policy.EnforceRouter {
		return nil
	}
	_, bp, err := m.resolveBlacklistRouter(ctx, policy.RouterID)
	if err != nil {
		return err
	}
	return bp.RemoveBlacklistIP(ctx, policy.RouterAliasName, ip)
}

// SyncAll 执行一次全量双层防火墙同步（Nginx + OPNsense 差集对账）
func (m *Manager) SyncAll(ctx context.Context, actorName, actorIP string) (*SyncResult, error) {
	if m == nil {
		return nil, errors.New("自动拉黑引擎未初始化")
	}
	policy, err := m.GetPolicy(ctx)
	if err != nil {
		return nil, err
	}
	_, _ = m.store.ExpireDueBans(ctx, m.now())
	active, err := m.store.ListActiveBannedIPs(ctx)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.rebuildMemoryIndexLocked(active)
	m.mu.Unlock()

	ips := make([]string, 0, len(active))
	for _, item := range active {
		ips = append(ips, item.IP)
	}

	res := &SyncResult{ActiveCount: len(ips)}

	if policy.Enabled && policy.EnforceNginx && m.nginxMgr != nil {
		if err := m.nginxMgr.SyncBlacklist(ctx, ips); err != nil {
			res.NginxError = err.Error()
		} else {
			res.NginxSynced = true
			_ = m.store.UpdateAllActiveNginxSyncState(ctx, true)
		}
	} else if m.nginxMgr != nil {
		_ = m.nginxMgr.RemoveBlacklist(ctx)
		_ = m.store.UpdateAllActiveNginxSyncState(ctx, false)
	}

	if policy.Enabled && policy.EnforceRouter && m.routerFactory != nil {
		cfg, bp, rErr := m.resolveBlacklistRouter(ctx, policy.RouterID)
		if rErr != nil {
			res.RouterError = rErr.Error()
			_ = m.store.UpdateAllActiveRouterSyncState(ctx, false, rErr.Error())
		} else {
			report, sErr := bp.SyncBlacklistIPs(ctx, policy.RouterAliasName, cfg.WANInterface, ips)
			res.RouterReport = report
			if sErr != nil {
				res.RouterError = sErr.Error()
				_ = m.store.UpdateAllActiveRouterSyncState(ctx, false, sErr.Error())
			} else {
				res.RouterSynced = true
				_ = m.store.UpdateAllActiveRouterSyncState(ctx, true, "")
			}
		}
	}

	if actorName != "" {
		m.store.RecordAudit(ctx, 0, actorName, "autoban.sync", "auto_ban_policy", "1", actorIP, models.AuditSuccess, res)
	}
	return res, nil
}

// ReconcileRouterIfEnabled 在后台周期巡检时静默将活跃黑名单对账到 OPNsense（防止路由器重启丢失内存 PF Table）
func (m *Manager) ReconcileRouterIfEnabled(ctx context.Context) {
	if m == nil || m.store == nil || m.routerFactory == nil {
		return
	}
	policy := m.currentPolicySnapshot()
	if !policy.Enabled || !policy.EnforceRouter {
		return
	}
	cfg, bp, err := m.resolveBlacklistRouter(ctx, policy.RouterID)
	if err != nil {
		return
	}
	ips, err := m.activeIPStrings(ctx)
	if err != nil {
		return
	}
	if _, sErr := bp.SyncBlacklistIPs(ctx, policy.RouterAliasName, cfg.WANInterface, ips); sErr != nil {
		_ = m.store.UpdateAllActiveRouterSyncState(ctx, false, sErr.Error())
	} else {
		_ = m.store.UpdateAllActiveRouterSyncState(ctx, true, "")
	}
}

// TestAndInitRouter 检查路由器黑名单权限并初始化托管 Alias 与阻断规则
func (m *Manager) TestAndInitRouter(ctx context.Context, routerID int64, aliasName string) (string, string, error) {
	cleanAlias, err := router.ValidateAliasName(aliasName)
	if err != nil {
		return "", "", err
	}
	cfg, bp, err := m.resolveBlacklistRouter(ctx, routerID)
	if err != nil {
		return "", "", err
	}
	return bp.EnsureBlacklistRule(ctx, cleanAlias, cfg.WANInterface)
}
