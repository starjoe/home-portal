package api

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
)

const (
	maxPersonalPrefsBytes = 512 * 1024
	maxBingImageBytes     = 8 * 1024 * 1024
	maxSiteCacheEntries   = 200
	bingRefreshCooldown   = 3 * time.Second
)

var cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")

// BingWallpaperItem 返回给前端的必应每日壁纸元数据
type BingWallpaperItem struct {
	Idx       int    `json:"idx"`
	StartDate string `json:"startdate"`
	Title     string `json:"title"`
	Copyright string `json:"copyright"`
	ImageURL  string `json:"image_url"`
}

type bingArchiveEntry struct {
	Idx       int
	StartDate string
	Title     string
	Copyright string
	URLBase   string
	RawURL    string
}

type cachedBingImage struct {
	data        []byte
	contentType string
	assetKey    string
	expiresAt   time.Time
}

type cachedSiteFavicon struct {
	data        []byte
	contentType string
	notFound    bool
	expiresAt   time.Time
}

// SiteMetaResult 返回给前端的任意网址元数据摘要
type SiteMetaResult struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	URL         string `json:"url"`
}

type cachedSiteMeta struct {
	meta      SiteMetaResult
	expiresAt time.Time
}

func newPublicOnlyHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
			TLSClientConfig: &tls.Config{
				CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384},
			},
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
				if err != nil || len(ips) == 0 {
					return nil, fmt.Errorf("无法解析目标主机: %w", err)
				}
				var chosen netip.Addr
				for _, ip := range ips {
					ip = ip.Unmap()
					if isBlockedPublicTargetIP(ip) {
						return nil, errors.New("禁止访问内网或保留地址")
					}
					if !chosen.IsValid() {
						chosen = ip
					}
				}
				if !chosen.IsValid() {
					return nil, errors.New("未找到可用的公网 IP")
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(chosen.String(), port))
			},
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

func isBlockedPublicTargetIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if ip.Is4() && cgnatPrefix.Contains(ip) {
		return true
	}
	return false
}

func bingArchiveEqual(a, b []bingArchiveEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].StartDate != b[i].StartDate ||
			a[i].Title != b[i].Title ||
			a[i].URLBase != b[i].URLBase ||
			a[i].RawURL != b[i].RawURL {
			return false
		}
	}
	return true
}

func buildBingImageURL(idx int, startDate string, revision int64) string {
	ver := fmt.Sprintf("r%d", revision)
	if startDate != "" {
		ver = fmt.Sprintf("%s-%d", startDate, revision)
	}
	return fmt.Sprintf("/api/portal/wallpaper/bing/image?idx=%d&v=%s", idx, url.QueryEscape(ver))
}

func buildBingWallpaperItems(entries []bingArchiveEntry, revision int64) []BingWallpaperItem {
	items := make([]BingWallpaperItem, 0, len(entries))
	for _, entry := range entries {
		items = append(items, BingWallpaperItem{
			Idx:       entry.Idx,
			StartDate: entry.StartDate,
			Title:     entry.Title,
			Copyright: entry.Copyright,
			ImageURL:  buildBingImageURL(entry.Idx, entry.StartDate, revision),
		})
	}
	return items
}

// BingWallpapers 获取近 8 天必应每日一图列表（带 2 小时内存缓存，支持 refresh=1 强制刷新，离线时优雅降级）
func (h *PortalHandler) BingWallpapers(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	forceRefresh := c.Query("refresh") == "1" || strings.EqualFold(c.Query("refresh"), "true")

	entries, revision, updatedAt, refreshed, err := h.ensureBingArchive(c.Request.Context(), forceRefresh)
	if err != nil {
		h.bingMu.RLock()
		var fallbackEntries []bingArchiveEntry
		if len(h.bingItems) > 0 {
			fallbackEntries = make([]bingArchiveEntry, len(h.bingItems))
			copy(fallbackEntries, h.bingItems)
		}
		fallbackRevision := h.bingRevision
		fallbackUpdatedAt := h.bingUpdatedAt
		h.bingMu.RUnlock()

		items := []BingWallpaperItem{}
		if len(fallbackEntries) > 0 {
			items = buildBingWallpaperItems(fallbackEntries, fallbackRevision)
		}
		resp := gin.H{
			"items":     items,
			"offline":   true,
			"refreshed": false,
			"error":     err.Error(),
		}
		if !fallbackUpdatedAt.IsZero() {
			resp["updated_at"] = fallbackUpdatedAt.UTC().Format(time.RFC3339)
		}
		c.JSON(http.StatusOK, resp)
		return
	}

	items := buildBingWallpaperItems(entries, revision)
	c.JSON(http.StatusOK, gin.H{
		"items":      items,
		"offline":    false,
		"refreshed":  refreshed,
		"updated_at": updatedAt.UTC().Format(time.RFC3339),
	})
}

