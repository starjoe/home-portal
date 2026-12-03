package ipinfo

import (
	"net"
	"net/netip"
	"net/url"
	"strings"

	"homelab-portal/internal/models"
)

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

var sensitiveQueryKeys = map[string]struct{}{
	"password":       {},
	"passwd":         {},
	"pwd":            {},
	"pass":           {},
	"token":          {},
	"access_token":   {},
	"refresh_token":  {},
	"id_token":       {},
	"secret":         {},
	"client_secret":  {},
	"api_key":        {},
	"apikey":         {},
	"key":            {},
	"code":           {},
	"otp":            {},
	"totp":           {},
	"session":        {},
	"session_id":     {},
	"sid":            {},
	"auth":           {},
	"authorization":  {},
	"jwt":            {},
	"cookie":         {},
	"credential":     {},
	"private_key":    {},
	"signature":      {},
	"sig":            {},
}

var sqliSignatures = []string{
	"union select",
	"union all select",
	"' or 1=1",
	"' or '1'='1",
	"\" or \"1\"=\"1",
	"or 1=1--",
	"sleep(",
	"benchmark(",
	"waitfor delay",
	"information_schema",
	"load_file(",
	"into outfile",
	"extractvalue(",
	"updatexml(",
}

var xssSignatures = []string{
	"<script",
	"</script>",
	"javascript:",
	"onerror=",
	"onload=",
	"onfocus=",
	"document.cookie",
	"<svg/onload",
	"<img src=x onerror",
}

var pathTraversalSignatures = []string{
	"../",
	"..\\",
	"..%2f",
	"%2e%2e/",
	"%2e%2e\\",
	"/etc/passwd",
	"/etc/shadow",
	"/proc/self/environ",
	"win.ini",
}

var cmdInjectionSignatures = []string{
	";cat ",
	";id",
	"|cat ",
	"|id",
	"$(whoami",
	"$(id",
	"/bin/sh",
	"/bin/bash",
	"cmd.exe",
	"powershell",
}

var scannerUASignatures = []string{
	"sqlmap",
	"nikto",
	"nmap",
	"masscan",
	"zgrab",
	"nuclei",
	"gobuster",
	"dirbuster",
	"ffuf",
	"wpscan",
	"acunetix",
	"nessus",
	"hydra",
	"dirsearch",
	"feroxbuster",
	"metasploit",
	"censys",
	"shodan",
}

var unusualMethods = map[string]struct{}{
	"TRACE":     {},
	"TRACK":     {},
	"CONNECT":   {},
	"PROPFIND":  {},
	"PROPPATCH": {},
	"MKCOL":     {},
	"COPY":      {},
	"MOVE":      {},
	"LOCK":      {},
	"UNLOCK":    {},
}

var defaultVulnPatterns = splitVulnPatterns(models.DefaultVulnScanPatterns)

// SecurityInput 描述用于单条请求安全风险识别的上下文输入
type SecurityInput struct {
	Source       string
	Method       string
	Path         string
	QueryString  string
	Protocol     string
	StatusCode   int
	ClientIP     string
	RemoteAddr   string
	XFF          string
	CFIP         string
	UserAgent    string
	UpstreamAddr string
	IsLAN        bool
	TrustedProxy bool
}

// ClassifyIP 识别 IP 地址版本与网络边界范围
func ClassifyIP(ipStr string, isLAN bool) (ipVersion, networkScope string) {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil || !addr.IsValid() {
		return "", "unknown"
	}
	addr = addr.Unmap()
	if addr.Is4() {
		ipVersion = "IPv4"
	} else if addr.Is6() {
		ipVersion = "IPv6"
	}

	switch {
	case addr.IsLoopback():
		networkScope = "loopback"
	case addr.Is4() && cgnatPrefix.Contains(addr):
		networkScope = "cgnat"
	case addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast():
		networkScope = "lan"
	case isLAN:
		networkScope = "lan"
	default:
		networkScope = "wan"
	}
	return ipVersion, networkScope
}

