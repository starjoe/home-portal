package api

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

type PortalHandler struct {
	store            *store.Store
	cfg              *config.Config
	httpClient       *http.Client
	publicHTTPClient      *http.Client
	bingBaseURL           string
	wallhavenBaseURL      string
	wallhavenThumbBaseURL string
	wallhavenFullBaseURL  string
	picsumBaseURL         string
	cacheMu               sync.RWMutex
	faviconCache          map[int64]cachedFavicon
	previewCache          map[int64]cachedPreview
	bingMu                sync.RWMutex
	bingItems             []bingArchiveEntry
	bingExpiresAt         time.Time
	bingRevision          int64
	bingUpdatedAt         time.Time
	bingLastForceAt       time.Time
	bingImages            map[int]cachedBingImage
	onlineWpMu            sync.RWMutex
	onlineWpBatches       map[string]cachedOnlineWallpaperBatch
	onlineWpImages        map[string]cachedBingImage
	onlineWpLastPage      map[string]int
	siteCacheMu      sync.RWMutex
	siteFaviconCache map[string]cachedSiteFavicon
	siteMetaCache    map[string]cachedSiteMeta
	ipCacheMu        sync.RWMutex
	ipGeoCache       map[string]cachedIPGeo
	ipLastForceAt    map[string]time.Time
	ipLookupClient   *http.Client
	ipLookupBaseURLs []ipLookupProvider
}

func NewPortalHandler(st *store.Store, cfg *config.Config) *PortalHandler {
	return &PortalHandler{
		store: st,
		cfg:   cfg,
		httpClient: &http.Client{
			Timeout: 8 * time.Second,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				TLSClientConfig: &tls.Config{
					InsecureSkipVerify: true,
					CurvePreferences:   []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384},
				},
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
		publicHTTPClient:      newPublicOnlyHTTPClient(),
		bingBaseURL:           "https://cn.bing.com",
		wallhavenBaseURL:      "https://wallhaven.cc",
		wallhavenThumbBaseURL: "https://th.wallhaven.cc",
		wallhavenFullBaseURL:  "https://w.wallhaven.cc",
		picsumBaseURL:         "https://picsum.photos",
		faviconCache:          make(map[int64]cachedFavicon),
		previewCache:          make(map[int64]cachedPreview),
		bingImages:            make(map[int]cachedBingImage),
		onlineWpBatches:       make(map[string]cachedOnlineWallpaperBatch),
		onlineWpImages:        make(map[string]cachedBingImage),
		onlineWpLastPage:      make(map[string]int),
		siteFaviconCache: make(map[string]cachedSiteFavicon),
		siteMetaCache:    make(map[string]cachedSiteMeta),
		ipGeoCache:       make(map[string]cachedIPGeo),
		ipLastForceAt:    make(map[string]time.Time),
		ipLookupClient:   newIPLookupHTTPClient(),
		ipLookupBaseURLs: defaultIPLookupProviders(),
	}
}

// PortalServiceDTO 面向前台家庭引导页的安全脱敏应用卡片视图
type PortalServiceDTO struct {
	ID              int64  `json:"id"`
	Name            string `json:"name"`
	GroupName       string `json:"group_name"`
	Description     string `json:"description"`
	Icon            string `json:"icon"`
	FaviconURL      string `json:"favicon_url"`
	SortOrder       int    `json:"sort_order"`
	Visibility      string `json:"visibility"`
	LANURL          string `json:"lan_url"`
	ExternalURL     string `json:"external_url"`
	WANURL          string                        `json:"wan_url"`
	ExposeWAN       bool                          `json:"expose_wan"`
	Protocol        string                        `json:"protocol"`
	L4Proto         string                        `json:"l4_proto"`
	L4DirectForward bool                          `json:"l4_direct_forward"`
	ExtraPorts      []models.ServicePortMapping   `json:"extra_ports"`
	EndpointsCount  int                           `json:"endpoints_count"`
	L7Count         int                           `json:"l7_count"`
	L4PortCount     int                           `json:"l4_port_count"`
	Status          string                        `json:"status"`
	HealthStatus    string `json:"health_status"`
	HealthLatencyMs int64  `json:"health_latency_ms"`
}

// LANProbe 提供给引导页前端用于探测当前访问来源是否处于局域网环境
func (h *PortalHandler) LANProbe(c *gin.Context) {
	clientIP := middleware.RealClientIP(c)
	settings, _ := h.store.GetSettings(c.Request.Context())
	allowCIDRs := "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"
	if settings != nil && settings.AdminAllowCIDRs != "" {
		allowCIDRs = settings.AdminAllowCIDRs
	}
	isLAN := middleware.IsIPInCIDRCSV(clientIP, allowCIDRs)
	c.JSON(http.StatusOK, gin.H{
		"ok":        true,
		"is_lan":    isLAN,
		"client_ip": clientIP,
	})
}