// BingWallpaperImage 代理拉取并缓存必应每日一图高清图片
func (h *PortalHandler) BingWallpaperImage(c *gin.Context) {
	idx, err := strconv.Atoi(strings.TrimSpace(c.DefaultQuery("idx", "0")))
	if err != nil || idx < 0 || idx > 14 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的壁纸索引 (0-14)"})
		return
	}

	entries, _, _, _, err := h.ensureBingArchive(c.Request.Context(), false)
	if err != nil {
		c.Status(http.StatusBadGateway)
		return
	}

	var targetPath string
	var startDate string
	for _, entry := range entries {
		if entry.Idx == idx {
			startDate = entry.StartDate
			if entry.URLBase != "" {
				targetPath = entry.URLBase + "_1920x1080.jpg"
			} else {
				targetPath = entry.RawURL
			}
			break
		}
	}
	if targetPath == "" {
		c.Status(http.StatusNotFound)
		return
	}

	assetKey := startDate + "|" + targetPath
	forceRefresh := c.Query("refresh") == "1" || strings.EqualFold(c.Query("refresh"), "true")
	cacheControl := "no-cache"
	if strings.TrimSpace(c.Query("v")) != "" {
		cacheControl = "public, max-age=7200"
	}

	now := time.Now()
	h.bingMu.RLock()
	cached, exists := h.bingImages[idx]
	h.bingMu.RUnlock()
	if !forceRefresh && exists && now.Before(cached.expiresAt) && cached.assetKey == assetKey {
		c.Header("Cache-Control", cacheControl)
		c.Data(http.StatusOK, cached.contentType, cached.data)
		return
	}

	imgURL, err := resolveBingAssetURL(h.bingBaseURL, targetPath)
	if err != nil {
		c.Status(http.StatusBadRequest)
		return
	}

	data, ct, ok := h.downloadBingImage(c.Request.Context(), imgURL)
	if !ok {
		c.Status(http.StatusBadGateway)
		return
	}

	h.bingMu.Lock()
	h.bingImages[idx] = cachedBingImage{
		data:        data,
		contentType: ct,
		assetKey:    assetKey,
		expiresAt:   now.Add(2 * time.Hour),
	}
	h.bingMu.Unlock()

	c.Header("Cache-Control", cacheControl)
	c.Data(http.StatusOK, ct, data)
}

