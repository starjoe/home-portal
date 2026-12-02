package nginx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/template"

	"homelab-portal/internal/models"
)

var (
	domainPattern   = regexp.MustCompile(`^[a-zA-Z0-9*.-]+$`)
	bodySizePattern = regexp.MustCompile(`^[0-9]+[kKmMgG]?$`)
)

const l7Template = `# Managed by HomeLab Portal - Service #{{.Service.ID}} ({{.Service.Name}}){{if .EndpointLabel}} - [{{.EndpointLabel}}]{{end}}
{{- if .CrossPort }}
# Port Mapping: WAN :{{.WANPort}} -> Nginx :{{.ListenPort}}
{{- end }}
server {
{{- if .UseTLS }}
    listen {{.ListenPort}} ssl;
    listen [::]:{{.ListenPort}} ssl;
    http2 on;
    ssl_certificate {{.CertPath}};
    ssl_certificate_key {{.KeyPath}};
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_prefer_server_ciphers on;
    ssl_session_cache shared:SSL:10m;
    ssl_session_timeout 10m;
{{- else }}
    listen {{.ListenPort}};
    listen [::]:{{.ListenPort}};
{{- end }}
    server_name {{.Domain}};
{{- if .CrossPort }}
    absolute_redirect off;
{{- end }}

    client_max_body_size {{.ClientMaxBodySize}};
{{- range .PathRoutes }}
{{- if .Label }}

    # Path Route: {{.Label}}
{{- else }}
{{ end }}
    location {{.LocationExpr}} {
        proxy_pass {{.ProxyPassTarget}};
{{- if $.RealIPEnabled }}
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $http_host;
        proxy_set_header X-Forwarded-Port {{$.ForwardedPort}};
{{- else }}
        proxy_set_header Host $http_host;
{{- end }}
{{- if .WebSocketEnabled }}
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
{{- end }}
        proxy_connect_timeout 30s;
        proxy_read_timeout {{.ReadTimeoutSec}}s;
        proxy_send_timeout {{.ReadTimeoutSec}}s;
    }
{{- end }}

    location / {
        proxy_pass {{.UpstreamScheme}}://{{.UpstreamHost}}:{{.UpstreamPort}};
{{- if .RealIPEnabled }}
        proxy_set_header Host $http_host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $http_host;
        proxy_set_header X-Forwarded-Port {{.ForwardedPort}};
{{- else }}
        proxy_set_header Host $http_host;
{{- end }}
{{- if .WebSocketEnabled }}
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
{{- end }}
        proxy_connect_timeout 30s;
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }
{{- if .CustomConfig }}

    # Custom Nginx directives
{{.CustomConfig}}
{{- end }}
}
`

const l4MultiTemplate = `# Managed by HomeLab Portal - L4 Stream Service #{{.Service.ID}} ({{.Service.Name}})
{{- range .Entries }}
{{- if .Label }}
# Port Mapping: {{.Label}}
{{- end }}
{{- if .EnableTCP }}
server {
    listen {{.ListenPort}};
    listen [::]:{{.ListenPort}};
    proxy_pass {{.UpstreamHost}}:{{.UpstreamPort}};
    proxy_connect_timeout 10s;
    proxy_timeout 600s;
}
{{- end }}
{{- if .EnableUDP }}
server {
    listen {{.ListenPort}} udp reuseport;
    listen [::]:{{.ListenPort}} udp reuseport;
    proxy_pass {{.UpstreamHost}}:{{.UpstreamPort}};
    proxy_timeout 60s;
    proxy_responses 1;
}
{{- end }}
{{- end }}
`

var (
	parsedL7Tmpl      = template.Must(template.New("l7").Parse(l7Template))
	parsedL4MultiTmpl = template.Must(template.New("l4").Parse(l4MultiTemplate))
)

type renderedPathRoute struct {
	Label            string
	LocationExpr     string
	ProxyPassTarget  string
	WebSocketEnabled bool
	ReadTimeoutSec   int
}

type l7TemplateData struct {
	Service           *models.Service
	EndpointLabel     string
	Cert              *models.Certificate
	UseTLS            bool
	CertPath          string
	KeyPath           string
	Domain            string
	WANPort           int
	ListenPort        int
	CrossPort         bool
	ForwardedPort     string
	UpstreamScheme    string
	UpstreamHost      string
	UpstreamPort      int
	WebSocketEnabled  bool
	RealIPEnabled     bool
	ClientMaxBodySize string
	PathRoutes        []renderedPathRoute
	CustomConfig      string
}

