package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	maxOnlineWallpaperImageBytes  = 12 * 1024 * 1024
	maxOnlineWallpaperCacheImages = 64
	onlineWallpaperBatchTTL       = 30 * time.Minute
	onlineWallpaperImageTTL       = 2 * time.Hour
)

// OnlineWallpaperItem 返回给前端的在线随机精选壁纸元数据
type OnlineWallpaperItem struct {
	ID       string `json:"id"`
	Source   string `json:"source"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	ThumbURL string `json:"thumb_url"`
	ImageURL string `json:"image_url"`
}

type cachedOnlineWallpaperBatch struct {
	items     []OnlineWallpaperItem
	updatedAt time.Time
	expiresAt time.Time
}

func isValidWallhavenID(id string) bool {
	if len(id) != 6 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	return true
}

func isValidPicsumID(id string) bool {
	if len(id) < 1 || len(id) > 6 {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}
	return true
}

func randomAlphaNumSeed(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	buf := make([]byte, length)
	for i := range buf {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			buf[i] = charset[i%len(charset)]
			continue
		}
		buf[i] = charset[n.Int64()]
	}
	return string(buf)
}

func randomIntRange(minVal, maxVal int) int {
	if maxVal <= minVal {
		return minVal
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(maxVal-minVal+1)))
	if err != nil {
		return minVal
	}
	return minVal + int(n.Int64())
}

// DiscoverWallpapers 获取随机精选壁纸批次（支持 wallhaven / picsum，支持 refresh=1 换一批）
func (h *PortalHandler) DiscoverWallpapers(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	source := strings.ToLower(strings.TrimSpace(c.DefaultQuery("source", "wallhaven")))
	if source != "wallhaven" && source != "picsum" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的壁纸源 (wallhaven / picsum)"})
		return
	}
	forceRefresh := c.Query("refresh") == "1" || strings.EqualFold(c.Query("refresh"), "true")

	now := time.Now()
	h.onlineWpMu.RLock()
	cached, exists := h.onlineWpBatches[source]
	h.onlineWpMu.RUnlock()
	if !forceRefresh && exists && now.Before(cached.expiresAt) && len(cached.items) > 0 {
		out := make([]OnlineWallpaperItem, len(cached.items))
		copy(out, cached.items)
		c.JSON(http.StatusOK, gin.H{
			"items":      out,
			"source":     source,
			"offline":    false,
			"refreshed":  false,
			"updated_at": cached.updatedAt.UTC().Format(time.RFC3339),
		})
		return
	}

	var (
		items []OnlineWallpaperItem
		err   error
	)
	if source == "wallhaven" {
		items, err = h.fetchWallhavenBatch(c.Request.Context())
	} else {
		items, err = h.fetchPicsumBatch(c.Request.Context())
	}

	if err != nil {
		h.onlineWpMu.RLock()
		fallback, hasFallback := h.onlineWpBatches[source]
		h.onlineWpMu.RUnlock()
		respItems := []OnlineWallpaperItem{}
		if hasFallback && len(fallback.items) > 0 {
			respItems = make([]OnlineWallpaperItem, len(fallback.items))
			copy(respItems, fallback.items)
		}
		resp := gin.H{
			"items":     respItems,
			"source":    source,
			"offline":   true,
			"refreshed": false,
			"error":     err.Error(),
		}
		if hasFallback && !fallback.updatedAt.IsZero() {
			resp["updated_at"] = fallback.updatedAt.UTC().Format(time.RFC3339)
		}
		c.JSON(http.StatusOK, resp)
		return
	}

	h.onlineWpMu.Lock()
	h.onlineWpBatches[source] = cachedOnlineWallpaperBatch{
		items:     items,
		updatedAt: now,
		expiresAt: now.Add(onlineWallpaperBatchTTL),
	}
	h.onlineWpMu.Unlock()

	out := make([]OnlineWallpaperItem, len(items))
	copy(out, items)
	c.JSON(http.StatusOK, gin.H{
		"items":      out,
		"source":     source,
		"offline":    false,
		"refreshed":  true,
		"updated_at": now.UTC().Format(time.RFC3339),
	})
}

func (h *PortalHandler) fetchWallhavenBatch(ctx context.Context) ([]OnlineWallpaperItem, error) {
	base := strings.TrimRight(strings.TrimSpace(h.wallhavenBaseURL), "/")
	if base == "" {
		base = "https://wallhaven.cc"
	}
	seed := randomAlphaNumSeed(6)
	apiURL := fmt.Sprintf("%s/api/v1/search?categories=100&purity=100&sorting=random&atleast=1920x1080&ratios=16x9&seed=%s", base, url.QueryEscape(seed))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", portalProbeUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接 Wallhaven 壁纸服务: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Wallhaven 服务响应异常 (%d)", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Data []struct {
			ID         string `json:"id"`
			Resolution string `json:"resolution"`
			Path       string `json:"path"`
			Category   string `json:"category"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("解析 Wallhaven 数据失败: %w", err)
	}

	items := make([]OnlineWallpaperItem, 0, 8)
	for _, entry := range parsed.Data {
		id := strings.ToLower(strings.TrimSpace(entry.ID))
		if !isValidWallhavenID(id) {
			continue
		}
		ext := "jpg"
		if strings.HasSuffix(strings.ToLower(strings.TrimSpace(entry.Path)), ".png") {
			ext = "png"
		}
		resLabel := strings.TrimSpace(entry.Resolution)
		if resLabel == "" {
			resLabel = "16:9 HD"
		}
		items = append(items, OnlineWallpaperItem{
			ID:       id,
			Source:   "wallhaven",
			Title:    fmt.Sprintf("Wallhaven #%s", strings.ToUpper(id)),
			Subtitle: resLabel,
			ThumbURL: fmt.Sprintf("/api/portal/wallpaper/online/image?source=wallhaven&id=%s&variant=thumb", id),
			ImageURL: fmt.Sprintf("/api/portal/wallpaper/online/image?source=wallhaven&id=%s&ext=%s", id, ext),
		})
		if len(items) >= 8 {
			break
		}
	}
	if len(items) == 0 {
		return nil, errors.New("未获取到有效的 Wallhaven 壁纸")
	}
	return items, nil
}

