package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"homelab-portal/internal/models"
)

func TestPortalFaviconAndPreviewProxy(t *testing.T) {
	// 1x1 透明 PNG 字节序列
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	}

	targetSite := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			_, _ = w.Write([]byte(`<!doctype html><html><head>
				<title>OPNsense 防火墙管理</title>
				<meta name="description" content="路由器控制面板" />
				<meta name="theme-color" content="#d94f00" />
				<link rel="icon" href="/assets/custom.png" />
			</head><body>OK</body></html>`))
		case "/assets/custom.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer targetSite.Close()

	h, st, _ := setupTestServer(t)

	publicSvc := &models.Service{
		Name:       "RouterPublic",
		Visibility: models.VisibilityPublic,
		LANURL:     targetSite.URL,
		Protocol:   models.ProtocolL7,
	}
	adminSvc := &models.Service{
		Name:       "RouterAdmin",
		Visibility: models.VisibilityAdmin,
		LANURL:     targetSite.URL,
		Protocol:   models.ProtocolL7,
	}
	if err := st.CreateService(context.Background(), publicSvc); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateService(context.Background(), adminSvc); err != nil {
		t.Fatal(err)
	}

	// 1. 公开服务应能成功代理拉取 Favicon PNG
	reqIcon := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/portal/services/%d/favicon", publicSvc.ID), nil)
	wIcon := httptest.NewRecorder()
	h.ServeHTTP(wIcon, reqIcon)
	if wIcon.Code != http.StatusOK || wIcon.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected 200 image/png, got code=%d ct=%s", wIcon.Code, wIcon.Header().Get("Content-Type"))
	}
	if wIcon.Body.Len() != len(pngBytes) {
		t.Fatalf("expected %d bytes png, got %d", len(pngBytes), wIcon.Body.Len())
	}

	// 2. 公开服务预览应提取标题、描述、主题色且识别 X-Frame-Options: SAMEORIGIN -> can_embed=false
	reqPreview := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/portal/services/%d/preview", publicSvc.ID), nil)
	wPreview := httptest.NewRecorder()
	h.ServeHTTP(wPreview, reqPreview)
	if wPreview.Code != http.StatusOK {
		t.Fatalf("expected 200 preview, got %d", wPreview.Code)
	}
	var meta ServicePreviewMeta
	if err := json.Unmarshal(wPreview.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.Title != "OPNsense 防火墙管理" || meta.Description != "路由器控制面板" || meta.ThemeColor != "#d94f00" || meta.CanEmbed {
		t.Fatalf("unexpected preview meta: %+v", meta)
	}

	// 3. 未登录访客不得通过 favicon/preview 接口探测仅管理员可见的服务
	reqAdminIcon := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/portal/services/%d/favicon", adminSvc.ID), nil)
	wAdminIcon := httptest.NewRecorder()
	h.ServeHTTP(wAdminIcon, reqAdminIcon)
	if wAdminIcon.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unauthorized admin service favicon, got %d", wAdminIcon.Code)
	}
}

func TestBuildWANURLWithURI(t *testing.T) {
	settings := &models.SystemSettings{DefaultWANHTTPSPort: 8443}
	cases := []struct {
		name string
		svc  models.Service
		want string
	}{
		{
			name: "自动继承内网路径与参数(443省略端口)",
			svc: models.Service{
				ExposeWAN:  true,
				Protocol:   models.ProtocolL7,
				Domain:     "iptv.oxvip.vip",
				WANPort:    443,
				ForceHTTPS: true,
				LANURL:     "http://192.168.10.186:1905/249973839/admin?tab=live#top",
			},
			want: "https://iptv.oxvip.vip/249973839/admin?tab=live#top",
		},
		{
			name: "自动继承内网路径(8443保留端口)",
			svc: models.Service{
				ExposeWAN:  true,
				Protocol:   models.ProtocolL7,
				Domain:     "iptv.oxvip.vip",
				WANPort:    8443,
				ForceHTTPS: true,
				LANURL:     "http://192.168.10.186:1905/249973839/admin",
			},
			want: "https://iptv.oxvip.vip:8443/249973839/admin",
		},
		{
			name: "内网仅为根路径时保持干净基址",
			svc: models.Service{
				ExposeWAN:  true,
				Protocol:   models.ProtocolL7,
				Domain:     "nas.oxvip.vip",
				WANPort:    443,
				ForceHTTPS: true,
				LANURL:     "http://192.168.10.10:5000/",
			},
			want: "https://nas.oxvip.vip",
		},
		{
			name: "外网字段填写相对URI自动拼接",
			svc: models.Service{
				ExposeWAN:   true,
				Protocol:    models.ProtocolL7,
				Domain:      "iptv.oxvip.vip",
				WANPort:     443,
				ForceHTTPS:  true,
				LANURL:      "http://192.168.10.186:1905/other",
				ExternalURL: "/custom/panel?v=2",
			},
			want: "https://iptv.oxvip.vip/custom/panel?v=2",
		},
		{
			name: "外网字段填写完整URL直接覆盖",
			svc: models.Service{
				ExposeWAN:   true,
				Protocol:    models.ProtocolL7,
				Domain:      "iptv.oxvip.vip",
				WANPort:     443,
				ForceHTTPS:  true,
				LANURL:      "http://192.168.10.186:1905/249973839/admin",
				ExternalURL: "https://iptv.oxvip.vip/v2/login",
			},
			want: "https://iptv.oxvip.vip/v2/login",
		},
		{
			name: "外网字段填写单斜杠时显式仅访问根路径不继承",
			svc: models.Service{
				ExposeWAN:   true,
				Protocol:    models.ProtocolL7,
				Domain:      "iptv.oxvip.vip",
				WANPort:     443,
				ForceHTTPS:  true,
				LANURL:      "http://192.168.10.186:1905/249973839/admin",
				ExternalURL: "/",
			},
			want: "https://iptv.oxvip.vip",
		},
		{
			name: "未开启外网联动时原样返回ExternalURL",
			svc: models.Service{
				ExposeWAN:   false,
				ExternalURL: "https://translate.google.com/?sl=en&tl=zh-CN",
			},
			want: "https://translate.google.com/?sl=en&tl=zh-CN",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := buildWANURL(&tc.svc, settings); got != tc.want {
				t.Fatalf("buildWANURL() = %q, want %q", got, tc.want)
			}
		})
	}
}