// IsPublicUnicastIP 判断并返回规范化的公网单播 IP
func IsPublicUnicastIP(ipStr string) (string, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil || !addr.IsValid() {
		return "", false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return "", false
	}
	if addr.Is4() && cgnatPrefix.Contains(addr) {
		return "", false
	}
	return addr.String(), true
}

// NormalizeCountryCode 规范化两位国家/地区代码
func NormalizeCountryCode(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if len(s) != 2 || s == "XX" || s == "--" {
		return ""
	}
	for i := 0; i < 2; i++ {
		c := s[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return ""
		}
	}
	return s
}

// ExtractRefererHost 提取并规范化 Referer 的主机名（小写、去掉 80/443 默认端口）
func ExtractRefererHost(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "-" {
		return ""
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(u.Host))
	if host == "" {
		return ""
	}
	if h, port, splitErr := net.SplitHostPort(host); splitErr == nil {
		if port == "80" || port == "443" {
			return strings.Trim(h, "[]")
		}
		return host
	}
	return strings.Trim(host, "[]")
}

// SanitizeQueryString 对 QueryString 进行敏感参数脱敏与长度截断
func SanitizeQueryString(raw string, maxLen int) string {
	if maxLen <= 0 {
		maxLen = 512
	}
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "?")
	if s == "" || s == "-" {
		return ""
	}
	parts := strings.Split(s, "&")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		eqIdx := strings.IndexByte(part, '=')
		if eqIdx < 0 {
			out = append(out, part)
			continue
		}
		keyRaw := part[:eqIdx]
		decodedKey, err := url.QueryUnescape(keyRaw)
		if err != nil {
			decodedKey = keyRaw
		}
		normKey := strings.ToLower(strings.TrimSpace(decodedKey))
		if _, sensitive := sensitiveQueryKeys[normKey]; sensitive {
			out = append(out, keyRaw+"=[REDACTED]")
		} else {
			out = append(out, part)
		}
	}
	res := strings.Join(out, "&")
	if len(res) <= maxLen {
		return res
	}
	return res[:maxLen]
}

// NormalizeAuthType 仅识别认证方式而不留存明文凭据
func NormalizeAuthType(authHeader string, hasCookie bool) string {
	trimmed := strings.ToLower(strings.TrimSpace(authHeader))
	switch {
	case strings.HasPrefix(trimmed, "bearer"):
		return "bearer"
	case strings.HasPrefix(trimmed, "basic"):
		return "basic"
	case trimmed != "":
		return "other"
	case hasCookie:
		return "cookie"
	default:
		return "none"
	}
}

