package router

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// OPNsenseCredentials OPNsense API 凭证
type OPNsenseCredentials struct {
	APIKey    string `json:"api_key"`
	APISecret string `json:"api_secret"`
}

// OPNsenseProvider 实现基于 OPNsense MVC Firewall API 的 Destination NAT + 受控 Filter Rule 联动
type OPNsenseProvider struct {
	endpoint     string
	apiKey       string
	apiSecret    string
	wanInterface string
	client       *http.Client
}

// NewOPNsenseProvider 创建 OPNsense 驱动实例
func NewOPNsenseProvider(endpoint, apiKey, apiSecret, wanInterface string, insecureSkipVerify bool) *OPNsenseProvider {
	if wanInterface == "" {
		wanInterface = "wan"
	}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: insecureSkipVerify},
	}
	return &OPNsenseProvider{
		endpoint:     strings.TrimRight(strings.TrimSpace(endpoint), "/"),
		apiKey:       apiKey,
		apiSecret:    apiSecret,
		wanInterface: wanInterface,
		client: &http.Client{
			Timeout:   20 * time.Second,
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (p *OPNsenseProvider) CreatePortForward(ctx context.Context, spec PortForwardSpec) (*ManagedRuleResult, error) {
	if spec.WANPort <= 0 || spec.TargetPort <= 0 || strings.TrimSpace(spec.TargetIP) == "" {
		return nil, fmt.Errorf("端口转发参数不完整: wan_port=%d target=%s:%d", spec.WANPort, spec.TargetIP, spec.TargetPort)
	}
	iface := spec.WANInterface
	if iface == "" {
		iface = p.wanInterface
	}
	desc := spec.Description
	if !IsManagedDescription(desc) {
		desc = BuildManagedDescription(spec.Proto, spec.WANPort)
	}
	proto := normalizeOPNsenseProto(spec.Proto)
	portStr := strconv.Itoa(spec.WANPort)
	targetPortStr := strconv.Itoa(spec.TargetPort)

	// 1. 创建 Destination NAT 规则（适配 OPNsense MVC DNat.xml 模型字段）
	dnatPayload := map[string]any{
		"rule": map[string]any{
			"disabled":   "0",
			"interface":  iface,
			"ipprotocol": "inet",
			"protocol":   proto,
			"destination": map[string]any{
				"network": iface + "ip",
				"port":    portStr,
			},
			"target":     spec.TargetIP,
			"local-port": targetPortStr,
			"descr":      desc,
		},
	}
	dnatUUID, err := p.addRule(ctx, "/api/firewall/d_nat/add_rule", dnatPayload)
	if err != nil {
		return nil, fmt.Errorf("创建 OPNsense DNAT 规则失败: %w", err)
	}

	// 2. 创建对应的 WAN 入向放行 Filter Rule
	filterPayload := map[string]any{
		"rule": map[string]any{
			"enabled":          "1",
			"action":           "pass",
			"interface":        iface,
			"direction":        "in",
			"ipprotocol":       "inet",
			"protocol":         proto,
			"source_net":       "any",
			"destination_net":  spec.TargetIP,
			"destination_port": targetPortStr,
			"description":      desc,
		},
	}
	filterUUID, err := p.addRule(ctx, "/api/firewall/filter/add_rule", filterPayload)
	if err != nil {
		// Filter 创建失败时立即回滚已创建的 DNAT 规则，防止孤立半成品
		_ = p.deleteRuleDirect(ctx, "/api/firewall/d_nat/del_rule/"+dnatUUID)
		return nil, fmt.Errorf("创建 OPNsense 防火墙放行规则失败（已回滚 DNAT）: %w", err)
	}

	return &ManagedRuleResult{
		DNATRuleID:   dnatUUID,
		FilterRuleID: filterUUID,
		Description:  desc,
	}, nil
}

func (p *OPNsenseProvider) DeletePortForward(ctx context.Context, ref ManagedRuleRef) error {
	if ref.DNATRuleID != "" {
		desc, err := p.getRuleDescription(ctx, "/api/firewall/d_nat/get_rule/"+ref.DNATRuleID)
		if err != nil {
			return fmt.Errorf("校验 DNAT 规则标识失败: %w", err)
		}
		if !IsManagedDescription(desc) {
			return fmt.Errorf("%w (DNAT UUID=%s)", ErrUnmanagedRule, ref.DNATRuleID)
		}
		if err := p.deleteRuleDirect(ctx, "/api/firewall/d_nat/del_rule/"+ref.DNATRuleID); err != nil {
			return fmt.Errorf("删除 OPNsense DNAT 规则失败: %w", err)
		}
	}

	if ref.FilterRuleID != "" {
		desc, err := p.getRuleDescription(ctx, "/api/firewall/filter/get_rule/"+ref.FilterRuleID)
		if err != nil {
			return fmt.Errorf("校验 Filter 规则标识失败: %w", err)
		}
		if !IsManagedDescription(desc) {
			return fmt.Errorf("%w (Filter UUID=%s)", ErrUnmanagedRule, ref.FilterRuleID)
		}
		if err := p.deleteRuleDirect(ctx, "/api/firewall/filter/del_rule/"+ref.FilterRuleID); err != nil {
			return fmt.Errorf("删除 OPNsense Filter 规则失败: %w", err)
		}
	}
	return nil
}

// ListAllPortForwards 获取路由器全部端口转发 (DNAT) 规则，并标记是否由本系统托管（非托管规则前端只读灰色禁止删除）
func (p *OPNsenseProvider) ListAllPortForwards(ctx context.Context) ([]RemoteRule, error) {
	dnatRows, err := p.searchRules(ctx, "/api/firewall/d_nat/search_rule?rowCount=500&current=1")
	if err != nil {
		return nil, fmt.Errorf("查询 OPNsense 全部端口转发规则失败: %w", err)
	}
	out := make([]RemoteRule, 0, len(dnatRows))
	for _, r := range dnatRows {
		desc := lookupField(r, "descr", "description")
		wanPortText := lookupField(r, "destination.port", "%destination.port", "destination_port", "dstport")
		targetPortText := lookupField(r, "local-port", "%local-port", "local_port", "target_port", "redirect_port")
		out = append(out, RemoteRule{
			Kind:           "dnat",
			UUID:           lookupField(r, "uuid"),
			Enabled:        parseRuleEnabled(r),
			Interface:      lookupField(r, "interface", "%interface"),
			Proto:          strings.ToLower(lookupField(r, "protocol", "%protocol", "proto")),
			WANPort:        parsePort(wanPortText),
			WANPortText:    wanPortText,
			TargetIP:       lookupField(r, "target", "redirect_ip", "target_ip"),
			TargetPort:     parsePort(targetPortText),
			TargetPortText: targetPortText,
			Description:    desc,
			Managed:        IsManagedDescription(desc),
		})
	}
	return out, nil
}

func (p *OPNsenseProvider) ListManagedRules(ctx context.Context) ([]RemoteRule, error) {
	var out []RemoteRule

	allDNAT, err := p.ListAllPortForwards(ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range allDNAT {
		if r.Managed {
			out = append(out, r)
		}
	}

	filterRows, err := p.searchRules(ctx, "/api/firewall/filter/search_rule?rowCount=500&current=1")
	if err != nil {
		return nil, fmt.Errorf("查询 OPNsense Filter 规则失败: %w", err)
	}
	for _, r := range filterRows {
		desc := lookupField(r, "description", "descr")
		if !IsManagedDescription(desc) || IsManagedBlacklistDescription(desc) {
			continue
		}
		dstPortText := lookupField(r, "destination_port", "destination.port", "dstport")
		out = append(out, RemoteRule{
			Kind:           "filter",
			UUID:           lookupField(r, "uuid"),
			Enabled:        parseRuleEnabled(r),
			Interface:      lookupField(r, "interface", "%interface"),
			Proto:          strings.ToLower(lookupField(r, "protocol", "%protocol", "proto")),
			TargetIP:       lookupField(r, "destination_net", "destination.network", "dst"),
			TargetPort:     parsePort(dstPortText),
			TargetPortText: dstPortText,
			Description:    desc,
			Managed:        true,
		})
	}
	return out, nil
}

func (p *OPNsenseProvider) ApplyChanges(ctx context.Context) error {
	status, body, err := p.doJSON(ctx, http.MethodPost, "/api/firewall/filter/apply", map[string]any{})
	if err == nil && status < 400 {
		return nil
	}
	// 部分 OPNsense 版本使用 filter_base/apply
	if status == http.StatusNotFound {
		status2, body2, err2 := p.doJSON(ctx, http.MethodPost, "/api/firewall/filter_base/apply", map[string]any{})
		if err2 == nil && status2 < 400 {
			return nil
		}
		return fmt.Errorf("OPNsense apply 失败 (status=%d): %s %v", status2, string(body2), err2)
	}
	return fmt.Errorf("OPNsense apply 失败 (status=%d): %s %v", status, string(body), err)
}

func (p *OPNsenseProvider) TestConnection(ctx context.Context) error {
	_, err := p.searchRules(ctx, "/api/firewall/d_nat/search_rule?rowCount=1&current=1")
	return err
}

// EnsureBlacklistRule 确保 OPNsense 侧已创建托管 External Alias 与顶部快速阻断 Filter Rule
func (p *OPNsenseProvider) EnsureBlacklistRule(ctx context.Context, aliasName, wanInterface string) (string, string, error) {
	cleanAlias, err := ValidateAliasName(aliasName)
	if err != nil {
		return "", "", err
	}
	iface := strings.TrimSpace(wanInterface)
	if iface == "" {
		iface = p.wanInterface
	}
	if iface == "" {
		iface = "wan"
	}

	aliasUUID, createdAlias, err := p.ensureBlacklistAlias(ctx, cleanAlias)
	if err != nil {
		return "", "", err
	}

	ruleUUID, createdRule, err := p.ensureBlacklistFilterRule(ctx, cleanAlias, iface)
	if err != nil {
		return aliasUUID, "", err
	}

	if createdAlias {
		if err := p.reconfigureAliases(ctx); err != nil {
			return aliasUUID, ruleUUID, err
		}
	}
	if createdRule {
		if err := p.ApplyChanges(ctx); err != nil {
			return aliasUUID, ruleUUID, fmt.Errorf("应用 OPNsense 黑名单阻断规则失败: %w", err)
		}
	}
	return aliasUUID, ruleUUID, nil
}

func (p *OPNsenseProvider) ensureBlacklistAlias(ctx context.Context, aliasName string) (string, bool, error) {
	rows, err := p.searchRules(ctx, "/api/firewall/alias/search_item?rowCount=500&current=1")
	if err != nil {
		return "", false, wrapOPNsenseBlacklistPermErr("查询 OPNsense Alias 列表失败", err)
	}
	for _, r := range rows {
		name := lookupField(r, "name")
		if strings.EqualFold(name, aliasName) {
			return lookupField(r, "uuid"), false, nil
		}
	}

	payload := map[string]any{
		"alias": map[string]any{
			"enabled":     "1",
			"name":        aliasName,
			"type":        "external",
			"proto":       "",
			"counters":    "1",
			"description": BuildManagedBlacklistAliasDesc(),
		},
	}
	uuid, err := p.addRule(ctx, "/api/firewall/alias/add_item", payload)
	if err != nil {
		return "", false, wrapOPNsenseBlacklistPermErr("创建 OPNsense 黑名单 Alias 失败", err)
	}
	return uuid, true, nil
}

func (p *OPNsenseProvider) ensureBlacklistFilterRule(ctx context.Context, aliasName, iface string) (string, bool, error) {
	rows, err := p.searchRules(ctx, "/api/firewall/filter/search_rule?rowCount=500&current=1")
	if err != nil {
		return "", false, wrapOPNsenseBlacklistPermErr("查询 OPNsense 防火墙 Filter 规则失败", err)
	}
	for _, r := range rows {
		desc := lookupField(r, "description", "descr")
		src := lookupField(r, "source_net", "source.network", "src")
		if IsManagedBlacklistDescription(desc) || strings.EqualFold(src, aliasName) {
			return lookupField(r, "uuid"), false, nil
		}
	}

	buildPayload := func(ipProto string) map[string]any {
		return map[string]any{
			"rule": map[string]any{
				"enabled":         "1",
				"sequence":        "1",
				"action":          "block",
				"quick":           "1",
				"interface":       iface,
				"direction":       "in",
				"ipprotocol":      ipProto,
				"protocol":        "any",
				"source_net":      aliasName,
				"destination_net": "any",
				"description":     BuildManagedBlacklistRuleDesc(iface),
			},
		}
	}

	uuid, err := p.addRule(ctx, "/api/firewall/filter/add_rule", buildPayload("inet46"))
	if err != nil {
		// 部分 OPNsense 版本或配置仅允许 inet/inet6，自动降级尝试 inet
		uuid2, err2 := p.addRule(ctx, "/api/firewall/filter/add_rule", buildPayload("inet"))
		if err2 != nil {
			return "", false, wrapOPNsenseBlacklistPermErr("创建 OPNsense 黑名单阻断规则失败", err)
		}
		uuid = uuid2
	}
	return uuid, true, nil
}

func (p *OPNsenseProvider) reconfigureAliases(ctx context.Context) error {
	status, body, err := p.doJSON(ctx, http.MethodPost, "/api/firewall/alias/reconfigure", map[string]any{})
	if err != nil {
		return wrapOPNsenseBlacklistPermErr("生效 OPNsense Alias 配置失败", err)
	}
	if status >= 400 {
		return wrapOPNsenseBlacklistPermErr("生效 OPNsense Alias 配置失败", fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(body))))
	}
	return nil
}

// AddBlacklistIP 向 OPNsense PF 运行时 Alias Table 实时写入拉黑 IP/CIDR
func (p *OPNsenseProvider) AddBlacklistIP(ctx context.Context, aliasName, ip string) error {
	cleanAlias, err := ValidateAliasName(aliasName)
	if err != nil {
		return err
	}
	target := strings.TrimSpace(ip)
	if target == "" {
		return fmt.Errorf("拉黑 IP 不能为空")
	}
	status, body, err := p.doJSON(ctx, http.MethodPost, "/api/firewall/alias_util/add/"+cleanAlias, map[string]any{
		"address": target,
	})
	if err != nil {
		return wrapOPNsenseBlacklistPermErr("向 OPNsense 黑名单表写入 IP 失败", err)
	}
	if status >= 400 {
		return wrapOPNsenseBlacklistPermErr("向 OPNsense 黑名单表写入 IP 失败", fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(body))))
	}
	return nil
}

