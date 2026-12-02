package models

import (
	"strconv"
	"strings"
	"time"
)

// 用户角色常量
const (
	RoleAdmin  = "admin"
	RoleMember = "member"
)

// 服务可见性级别
const (
	VisibilityPublic = "public"
	VisibilityMember = "member"
	VisibilityAdmin  = "admin"
)

// 服务代理协议类型
const (
	ProtocolL7 = "l7"
	ProtocolL4 = "l4"
)

// L4 传输层协议
const (
	L4ProtoTCP    = "tcp"
	L4ProtoUDP    = "udp"
	L4ProtoTCPUDP = "tcp/udp"
)

// 服务编排状态
const (
	ServiceStatusDraft    = "draft"
	ServiceStatusRunning  = "running"
	ServiceStatusDisabled = "disabled"
	ServiceStatusError    = "error"
	ServiceStatusDrift    = "drift"
)

// 服务健康检查状态
const (
	HealthUnknown = "unknown"
	HealthOnline  = "online"
	HealthOffline = "offline"
)

// 路由器类型
const (
	RouterTypeOPNsense = "opnsense"
	RouterTypeOpenWrt  = "openwrt"
)

// 托管规则同步状态
const (
	RuleSyncSynced         = "synced"
	RuleSyncDrift          = "drift"
	RuleSyncPendingCleanup = "pending_cleanup"
	RuleSyncError          = "error"
)

// 审计日志状态
const (
	AuditSuccess = "success"
	AuditFailed  = "failed"
)

// 访问日志来源
const (
	AccessLogSourcePortal = "portal"
	AccessLogSourceNginx  = "nginx"
)

// User 用户账号模型
type User struct {
	ID                int64     `json:"id"`
	Username          string    `json:"username"`
	DisplayName       string    `json:"display_name"`
	Email             string    `json:"email"`
	EmailVerified     bool      `json:"email_verified"`
	PasswordHash      string    `json:"-"`
	Role              string    `json:"role"`
	TOTPSecretEnc     string    `json:"-"`
	TOTPEnabled       bool      `json:"totp_enabled"`
	RecoveryCodesJSON string    `json:"-"`
	Enabled           bool      `json:"enabled"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// 邮件验证码用途常量
const (
	VerifyPurposeRegister      = "register"
	VerifyPurposeResetPassword = "reset_password"
)

// EmailVerificationCode 邮箱一次性验证码记录
type EmailVerificationCode struct {
	ID        int64      `json:"id"`
	Email     string     `json:"email"`
	Purpose   string     `json:"purpose"`
	CodeHash  string     `json:"-"`
	ClientIP  string     `json:"client_ip"`
	Attempts  int        `json:"attempts"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedAt    *time.Time `json:"used_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// Session 登录会话模型
type Session struct {
	TokenHash  string    `json:"-"`
	UserID     int64     `json:"user_id"`
	Pending2FA bool      `json:"pending_2fa"`
	ClientIP   string    `json:"client_ip"`
	UserAgent  string    `json:"user_agent"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
}

// SystemSettings 全局系统配置
type SystemSettings struct {
	SiteTitle                      string `json:"site_title"`
	DDNSDomain                     string `json:"ddns_domain"`
	DefaultWANHTTPSPort            int    `json:"default_wan_https_port"`
	HostLANIP                      string `json:"host_lan_ip"`
	LANProbeEnabled                bool   `json:"lan_probe_enabled"`
	AdminLANOnly                   bool   `json:"admin_lan_only"`
	AdminAllowCIDRs                string `json:"admin_allow_cidrs"`
	AdminDenyStatus                int    `json:"admin_deny_status"`
	ACMEEmail                      string `json:"acme_email"`
	ACMECA                         string `json:"acme_ca"`
	DefaultDNSCredentialID         int64  `json:"default_dns_credential_id"`
	DefaultPortalNavJSON           string `json:"default_portal_nav_json,omitempty"`
	RegistrationEnabled            bool   `json:"registration_enabled"`
	RegistrationRequireEmailVerify bool   `json:"registration_require_email_verify"`
	PasswordResetEnabled           bool   `json:"password_reset_enabled"`
	SMTPEnabled                    bool   `json:"smtp_enabled"`
	SMTPHost                       string `json:"smtp_host"`
	SMTPPort                       int    `json:"smtp_port"`
	SMTPEncryption                 string `json:"smtp_encryption"`
	SMTPUsername                   string `json:"smtp_username"`
	SMTPPasswordEnc                string `json:"-"`
	HasSMTPPassword                bool   `json:"has_smtp_password"`
	SMTPFromEmail                  string `json:"smtp_from_email"`
	SMTPFromName                   string `json:"smtp_from_name"`
	SMTPSkipTLSVerify              bool   `json:"smtp_skip_tls_verify"`
}