type streamEntry struct {
	Label        string
	ListenPort   int
	EnableTCP    bool
	EnableUDP    bool
	UpstreamHost string
	UpstreamPort int
}

type l4MultiTemplateData struct {
	Service *models.Service
	Entries []streamEntry
}

// RenderServiceConfig 根据服务配置与证书生成隔离的 Nginx 配置文本（若同时包含 L7 与附加 L4 端口则会合并展示）
func RenderServiceConfig(svc *models.Service, cert *models.Certificate) (string, error) {
	return RenderServiceConfigWithCerts(svc, nil, cert)
}

// RenderServiceConfigWithCerts 支持按各业务关联的不同证书 ID 生成完整的 Nginx 配置预览文本
func RenderServiceConfigWithCerts(svc *models.Service, certsByID map[int64]*models.Certificate, fallbackCert *models.Certificate) (string, error) {
	l7Conf, l4Conf, err := RenderServiceConfigsWithCerts(svc, certsByID, fallbackCert)
	if err != nil {
		return "", err
	}
	var directLines []string
	if svc != nil {
		previewSvc := *svc
		previewSvc.ExposeWAN = true
		for _, ep := range previewSvc.ExposedPortEndpoints() {
			if ep.Direct {
				directLines = append(directLines, fmt.Sprintf("#   WAN :%d/%s -> %s:%d", ep.WANPort, strings.ToUpper(ep.Proto), ep.TargetIP, ep.TargetPort))
			}
		}
	}
	if l7Conf == "" && l4Conf == "" {
		header := "# 当前服务已启用「L4 路由器直通上游」模式，跳过 Nginx Stream 转发。\n# 路由器将直接把外网端口 DNAT 转发至上游内网 IP："
		if len(directLines) == 0 {
			return header + "\n", nil
		}
		return header + "\n" + strings.Join(directLines, "\n") + "\n", nil
	}
	var out strings.Builder
	if l7Conf != "" {
		out.WriteString(l7Conf)
	}
	if l4Conf != "" {
		if out.Len() > 0 {
			out.WriteString("\n# --- L4 Stream 端口转发配置 ---\n")
		}
		out.WriteString(l4Conf)
	}
	if len(directLines) > 0 {
		if out.Len() > 0 {
			out.WriteString("\n# --- 路由器直通上游端口（跳过 Nginx Stream） ---\n")
		} else {
			out.WriteString("# --- 路由器直通上游端口（跳过 Nginx Stream） ---\n")
		}
		out.WriteString(strings.Join(directLines, "\n"))
		out.WriteString("\n")
	}
	return out.String(), nil
}

// RenderServiceConfigs 分别生成隔离的 L7 (http) 与 L4 (stream) Nginx 配置（兼容单证书入口）
func RenderServiceConfigs(svc *models.Service, cert *models.Certificate) (l7Config string, l4Config string, err error) {
	return RenderServiceConfigsWithCerts(svc, nil, cert)
}