// RemoveBlacklistIP 从 OPNsense PF 运行时 Alias Table 实时移除指定 IP/CIDR
func (p *OPNsenseProvider) RemoveBlacklistIP(ctx context.Context, aliasName, ip string) error {
	cleanAlias, err := ValidateAliasName(aliasName)
	if err != nil {
		return err
	}
	target := strings.TrimSpace(ip)
	if target == "" {
		return nil
	}
	status, body, err := p.doJSON(ctx, http.MethodPost, "/api/firewall/alias_util/delete/"+cleanAlias, map[string]any{
		"address": target,
	})
	if err != nil {
		return wrapOPNsenseBlacklistPermErr("从 OPNsense 黑名单表移除 IP 失败", err)
	}
	if status >= 400 {
		return wrapOPNsenseBlacklistPermErr("从 OPNsense 黑名单表移除 IP 失败", fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(body))))
	}
	return nil
}

// ListBlacklistIPs 查询 OPNsense PF 运行时 Alias Table 当前生效的 IP/CIDR 列表
func (p *OPNsenseProvider) ListBlacklistIPs(ctx context.Context, aliasName string) ([]string, error) {
	cleanAlias, err := ValidateAliasName(aliasName)
	if err != nil {
		return nil, err
	}
	status, body, err := p.doJSON(ctx, http.MethodGet, "/api/firewall/alias_util/list/"+cleanAlias+"?rowCount=5000&current=1", nil)
	if err != nil {
		return nil, wrapOPNsenseBlacklistPermErr("查询 OPNsense 黑名单表失败", err)
	}
	if status >= 400 {
		return nil, wrapOPNsenseBlacklistPermErr("查询 OPNsense 黑名单表失败", fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(body))))
	}
	var resp struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析 OPNsense 黑名单表响应失败: %w", err)
	}
	out := make([]string, 0, len(resp.Rows))
	for _, r := range resp.Rows {
		ipStr := lookupField(r, "ip", "address")
		if ipStr != "" {
			out = append(out, ipStr)
		}
	}
	return out, nil
}