// AnalyzeSecurity 依据请求特征自动识别常见安全风险等级与标签
func AnalyzeSecurity(in SecurityInput) (riskLevel string, flags string) {
	riskRank := 0
	flagList := make([]string, 0, 4)
	seen := make(map[string]struct{})
	addFlag := func(level int, name string) {
		if _, ok := seen[name]; !ok {
			seen[name] = struct{}{}
			flagList = append(flagList, name)
		}
		if level > riskRank {
			riskRank = level
		}
	}

	rawPath := strings.TrimSpace(in.Path)
	rawQuery := strings.TrimPrefix(strings.TrimSpace(in.QueryString), "?")
	combinedRaw := rawPath
	if rawQuery != "" {
		combinedRaw += "?" + rawQuery
	}
	decodedCombined := decodeBestEffort(combinedRaw)
	lowerCombined := strings.ToLower(combinedRaw + "\n" + decodedCombined)
	lowerPath := strings.ToLower(rawPath + "\n" + decodeBestEffort(rawPath))
	lowerQuery := strings.ToLower(rawQuery + "\n" + decodeBestEffort(rawQuery))
	lowerUA := strings.ToLower(strings.TrimSpace(in.UserAgent))

	// High 风险检测
	if containsAny(lowerCombined, sqliSignatures) {
		addFlag(3, "sqli")
	}
	if containsAny(lowerCombined, xssSignatures) {
		addFlag(3, "xss")
	}
	if containsAny(lowerCombined, pathTraversalSignatures) {
		addFlag(3, "path_traversal")
	}
	if rawQuery != "" && containsAny(lowerQuery, cmdInjectionSignatures) {
		addFlag(3, "cmd_injection")
	}
	if matchesAnyPattern(lowerPath, defaultVulnPatterns) {
		addFlag(3, "vuln_scan")
	}
	if lowerUA != "" && containsAny(lowerUA, scannerUASignatures) {
		addFlag(3, "scanner_ua")
	}

	// Medium 风险检测
	if !in.IsLAN && isAdminPath(strings.ToLower(rawPath)) && (in.StatusCode == 401 || in.StatusCode == 403 || in.StatusCode == 404) {
		addFlag(2, "admin_probe")
	}
	if !in.IsLAN && !in.TrustedProxy && strings.TrimSpace(in.RemoteAddr) != "" &&
		strings.TrimSpace(in.RemoteAddr) == strings.TrimSpace(in.ClientIP) &&
		(strings.TrimSpace(in.XFF) != "" || strings.TrimSpace(in.CFIP) != "") {
		addFlag(2, "xff_spoof")
	}
	if isAuthEndpoint(strings.ToLower(rawPath)) && (in.StatusCode == 401 || in.StatusCode == 403 || in.StatusCode == 429) {
		addFlag(2, "auth_fail")
	}
	if in.StatusCode == 444 || (!in.IsLAN && in.Source == models.AccessLogSourceNginx && in.StatusCode == 403 && strings.TrimSpace(in.UpstreamAddr) == "") {
		addFlag(2, "blocked")
	}

	// Low 风险检测
	if !in.IsLAN && strings.TrimSpace(in.UserAgent) == "" {
		addFlag(1, "empty_ua")
	}
	if !in.IsLAN && strings.EqualFold(strings.TrimSpace(in.Protocol), "HTTP/1.0") {
		addFlag(1, "http10")
	}
	if _, unusual := unusualMethods[strings.ToUpper(strings.TrimSpace(in.Method))]; unusual {
		addFlag(1, "unusual_method")
	}

	switch riskRank {
	case 3:
		riskLevel = models.RiskLevelHigh
	case 2:
		riskLevel = models.RiskLevelMedium
	case 1:
		riskLevel = models.RiskLevelLow
	default:
		riskLevel = models.RiskLevelNone
	}
	return riskLevel, strings.Join(flagList, ",")
}

func splitVulnPatterns(csv string) []string {
	parts := strings.Split(csv, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.ToLower(strings.TrimSpace(p)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func decodeBestEffort(raw string) string {
	if raw == "" {
		return ""
	}
	cur := raw
	for i := 0; i < 2; i++ {
		dec, err := url.QueryUnescape(cur)
		if err != nil || dec == cur {
			break
		}
		cur = dec
	}
	return cur
}

func containsAny(haystack string, needles []string) bool {
	for _, n := range needles {
		if n != "" && strings.Contains(haystack, n) {
			return true
		}
	}
	return false
}

func matchesAnyPattern(haystack string, patterns []string) bool {
	for _, p := range patterns {
		if p != "" && strings.Contains(haystack, p) {
			return true
		}
	}
	return false
}

func isAdminPath(lowerPath string) bool {
	return lowerPath == "/admin" ||
		strings.HasPrefix(lowerPath, "/admin/") ||
		strings.HasPrefix(lowerPath, "/api/admin/") ||
		lowerPath == "/setup" ||
		strings.HasPrefix(lowerPath, "/setup/")
}

func isAuthEndpoint(lowerPath string) bool {
	return strings.HasPrefix(lowerPath, "/api/auth/login") ||
		strings.HasPrefix(lowerPath, "/api/auth/verify-2fa") ||
		strings.HasPrefix(lowerPath, "/api/auth/register") ||
		strings.HasPrefix(lowerPath, "/api/auth/password-reset")
}
