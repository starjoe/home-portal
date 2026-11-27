package acme

// ProviderField 描述某家 DNS 服务商所需的认证参数（供前端动态生成配置表单）
type ProviderField struct {
	EnvKey      string `json:"env_key"`
	Label       string `json:"label"`
	Placeholder string `json:"placeholder"`
	Secret      bool   `json:"secret"`
	Required    bool   `json:"required"`
}

// ProviderMeta 描述支持的 DNS-01 服务商元信息
type ProviderMeta struct {
	Code        string          `json:"code"`
	DisplayName string          `json:"display_name"`
	Description string          `json:"description"`
	Fields      []ProviderField `json:"fields"`
}

// SupportedDNSProviders 返回常用 DNS-01 服务商及环境变量映射清单
func SupportedDNSProviders() []ProviderMeta {
	return []ProviderMeta{
		{
			Code:        "cloudflare",
			DisplayName: "Cloudflare",
			Description: "推荐使用仅包含 Zone:DNS:Edit 权限的 API Token",
			Fields: []ProviderField{
				{EnvKey: "CF_DNS_API_TOKEN", Label: "DNS API Token", Placeholder: "输入 Cloudflare API Token", Secret: true, Required: true},
				{EnvKey: "CF_ZONE_API_TOKEN", Label: "Zone API Token（可选）", Placeholder: "分权读取 Zone 时填写", Secret: true, Required: false},
			},
		},
		{
			Code:        "alidns",
			DisplayName: "阿里云 DNS (AliDNS)",
			Description: "使用阿里云 RAM 子账号 AccessKey（仅授予 AliyunDNSFullAccess）",
			Fields: []ProviderField{
				{EnvKey: "ALICLOUD_ACCESS_KEY", Label: "AccessKey ID", Placeholder: "LTAI...", Secret: false, Required: true},
				{EnvKey: "ALICLOUD_SECRET_KEY", Label: "AccessKey Secret", Placeholder: "输入 Secret", Secret: true, Required: true},
			},
		},
		{
			Code:        "tencentcloud",
			DisplayName: "腾讯云 DNS (EdgeOne/DNSPod 国际)",
			Description: "使用腾讯云 CAM API 密钥",
			Fields: []ProviderField{
				{EnvKey: "TENCENTCLOUD_SECRET_ID", Label: "SecretId", Placeholder: "AKID...", Secret: false, Required: true},
				{EnvKey: "TENCENTCLOUD_SECRET_KEY", Label: "SecretKey", Placeholder: "输入 SecretKey", Secret: true, Required: true},
			},
		},
		{
			Code:        "dnspod",
			DisplayName: "DNSPod（传统 Token）",
			Description: "格式为 ID,Token 的 DNSPod API 密钥",
			Fields: []ProviderField{
				{EnvKey: "DNSPOD_API_KEY", Label: "API Key (ID,Token)", Placeholder: "12345,abcdef...", Secret: true, Required: true},
			},
		},
		{
			Code:        "huaweicloud",
			DisplayName: "华为云 DNS",
			Description: "使用华为云 IAM AK/SK 及区域",
			Fields: []ProviderField{
				{EnvKey: "HUAWEICLOUD_ACCESS_KEY_ID", Label: "Access Key ID", Placeholder: "输入 AK", Secret: false, Required: true},
				{EnvKey: "HUAWEICLOUD_SECRET_ACCESS_KEY", Label: "Secret Access Key", Placeholder: "输入 SK", Secret: true, Required: true},
				{EnvKey: "HUAWEICLOUD_REGION", Label: "Region", Placeholder: "例如 cn-south-1", Secret: false, Required: true},
			},
		},
		{
			Code:        "route53",
			DisplayName: "AWS Route 53",
			Description: "使用具有 Route53 ChangeResourceRecordSets 权限的 IAM 凭证",
			Fields: []ProviderField{
				{EnvKey: "AWS_ACCESS_KEY_ID", Label: "AWS Access Key ID", Placeholder: "AKIA...", Secret: false, Required: true},
				{EnvKey: "AWS_SECRET_ACCESS_KEY", Label: "AWS Secret Access Key", Placeholder: "输入 Secret", Secret: true, Required: true},
				{EnvKey: "AWS_REGION", Label: "AWS Region", Placeholder: "us-east-1", Secret: false, Required: false},
			},
		},
		{
			Code:        "porkbun",
			DisplayName: "Porkbun",
			Description: "使用 Porkbun API Key 与 Secret API Key",
			Fields: []ProviderField{
				{EnvKey: "PORKBUN_API_KEY", Label: "API Key", Placeholder: "pk1_...", Secret: true, Required: true},
				{EnvKey: "PORKBUN_SECRET_API_KEY", Label: "Secret API Key", Placeholder: "sk1_...", Secret: true, Required: true},
			},
		},
		{
			Code:        "godaddy",
			DisplayName: "GoDaddy",
			Description: "使用 GoDaddy Production API Key / Secret",
			Fields: []ProviderField{
				{EnvKey: "GODADDY_API_KEY", Label: "API Key", Placeholder: "输入 Key", Secret: false, Required: true},
				{EnvKey: "GODADDY_API_SECRET", Label: "API Secret", Placeholder: "输入 Secret", Secret: true, Required: true},
			},
		},
		{
			Code:        "digitalocean",
			DisplayName: "DigitalOcean",
			Description: "使用具有 DNS 写权限的 Personal Access Token",
			Fields: []ProviderField{
				{EnvKey: "DO_AUTH_TOKEN", Label: "API Token", Placeholder: "dop_v1_...", Secret: true, Required: true},
			},
		},
		{
			Code:        "rfc2136",
			DisplayName: "RFC2136 (自建 Bind / PowerDNS)",
			Description: "使用 TSIG 密钥动态更新自建权威 DNS 记录",
			Fields: []ProviderField{
				{EnvKey: "RFC2136_NAMESERVER", Label: "DNS 服务器地址", Placeholder: "192.168.1.2:53", Secret: false, Required: true},
				{EnvKey: "RFC2136_TSIG_KEY", Label: "TSIG Key 名称", Placeholder: "acme-key.", Secret: false, Required: true},
				{EnvKey: "RFC2136_TSIG_SECRET", Label: "TSIG Secret (Base64)", Placeholder: "输入 Base64 Secret", Secret: true, Required: true},
				{EnvKey: "RFC2136_TSIG_ALGORITHM", Label: "TSIG 算法", Placeholder: "hmac-sha256.", Secret: false, Required: false},
			},
		},
	}
}

// IsSecretField 检查某个字段 Key 是否需要前端脱敏展示
func IsSecretField(providerCode, envKey string) bool {
	for _, p := range SupportedDNSProviders() {
		if p.Code == providerCode {
			for _, f := range p.Fields {
				if f.EnvKey == envKey {
					return f.Secret
				}
			}
		}
	}
	return true
}