// SyncBlacklistIPs 确保规则存在并对 OPNsense Alias Table 执行差集全量对账
func (p *OPNsenseProvider) SyncBlacklistIPs(ctx context.Context, aliasName, wanInterface string, desiredIPs []string) (*BlacklistSyncReport, error) {
	cleanAlias, err := ValidateAliasName(aliasName)
	if err != nil {
		return nil, err
	}
	aliasUUID, ruleUUID, err := p.EnsureBlacklistRule(ctx, cleanAlias, wanInterface)
	if err != nil {
		return nil, err
	}

	remoteIPs, err := p.ListBlacklistIPs(ctx, cleanAlias)
	if err != nil {
		return nil, err
	}

	desiredSet := make(map[string]struct{}, len(desiredIPs))
	for _, ip := range desiredIPs {
		trimmed := strings.TrimSpace(ip)
		if trimmed != "" {
			desiredSet[trimmed] = struct{}{}
		}
	}
	remoteSet := make(map[string]struct{}, len(remoteIPs))
	for _, ip := range remoteIPs {
		trimmed := strings.TrimSpace(ip)
		if trimmed != "" {
			remoteSet[trimmed] = struct{}{}
		}
	}

	report := &BlacklistSyncReport{
		AliasName: cleanAlias,
		AliasUUID: aliasUUID,
		RuleUUID:  ruleUUID,
		Total:     len(desiredSet),
	}

	for ip := range desiredSet {
		if _, exists := remoteSet[ip]; !exists {
			if err := p.AddBlacklistIP(ctx, cleanAlias, ip); err != nil {
				return report, err
			}
			report.Added++
		}
	}
	for ip := range remoteSet {
		if _, keep := desiredSet[ip]; !keep {
			if err := p.RemoveBlacklistIP(ctx, cleanAlias, ip); err != nil {
				return report, err
			}
			report.Removed++
		}
	}
	return report, nil
}

