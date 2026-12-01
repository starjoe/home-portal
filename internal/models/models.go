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
	PasswordHash      string    `json:"-"`
	Role              string    `json:"role"`
	TOTPSecretEnc     string    `json:"-"`
	TOTPEnabled       bool      `json:"totp_enabled"`
	RecoveryCodesJSON string    `json:"-"`
	Enabled           bool      `json:"enabled"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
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
	SiteTitle              string `json:"site_title"`
	DDNSDomain             string `json:"ddns_domain"`
	DefaultWANHTTPSPort    int    `json:"default_wan_https_port"`
	HostLANIP              string `json:"host_lan_ip"`
	LANProbeEnabled        bool   `json:"lan_probe_enabled"`
	AdminLANOnly           bool   `json:"admin_lan_only"`
	AdminAllowCIDRs        string `json:"admin_allow_cidrs"`
	AdminDenyStatus        int    `json:"admin_deny_status"`
	ACMEEmail              string `json:"acme_email"`
	ACMECA                 string `json:"acme_ca"`
	DefaultDNSCredentialID int64  `json:"default_dns_credential_id"`
	DefaultPortalNavJSON   string `json:"default_portal_nav_json,omitempty"`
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
	Proto      string
	WANPort    int
	ListenPort int
	TargetIP   string // 直通模式为上游 IP（为空回退至 Service.UpstreamHost）；非直通为空（由编排器填入 settings.HostLANIP）
	TargetPort int    // 直通模式为上游端口（<=0 回退 WANPort）；非直通为 ListenPort
	Direct     bool   // true 表示路由器直接 DNAT 到上游，跳过 Nginx Stream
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

// ExposedPortEndpoints 返回开启外网暴露时该应用占用的全部外网端口与协议列表（主端口 + 附加端口）
func (s *Service) ExposedPortEndpoints() []PortEndpoint {
	if s == nil || !s.ExposeWAN {
		return nil
	}
	mainHost := strings.TrimSpace(s.UpstreamHost)
	seen := make(map[string]struct{}, 1+len(s.ExtraPorts))
	out := make([]PortEndpoint, 0, 1+len(s.ExtraPorts))
	add := func(proto string, wanPort, listenPort int, direct bool, upstreamHost string, upstreamPort int) {
		if wanPort <= 0 {
			return
		}
		p := NormalizeTransportProto(proto)
		if listenPort <= 0 {
			listenPort = wanPort
		}
		key := p + ":" + strconv.Itoa(wanPort)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		ep := PortEndpoint{
			Proto:      p,
			WANPort:    wanPort,
			ListenPort: listenPort,
			Direct:     direct,
		}
		if direct {
			tIP := strings.TrimSpace(upstreamHost)
			if tIP == "" {
				tIP = mainHost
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

	if s.Protocol == ProtocolL4 {
		add(s.L4Proto, s.WANPort, s.ListenPort, s.L4DirectForward, mainHost, s.UpstreamPort)
	} else {
		add(L4ProtoTCP, s.WANPort, s.ListenPort, false, "", 0)
	}

	for _, ep := range s.ExtraPorts {
		add(ep.Proto, ep.WANPort, ep.ListenPort, s.L4DirectForward, ep.UpstreamHost, ep.UpstreamPort)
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