// RenderServiceConfigsWithCerts 支持多业务组与多证书映射，分别生成隔离的 L7 (http) 与 L4 (stream) Nginx 配置
func RenderServiceConfigsWithCerts(svc *models.Service, certsByID map[int64]*models.Certificate, fallbackCert *models.Certificate) (l7Config string, l4Config string, err error) {
	if svc == nil {
		return "", "", errors.New("服务对象不能为空")
	}
	effectiveSvc := *svc
	effectiveSvc.ExposeWAN = true
	eps := effectiveSvc.EffectiveEndpoints()
	if len(eps) == 0 {
		return "", "", errors.New("请至少配置 1 条有效的外网反代或端口转发业务")
	}

	l7ListenPorts := make(map[int]bool)
	l7ServerKeys := make(map[string]struct{})
	l4ListenUsed := make(map[string]struct{})

	reserveL4Listen := func(port int, proto string) error {
		p := models.NormalizeTransportProto(proto)
		check := func(sub string) error {
			key := fmt.Sprintf("%s:%d", sub, port)
			if _, exists := l4ListenUsed[key]; exists {
				return fmt.Errorf("Nginx L4 监听端口冲突：%d/%s 在同一应用内重复绑定", port, strings.ToUpper(sub))
			}
			l4ListenUsed[key] = struct{}{}
			return nil
		}
		if p == models.L4ProtoTCP || p == models.L4ProtoTCPUDP {
			if err := check(models.L4ProtoTCP); err != nil {
				return err
			}
		}
		if p == models.L4ProtoUDP || p == models.L4ProtoTCPUDP {
			if err := check(models.L4ProtoUDP); err != nil {
				return err
			}
		}
		return nil
	}

	var l7Blocks []string
	var entries []streamEntry

	for idx, ep := range eps {
		epLabel := strings.TrimSpace(ep.Name)
		mainHost := strings.TrimSpace(ep.UpstreamHost)
		if mainHost == "" || ep.UpstreamPort <= 0 || ep.UpstreamPort > 65535 {
			if epLabel != "" {
				return "", "", fmt.Errorf("业务「%s」上游主机或端口不合法", epLabel)
			}
			return "", "", errors.New("上游主机或端口不合法")
		}
		if strings.ContainsAny(mainHost, " \t\r\n;{}") {
			return "", "", errors.New("上游主机包含非法字符")
		}

		listenPort := ep.ListenPort
		if listenPort <= 0 {
			listenPort = ep.WANPort
		}
		if listenPort <= 0 || listenPort > 65535 {
			return "", "", errors.New("Nginx 监听端口必须在 1-65535 之间")
		}

		if ep.Protocol == models.ProtocolL4 {
			if !ep.L4DirectForward {
				p := models.NormalizeTransportProto(ep.L4Proto)
				if err := reserveL4Listen(listenPort, p); err != nil {
					return "", "", err
				}
				entries = append(entries, streamEntry{
					Label:        epLabel,
					ListenPort:   listenPort,
					EnableTCP:    p == models.L4ProtoTCP || p == models.L4ProtoTCPUDP,
					EnableUDP:    p == models.L4ProtoUDP || p == models.L4ProtoTCPUDP,
					UpstreamHost: mainHost,
					UpstreamPort: ep.UpstreamPort,
				})
			}
		} else {
			domain := strings.TrimSpace(ep.Domain)
			if domain == "" || !domainPattern.MatchString(domain) {
				if epLabel != "" {
					return "", "", fmt.Errorf("业务「%s」L7 反代域名不合法", epLabel)
				}
				return "", "", errors.New("L7 反代域名不合法")
			}
			serverKey := fmt.Sprintf("%d:%s", listenPort, strings.ToLower(domain))
			if _, exists := l7ServerKeys[serverKey]; exists {
				return "", "", fmt.Errorf("L7 域名配置重复：监听端口 %d 下已存在域名 %q", listenPort, domain)
			}
			l7ServerKeys[serverKey] = struct{}{}
			l7ListenPorts[listenPort] = true

			var cert *models.Certificate
			if ep.CertID > 0 && certsByID != nil {
				cert = certsByID[ep.CertID]
			}
			if cert == nil {
				cert = fallbackCert
			}
			useTLS := ep.ForceHTTPS && cert != nil && cert.CertPath != "" && cert.KeyPath != ""
			if ep.ForceHTTPS && !useTLS {
				return "", "", errors.New("开启 HTTPS 时必须提供或自动匹配有效的 SSL 证书")
			}

			scheme := ep.UpstreamScheme
			if scheme != "https" {
				scheme = "http"
			}

			bodySize := strings.TrimSpace(ep.ClientMaxBodySize)
			if bodySize == "" {
				bodySize = "100m"
			}
			if !bodySizePattern.MatchString(bodySize) {
				return "", "", errors.New("client_max_body_size 格式不合法（例如 100m / 2g）")
			}

			custom := strings.TrimSpace(ep.CustomNginxConfig)
			if custom != "" {
				if err := ValidateCustomSnippet(custom); err != nil {
					return "", "", err
				}
				lines := strings.Split(custom, "\n")
				for i, line := range lines {
					lines[i] = "    " + strings.TrimRight(line, "\r")
				}
				custom = strings.Join(lines, "\n")
			}

			var certPath, keyPath string
			if useTLS {
				certPath = resolveNginxFilePath(cert.CertPath)
				keyPath = resolveNginxFilePath(cert.KeyPath)
			}

			renderedRoutes, err := buildRenderedPathRoutes(ep.PathRoutes, mainHost, scheme)
			if err != nil {
				return "", "", err
			}

			crossPort := ep.WANPort > 0 && ep.WANPort != listenPort
			forwardedPort := "$server_port"
			if crossPort {
				forwardedPort = strconv.Itoa(ep.WANPort)
			}

			if len(eps) > 1 && epLabel == "" {
				epLabel = fmt.Sprintf("L7 #%d", idx+1)
			}

			var buf bytes.Buffer
			if err := parsedL7Tmpl.Execute(&buf, l7TemplateData{
				Service:           svc,
				EndpointLabel:     epLabel,
				Cert:              cert,
				UseTLS:            useTLS,
				CertPath:          certPath,
				KeyPath:           keyPath,
				Domain:            domain,
				WANPort:           ep.WANPort,
				ListenPort:        listenPort,
				CrossPort:         crossPort,
				ForwardedPort:     forwardedPort,
				UpstreamScheme:    scheme,
				UpstreamHost:      mainHost,
				UpstreamPort:      ep.UpstreamPort,
				WebSocketEnabled:  ep.WebSocketEnabled,
				RealIPEnabled:     ep.RealIPEnabled,
				ClientMaxBodySize: bodySize,
				PathRoutes:        renderedRoutes,
				CustomConfig:      custom,
			}); err != nil {
				return "", "", err
			}
			l7Blocks = append(l7Blocks, strings.TrimSpace(buf.String()))
		}

		for _, extra := range ep.ExtraPorts {
			epHost := strings.TrimSpace(extra.UpstreamHost)
			if epHost == "" {
				epHost = mainHost
			}
			if strings.ContainsAny(epHost, " \t\r\n;{}") {
				return "", "", errors.New("附加端口映射的上游主机包含非法字符")
			}
			epUpPort := extra.UpstreamPort
			if epUpPort <= 0 {
				epUpPort = extra.WANPort
			}
			if epUpPort <= 0 || epUpPort > 65535 {
				return "", "", fmt.Errorf("附加端口映射上游端口 (%d) 必须在 1-65535 之间", epUpPort)
			}
			if ep.L4DirectForward {
				continue
			}
			epListen := extra.ListenPort
			if epListen <= 0 {
				epListen = extra.WANPort
			}
			if epListen <= 0 || epListen > 65535 {
				return "", "", fmt.Errorf("附加端口映射 listen_port (%d) 必须在 1-65535 之间", epListen)
			}
			p := models.NormalizeTransportProto(extra.Proto)
			if err := reserveL4Listen(epListen, p); err != nil {
				return "", "", err
			}
			entryLabel := strings.TrimSpace(extra.Label)
			if epLabel != "" && entryLabel != "" {
				entryLabel = epLabel + " - " + entryLabel
			} else if entryLabel == "" {
				entryLabel = epLabel
			}
			entries = append(entries, streamEntry{
				Label:        entryLabel,
				ListenPort:   epListen,
				EnableTCP:    p == models.L4ProtoTCP || p == models.L4ProtoTCPUDP,
				EnableUDP:    p == models.L4ProtoUDP || p == models.L4ProtoTCPUDP,
				UpstreamHost: epHost,
				UpstreamPort: epUpPort,
			})
		}
	}

	// 检查非直通 L4 TCP 监听端口是否与 L7 HTTP/HTTPS 监听端口冲突
	for p := range l7ListenPorts {
		if _, conflict := l4ListenUsed[fmt.Sprintf("%s:%d", models.L4ProtoTCP, p)]; conflict {
			return "", "", fmt.Errorf("Nginx 监听端口冲突：%d/TCP 同时被 L7 反代与 L4 Stream 转发占用", p)
		}
	}

	if len(l7Blocks) > 0 {
		l7Config = strings.Join(l7Blocks, "\n\n") + "\n"
	}

	if len(entries) > 0 {
		var l4Buf bytes.Buffer
		if err := parsedL4MultiTmpl.Execute(&l4Buf, l4MultiTemplateData{
			Service: svc,
			Entries: entries,
		}); err != nil {
			return "", "", err
		}
		l4Config = l4Buf.String()
	}

	return l7Config, l4Config, nil
}

