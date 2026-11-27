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
		if !IsManagedDescription(desc) {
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