func wrapOPNsenseBlacklistPermErr(prefix string, err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if strings.Contains(msg, "HTTP 401") || strings.Contains(msg, "HTTP 403") {
		return fmt.Errorf("%s: %w（请确认 OPNsense API 用户已授予 Firewall: Alias 与 Diagnostics: PF Table IP addresses 权限）", prefix, err)
	}
	return fmt.Errorf("%s: %w", prefix, err)
}

func (p *OPNsenseProvider) addRule(ctx context.Context, path string, payload any) (string, error) {
	status, body, err := p.doJSON(ctx, http.MethodPost, path, payload)
	if err != nil {
		return "", err
	}
	if status >= 400 {
		return "", fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(body)))
	}
	var resp struct {
		Result      string         `json:"result"`
		UUID        string         `json:"uuid"`
		Validations map[string]any `json:"validations"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", fmt.Errorf("解析 OPNsense 响应失败: %w", err)
	}
	if resp.UUID == "" {
		return "", fmt.Errorf("OPNsense 拒绝创建规则 (result=%s, validations=%v)", resp.Result, resp.Validations)
	}
	return resp.UUID, nil
}

func (p *OPNsenseProvider) deleteRuleDirect(ctx context.Context, path string) error {
	status, body, err := p.doJSON(ctx, http.MethodPost, path, map[string]any{})
	if err != nil {
		return err
	}
	if status >= 400 {
		return fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(body)))
	}
	return nil
}

func (p *OPNsenseProvider) getRuleDescription(ctx context.Context, path string) (string, error) {
	status, body, err := p.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return "", err
	}
	if status >= 400 {
		return "", fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(body)))
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", err
	}
	if ruleObj, ok := raw["rule"].(map[string]any); ok {
		return lookupField(ruleObj, "descr", "description"), nil
	}
	return lookupField(raw, "descr", "description"), nil
}

func (p *OPNsenseProvider) searchRules(ctx context.Context, path string) ([]map[string]any, error) {
	status, body, err := p.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, fmt.Errorf("HTTP %d: %s", status, strings.TrimSpace(string(body)))
	}
	var resp struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析规则列表失败: %w", err)
	}
	return resp.Rows, nil
}

func (p *OPNsenseProvider) doJSON(ctx context.Context, method, path string, payload any) (int, []byte, error) {
	var bodyReader io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.endpoint+path, bodyReader)
	if err != nil {
		return 0, nil, err
	}
	req.SetBasicAuth(p.apiKey, p.apiSecret)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := p.client.Do(req)
	if err != nil {
		errMsg := err.Error()
		if strings.Contains(errMsg, "tls:") || strings.Contains(errMsg, "HTTP response to HTTPS client") {
			return 0, nil, fmt.Errorf("%w（提示：TLS 握手被路由器拒绝。请确认 OPNsense 后台实际协议与端口——若后台使用 HTTP 请将地址改为 http://...，若启用了 HTTPS 请核对 System → Settings → Administration 中的端口与 TLS/SNI 设置）", err)
		}
		return 0, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		loc := resp.Header.Get("Location")
		return resp.StatusCode, nil, fmt.Errorf("路由器返回重定向 HTTP %d -> %s（提示：若使用 http:// 且 OPNsense 开启了 HTTP→HTTPS 强制跳转，请改用正确的 https:// 端口；若出现跳转登录页请检查 API 凭证与用户权限）", resp.StatusCode, loc)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, data, err
}

func normalizeOPNsenseProto(proto string) string {
	switch strings.ToLower(strings.TrimSpace(proto)) {
	case "udp":
		return "udp"
	case "tcp/udp":
		return "tcp/udp"
	default:
		return "tcp"
	}
}

func strFieldValue(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatInt(int64(t), 10)
	case bool:
		if t {
			return "1"
		}
		return "0"
	case map[string]any:
		// 兼容 OPNsense get_rule 下拉选项结构 {"val1": {"value": "WAN", "selected": 1}}
		var selectedVals []string
		for k, item := range t {
			if opt, ok := item.(map[string]any); ok {
				if sel := strFieldValue(opt["selected"]); sel == "1" || sel == "true" {
					if label := strFieldValue(opt["value"]); label != "" {
						selectedVals = append(selectedVals, label)
					} else {
						selectedVals = append(selectedVals, k)
					}
				}
			}
		}
		return strings.Join(selectedVals, ",")
	default:
		return fmt.Sprintf("%v", t)
	}
}

func lookupField(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := m[key]; ok {
			if s := strings.TrimSpace(strFieldValue(v)); s != "" {
				return s
			}
		}
		if strings.Contains(key, ".") {
			parts := strings.Split(key, ".")
			var cur any = m
			matched := true
			for _, part := range parts {
				obj, ok := cur.(map[string]any)
				if !ok {
					matched = false
					break
				}
				cur, ok = obj[part]
				if !ok {
					matched = false
					break
				}
			}
			if matched {
				if s := strings.TrimSpace(strFieldValue(cur)); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func parseRuleEnabled(m map[string]any) bool {
	if dis := strings.ToLower(lookupField(m, "disabled")); dis != "" {
		return dis != "1" && dis != "true"
	}
	if en := strings.ToLower(lookupField(m, "enabled")); en != "" {
		return en == "1" || en == "true"
	}
	return true
}

func parsePort(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if idx := strings.IndexAny(s, " (:-"); idx > 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "https":
		return 443
	case "http":
		return 80
	case "ssh":
		return 22
	case "dns", "domain":
		return 53
	case "ftp":
		return 21
	case "smtp":
		return 25
	}
	n, _ := strconv.Atoi(s)
	return n
}