// ValidatePathRoutePath 校验 L7 子路径规则格式并返回清洗后的路径
func ValidatePathRoutePath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" || !strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("子路径 %q 必须以 / 开头（例如 /ws/id）", raw)
	}
	if p == "/" {
		return "", errors.New("子路径不能为根路径 /（根路径已由主上游配置默认承接）")
	}
	if strings.ContainsAny(p, " \t\r\n;{}#\"'\\?") {
		return "", fmt.Errorf("子路径 %q 包含非法字符", raw)
	}
	return p, nil
}

func resolveNginxFilePath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" || filepath.IsAbs(trimmed) {
		return trimmed
	}
	if _, err := os.Stat(trimmed); err == nil {
		if abs, absErr := filepath.Abs(trimmed); absErr == nil {
			return abs
		}
	}
	return trimmed
}

func buildRenderedPathRoutes(routes []models.ServicePathRoute, defaultHost, defaultScheme string) ([]renderedPathRoute, error) {
	if len(routes) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(routes))
	out := make([]renderedPathRoute, 0, len(routes))
	for _, r := range routes {
		if strings.TrimSpace(r.Path) == "" && r.UpstreamPort <= 0 {
			continue
		}
		p, err := ValidatePathRoutePath(r.Path)
		if err != nil {
			return nil, err
		}
		matchType := models.NormalizePathMatchType(r.MatchType)
		key := matchType + ":" + p
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("子路径路由冲突：路径 %q（匹配方式 %s）重复配置", p, matchType)
		}
		seen[key] = struct{}{}

		rHost := strings.TrimSpace(r.UpstreamHost)
		if rHost == "" {
			rHost = defaultHost
		}
		if rHost == "" || strings.ContainsAny(rHost, " \t\r\n;{}") {
			return nil, fmt.Errorf("子路径 %q 的上游主机不合法", p)
		}
		if r.UpstreamPort <= 0 || r.UpstreamPort > 65535 {
			return nil, fmt.Errorf("子路径 %q 的上游端口 (%d) 必须在 1-65535 之间", p, r.UpstreamPort)
		}

		rScheme := strings.ToLower(strings.TrimSpace(r.UpstreamScheme))
		if rScheme == "" {
			rScheme = defaultScheme
		} else if rScheme != "https" {
			rScheme = "http"
		}

		timeout := r.ReadTimeoutSec
		if timeout <= 0 {
			timeout = 300
		} else if timeout > 86400 {
			return nil, fmt.Errorf("子路径 %q 的读取超时 (%d) 不能超过 86400 秒", p, timeout)
		}

		baseTarget := fmt.Sprintf("%s://%s:%d", rScheme, rHost, r.UpstreamPort)
		var locExpr, proxyTarget string
		switch matchType {
		case models.PathMatchExact:
			locExpr = "= " + p
			proxyTarget = baseTarget
		case models.PathMatchPreferPrefix:
			locPath := p
			if r.StripPrefix && !strings.HasSuffix(locPath, "/") {
				locPath += "/"
			}
			locExpr = "^~ " + locPath
			proxyTarget = baseTarget
			if r.StripPrefix {
				proxyTarget += "/"
			}
		default:
			locPath := p
			if r.StripPrefix && !strings.HasSuffix(locPath, "/") {
				locPath += "/"
			}
			locExpr = locPath
			proxyTarget = baseTarget
			if r.StripPrefix {
				proxyTarget += "/"
			}
		}

		out = append(out, renderedPathRoute{
			Label:            strings.TrimSpace(r.Label),
			LocationExpr:     locExpr,
			ProxyPassTarget:  proxyTarget,
			WebSocketEnabled: r.WebSocketEnabled,
			ReadTimeoutSec:   timeout,
		})
	}
	return out, nil
}

// ValidateCustomSnippet 校验自定义 Nginx 配置片段禁止包含全局顶层指令
func ValidateCustomSnippet(snippet string) error {
	lower := strings.ToLower(snippet)
	forbidden := []string{"events {", "http {", "stream {", "pid ", "user ", "load_module "}
	for _, f := range forbidden {
		if strings.Contains(lower, f) {
			return fmt.Errorf("Nginx 配置片段禁止包含全局顶层指令 %q", strings.TrimSpace(f))
		}
	}
	return nil
}
