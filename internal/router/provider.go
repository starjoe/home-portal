package router

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ManagedRulePrefix 所有由本系统在路由器创建的规则都必须带此固定标识前缀，严禁触碰无此标识的手工规则
const ManagedRulePrefix = "[HomePortal:managed:"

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

// BuildManagedDescription 构造标准化托管规则描述标识
func BuildManagedDescription(proto string, wanPort int) string {
	return fmt.Sprintf("%sport:%s:%d] Auto-managed by HomeLab Portal", ManagedRulePrefix, strings.ToLower(proto), wanPort)
}

// IsManagedDescription 检查描述是否携带本系统托管标识前缀
func IsManagedDescription(desc string) bool {
	return strings.HasPrefix(strings.TrimSpace(desc), ManagedRulePrefix)
}
