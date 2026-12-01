package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
	"homelab-portal/internal/store"
)

func TestDiscoverWallpapersAndOnlineImageProxy(t *testing.T) {
	jpgThumb := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x11}
	pngFull := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n', 0x00, 0x01}
	jpgPicsum := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x22}

	var whBatch atomic.Int32
	var whDown atomic.Bool
	var whThumbHits atomic.Int32
	var whFullHits atomic.Int32
	var picsumHits atomic.Int32

	mockWallhaven := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if whDown.Load() {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		if r.URL.Path == "/api/v1/search" {
			w.Header().Set("Content-Type", "application/json")
			if whBatch.Load() == 0 {
				_, _ = w.Write([]byte(`{
					"data": [
						{"id": "ab12cd", "resolution": "3840x2160", "path": "https://w.wallhaven.cc/full/ab/wallhaven-ab12cd.png"},
						{"id": "../bad", "resolution": "1920x1080", "path": "https://evil.local/x.jpg"}
					]
				}`))
			} else {
				_, _ = w.Write([]byte(`{
					"data": [
						{"id": "xy89zz", "resolution": "2560x1440", "path": "https://w.wallhaven.cc/full/xy/wallhaven-xy89zz.jpg"}
					]
				}`))
			}
			return
		}
		http.NotFound(w, r)
	}))
	defer mockWallhaven.Close()

	mockWhThumb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		whThumbHits.Add(1)
		if r.URL.Path == "/small/ab/ab12cd.jpg" {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpgThumb)
			return
		}
		http.NotFound(w, r)
	}))
	defer mockWhThumb.Close()

	mockWhFull := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		whFullHits.Add(1)
		// 测试 .jpg 404 时自动回退到 .png
		if r.URL.Path == "/full/ab/wallhaven-ab12cd.png" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngFull)
			return
		}
		http.NotFound(w, r)
	}))
	defer mockWhFull.Close()

	mockPicsum := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/list":
			picsumHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[
				{"id": "101", "author": "Alice", "width": 2400, "height": 1600},
				{"id": "102", "author": "Bob", "width": 800, "height": 1200}
			]`))
		case "/id/101/480/270", "/id/101/1920/1080":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(jpgPicsum)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockPicsum.Close()

	cfg := config.Load()
	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	portalH := NewPortalHandler(st, cfg)
	portalH.wallhavenBaseURL = mockWallhaven.URL
	portalH.wallhavenThumbBaseURL = mockWhThumb.URL
	portalH.wallhavenFullBaseURL = mockWhFull.URL
	portalH.picsumBaseURL = mockPicsum.URL

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/portal/wallpaper/discover", portalH.DiscoverWallpapers)
	r.GET("/api/portal/wallpaper/online/image", portalH.OnlineWallpaperImage)

	type discoverResp struct {
		Items     []OnlineWallpaperItem `json:"items"`
		Source    string                `json:"source"`
		Offline   bool                  `json:"offline"`
		Refreshed bool                  `json:"refreshed"`
		Error     string                `json:"error"`
	}

	// 1. 非法 source 返回 400
	wBadSource := httptest.NewRecorder()
	r.ServeHTTP(wBadSource, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/discover?source=evil", nil))
	if wBadSource.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid source, got %d", wBadSource.Code)
	}

	// 2. Wallhaven 首次拉取（自动过滤非法 id）
	wWh1 := httptest.NewRecorder()
	r.ServeHTTP(wWh1, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/discover?source=wallhaven", nil))
	if wWh1.Code != http.StatusOK || wWh1.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected wallhaven status/cache: %d %q", wWh1.Code, wWh1.Header().Get("Cache-Control"))
	}
	var respWh1 discoverResp
	if err := json.Unmarshal(wWh1.Body.Bytes(), &respWh1); err != nil {
		t.Fatal(err)
	}
	if !respWh1.Refreshed || respWh1.Offline || len(respWh1.Items) != 1 || respWh1.Items[0].ID != "ab12cd" {
		t.Fatalf("unexpected wallhaven resp1: %+v", respWh1)
	}

	// 3. 不带 refresh=1 命中批次缓存
	whBatch.Store(1)
	wWhCache := httptest.NewRecorder()
	r.ServeHTTP(wWhCache, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/discover?source=wallhaven", nil))
	var respWhCache discoverResp
	_ = json.Unmarshal(wWhCache.Body.Bytes(), &respWhCache)
	if respWhCache.Refreshed || respWhCache.Items[0].ID != "ab12cd" {
		t.Fatalf("expected cached wallhaven batch, got %+v", respWhCache)
	}

	// 4. 带 refresh=1 换一批获取全新数据
	wWh2 := httptest.NewRecorder()
	r.ServeHTTP(wWh2, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/discover?source=wallhaven&refresh=1", nil))
	var respWh2 discoverResp
	_ = json.Unmarshal(wWh2.Body.Bytes(), &respWh2)
	if !respWh2.Refreshed || respWh2.Items[0].ID != "xy89zz" {
		t.Fatalf("expected refreshed wallhaven batch, got %+v", respWh2)
	}

	// 5. 上游故障时保留上次缓存并标记 offline=true
	whDown.Store(true)
	wWhErr := httptest.NewRecorder()
	r.ServeHTTP(wWhErr, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/discover?source=wallhaven&refresh=1", nil))
	var respWhErr discoverResp
	_ = json.Unmarshal(wWhErr.Body.Bytes(), &respWhErr)
	if wWhErr.Code != http.StatusOK || !respWhErr.Offline || respWhErr.Error == "" || len(respWhErr.Items) != 1 || respWhErr.Items[0].ID != "xy89zz" {
		t.Fatalf("expected graceful fallback on wallhaven error, got %+v", respWhErr)
	}

	// 6. Picsum 批次拉取（横屏优先且可 refresh=1）
	wPs := httptest.NewRecorder()
	r.ServeHTTP(wPs, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/discover?source=picsum&refresh=1", nil))
	var respPs discoverResp
	if err := json.Unmarshal(wPs.Body.Bytes(), &respPs); err != nil {
		t.Fatal(err)
	}
	if !respPs.Refreshed || len(respPs.Items) != 2 || respPs.Items[0].ID != "101" || picsumHits.Load() != 1 {
		t.Fatalf("unexpected picsum resp: %+v hits=%d", respPs, picsumHits.Load())
	}

	// 7. OnlineWallpaperImage 缩略图、原图（含 jpg->png 回退）与缓存命中
	wThumb := httptest.NewRecorder()
	r.ServeHTTP(wThumb, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/online/image?source=wallhaven&id=ab12cd&variant=thumb", nil))
	if wThumb.Code != http.StatusOK || !bytes.Equal(wThumb.Body.Bytes(), jpgThumb) || wThumb.Header().Get("Cache-Control") != "public, max-age=86400" {
		t.Fatalf("unexpected thumb response: code=%d cc=%q", wThumb.Code, wThumb.Header().Get("Cache-Control"))
	}
	// 第二次应命中内存缓存
	wThumb2 := httptest.NewRecorder()
	r.ServeHTTP(wThumb2, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/online/image?source=wallhaven&id=ab12cd&variant=thumb", nil))
	if wThumb2.Code != http.StatusOK || whThumbHits.Load() != 1 {
		t.Fatalf("expected thumb cache hit, got code=%d hits=%d", wThumb2.Code, whThumbHits.Load())
	}

	// 传 ext=jpg 时先尝试 .jpg (404) 后回退 .png (200)
	wFull := httptest.NewRecorder()
	r.ServeHTTP(wFull, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/online/image?source=wallhaven&id=ab12cd&ext=jpg", nil))
	if wFull.Code != http.StatusOK || !bytes.Equal(wFull.Body.Bytes(), pngFull) || whFullHits.Load() != 2 {
		t.Fatalf("expected fallback to pngFull, got code=%d len=%d hits=%d", wFull.Code, wFull.Body.Len(), whFullHits.Load())
	}

	wPsImg := httptest.NewRecorder()
	r.ServeHTTP(wPsImg, httptest.NewRequest(http.MethodGet, "/api/portal/wallpaper/online/image?source=picsum&id=101", nil))
	if wPsImg.Code != http.StatusOK || !bytes.Equal(wPsImg.Body.Bytes(), jpgPicsum) {
		t.Fatalf("expected jpgPicsum, got code=%d len=%d", wPsImg.Code, wPsImg.Body.Len())
	}

	// 8. 非法参数（路径穿越 / SSRF 企图）全部返回 400
	badURLs := []string{
		"/api/portal/wallpaper/online/image?source=wallhaven&id=../etc",
		"/api/portal/wallpaper/online/image?source=wallhaven&id=ab12cd&ext=svg",
		"/api/portal/wallpaper/online/image?source=picsum&id=http://127.0.0.1",
		"/api/portal/wallpaper/online/image?source=custom&id=101",
		"/api/portal/wallpaper/online/image?source=picsum&id=101&variant=raw",
	}
	for _, u := range badURLs {
		wBad := httptest.NewRecorder()
		r.ServeHTTP(wBad, httptest.NewRequest(http.MethodGet, u, nil))
		if wBad.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d", u, wBad.Code)
		}
	}
}