// ListPortalServices 按当前登录身份与角色可见性返回可访问的引导页应用列表
func (h *PortalHandler) ListPortalServices(c *gin.Context) {
	ctx := c.Request.Context()
	services, err := h.store.ListServices(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	settings, _ := h.store.GetSettings(ctx)

	user := middleware.CurrentUser(c)
	sess := middleware.CurrentSession(c)
	authenticated := user != nil && sess != nil && !sess.Pending2FA

	role := "guest"
	if authenticated {
		role = user.Role
	}

	items := make([]PortalServiceDTO, 0, len(services))
	for _, svc := range services {
		if !isVisibleForRole(svc.Visibility, role) {
			continue
		}
		faviconURL := ""
		if resolveServiceProbeTarget(&svc) != "" || strings.HasPrefix(svc.Icon, "http://") || strings.HasPrefix(svc.Icon, "https://") {
			faviconURL = fmt.Sprintf("/api/portal/services/%d/favicon", svc.ID)
		}
		epCount, l7Count, l4PortCount := summarizeServiceEndpoints(&svc)
		items = append(items, PortalServiceDTO{
			ID:              svc.ID,
			Name:            svc.Name,
			GroupName:       svc.GroupName,
			Description:     svc.Description,
			Icon:            svc.Icon,
			FaviconURL:      faviconURL,
			SortOrder:       svc.SortOrder,
			Visibility:      svc.Visibility,
			LANURL:          svc.LANURL,
			ExternalURL:     svc.ExternalURL,
			WANURL:          buildWANURL(&svc, settings),
			ExposeWAN:       svc.ExposeWAN,
			Protocol:        svc.Protocol,
			L4Proto:         svc.L4Proto,
			L4DirectForward: svc.L4DirectForward,
			ExtraPorts:      svc.ExtraPorts,
			EndpointsCount:  epCount,
			L7Count:         l7Count,
			L4PortCount:     l4PortCount,
			Status:          svc.Status,
			HealthStatus:    svc.HealthStatus,
			HealthLatencyMs: svc.HealthLatencyMs,
		})
	}

	siteTitle := "家庭网络门户"
	ddnsDomain := ""
	if settings != nil {
		if settings.SiteTitle != "" {
			siteTitle = settings.SiteTitle
		}
		ddnsDomain = settings.DDNSDomain
	}

	c.JSON(http.StatusOK, gin.H{
		"site_title":  siteTitle,
		"ddns_domain": ddnsDomain,
		"services":    items,
	})
}

func isVisibleForRole(visibility, role string) bool {
	switch visibility {
	case models.VisibilityPublic:
		return true
	case models.VisibilityMember:
		return role == models.RoleMember || role == models.RoleAdmin
	case models.VisibilityAdmin:
		return role == models.RoleAdmin
	default:
		return role == models.RoleAdmin
	}
}

func summarizeServiceEndpoints(svc *models.Service) (total int, l7Count int, l4PortCount int) {
	if svc == nil || !svc.ExposeWAN {
		return 0, 0, 0
	}
	eps := svc.EffectiveEndpoints()
	total = len(eps)
	for _, ep := range eps {
		if ep.Protocol == models.ProtocolL7 {
			l7Count++
			l4PortCount += len(ep.ExtraPorts)
		} else {
			l4PortCount += 1 + len(ep.ExtraPorts)
		}
	}
	return total, l7Count, l4PortCount
}

func buildWANURL(svc *models.Service, settings *models.SystemSettings) string {
	if !svc.ExposeWAN {
		return strings.TrimSpace(svc.ExternalURL)
	}
	primary := svc.PrimaryEndpoint()
	proto := svc.Protocol
	domain := svc.Domain
	forceHTTPS := svc.ForceHTTPS
	wanPort := svc.WANPort
	if primary != nil {
		proto = primary.Protocol
		domain = primary.Domain
		forceHTTPS = primary.ForceHTTPS
		wanPort = primary.WANPort
	}
	if proto == models.ProtocolL4 {
		host := ""
		if settings != nil {
			host = settings.DDNSDomain
		}
		if host == "" {
			host = domain
		}
		if host == "" || wanPort <= 0 {
			return ""
		}
		return fmt.Sprintf("%s:%d", host, wanPort)
	}

	if domain == "" {
		return ""
	}
	scheme := "http"
	if forceHTTPS {
		scheme = "https"
	}
	port := wanPort
	if port <= 0 && settings != nil {
		port = settings.DefaultWANHTTPSPort
	}
	var baseURL string
	if (scheme == "https" && port == 443) || (scheme == "http" && port == 80) || port <= 0 {
		baseURL = fmt.Sprintf("%s://%s", scheme, domain)
	} else {
		baseURL = fmt.Sprintf("%s://%s:%d", scheme, domain, port)
	}

	ext := strings.TrimSpace(svc.ExternalURL)
	if ext != "" {
		if strings.HasPrefix(ext, "http://") || strings.HasPrefix(ext, "https://") || strings.Contains(ext, "://") {
			return ext
		}
		if ext == "/" {
			return baseURL
		}
		if strings.HasPrefix(ext, "/") {
			return baseURL + ext
		}
		return baseURL + "/" + ext
	}

	if suffix := extractURLSuffix(svc.LANURL); suffix != "" {
		return baseURL + suffix
	}
	return baseURL
}

func extractURLSuffix(rawURL string) string {
	raw := strings.TrimSpace(rawURL)
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	path := u.EscapedPath()
	if (path == "" || path == "/") && u.RawQuery == "" && u.Fragment == "" {
		return ""
	}
	var sb strings.Builder
	if path == "" {
		sb.WriteByte('/')
	} else {
		sb.WriteString(path)
	}
	if u.RawQuery != "" {
		sb.WriteByte('?')
		sb.WriteString(u.RawQuery)
	}
	if u.Fragment != "" {
		sb.WriteByte('#')
		sb.WriteString(u.EscapedFragment())
	}
	return sb.String()
}
