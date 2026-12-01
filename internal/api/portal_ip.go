package api

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/middleware"
)

const (
	ipGeoCacheTTL        = 10 * time.Minute
	ipGeoFailureCacheTTL = 45 * time.Second
	ipGeoMaxCacheEntries = 256
	ipRefreshCooldown    = 10 * time.Second
)

// PortalIPInfo 返回给门户首页的当前访问者 IP 及公网归属地信息
type PortalIPInfo struct {
	ClientIP     string    `json:"client_ip"`
	IPVersion    string    `json:"ip_version"`
	IsLAN        bool      `json:"is_lan"`
	NetworkScope string    `json:"network_scope"`
	PublicIP     string    `json:"public_ip"`
	Country      string    `json:"country"`
	Region       string    `json:"region"`
	City         string    `json:"city"`
	ISP          string    `json:"isp"`
	Org          string    `json:"org"`
	ASN          string    `json:"asn"`
	Timezone     string    `json:"timezone"`
	LookupOK     bool      `json:"lookup_ok"`
	Source       string    `json:"source"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type ipGeoSummary struct {
	PublicIP  string
	Country   string
	Region    string
	City      string
	ISP       string
	Org       string
	ASN       string
	Timezone  string
	LookupOK  bool
	Source    string
	UpdatedAt time.Time
}

type cachedIPGeo struct {
	data      ipGeoSummary
	expiresAt time.Time
}

type ipLookupProvider struct {
	kind    string
	baseURL string
}

func defaultIPLookupProviders() []ipLookupProvider {
	return []ipLookupProvider{
		{kind: "ip-api", baseURL: "http://ip-api.com"},
		{kind: "ipwhois", baseURL: "https://ipwho.is"},
		{kind: "ipsb", baseURL: "https://api.ip.sb"},
	}
}

func newIPLookupHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			TLSClientConfig: &tls.Config{
				CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384},
			},
		},
	}
}

// IPInfo 查询当前访问者的来源 IP、网络环境及公网 IP 归属地摘要（绝不返回宿主机内网 IP）
func (h *PortalHandler) IPInfo(c *gin.Context) {
	ctx := c.Request.Context()
	clientIP := strings.TrimSpace(middleware.RealClientIP(c))
	settings, _ := h.store.GetSettings(ctx)
	allowCIDRs := "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"
	if h.cfg != nil && len(h.cfg.AdminAllowCIDRs) > 0 {
		allowCIDRs = strings.Join(h.cfg.AdminAllowCIDRs, ",")
	}
	if settings != nil && strings.TrimSpace(settings.AdminAllowCIDRs) != "" {
		allowCIDRs = settings.AdminAllowCIDRs
	}

	isLAN := middleware.IsIPInCIDRCSV(clientIP, allowCIDRs)
	if visitorIP, ok := resolveVisitorPublicIPFromHeaders(c, clientIP, isLAN); ok {
		clientIP = visitorIP
		isLAN = middleware.IsIPInCIDRCSV(clientIP, allowCIDRs)
	}
	ipVersion, networkScope := classifyClientIP(clientIP, isLAN)
	lang := normalizeIPLookupLang(c.Query("lang"))
	forceRefresh := c.Query("refresh") == "1" || strings.EqualFold(c.Query("refresh"), "true")

	info := PortalIPInfo{
		ClientIP:     clientIP,
		IPVersion:    ipVersion,
		IsLAN:        isLAN,
		NetworkScope: networkScope,
		UpdatedAt:    time.Now().UTC(),
	}

	// 内网访客查询本机公网出口 IP 及其归属地；外网访客直接查询访客自身公网 IP 的归属地
	targetIP := ""
	if !isLAN && networkScope == "wan" {
		if addr, err := netip.ParseAddr(clientIP); err == nil {
			addr = addr.Unmap()
			if !isBlockedPublicTargetIP(addr) {
				targetIP = addr.String()
				info.PublicIP = targetIP
			}
		}
	}

	geo := h.lookupIPGeo(ctx, targetIP, lang, forceRefresh)
	if geo.PublicIP != "" {
		info.PublicIP = geo.PublicIP
	}
	info.Country = geo.Country
	info.Region = geo.Region
	info.City = geo.City
	info.ISP = geo.ISP
	info.Org = geo.Org
	info.ASN = geo.ASN
	info.Timezone = geo.Timezone
	info.LookupOK = geo.LookupOK
	info.Source = geo.Source
	if !geo.UpdatedAt.IsZero() {
		info.UpdatedAt = geo.UpdatedAt
	}

	c.JSON(http.StatusOK, info)
}

func resolveVisitorPublicIPFromHeaders(c *gin.Context, fallbackIP string, fallbackIsLAN bool) (string, bool) {
	isValidVisitorPublic := func(raw string) (string, bool) {
		addr, err := netip.ParseAddr(strings.TrimSpace(raw))
		if err != nil {
			return "", false
		}
		addr = addr.Unmap()
		if isBlockedPublicTargetIP(addr) {
			return "", false
		}
		ipStr := addr.String()
		if middleware.IsCloudflareIP(ipStr) {
			return "", false
		}
		return ipStr, true
	}

	// 1. 常见 CDN 透传真实访客 IP 请求头
	for _, header := range []string{
		"CF-Connecting-IP",
		"True-Client-IP",
		"EO-Connecting-IP",
		"Ali-CDN-Real-IP",
		"Fastly-Client-IP",
	} {
		if ip, ok := isValidVisitorPublic(c.GetHeader(header)); ok {
			return ip, true
		}
	}

	isProxied := fallbackIsLAN || middleware.IsCloudflareIP(fallbackIP)

	// 2. X-Forwarded-For：当经过本地/Docker 反代、Cloudflare 或包含多级代理链时，取最左侧非 CDN 公网 IP
	if xff := c.GetHeader("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if isProxied || len(parts) >= 2 {
			for _, part := range parts {
				if ip, ok := isValidVisitorPublic(part); ok {
					return ip, true
				}
			}
		}
	}

	// 3. X-Real-IP：仅在经过本地/Docker 反代或 Cloudflare 边缘节点时采纳
	if isProxied {
		if ip, ok := isValidVisitorPublic(c.GetHeader("X-Real-IP")); ok {
			return ip, true
		}
	}

	return "", false
}

func classifyClientIP(ipStr string, isLAN bool) (ipVersion string, networkScope string) {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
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

func normalizeIPLookupLang(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "en" || strings.HasPrefix(lower, "en-") || strings.HasPrefix(lower, "en_") {
		return "en"
	}
	return "zh-CN"
}

func (h *PortalHandler) lookupIPGeo(ctx context.Context, targetIP, lang string, forceRefresh bool) ipGeoSummary {
	cacheKey := targetIP + "|" + lang
	now := time.Now().UTC()

	h.ipCacheMu.RLock()
	cached, exists := h.ipGeoCache[cacheKey]
	lastForce := h.ipLastForceAt[cacheKey]
	h.ipCacheMu.RUnlock()

	if forceRefresh && !lastForce.IsZero() && now.Sub(lastForce) < ipRefreshCooldown {
		forceRefresh = false
	}

	if !forceRefresh && exists && now.Before(cached.expiresAt) {
		return cached.data
	}

	providers := h.ipLookupBaseURLs
	if len(providers) == 0 {
		providers = defaultIPLookupProviders()
	}
	client := h.ipLookupClient
	if client == nil {
		client = newIPLookupHTTPClient()
	}

	var result ipGeoSummary
	for _, provider := range providers {
		if geo, ok := queryIPProvider(ctx, client, provider, targetIP, lang); ok {
			result = geo
			break
		}
	}

	if result.UpdatedAt.IsZero() {
		result.UpdatedAt = now
	}
	ttl := ipGeoCacheTTL
	if !result.LookupOK {
		ttl = ipGeoFailureCacheTTL
	}

	h.ipCacheMu.Lock()
	if forceRefresh {
		h.ipLastForceAt[cacheKey] = now
	}
	if len(h.ipGeoCache) >= ipGeoMaxCacheEntries {
		for k, v := range h.ipGeoCache {
			if now.After(v.expiresAt) {
				delete(h.ipGeoCache, k)
			}
		}
		if len(h.ipGeoCache) >= ipGeoMaxCacheEntries {
			clear(h.ipGeoCache)
		}
	}
	h.ipGeoCache[cacheKey] = cachedIPGeo{
		data:      result,
		expiresAt: now.Add(ttl),
	}
	h.ipCacheMu.Unlock()

	return result
}

func queryIPProvider(ctx context.Context, client *http.Client, provider ipLookupProvider, targetIP, lang string) (ipGeoSummary, bool) {
	base := strings.TrimRight(strings.TrimSpace(provider.baseURL), "/")
	if base == "" {
		return ipGeoSummary{}, false
	}
	escapedIP := url.PathEscape(targetIP)
	var reqURL string
	switch provider.kind {
	case "ip-api":
		if targetIP != "" {
			reqURL = fmt.Sprintf("%s/json/%s?fields=status,country,regionName,city,isp,org,as,timezone,query&lang=%s", base, escapedIP, url.QueryEscape(lang))
		} else {
			reqURL = fmt.Sprintf("%s/json/?fields=status,country,regionName,city,isp,org,as,timezone,query&lang=%s", base, url.QueryEscape(lang))
		}
	case "ipwhois":
		if targetIP != "" {
			reqURL = fmt.Sprintf("%s/%s?lang=%s", base, escapedIP, url.QueryEscape(lang))
		} else {
			reqURL = fmt.Sprintf("%s/?lang=%s", base, url.QueryEscape(lang))
		}
	case "ipsb":
		if targetIP != "" {
			reqURL = fmt.Sprintf("%s/geoip/%s", base, escapedIP)
		} else {
			reqURL = fmt.Sprintf("%s/geoip", base)
		}
	default:
		return ipGeoSummary{}, false
	}

	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL, nil)
	if err != nil {
		return ipGeoSummary{}, false
	}
	req.Header.Set("User-Agent", portalProbeUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return ipGeoSummary{}, false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ipGeoSummary{}, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil || len(body) == 0 {
		return ipGeoSummary{}, false
	}

	now := time.Now().UTC()
	switch provider.kind {
	case "ip-api":
		var payload struct {
			Status     string `json:"status"`
			Country    string `json:"country"`
			RegionName string `json:"regionName"`
			City       string `json:"city"`
			ISP        string `json:"isp"`
			Org        string `json:"org"`
			AS         string `json:"as"`
			Timezone   string `json:"timezone"`
			Query      string `json:"query"`
		}
		if err := json.Unmarshal(body, &payload); err != nil || strings.ToLower(payload.Status) != "success" {
			return ipGeoSummary{}, false
		}
		return ipGeoSummary{
			PublicIP:  strings.TrimSpace(payload.Query),
			Country:   strings.TrimSpace(payload.Country),
			Region:    strings.TrimSpace(payload.RegionName),
			City:      strings.TrimSpace(payload.City),
			ISP:       strings.TrimSpace(payload.ISP),
			Org:       strings.TrimSpace(payload.Org),
			ASN:       strings.TrimSpace(payload.AS),
			Timezone:  strings.TrimSpace(payload.Timezone),
			LookupOK:  true,
			Source:    "ip-api.com",
			UpdatedAt: now,
		}, true

	case "ipwhois":
		var payload struct {
			Success    bool   `json:"success"`
			IP         string `json:"ip"`
			Country    string `json:"country"`
			Region     string `json:"region"`
			City       string `json:"city"`
			Connection struct {
				ASN int    `json:"asn"`
				Org string `json:"org"`
				ISP string `json:"isp"`
			} `json:"connection"`
			Timezone struct {
				ID string `json:"id"`
			} `json:"timezone"`
		}
		if err := json.Unmarshal(body, &payload); err != nil || !payload.Success {
			return ipGeoSummary{}, false
		}
		asnStr := ""
		if payload.Connection.ASN > 0 {
			asnStr = "AS" + strconv.Itoa(payload.Connection.ASN)
		}
		return ipGeoSummary{
			PublicIP:  strings.TrimSpace(payload.IP),
			Country:   strings.TrimSpace(payload.Country),
			Region:    strings.TrimSpace(payload.Region),
			City:      strings.TrimSpace(payload.City),
			ISP:       strings.TrimSpace(payload.Connection.ISP),
			Org:       strings.TrimSpace(payload.Connection.Org),
			ASN:       asnStr,
			Timezone:  strings.TrimSpace(payload.Timezone.ID),
			LookupOK:  true,
			Source:    "ipwho.is",
			UpdatedAt: now,
		}, true

	case "ipsb":
		var payload struct {
			IP           string `json:"ip"`
			Country      string `json:"country"`
			Region       string `json:"region"`
			City         string `json:"city"`
			ISP          string `json:"isp"`
			Organization string `json:"organization"`
			ASN          int    `json:"asn"`
			Timezone     string `json:"timezone"`
		}
		if err := json.Unmarshal(body, &payload); err != nil || strings.TrimSpace(payload.IP) == "" {
			return ipGeoSummary{}, false
		}
		asnStr := ""
		if payload.ASN > 0 {
			asnStr = "AS" + strconv.Itoa(payload.ASN)
		}
		return ipGeoSummary{
			PublicIP:  strings.TrimSpace(payload.IP),
			Country:   strings.TrimSpace(payload.Country),
			Region:    strings.TrimSpace(payload.Region),
			City:      strings.TrimSpace(payload.City),
			ISP:       strings.TrimSpace(payload.ISP),
			Org:       strings.TrimSpace(payload.Organization),
			ASN:       asnStr,
			Timezone:  strings.TrimSpace(payload.Timezone),
			LookupOK:  true,
			Source:    "api.ip.sb",
			UpdatedAt: now,
		}, true
	}
	return ipGeoSummary{}, false
}
