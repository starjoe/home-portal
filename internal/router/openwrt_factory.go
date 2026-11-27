package router

import (
	"context"
	"encoding/json"
	"fmt"

	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
)

// OpenWrtProvider 预留给 Phase 4 OpenWrt（ubus / LuCI RPC / UCI）的驱动占位实现
type OpenWrtProvider struct {
	Endpoint string
}

func NewOpenWrtProvider(endpoint string) *OpenWrtProvider {
	return &OpenWrtProvider{Endpoint: endpoint}
}

func (p *OpenWrtProvider) CreatePortForward(ctx context.Context, spec PortForwardSpec) (*ManagedRuleResult, error) {
	return nil, ErrNotImplemented
}

func (p *OpenWrtProvider) DeletePortForward(ctx context.Context, ref ManagedRuleRef) error {
	return ErrNotImplemented
}

func (p *OpenWrtProvider) ListManagedRules(ctx context.Context) ([]RemoteRule, error) {
	return nil, ErrNotImplemented
}

func (p *OpenWrtProvider) ListAllPortForwards(ctx context.Context) ([]RemoteRule, error) {
	return nil, ErrNotImplemented
}

func (p *OpenWrtProvider) ApplyChanges(ctx context.Context) error {
	return ErrNotImplemented
}

func (p *OpenWrtProvider) TestConnection(ctx context.Context) error {
	return ErrNotImplemented
}

// Factory 负责解密路由器凭证并构建对应的 RouterProvider
type Factory interface {
	Build(cfg *models.RouterConfig) (RouterProvider, error)
}

// DefaultFactory 默认路由器工厂实现
type DefaultFactory struct {
	Cipher *appcrypto.Cipher
}

func (f *DefaultFactory) Build(cfg *models.RouterConfig) (RouterProvider, error) {
	if cfg == nil {
		return nil, fmt.Errorf("路由器配置为空")
	}
	switch cfg.Type {
	case models.RouterTypeOPNsense, "":
		plain, err := f.Cipher.Decrypt(cfg.AuthEnc)
		if err != nil {
			return nil, fmt.Errorf("解密 OPNsense 凭证失败: %w", err)
		}
		var creds OPNsenseCredentials
		if err := json.Unmarshal([]byte(plain), &creds); err != nil {
			return nil, fmt.Errorf("解析 OPNsense 凭证格式失败: %w", err)
		}
		return NewOPNsenseProvider(cfg.Endpoint, creds.APIKey, creds.APISecret, cfg.WANInterface, cfg.InsecureSkipVerify), nil
	case models.RouterTypeOpenWrt:
		return NewOpenWrtProvider(cfg.Endpoint), nil
	default:
		return nil, fmt.Errorf("不支持的路由器类型: %s", cfg.Type)
	}
}