// IsSMTPReady 判断是否已开启并配置了可用的 SMTP 发信参数
func (s *SystemSettings) IsSMTPReady() bool {
	if s == nil || !s.SMTPEnabled {
		return false
	}
	if strings.TrimSpace(s.SMTPHost) == "" {
		return false
	}
	return strings.TrimSpace(s.SMTPFromEmail) != "" || strings.TrimSpace(s.SMTPUsername) != ""
}

// DNSCredential DNS-01 凭证（config_enc 密文仅在后端解密使用）
type DNSCredential struct {
	ID           int64             `json:"id"`
	Name         string            `json:"name"`
	Provider     string            `json:"provider"`
	ConfigEnc    string            `json:"-"`
	ConfigMasked map[string]string `json:"config_masked"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// Certificate SSL 证书元数据
type Certificate struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	DomainsJSON     string     `json:"-"`
	Domains         []string   `json:"domains"`
	DNSCredentialID int64      `json:"dns_credential_id"`
	CAProvider      string     `json:"ca_provider"`
	CertPath        string     `json:"cert_path"`
	KeyPath         string     `json:"key_path"`
	Issuer          string     `json:"issuer"`
	ExpiresAt       *time.Time `json:"expires_at"`
	AutoRenew       bool       `json:"auto_renew"`
	Status          string     `json:"status"`
	LastError       string     `json:"last_error"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// RouterConfig 路由器连接配置
type RouterConfig struct {
	ID                 int64      `json:"id"`
	Name               string     `json:"name"`
	Type               string     `json:"type"`
	Endpoint           string     `json:"endpoint"`
	AuthEnc            string     `json:"-"`
	AuthMasked         string     `json:"auth_masked"`
	WANInterface       string     `json:"wan_interface"`
	InsecureSkipVerify bool       `json:"insecure_skip_verify"`
	Enabled            bool       `json:"enabled"`
	IsDefault          bool       `json:"is_default"`
	LastSyncAt         *time.Time `json:"last_sync_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// ServicePortMapping 描述同一应用附加的多端口映射条目（支持 L4 多端口及 L7+L4 混合暴露）
type ServicePortMapping struct {
	Label        string `json:"label,omitempty"`
	Proto        string `json:"proto"`
	WANPort      int    `json:"wan_port"`
	ListenPort   int    `json:"listen_port,omitempty"`
	UpstreamHost string `json:"upstream_host,omitempty"`
	UpstreamPort int    `json:"upstream_port"`
}

// L7 路径匹配模式常量
const (
	PathMatchPrefix       = "prefix"
	PathMatchExact        = "exact"
	PathMatchPreferPrefix = "prefer_prefix"
)

// NormalizePathMatchType 规范化 L7 路径匹配类型
func NormalizePathMatchType(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case PathMatchExact, "=":
		return PathMatchExact
	case PathMatchPreferPrefix, "^~":
		return PathMatchPreferPrefix
	default:
		return PathMatchPrefix
	}
}

// ServicePathRoute 描述 L7 应用的子路径反代规则（如 /ws/id -> 192.168.10.186:21118）
type ServicePathRoute struct {
	Label            string `json:"label,omitempty"`
	Path             string `json:"path"`
	MatchType        string `json:"match_type,omitempty"`
	UpstreamScheme   string `json:"upstream_scheme,omitempty"`
	UpstreamHost     string `json:"upstream_host,omitempty"`
	UpstreamPort     int    `json:"upstream_port"`
	StripPrefix      bool   `json:"strip_prefix,omitempty"`
	WebSocketEnabled bool   `json:"websocket_enabled"`
	ReadTimeoutSec   int    `json:"read_timeout_sec,omitempty"`
}

// PortEndpoint 描述一条归一化后的路由器/Nginx 外网暴露端口端点
type PortEndpoint struct {
	RouterID   int64
	Proto      string
	WANPort    int
	ListenPort int
	TargetIP   string // 直通模式为上游 IP（为空回退至 Service.UpstreamHost）；非直通为空（由编排器填入 settings.HostLANIP）
	TargetPort int    // 直通模式为上游端口（<=0 回退 WANPort）；非直通为 ListenPort
	Direct     bool   // true 表示路由器直接 DNAT 到上游，跳过 Nginx Stream
}

// ServiceEndpoint 描述单个应用内的一条独立外网反代或端口转发业务
type ServiceEndpoint struct {
	ID                string               `json:"id,omitempty"`
	Name              string               `json:"name,omitempty"`
	IsPrimary         bool                 `json:"is_primary,omitempty"`
	Protocol          string               `json:"protocol"` // "l7" | "l4"
	RouterID          int64                `json:"router_id"`
	Domain            string               `json:"domain,omitempty"`
	WANPort           int                  `json:"wan_port,omitempty"`
	ListenPort        int                  `json:"listen_port,omitempty"`
	UpstreamScheme    string               `json:"upstream_scheme,omitempty"`
	UpstreamHost      string               `json:"upstream_host,omitempty"`
	UpstreamPort      int                  `json:"upstream_port,omitempty"`
	CertID            int64                `json:"cert_id,omitempty"`
	ForceHTTPS        bool                 `json:"force_https"`
	WebSocketEnabled  bool                 `json:"websocket_enabled"`
	RealIPEnabled     bool                 `json:"real_ip_enabled"`
	AutoIssueCert     *bool                `json:"auto_issue_cert,omitempty"`
	ClientMaxBodySize string               `json:"client_max_body_size,omitempty"`
	CustomNginxConfig string               `json:"custom_nginx_config,omitempty"`
	PathRoutes        []ServicePathRoute   `json:"path_routes,omitempty"`
	L4Proto           string               `json:"l4_proto,omitempty"`
	L4DirectForward   bool                 `json:"l4_direct_forward,omitempty"`
	ExtraPorts        []ServicePortMapping `json:"extra_ports,omitempty"`
}

// NormalizeTransportProto 规范化传输层协议为 tcp / udp / tcp/udp
func NormalizeTransportProto(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case L4ProtoUDP:
		return L4ProtoUDP
	case L4ProtoTCPUDP:
		return L4ProtoTCPUDP
	default:
		return L4ProtoTCP
	}
}

// Service 以应用/服务为中心的核心聚合模型
type Service struct {
	ID                int64                `json:"id"`
	Name              string               `json:"name"`
	GroupName         string               `json:"group_name"`
	Description       string               `json:"description"`
	Icon              string               `json:"icon"`
	SortOrder         int                  `json:"sort_order"`
	Visibility        string               `json:"visibility"`
	LANURL            string               `json:"lan_url"`
	ExternalURL       string               `json:"external_url"`
	ExposeWAN         bool                 `json:"expose_wan"`
	Protocol          string               `json:"protocol"`
	L4Proto           string               `json:"l4_proto"`
	L4DirectForward   bool                 `json:"l4_direct_forward"`
	Domain            string               `json:"domain"`
	WANPort           int                  `json:"wan_port"`
	ListenPort        int                  `json:"listen_port"`
	UpstreamHost      string               `json:"upstream_host"`
	UpstreamPort      int                  `json:"upstream_port"`
	UpstreamScheme    string               `json:"upstream_scheme"`
	ExtraPortsJSON    string               `json:"-"`
	ExtraPorts        []ServicePortMapping `json:"extra_ports"`
	PathRoutesJSON    string               `json:"-"`
	PathRoutes        []ServicePathRoute   `json:"path_routes"`
	EndpointsJSON     string               `json:"-"`
	Endpoints         []ServiceEndpoint    `json:"endpoints"`
	CertID            int64                `json:"cert_id"`
	ForceHTTPS        bool                 `json:"force_https"`
	WebSocketEnabled  bool                 `json:"websocket_enabled"`
	RealIPEnabled     bool                 `json:"real_ip_enabled"`
	ClientMaxBodySize string               `json:"client_max_body_size"`
	CustomNginxConfig string               `json:"custom_nginx_config"`
	RouterID          int64                `json:"router_id"`
	Status            string               `json:"status"`
	LastError         string               `json:"last_error"`
	HealthStatus      string               `json:"health_status"`
	HealthLatencyMs   int64                `json:"health_latency_ms"`
	HealthCheckedAt   *time.Time           `json:"health_checked_at"`
	CreatedAt         time.Time            `json:"created_at"`
	UpdatedAt         time.Time            `json:"updated_at"`
}

// EffectiveEndpoints 返回开启外网暴露后归一化后的全部业务列表（若未配置 Endpoints 则自动回退构造主业务）
func (s *Service) EffectiveEndpoints() []ServiceEndpoint {
	if s == nil || !s.ExposeWAN {
		return nil
	}
	cloneExtraPorts := func(src []ServicePortMapping) []ServicePortMapping {
		if len(src) == 0 {
			return nil
		}
		out := make([]ServicePortMapping, len(src))
		copy(out, src)
		return out
	}
	clonePathRoutes := func(src []ServicePathRoute) []ServicePathRoute {
		if len(src) == 0 {
			return nil
		}
		out := make([]ServicePathRoute, len(src))
		copy(out, src)
		return out
	}
	normalizeEP := func(ep ServiceEndpoint) ServiceEndpoint {
		if strings.ToLower(strings.TrimSpace(ep.Protocol)) == ProtocolL4 {
			ep.Protocol = ProtocolL4
		} else {
			ep.Protocol = ProtocolL7
		}
		ep.L4Proto = NormalizeTransportProto(ep.L4Proto)
		if strings.ToLower(strings.TrimSpace(ep.UpstreamScheme)) == "https" {
			ep.UpstreamScheme = "https"
		} else {
			ep.UpstreamScheme = "http"
		}
		ep.ClientMaxBodySize = strings.TrimSpace(ep.ClientMaxBodySize)
		if ep.ClientMaxBodySize == "" {
			ep.ClientMaxBodySize = "100m"
		}
		if ep.RouterID <= 0 {
			ep.RouterID = s.RouterID
		}
		ep.ExtraPorts = cloneExtraPorts(ep.ExtraPorts)
		ep.PathRoutes = clonePathRoutes(ep.PathRoutes)
		return ep
	}

	if len(s.Endpoints) > 0 {
		out := make([]ServiceEndpoint, 0, len(s.Endpoints))
		for _, ep := range s.Endpoints {
			out = append(out, normalizeEP(ep))
		}
		return out
	}

	return []ServiceEndpoint{normalizeEP(ServiceEndpoint{
		ID:                "primary",
		Name:              s.Name,
		IsPrimary:         true,
		Protocol:          s.Protocol,
		RouterID:          s.RouterID,
		Domain:            s.Domain,
		WANPort:           s.WANPort,
		ListenPort:        s.ListenPort,
		UpstreamScheme:    s.UpstreamScheme,
		UpstreamHost:      s.UpstreamHost,
		UpstreamPort:      s.UpstreamPort,
		CertID:            s.CertID,
		ForceHTTPS:        s.ForceHTTPS,
		WebSocketEnabled:  s.WebSocketEnabled,
		RealIPEnabled:     s.RealIPEnabled,
		ClientMaxBodySize: s.ClientMaxBodySize,
		CustomNginxConfig: s.CustomNginxConfig,
		PathRoutes:        s.PathRoutes,
		L4Proto:           s.L4Proto,
		L4DirectForward:   s.L4DirectForward,
		ExtraPorts:        s.ExtraPorts,
	})}
}

// PrimaryEndpoint 从有效业务列表中选择主业务（优先 IsPrimary 的 L7，其次首条 L7，否则首条）
func (s *Service) PrimaryEndpoint() *ServiceEndpoint {
	eps := s.EffectiveEndpoints()
	if len(eps) == 0 {
		return nil
	}
	for i := range eps {
		if eps[i].IsPrimary && eps[i].Protocol == ProtocolL7 {
			cp := eps[i]
			return &cp
		}
	}
	for i := range eps {
		if eps[i].Protocol == ProtocolL7 {
			cp := eps[i]
			return &cp
		}
	}
	for i := range eps {
		if eps[i].IsPrimary {
			cp := eps[i]
			return &cp
		}
	}
	cp := eps[0]
	return &cp
}

// SyncLegacyFieldsFromEndpoints 当配置了多业务组 Endpoints 时，将主业务字段同步到 Service 顶层兼容字段
func (s *Service) SyncLegacyFieldsFromEndpoints() {
	if s == nil || len(s.Endpoints) == 0 {
		return
	}
	primary := s.PrimaryEndpoint()
	if primary == nil {
		return
	}
	s.Protocol = primary.Protocol
	s.Domain = primary.Domain
	s.WANPort = primary.WANPort
	s.ListenPort = primary.ListenPort
	s.UpstreamHost = primary.UpstreamHost
	s.UpstreamPort = primary.UpstreamPort
	s.UpstreamScheme = primary.UpstreamScheme
	s.CertID = primary.CertID
	s.ForceHTTPS = primary.ForceHTTPS
	s.WebSocketEnabled = primary.WebSocketEnabled
	s.RealIPEnabled = primary.RealIPEnabled
	s.ClientMaxBodySize = primary.ClientMaxBodySize
	s.CustomNginxConfig = primary.CustomNginxConfig
	if len(primary.PathRoutes) > 0 {
		s.PathRoutes = make([]ServicePathRoute, len(primary.PathRoutes))
		copy(s.PathRoutes, primary.PathRoutes)
	} else {
		s.PathRoutes = []ServicePathRoute{}
	}
	s.L4Proto = primary.L4Proto
	s.L4DirectForward = primary.L4DirectForward
	if len(primary.ExtraPorts) > 0 {
		s.ExtraPorts = make([]ServicePortMapping, len(primary.ExtraPorts))
		copy(s.ExtraPorts, primary.ExtraPorts)
	} else {
		s.ExtraPorts = []ServicePortMapping{}
	}
	if s.RouterID <= 0 && primary.RouterID > 0 {
		s.RouterID = primary.RouterID
	}
}

// AllDomains 返回该服务配置的所有去重 L7 外网反代域名（小写去空白）
func (s *Service) AllDomains() []string {
	if s == nil {
		return nil
	}
	seen := make(map[string]struct{})
	out := make([]string, 0, len(s.Endpoints)+1)
	add := func(raw string) {
		d := strings.ToLower(strings.TrimSpace(raw))
		if d == "" {
			return
		}
		if _, ok := seen[d]; ok {
			return
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	for _, ep := range s.Endpoints {
		if ep.Protocol == "" || ep.Protocol == ProtocolL7 {
			add(ep.Domain)
		}
	}
	add(s.Domain)
	return out
}

// ExposedPortEndpoints 返回开启外网暴露时该应用占用的全部外网端口与协议列表（覆盖所有业务及附加端口）
func (s *Service) ExposedPortEndpoints() []PortEndpoint {
	eps := s.EffectiveEndpoints()
	if len(eps) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(eps)*2)
	out := make([]PortEndpoint, 0, len(eps)*2)
	add := func(routerID int64, proto string, wanPort, listenPort int, direct bool, upstreamHost string, upstreamPort int, fallbackHost string) {
		if wanPort <= 0 {
			return
		}
		p := NormalizeTransportProto(proto)
		if listenPort <= 0 {
			listenPort = wanPort
		}
		key := strconv.FormatInt(routerID, 10) + ":" + p + ":" + strconv.Itoa(wanPort)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		ep := PortEndpoint{
			RouterID:   routerID,
			Proto:      p,
			WANPort:    wanPort,
			ListenPort: listenPort,
			Direct:     direct,
		}
		if direct {
			tIP := strings.TrimSpace(upstreamHost)
			if tIP == "" {
				tIP = fallbackHost
			}
			tPort := upstreamPort
			if tPort <= 0 {
				tPort = wanPort
			}
			ep.TargetIP = tIP
			ep.TargetPort = tPort
		} else {
			ep.TargetPort = listenPort
		}
		out = append(out, ep)
	}

	for _, item := range eps {
		rid := item.RouterID
		if rid <= 0 {
			rid = s.RouterID
		}
		mainHost := strings.TrimSpace(item.UpstreamHost)
		if item.Protocol == ProtocolL4 {
			add(rid, item.L4Proto, item.WANPort, item.ListenPort, item.L4DirectForward, mainHost, item.UpstreamPort, mainHost)
		} else {
			add(rid, L4ProtoTCP, item.WANPort, item.ListenPort, false, "", 0, mainHost)
		}
		for _, extra := range item.ExtraPorts {
			add(rid, extra.Proto, extra.WANPort, extra.ListenPort, item.L4DirectForward, extra.UpstreamHost, extra.UpstreamPort, mainHost)
		}
	}
	return out
}

// ManagedRule 路由器端口转发与防火墙放行规则映射
type ManagedRule struct {
	ID            int64      `json:"id"`
	RouterID      int64      `json:"router_id"`
	WANPort       int        `json:"wan_port"`
	Proto         string     `json:"proto"`
	TargetIP      string     `json:"target_ip"`
	TargetPort    int        `json:"target_port"`
	DNATRuleID    string     `json:"dnat_rule_id"`
	FilterRuleID  string     `json:"filter_rule_id"`
	Description   string     `json:"description"`
	SyncStatus    string     `json:"sync_status"`
	LastCheckedAt *time.Time `json:"last_checked_at"`
	LastError     string     `json:"last_error"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// AuditLog 安全审计日志模型
type AuditLog struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	Username   string    `json:"username"`
	Action     string    `json:"action"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	ClientIP   string    `json:"client_ip"`
	Status     string    `json:"status"`
	DetailJSON string    `json:"detail_json"`
	CreatedAt  time.Time `json:"created_at"`
}

// AccessLog 门户与 Nginx 反向代理访问日志模型
type AccessLog struct {
	ID           int64     `json:"id"`
	Source       string    `json:"source"`
	ServiceID    int64     `json:"service_id"`
	ServiceName  string    `json:"service_name"`
	Host         string    `json:"host"`
	Method       string    `json:"method"`
	Path         string    `json:"path"`
	StatusCode   int       `json:"status_code"`
	BytesSent    int64     `json:"bytes_sent"`
	LatencyMs    int64     `json:"latency_ms"`
	ClientIP     string    `json:"client_ip"`
	IsLAN        bool      `json:"is_lan"`
	Username     string    `json:"username"`
	Referer      string    `json:"referer"`
	UserAgent    string    `json:"user_agent"`
	UpstreamAddr string    `json:"upstream_addr"`
	CreatedAt    time.Time `json:"created_at"`
}
