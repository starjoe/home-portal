package router

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ManagedRulePrefix 所有由本系统在路由器创建的规则都必须带此固定标识前缀，严禁触碰无此标识的手工规则
const (
	ManagedRulePrefix      = "[HomePortal:managed:"
	ManagedBlacklistPrefix = "[HomePortal:managed:blacklist:"
	DefaultBlacklistAlias  = "HomePortal_Blacklist"
)

var validAliasNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,31}$`)

var (
	ErrUnmanagedRule = errors.New("目标规则缺少 HomePortal 托管标识，已拒绝修改或删除")
	ErrNotImplemented = errors.New("该路由器驱动尚未实现")
)

// PortForwardSpec 描述需要创建的端口转发与防火墙放行规则
type PortForwardSpec struct {
	WANInterface string
	Proto        string // tcp | udp | tcp/udp
	WANPort      int
	TargetIP     string
	TargetPort   int
	Description  string
}

// ManagedRuleRef 指向路由器侧已创建的规则 UUID 引用
type ManagedRuleRef struct {
	DNATRuleID   string
	FilterRuleID string
}

// ManagedRuleResult 创建端口转发后返回的路由器规则 ID 与描述
type ManagedRuleResult struct {
	DNATRuleID   string
	FilterRuleID string
	Description  string
}

// RemoteRule 用于状态对账与端口转发总览的远端规则抽象
type RemoteRule struct {
	Kind           string `json:"kind"` // dnat | filter
	UUID           string `json:"uuid"`
	Enabled        bool   `json:"enabled"`
	Interface      string `json:"interface"`
	Proto          string `json:"proto"`
	WANPort        int    `json:"wan_port"`
	WANPortText    string `json:"wan_port_text"`
	TargetIP       string `json:"target_ip"`
	TargetPort     int    `json:"target_port"`
	TargetPortText string `json:"target_port_text"`
	Description    string `json:"description"`
	Managed        bool   `json:"managed"`
}

// RouterProvider 路由器与防火墙联动统一抽象接口（首期 OPNsense，预留 OpenWrt）
type RouterProvider interface {
	CreatePortForward(ctx context.Context, spec PortForwardSpec) (*ManagedRuleResult, error)
	DeletePortForward(ctx context.Context, ref ManagedRuleRef) error
	ListManagedRules(ctx context.Context) ([]RemoteRule, error)
	ListAllPortForwards(ctx context.Context) ([]RemoteRule, error)
	ApplyChanges(ctx context.Context) error
	TestConnection(ctx context.Context) error
}

// BlacklistSyncReport 描述一次路由器黑名单全量对账结果
type BlacklistSyncReport struct {
	AliasName string `json:"alias_name"`
	AliasUUID string `json:"alias_uuid"`
	RuleUUID  string `json:"rule_uuid"`
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Total     int    `json:"total"`
}

// BlacklistProvider 路由器防火墙动态黑名单可选扩展能力（目前由 OPNsense 实现）
type BlacklistProvider interface {
	EnsureBlacklistRule(ctx context.Context, aliasName, wanInterface string) (aliasUUID, ruleUUID string, err error)
	AddBlacklistIP(ctx context.Context, aliasName, ip string) error
	RemoveBlacklistIP(ctx context.Context, aliasName, ip string) error
	ListBlacklistIPs(ctx context.Context, aliasName string) ([]string, error)
	SyncBlacklistIPs(ctx context.Context, aliasName, wanInterface string, desiredIPs []string) (*BlacklistSyncReport, error)
}

// BuildManagedDescription 构造标准化托管规则描述标识
func BuildManagedDescription(proto string, wanPort int) string {
	return fmt.Sprintf("%sport:%s:%d] Auto-managed by HomeLab Portal", ManagedRulePrefix, strings.ToLower(proto), wanPort)
}

// IsManagedDescription 检查描述是否携带本系统托管标识前缀
func IsManagedDescription(desc string) bool {
	return strings.HasPrefix(strings.TrimSpace(desc), ManagedRulePrefix)
}

// BuildManagedBlacklistAliasDesc 构造路由器托管黑名单 Alias 描述标识
func BuildManagedBlacklistAliasDesc() string {
	return ManagedBlacklistPrefix + "alias] Auto-managed IP Blacklist by HomeLab Portal"
}

// BuildManagedBlacklistRuleDesc 构造路由器托管黑名单拦截 Filter Rule 描述标识
func BuildManagedBlacklistRuleDesc(iface string) string {
	cleanIface := strings.ToLower(strings.TrimSpace(iface))
	if cleanIface == "" {
		cleanIface = "wan"
	}
	return fmt.Sprintf("%s%s] Auto-managed IP Blacklist Block by HomeLab Portal", ManagedBlacklistPrefix, cleanIface)
}

// IsManagedBlacklistDescription 检查描述是否属于 HomePortal 托管的黑名单 Alias/Filter 规则
func IsManagedBlacklistDescription(desc string) bool {
	return strings.HasPrefix(strings.TrimSpace(desc), ManagedBlacklistPrefix)
}

// ValidateAliasName 校验并规范化路由器防火墙 Alias 名称
func ValidateAliasName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return DefaultBlacklistAlias, nil
	}
	if !validAliasNamePattern.MatchString(trimmed) {
		return "", fmt.Errorf("防火墙 Alias 名称 %q 不合法（必须以字母开头，仅允许字母、数字与下划线，最长 32 位）", name)
	}
	return trimmed, nil
}