func (h *PortalHandler) fetchBingArchivePage(ctx context.Context, base string, offset int) ([]bingArchiveEntry, error) {
	apiURL := fmt.Sprintf("%s/HPImageArchive.aspx?format=js&idx=%d&n=8&mkt=zh-CN", base, offset)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", portalProbeUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接必应壁纸服务: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("必应壁纸服务响应异常 (%d)", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Images []struct {
			StartDate string `json:"startdate"`
			URL       string `json:"url"`
			URLBase   string `json:"urlbase"`
			Copyright string `json:"copyright"`
			Title     string `json:"title"`
		} `json:"images"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("解析必应壁纸数据失败: %w", err)
	}
	if len(parsed.Images) == 0 {
		return nil, errors.New("未获取到必应壁纸条目")
	}

	entries := make([]bingArchiveEntry, 0, len(parsed.Images))
	for i, img := range parsed.Images {
		title := strings.TrimSpace(img.Title)
		if title == "" {
			title = strings.TrimSpace(strings.Split(img.Copyright, "(")[0])
		}
		if title == "" {
			title = fmt.Sprintf("必应每日一图 #%d", i+1)
		}
		entries = append(entries, bingArchiveEntry{
			Idx:       i,
			StartDate: img.StartDate,
			Title:     title,
			Copyright: strings.TrimSpace(img.Copyright),
			URLBase:   strings.TrimSpace(img.URLBase),
			RawURL:    strings.TrimSpace(img.URL),
		})
	}
	return entries, nil
}

func (h *PortalHandler) ensureBingArchive(ctx context.Context, forceRefresh bool) ([]bingArchiveEntry, int64, time.Time, bool, error) {
	now := time.Now()
	h.bingMu.RLock()
	hasCache := len(h.bingItems) > 0
	cacheValid := hasCache && now.Before(h.bingExpiresAt)
	inCooldown := forceRefresh && !h.bingLastForceAt.IsZero() && now.Sub(h.bingLastForceAt) < bingRefreshCooldown
	if (inCooldown && cacheValid) || (!forceRefresh && cacheValid) {
		out := make([]bingArchiveEntry, len(h.bingItems))
		copy(out, h.bingItems)
		rev := h.bingRevision
		updatedAt := h.bingUpdatedAt
		h.bingMu.RUnlock()
		return out, rev, updatedAt, false, nil
	}
	h.bingMu.RUnlock()

	base := strings.TrimRight(strings.TrimSpace(h.bingBaseURL), "/")
	if base == "" {
		base = "https://cn.bing.com"
	}

	page0, err := h.fetchBingArchivePage(ctx, base, 0)
	if err != nil {
		return nil, 0, time.Time{}, false, err
	}

	entries := make([]bingArchiveEntry, 0, 15)
	seen := make(map[string]struct{}, 16)
	appendUnique := func(batch []bingArchiveEntry) {
		for _, item := range batch {
			key := item.StartDate + "|" + item.URLBase + "|" + item.RawURL
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			item.Idx = len(entries)
			entries = append(entries, item)
			if len(entries) >= 15 {
				return
			}
		}
	}
	appendUnique(page0)

	// 尝试追加拉取第 2 页历史归档（offset=7），若失败或无新增则静默降级仅保留第 1 页
	if len(entries) < 15 {
		if page1, errPage1 := h.fetchBingArchivePage(ctx, base, 7); errPage1 == nil {
			appendUnique(page1)
		}
	}

	h.bingMu.Lock()
	changed := !bingArchiveEqual(h.bingItems, entries)
	if h.bingRevision == 0 {
		h.bingRevision = 1
	} else if changed {
		// 仅当列表内容实际变化时才递增版本号并失效旧图缓存，避免无变化刷新导致已设壁纸重加载
		h.bingRevision++
		clear(h.bingImages)
	}
	h.bingItems = entries
	h.bingExpiresAt = now.Add(2 * time.Hour)
	h.bingUpdatedAt = now
	if forceRefresh {
		h.bingLastForceAt = now
	}
	rev := h.bingRevision
	updatedAt := h.bingUpdatedAt
	h.bingMu.Unlock()

	out := make([]bingArchiveEntry, len(entries))
	copy(out, entries)
	return out, rev, updatedAt, true, nil
}

func resolveBingAssetURL(baseRaw, assetPath string) (string, error) {
	base, err := url.Parse(strings.TrimSpace(baseRaw))
	if err != nil || base.Scheme == "" || base.Host == "" {
		return "", errors.New("invalid bing base url")
	}
	trimmed := strings.TrimSpace(assetPath)
	if trimmed == "" {
		return "", errors.New("empty asset path")
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return "", err
		}
		if !strings.EqualFold(u.Host, base.Host) {
			return "", errors.New("asset host mismatch")
		}
		return u.String(), nil
	}
	if !strings.HasPrefix(trimmed, "/") {
		trimmed = "/" + trimmed
	}
	return fmt.Sprintf("%s://%s%s", base.Scheme, base.Host, trimmed), nil
}

func (h *PortalHandler) downloadBingImage(ctx context.Context, imgURL string) ([]byte, string, bool) {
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
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBingImageBytes))
	if err != nil || len(data) == 0 {
		return nil, "", false
	}

	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if !strings.HasPrefix(ct, "image/") {
		detected := http.DetectContentType(data)
		if !strings.HasPrefix(detected, "image/") {
			return nil, "", false
		}
		ct = detected
	}
	return data, ct, true
}

// SiteFavicon 为个人导航网址代理拉取 Favicon（未登录/公网访客强制启用防 SSRF 公网校验）
func (h *PortalHandler) SiteFavicon(c *gin.Context) {
	targetURL, ok := normalizeProbeHTTPURL(c.Query("url"))
	if !ok {
		c.Status(http.StatusBadRequest)
		return
	}

	client, scope := h.selectSiteProbeClient(c)
	cacheKey := scope + "|" + targetURL.String()

	now := time.Now()
	h.siteCacheMu.RLock()
	cached, exists := h.siteFaviconCache[cacheKey]
	h.siteCacheMu.RUnlock()
	if exists && now.Before(cached.expiresAt) {
		if cached.notFound {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "public, max-age=3600")
		c.Data(http.StatusOK, cached.contentType, cached.data)
		return
	}

	data, ct, found := h.fetchSiteFaviconWithClient(c.Request.Context(), client, targetURL)
	ttl := 6 * time.Hour
	if !found {
		ttl = 60 * time.Second
	}

	h.siteCacheMu.Lock()
	if len(h.siteFaviconCache) >= maxSiteCacheEntries {
		pruneFaviconCache(h.siteFaviconCache, now)
	}
	h.siteFaviconCache[cacheKey] = cachedSiteFavicon{
		data:        data,
		contentType: ct,
		notFound:    !found,
		expiresAt:   now.Add(ttl),
	}
	h.siteCacheMu.Unlock()

	if !found {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "public, max-age=3600")
	c.Data(http.StatusOK, ct, data)
}

// SiteMeta 抓取指定网址的标题与简介（未登录/公网访客强制启用防 SSRF 公网校验）
func (h *PortalHandler) SiteMeta(c *gin.Context) {
	targetURL, ok := normalizeProbeHTTPURL(c.Query("url"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的 http:// 或 https:// 网址"})
		return
	}

	client, scope := h.selectSiteProbeClient(c)
	cacheKey := scope + "|" + targetURL.String()

	now := time.Now()
	h.siteCacheMu.RLock()
	cached, exists := h.siteMetaCache[cacheKey]
	h.siteCacheMu.RUnlock()
	if exists && now.Before(cached.expiresAt) {
		c.JSON(http.StatusOK, cached.meta)
		return
	}

	body, finalURL, _, err := fetchHTMLWithClient(c.Request.Context(), client, targetURL.String(), 256*1024)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "获取网站信息失败: " + err.Error()})
		return
	}

	result := SiteMetaResult{
		Title: targetURL.Host,
		URL:   targetURL.String(),
	}
	if finalURL != nil {
		result.URL = finalURL.String()
	}

	htmlStr := string(body)
	if m := reTitleTag.FindStringSubmatch(htmlStr); len(m) > 1 {
		cleaned := strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
		if cleaned != "" {
			result.Title = cleaned
		}
	}
	for _, tag := range reMetaTag.FindAllString(htmlStr, -1) {
		name := strings.ToLower(firstGroup(reAttrName.FindStringSubmatch(tag)))
		content := strings.TrimSpace(html.UnescapeString(firstGroup(reAttrContent.FindStringSubmatch(tag))))
		if name == "" || content == "" {
			continue
		}
		if (name == "description" || name == "og:description") && result.Description == "" {
			result.Description = content
		}
	}

	h.siteCacheMu.Lock()
	if len(h.siteMetaCache) >= maxSiteCacheEntries {
		pruneMetaCache(h.siteMetaCache, now)
	}
	h.siteMetaCache[cacheKey] = cachedSiteMeta{
		meta:      result,
		expiresAt: now.Add(30 * time.Minute),
	}
	h.siteCacheMu.Unlock()

	c.JSON(http.StatusOK, result)
}

func (h *PortalHandler) selectSiteProbeClient(c *gin.Context) (*http.Client, string) {
	user := middleware.CurrentUser(c)
	sess := middleware.CurrentSession(c)
	authenticated := user != nil && sess != nil && !sess.Pending2FA && user.Enabled
	if authenticated {
		clientIP := middleware.RealClientIP(c)
		allowCIDRs := "127.0.0.1/32,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,fc00::/7"
		if h.cfg != nil && len(h.cfg.AdminAllowCIDRs) > 0 {
			allowCIDRs = strings.Join(h.cfg.AdminAllowCIDRs, ",")
		}
		if settings, err := h.store.GetSettings(c.Request.Context()); err == nil && strings.TrimSpace(settings.AdminAllowCIDRs) != "" {
			allowCIDRs = settings.AdminAllowCIDRs
		}
		if middleware.IsIPInCIDRCSV(clientIP, allowCIDRs) {
			return h.httpClient, "lan"
		}
	}
	return h.publicHTTPClient, "pub"
}

func normalizeProbeHTTPURL(raw string) (*url.URL, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 2048 {
		return nil, false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, false
	}
	scheme := strings.ToLower(parsed.Scheme)
	if (scheme != "http" && scheme != "https") || parsed.Host == "" {
		return nil, false
	}
	parsed.Scheme = scheme
	return parsed, true
}

func (h *PortalHandler) fetchSiteFaviconWithClient(ctx context.Context, client *http.Client, targetURL *url.URL) ([]byte, string, bool) {
	baseURL := targetURL
	candidates := make([]string, 0, 5)
	if htmlBody, finalURL, _, err := fetchHTMLWithClient(ctx, client, targetURL.String(), 512*1024); err == nil && len(htmlBody) > 0 {
		if finalURL != nil {
			baseURL = finalURL
		}
		candidates = append(candidates, extractFaviconLinks(string(htmlBody), baseURL)...)
	}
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
		if data, ct, ok := downloadImageWithClient(ctx, client, cand); ok {
			return data, ct, true
		}
	}
	return nil, "", false
}

func fetchHTMLWithClient(ctx context.Context, client *http.Client, targetURL string, maxBytes int64) ([]byte, *url.URL, probeHeaderInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, nil, probeHeaderInfo{}, err
	}
	req.Header.Set("User-Agent", portalProbeUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := client.Do(req)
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

func downloadImageWithClient(ctx context.Context, client *http.Client, imgURL string) ([]byte, string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
	if err != nil {
		return nil, "", false
	}
	req.Header.Set("User-Agent", portalProbeUserAgent)
	resp, err := client.Do(req)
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

func pruneFaviconCache(m map[string]cachedSiteFavicon, now time.Time) {
	for k, v := range m {
		if now.After(v.expiresAt) {
			delete(m, k)
		}
	}
	if len(m) >= maxSiteCacheEntries {
		clear(m)
	}
}

func pruneMetaCache(m map[string]cachedSiteMeta, now time.Time) {
	for k, v := range m {
		if now.After(v.expiresAt) {
			delete(m, k)
		}
	}
	if len(m) >= maxSiteCacheEntries {
		clear(m)
	}
}

// GetPersonalPrefs 获取当前登录用户的云端导航网址、搜索引擎与壁纸偏好
func (h *PortalHandler) GetPersonalPrefs(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	raw, updatedAt, err := h.store.GetUserPortalPrefs(c.Request.Context(), user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		c.JSON(http.StatusOK, gin.H{
			"has_data":   false,
			"data":       nil,
			"updated_at": nil,
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"has_data":   true,
		"data":       json.RawMessage(trimmed),
		"updated_at": updatedAt,
	})
}

// SavePersonalPrefs 保存当前登录用户的云端导航网址、搜索引擎与壁纸偏好
func (h *PortalHandler) SavePersonalPrefs(c *gin.Context) {
	user := middleware.CurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxPersonalPrefsBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "读取请求体失败"})
		return
	}
	if len(body) > maxPersonalPrefsBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "个人导航配置体积超出 512KB 上限"})
		return
	}
	trimmed := strings.TrimSpace(string(body))
	if !strings.HasPrefix(trimmed, "{") || !json.Valid([]byte(trimmed)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "配置内容必须是有效的 JSON 对象"})
		return
	}
	updatedAt, err := h.store.SaveUserPortalPrefs(c.Request.Context(), user.ID, trimmed)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":         true,
		"updated_at": updatedAt,
	})
}

// GetDefaultPortalNav 获取管理员配置的全局默认门户导航、搜索引擎、壁纸与外观配置
func (h *PortalHandler) GetDefaultPortalNav(c *gin.Context) {
	raw, updatedAt, err := h.store.GetDefaultPortalNav(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		c.JSON(http.StatusOK, gin.H{
			"has_data":   false,
			"data":       nil,
			"updated_at": nil,
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"has_data":   true,
		"data":       json.RawMessage(trimmed),
		"updated_at": updatedAt,
	})
}

// SaveDefaultPortalNav 保存管理员配置的全局默认门户导航配置
func (h *PortalHandler) SaveDefaultPortalNav(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxPersonalPrefsBytes+1))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "读取请求体失败"})
		return
	}
	if len(body) > maxPersonalPrefsBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "默认导航配置体积超出 512KB 上限"})
		return
	}
	trimmed := strings.TrimSpace(string(body))
	if !strings.HasPrefix(trimmed, "{") || !json.Valid([]byte(trimmed)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "配置内容必须是有效的 JSON 对象"})
		return
	}
	ctx := c.Request.Context()
	updatedAt, err := h.store.SaveDefaultPortalNav(ctx, trimmed)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if actor := middleware.CurrentUser(c); actor != nil {
		h.store.RecordAudit(ctx, actor.ID, actor.Username, "portal.default_nav.update", "settings", "1", middleware.RealClientIP(c), models.AuditSuccess, map[string]any{"bytes": len(trimmed)})
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":         true,
		"updated_at": updatedAt,
	})
}

// ResetDefaultPortalNav 清空管理员自定义默认门户导航，恢复为系统内置默认
func (h *PortalHandler) ResetDefaultPortalNav(c *gin.Context) {
	ctx := c.Request.Context()
	if _, err := h.store.SaveDefaultPortalNav(ctx, ""); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if actor := middleware.CurrentUser(c); actor != nil {
		h.store.RecordAudit(ctx, actor.ID, actor.Username, "portal.default_nav.reset", "settings", "1", middleware.RealClientIP(c), models.AuditSuccess, nil)
	}
	c.JSON(http.StatusOK, gin.H{
		"ok": true,
	})
}
