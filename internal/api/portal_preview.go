package api

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
)

type cachedFavicon struct {
	data         []byte
	contentType  string
	notFound     bool
	svcUpdatedAt time.Time
	expiresAt    time.Time
}

// ServicePreviewMeta 描述引导页卡片的页面预览信息
type ServicePreviewMeta struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	ThemeColor  string `json:"theme_color"`
	OGImage     string `json:"og_image"`
	CanEmbed    bool   `json:"can_embed"`
	StatusCode  int    `json:"status_code"`
	TargetURL   string `json:"target_url"`
}

type cachedPreview struct {
	meta         ServicePreviewMeta
	svcUpdatedAt time.Time
	expiresAt    time.Time
}

var (
	reTitleTag    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reLinkTag     = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	reMetaTag     = regexp.MustCompile(`(?is)<meta\b[^>]*>`)
	reAttrRel     = regexp.MustCompile(`(?is)\brel\s*=\s*["']?([^"'>\s][^"'>]*)["']?`)
	reAttrHref    = regexp.MustCompile(`(?is)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	reAttrName    = regexp.MustCompile(`(?is)\b(?:name|property)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	reAttrContent = regexp.MustCompile(`(?is)\bcontent\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
)

// ServiceFavicon 代理拉取并缓存已注册服务的真实 Favicon 图标（受角色可见性权限约束）
func (h *PortalHandler) ServiceFavicon(c *gin.Context) {
	svc, ok := h.authorizePortalService(c)
	if !ok {
		return
	}

	now := time.Now()
	h.cacheMu.RLock()
	cached, exists := h.faviconCache[svc.ID]
	h.cacheMu.RUnlock()
	if exists && now.Before(cached.expiresAt) && !svc.UpdatedAt.After(cached.svcUpdatedAt) {
		if cached.notFound {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "public, max-age=3600")
		c.Data(http.StatusOK, cached.contentType, cached.data)
		return
	}

	data, ct, found := h.fetchServiceFavicon(c.Request.Context(), svc)
	ttl := 6 * time.Hour
	if !found {
		ttl = 60 * time.Second
	}
	h.cacheMu.Lock()
	h.faviconCache[svc.ID] = cachedFavicon{
		data:         data,
		contentType:  ct,
		notFound:     !found,
		svcUpdatedAt: svc.UpdatedAt,
		expiresAt:    now.Add(ttl),
	}
	h.cacheMu.Unlock()

	if !found {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "public, max-age=3600")
	c.Data(http.StatusOK, ct, data)
}

// ServicePreview 探测并返回已注册服务首页的标题、描述、主题色及是否允许 iframe 嵌入
func (h *PortalHandler) ServicePreview(c *gin.Context) {
	svc, ok := h.authorizePortalService(c)
	if !ok {
		return
	}

	now := time.Now()
	h.cacheMu.RLock()
	cached, exists := h.previewCache[svc.ID]
	h.cacheMu.RUnlock()
	if exists && now.Before(cached.expiresAt) && !svc.UpdatedAt.After(cached.svcUpdatedAt) {
		c.JSON(http.StatusOK, cached.meta)
		return
	}

	meta := h.fetchServicePreview(c.Request.Context(), svc)
	h.cacheMu.Lock()
	h.previewCache[svc.ID] = cachedPreview{
		meta:         meta,
		svcUpdatedAt: svc.UpdatedAt,
		expiresAt:    now.Add(30 * time.Minute),
	}
	h.cacheMu.Unlock()

	c.JSON(http.StatusOK, meta)
}

func (h *PortalHandler) authorizePortalService(c *gin.Context) (*models.Service, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.Status(http.StatusNotFound)
		return nil, false
	}
	svc, err := h.store.GetService(c.Request.Context(), id)
	if err != nil {
		c.Status(http.StatusNotFound)
		return nil, false
	}

	user := middleware.CurrentUser(c)
	sess := middleware.CurrentSession(c)
	role := "guest"
	if user != nil && sess != nil && !sess.Pending2FA {
		role = user.Role
	}
	if !isVisibleForRole(svc.Visibility, role) {
		c.Status(http.StatusNotFound)
		return nil, false
	}
	return svc, true
}

func (h *PortalHandler) fetchServiceFavicon(ctx context.Context, svc *models.Service) ([]byte, string, bool) {
	// 1. 若管理员直接填了自定义图标 URL，优先尝试抓取
	if strings.HasPrefix(svc.Icon, "http://") || strings.HasPrefix(svc.Icon, "https://") {
		if data, ct, ok := h.downloadImage(ctx, svc.Icon); ok {
			return data, ct, true
		}
	}

	target := resolveServiceProbeTarget(svc)
	if target == "" {
		return nil, "", false
	}
	baseURL, err := url.Parse(target)
	if err != nil {
		return nil, "", false
	}

	// 2. 拉取首页 HTML 解析 <link rel="icon"> / apple-touch-icon 等图标路径（流式读到 </head> 即止）
	candidates := make([]string, 0, 4)
	if htmlBody, finalURL, _, err := h.fetchHTML(ctx, target, 2*1024*1024); err == nil && len(htmlBody) > 0 {
		if finalURL != nil {
			baseURL = finalURL
		}
		candidates = append(candidates, extractFaviconLinks(string(htmlBody), baseURL)...)
	}

	// 3. 回退尝试根路径 /favicon.ico 与 /favicon.png
	candidates = append(candidates,
		fmt.Sprintf("%s://%s/favicon.ico", baseURL.Scheme, baseURL.Host),
		fmt.Sprintf("%s://%s/favicon.png", baseURL.Scheme, baseURL.Host),
	)

	seen := make(map[string]struct{}, len(candidates))
	for _, cand := range candidates {
		if _, dup := seen[cand]; dup {
			continue
		}
		seen[cand] = struct{}{}
		if data, ct, ok := h.downloadImage(ctx, cand); ok {
			return data, ct, true
		}
	}
	return nil, "", false
}

func (h *PortalHandler) fetchServicePreview(ctx context.Context, svc *models.Service) ServicePreviewMeta {
	target := resolveServiceProbeTarget(svc)
	meta := ServicePreviewMeta{
		Title:     svc.Name,
		TargetURL: target,
		CanEmbed:  false,
	}
	if target == "" {
		return meta
	}

	body, finalURL, respHeaders, err := h.fetchHTML(ctx, target, 2*1024*1024)
	if err != nil {
		return meta
	}
	meta.StatusCode = respHeaders.statusCode
	if finalURL != nil {
		meta.TargetURL = finalURL.String()
	}
	meta.CanEmbed = isEmbeddable(respHeaders.xFrameOptions, respHeaders.csp)

	htmlStr := string(body)
	if m := reTitleTag.FindStringSubmatch(htmlStr); len(m) > 1 {
		cleaned := strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
		if cleaned != "" {
			meta.Title = cleaned
		}
	}

	for _, tag := range reMetaTag.FindAllString(htmlStr, -1) {
		name := strings.ToLower(firstGroup(reAttrName.FindStringSubmatch(tag)))
		content := strings.TrimSpace(html.UnescapeString(firstGroup(reAttrContent.FindStringSubmatch(tag))))
		if name == "" || content == "" {
			continue
		}
		switch name {
		case "description", "og:description":
			if meta.Description == "" {
				meta.Description = content
			}
		case "theme-color":
			if meta.ThemeColor == "" {
				meta.ThemeColor = content
			}
		case "og:image":
			if meta.OGImage == "" && finalURL != nil {
				if parsed, pErr := url.Parse(content); pErr == nil {
					meta.OGImage = finalURL.ResolveReference(parsed).String()
				}
			}
		}
	}
	return meta
}

type probeHeaderInfo struct {
	statusCode    int
	xFrameOptions string
	csp           string
}

const portalProbeUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"

func (h *PortalHandler) fetchHTML(ctx context.Context, targetURL string, maxBytes int64) ([]byte, *url.URL, probeHeaderInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, nil, probeHeaderInfo{}, err
	}
	req.Header.Set("User-Agent", portalProbeUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, nil, probeHeaderInfo{}, err
	}
	defer resp.Body.Close()

	info := probeHeaderInfo{
		statusCode:    resp.StatusCode,
		xFrameOptions: resp.Header.Get("X-Frame-Options"),
		csp:           resp.Header.Get("Content-Security-Policy"),
	}
	body, err := readHTMLHead(resp.Body, maxBytes)
	return body, resp.Request.URL, info, err
}

// readHTMLHead 流式读取 HTML 直到遇到 </head> 闭合标签或达到 maxBytes 上限，兼顾小站速度与大型站点的元信息完整性
func readHTMLHead(r io.Reader, maxBytes int64) ([]byte, error) {
	var buf bytes.Buffer
	chunk := make([]byte, 16*1024)
	for int64(buf.Len()) < maxBytes {
		n, err := r.Read(chunk)
		if n > 0 {
			remain := int(maxBytes - int64(buf.Len()))
			if n > remain {
				n = remain
			}
			buf.Write(chunk[:n])
			data := buf.Bytes()
			if idx := bytes.Index(bytes.ToLower(data), []byte("</head>")); idx >= 0 {
				return data[:idx+7], nil
			}
		}
		if err != nil {
			if err == io.EOF {
				return buf.Bytes(), nil
			}
			return buf.Bytes(), err
		}
	}
	return buf.Bytes(), nil
}

func (h *PortalHandler) downloadImage(ctx context.Context, imgURL string) ([]byte, string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
	if err != nil {
		return nil, "", false
	}
	req.Header.Set("User-Agent", portalProbeUserAgent)
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil || len(data) == 0 {
		return nil, "", false
	}

	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if strings.HasPrefix(ct, "text/html") || strings.Contains(ct, "json") {
		return nil, "", false
	}

	// 检测是否为误返回的 HTML 错误页
	trimmed := strings.ToLower(strings.TrimSpace(string(data[:minInt(len(data), 128)])))
	if strings.HasPrefix(trimmed, "<!doctype html") || strings.HasPrefix(trimmed, "<html") {
		return nil, "", false
	}

	if strings.HasSuffix(strings.ToLower(imgURL), ".svg") || strings.Contains(trimmed, "<svg") {
		ct = "image/svg+xml"
	} else if ct == "" || ct == "application/octet-stream" || ct == "text/plain" {
		ct = http.DetectContentType(data)
		if !strings.HasPrefix(ct, "image/") {
			if strings.HasSuffix(strings.ToLower(imgURL), ".ico") {
				ct = "image/x-icon"
			} else {
				return nil, "", false
			}
		}
	}
	return data, ct, true
}

func extractFaviconLinks(htmlStr string, base *url.URL) []string {
	type weightedLink struct {
		href   string
		weight int
	}
	var links []weightedLink
	for _, tag := range reLinkTag.FindAllString(htmlStr, -1) {
		rel := strings.ToLower(firstGroup(reAttrRel.FindStringSubmatch(tag)))
		if rel == "" {
			continue
		}
		if !strings.Contains(rel, "icon") {
			continue
		}
		href := strings.TrimSpace(html.UnescapeString(firstGroup(reAttrHref.FindStringSubmatch(tag))))
		if href == "" || strings.HasPrefix(href, "data:") {
			continue
		}
		parsed, err := url.Parse(href)
		if err != nil {
			continue
		}
		absURL := base.ResolveReference(parsed).String()
		weight := 1
		if strings.Contains(rel, "apple-touch-icon") {
			weight = 3
		} else if strings.HasSuffix(strings.ToLower(parsed.Path), ".png") || strings.HasSuffix(strings.ToLower(parsed.Path), ".svg") {
			weight = 2
		}
		links = append(links, weightedLink{href: absURL, weight: weight})
	}

	// 按优先级简单排序（高权重在前）
	for i := 0; i < len(links); i++ {
		for j := i + 1; j < len(links); j++ {
			if links[j].weight > links[i].weight {
				links[i], links[j] = links[j], links[i]
			}
		}
	}
	out := make([]string, 0, len(links))
	for _, l := range links {
		out = append(out, l.href)
	}
	return out
}

func isEmbeddable(xfo, csp string) bool {
	if strings.TrimSpace(xfo) != "" {
		upper := strings.ToUpper(xfo)
		if strings.Contains(upper, "DENY") || strings.Contains(upper, "SAMEORIGIN") {
			return false
		}
	}
	if strings.TrimSpace(csp) != "" {
		lower := strings.ToLower(csp)
		if idx := strings.Index(lower, "frame-ancestors"); idx >= 0 {
			rest := lower[idx:]
			if semi := strings.Index(rest, ";"); semi >= 0 {
				rest = rest[:semi]
			}
			if !strings.Contains(rest, "*") {
				return false
			}
		}
	}
	return true
}

func resolveServiceProbeTarget(svc *models.Service) string {
	if svc == nil || svc.Protocol == models.ProtocolL4 {
		return ""
	}
	lan := strings.TrimSpace(svc.LANURL)
	if strings.HasPrefix(lan, "http://") || strings.HasPrefix(lan, "https://") {
		return lan
	}
	ext := strings.TrimSpace(svc.ExternalURL)
	if strings.HasPrefix(ext, "http://") || strings.HasPrefix(ext, "https://") {
		return ext
	}
	if svc.UpstreamHost != "" && svc.UpstreamPort > 0 {
		scheme := svc.UpstreamScheme
		if scheme != "https" {
			scheme = "http"
		}
		return fmt.Sprintf("%s://%s:%d", scheme, svc.UpstreamHost, svc.UpstreamPort)
	}
	return ""
}

func firstGroup(m []string) string {
	for i := 1; i < len(m); i++ {
		if m[i] != "" {
			return m[i]
		}
	}
	return ""
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