func (h *PortalHandler) fetchPicsumBatch(ctx context.Context) ([]OnlineWallpaperItem, error) {
	base := strings.TrimRight(strings.TrimSpace(h.picsumBaseURL), "/")
	if base == "" {
		base = "https://picsum.photos"
	}

	h.onlineWpMu.RLock()
	lastPage := h.onlineWpLastPage["picsum"]
	h.onlineWpMu.RUnlock()

	page := randomIntRange(1, 100)
	if page == lastPage {
		page = (page % 100) + 1
	}
	apiURL := fmt.Sprintf("%s/v2/list?page=%d&limit=20", base, page)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", portalProbeUserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接 Unsplash/Picsum 壁纸服务: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Picsum 服务响应异常 (%d)", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil {
		return nil, err
	}

	var parsed []struct {
		ID     string `json:"id"`
		Author string `json:"author"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("解析 Picsum 数据失败: %w", err)
	}

	preferred := make([]OnlineWallpaperItem, 0, 8)
	fallback := make([]OnlineWallpaperItem, 0, 8)
	for _, entry := range parsed {
		id := strings.TrimSpace(entry.ID)
		if !isValidPicsumID(id) {
			continue
		}
		author := strings.TrimSpace(entry.Author)
		if author == "" {
			author = fmt.Sprintf("Photo #%s", id)
		}
		subtitle := "1920x1080"
		if entry.Width > 0 && entry.Height > 0 {
			subtitle = fmt.Sprintf("%dx%d", entry.Width, entry.Height)
		}
		item := OnlineWallpaperItem{
			ID:       id,
			Source:   "picsum",
			Title:    author,
			Subtitle: subtitle,
			ThumbURL: fmt.Sprintf("/api/portal/wallpaper/online/image?source=picsum&id=%s&variant=thumb", id),
			ImageURL: fmt.Sprintf("/api/portal/wallpaper/online/image?source=picsum&id=%s", id),
		}
		if entry.Width >= entry.Height && entry.Width >= 1200 {
			preferred = append(preferred, item)
		} else {
			fallback = append(fallback, item)
		}
	}

	items := make([]OnlineWallpaperItem, 0, 8)
	for _, item := range preferred {
		items = append(items, item)
		if len(items) >= 8 {
			break
		}
	}
	for _, item := range fallback {
		if len(items) >= 8 {
			break
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil, errors.New("未获取到有效的 Picsum 壁纸")
	}

	h.onlineWpMu.Lock()
	h.onlineWpLastPage["picsum"] = page
	h.onlineWpMu.Unlock()

	return items, nil
}

// OnlineWallpaperImage 安全代理并缓存精选在线壁纸缩略图或高清原图
func (h *PortalHandler) OnlineWallpaperImage(c *gin.Context) {
	source := strings.ToLower(strings.TrimSpace(c.Query("source")))
	id := strings.TrimSpace(c.Query("id"))
	variant := strings.ToLower(strings.TrimSpace(c.DefaultQuery("variant", "full")))
	if variant != "thumb" && variant != "full" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 variant 参数"})
		return
	}

	var candidateURLs []string
	var cacheKey string

	switch source {
	case "wallhaven":
		id = strings.ToLower(id)
		if !isValidWallhavenID(id) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 Wallhaven 壁纸 ID"})
			return
		}
		ext := strings.ToLower(strings.TrimSpace(c.DefaultQuery("ext", "jpg")))
		if ext != "jpg" && ext != "png" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的图片扩展名"})
			return
		}
		if variant == "thumb" {
			base := strings.TrimRight(strings.TrimSpace(h.wallhavenThumbBaseURL), "/")
			if base == "" {
				base = "https://th.wallhaven.cc"
			}
			candidateURLs = []string{fmt.Sprintf("%s/small/%s/%s.jpg", base, id[:2], id)}
			cacheKey = fmt.Sprintf("wallhaven|%s|thumb", id)
		} else {
			base := strings.TrimRight(strings.TrimSpace(h.wallhavenFullBaseURL), "/")
			if base == "" {
				base = "https://w.wallhaven.cc"
			}
			altExt := "png"
			if ext == "png" {
				altExt = "jpg"
			}
			candidateURLs = []string{
				fmt.Sprintf("%s/full/%s/wallhaven-%s.%s", base, id[:2], id, ext),
				fmt.Sprintf("%s/full/%s/wallhaven-%s.%s", base, id[:2], id, altExt),
			}
			cacheKey = fmt.Sprintf("wallhaven|%s|full|%s", id, ext)
		}
	case "picsum":
		if !isValidPicsumID(id) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 Picsum 壁纸 ID"})
			return
		}
		base := strings.TrimRight(strings.TrimSpace(h.picsumBaseURL), "/")
		if base == "" {
			base = "https://picsum.photos"
		}
		if variant == "thumb" {
			candidateURLs = []string{fmt.Sprintf("%s/id/%s/480/270", base, id)}
			cacheKey = fmt.Sprintf("picsum|%s|thumb", id)
		} else {
			candidateURLs = []string{fmt.Sprintf("%s/id/%s/1920/1080", base, id)}
			cacheKey = fmt.Sprintf("picsum|%s|full", id)
		}
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的壁纸源"})
		return
	}

	now := time.Now()
	h.onlineWpMu.RLock()
	cached, exists := h.onlineWpImages[cacheKey]
	h.onlineWpMu.RUnlock()
	if exists && now.Before(cached.expiresAt) {
		c.Header("Cache-Control", "public, max-age=86400")
		c.Data(http.StatusOK, cached.contentType, cached.data)
		return
	}

	var (
		data []byte
		ct   string
		ok   bool
	)
	for _, targetURL := range candidateURLs {
		data, ct, ok = h.downloadOnlineWallpaperImage(c.Request.Context(), targetURL)
		if ok {
			break
		}
	}
	if !ok {
		c.Status(http.StatusBadGateway)
		return
	}

	h.onlineWpMu.Lock()
	if len(h.onlineWpImages) >= maxOnlineWallpaperCacheImages {
		for k, v := range h.onlineWpImages {
			if now.After(v.expiresAt) {
				delete(h.onlineWpImages, k)
			}
		}
		if len(h.onlineWpImages) >= maxOnlineWallpaperCacheImages {
			clear(h.onlineWpImages)
		}
	}
	h.onlineWpImages[cacheKey] = cachedBingImage{
		data:        data,
		contentType: ct,
		expiresAt:   now.Add(onlineWallpaperImageTTL),
	}
	h.onlineWpMu.Unlock()

	c.Header("Cache-Control", "public, max-age=86400")
	c.Data(http.StatusOK, ct, data)
}

func (h *PortalHandler) downloadOnlineWallpaperImage(ctx context.Context, imgURL string) ([]byte, string, bool) {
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
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxOnlineWallpaperImageBytes))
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
