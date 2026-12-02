package nginx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"homelab-portal/internal/models"
)

type mockExecutor struct {
	testErr   error
	reloadErr error
	tests     int
	reloads   int
}

func (m *mockExecutor) Test(ctx context.Context) (string, error) {
	m.tests++
	if m.testErr != nil {
		return "nginx: [emerg] invalid directive on line 12", m.testErr
	}
	return "syntax is ok", nil
}

func (m *mockExecutor) Reload(ctx context.Context) (string, error) {
	m.reloads++
	if m.reloadErr != nil {
		return "reload failed", m.reloadErr
	}
	return "reloaded", nil
}

func TestRenderL7AndL4Configs(t *testing.T) {
	cert := &models.Certificate{
		CertPath: "/data/certs/cert_1/fullchain.pem",
		KeyPath:  "/data/certs/cert_1/privkey.pem",
	}
	l7Svc := &models.Service{
		ID:                7,
		Name:              "Jellyfin",
		Protocol:          models.ProtocolL7,
		Domain:            "jellyfin.home.example.com",
		ListenPort:        8443,
		UpstreamHost:      "192.168.1.10",
		UpstreamPort:      8096,
		UpstreamScheme:    "http",
		ForceHTTPS:        true,
		WebSocketEnabled:  true,
		RealIPEnabled:     true,
		ClientMaxBodySize: "512m",
		CustomNginxConfig: "proxy_buffering off;",
	}

	out, err := RenderServiceConfig(l7Svc, cert)
	if err != nil {
		t.Fatalf("Render L7 failed: %v", err)
	}
	for _, want := range []string{
		"listen 8443 ssl;",
		"server_name jellyfin.home.example.com;",
		"ssl_certificate /data/certs/cert_1/fullchain.pem;",
		"proxy_pass http://192.168.1.10:8096;",
		"Upgrade $http_upgrade;",
		"client_max_body_size 512m;",
		"proxy_buffering off;",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected L7 config to contain %q, got:\n%s", want, out)
		}
	}

	l4Svc := &models.Service{
		ID:           8,
		Name:         "Minecraft",
		Protocol:     models.ProtocolL4,
		L4Proto:      models.L4ProtoTCPUDP,
		ListenPort:   25565,
		UpstreamHost: "192.168.1.20",
		UpstreamPort: 25565,
	}
	l4Out, err := RenderServiceConfig(l4Svc, nil)
	if err != nil {
		t.Fatalf("Render L4 failed: %v", err)
	}
	if !strings.Contains(l4Out, "listen 25565;") || !strings.Contains(l4Out, "listen 25565 udp reuseport;") {
		t.Fatalf("expected L4 config to contain tcp and udp blocks:\n%s", l4Out)
	}
}

func TestManagerApplyAndRollbackOnTestFailure(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf.d")
	streamDir := filepath.Join(dir, "stream.d")

	exec := &mockExecutor{}
	mgr := NewManager(confDir, streamDir, exec, false)
	cert := &models.Certificate{CertPath: "/tmp/c.pem", KeyPath: "/tmp/k.pem"}

	svc := &models.Service{
		ID: 1, Name: "NAS", Protocol: models.ProtocolL7, Domain: "nas.example.com",
		ListenPort: 8443, UpstreamHost: "192.168.1.2", UpstreamPort: 5000, ForceHTTPS: true,
	}

	rollback, err := mgr.ApplyService(context.Background(), svc, cert)
	if err != nil {
		t.Fatalf("first ApplyService failed: %v", err)
	}
	confFile := filepath.Join(confDir, "app_1.conf")
	initialContent, err := os.ReadFile(confFile)
	if err != nil {
		t.Fatalf("expected config file to exist: %v", err)
	}

	// 模拟修改后 nginx -t 失败，旧配置必须完整恢复
	exec.testErr = errors.New("syntax error")
	svcUpdated := *svc
	svcUpdated.UpstreamPort = 5001
	if _, err := mgr.ApplyService(context.Background(), &svcUpdated, cert); err == nil {
		t.Fatalf("expected ApplyService to fail when nginx -t fails")
	}
	afterFail, _ := os.ReadFile(confFile)
	if string(afterFail) != string(initialContent) {
		t.Fatalf("expected old config to be restored after test failure")
	}

	// 验证上层显式调用 rollback 能删除首次创建的文件
	exec.testErr = nil
	if err := rollback(); err != nil {
		t.Fatalf("rollback failed: %v", err)
	}
	if _, err := os.Stat(confFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected config file to be removed on rollback, err=%v", err)
	}
}

func TestRenderMultiPortL4AndHybridL7L4Configs(t *testing.T) {
	// 1. 纯 L4 多端口（RustDesk 21115-21119）
	rustdesk := &models.Service{
		ID:           20,
		Name:         "RustDesk",
		Protocol:     models.ProtocolL4,
		L4Proto:      models.L4ProtoTCP,
		WANPort:      21115,
		ListenPort:   21115,
		UpstreamHost: "192.168.10.186",
		UpstreamPort: 21115,
		ExtraPorts: []models.ServicePortMapping{
			{Label: "ID", Proto: models.L4ProtoTCPUDP, WANPort: 21116, UpstreamPort: 21116},
			{Label: "Relay", Proto: models.L4ProtoTCP, WANPort: 21117, UpstreamPort: 21117},
			{Label: "Web", Proto: models.L4ProtoTCP, WANPort: 21118, UpstreamPort: 21118},
			{Label: "WS", Proto: models.L4ProtoTCP, WANPort: 21119, UpstreamPort: 21119},
		},
	}
	l7Conf, l4Conf, err := RenderServiceConfigs(rustdesk, nil)
	if err != nil {
		t.Fatalf("RenderServiceConfigs rustdesk failed: %v", err)
	}
	if l7Conf != "" {
		t.Fatalf("expected empty l7Conf for L4 service, got:\n%s", l7Conf)
	}
	for _, want := range []string{"listen 21115;", "listen 21116;", "listen 21116 udp reuseport;", "listen 21117;", "listen 21118;", "listen 21119;"} {
		if !strings.Contains(l4Conf, want) {
			t.Fatalf("expected rustdesk stream conf to contain %q, got:\n%s", want, l4Conf)
		}
	}

	// 2. 同应用内端口冲突检测
	dupSvc := *rustdesk
	dupSvc.ExtraPorts = []models.ServicePortMapping{{Proto: models.L4ProtoTCP, WANPort: 21115, UpstreamPort: 21115}}
	if _, _, err := RenderServiceConfigs(&dupSvc, nil); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("expected port conflict error, got %v", err)
	}

	// 3. L7 + 附加 L4 混合写盘与双文件回滚
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf.d")
	streamDir := filepath.Join(dir, "stream.d")
	exec := &mockExecutor{}
	mgr := NewManager(confDir, streamDir, exec, false)
	cert := &models.Certificate{CertPath: "/tmp/c.pem", KeyPath: "/tmp/k.pem"}
	hybrid := &models.Service{
		ID: 21, Name: "Hybrid", Protocol: models.ProtocolL7, Domain: "app.example.com",
		ListenPort: 8443, UpstreamHost: "192.168.10.20", UpstreamPort: 8080, ForceHTTPS: true,
		ExtraPorts: []models.ServicePortMapping{
			{Proto: models.L4ProtoUDP, WANPort: 9000, UpstreamPort: 9000},
		},
	}
	rollback, err := mgr.ApplyService(context.Background(), hybrid, cert)
	if err != nil {
		t.Fatalf("ApplyService hybrid failed: %v", err)
	}
	l7File := filepath.Join(confDir, "app_21.conf")
	l4File := filepath.Join(streamDir, "app_21.conf")
	if _, err := os.Stat(l7File); err != nil {
		t.Fatalf("expected L7 conf file %s: %v", l7File, err)
	}
	if _, err := os.Stat(l4File); err != nil {
		t.Fatalf("expected L4 conf file %s: %v", l4File, err)
	}
	if err := rollback(); err != nil {
		t.Fatalf("hybrid rollback failed: %v", err)
	}
	if _, err := os.Stat(l7File); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected L7 conf removed on rollback")
	}
	if _, err := os.Stat(l4File); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected L4 conf removed on rollback")
	}
}

func TestL4DirectForwardSkipsStreamAndCleansOldStreamFile(t *testing.T) {
	// 1. 纯 L4 直通模式：RenderServiceConfigs 返回空，RenderServiceConfig 返回直通摘要注释，ApplyService 跳过 nginx -t / reload
	directL4 := &models.Service{
		ID:              30,
		Name:            "RustDesk",
		Protocol:        models.ProtocolL4,
		L4Proto:         models.L4ProtoTCP,
		L4DirectForward: true,
		WANPort:         21115,
		ListenPort:      21115,
		UpstreamHost:    "192.168.10.186",
		UpstreamPort:    21115,
		ExtraPorts: []models.ServicePortMapping{
			{Label: "ID", Proto: models.L4ProtoTCPUDP, WANPort: 21116, UpstreamPort: 21116},
		},
	}
	l7Conf, l4Conf, err := RenderServiceConfigs(directL4, nil)
	if err != nil {
		t.Fatalf("RenderServiceConfigs direct L4 failed: %v", err)
	}
	if l7Conf != "" || l4Conf != "" {
		t.Fatalf("expected empty l7Conf and l4Conf for direct L4, got l7=%q l4=%q", l7Conf, l4Conf)
	}
	preview, err := RenderServiceConfig(directL4, nil)
	if err != nil {
		t.Fatalf("RenderServiceConfig direct L4 failed: %v", err)
	}
	for _, want := range []string{"L4 路由器直通上游", "WAN :21115/TCP -> 192.168.10.186:21115", "WAN :21116/TCP/UDP -> 192.168.10.186:21116"} {
		if !strings.Contains(preview, want) {
			t.Fatalf("expected preview to contain %q, got:\n%s", want, preview)
		}
	}

	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf.d")
	streamDir := filepath.Join(dir, "stream.d")
	exec := &mockExecutor{}
	mgr := NewManager(confDir, streamDir, exec, false)

	rb, err := mgr.ApplyService(context.Background(), directL4, nil)
	if err != nil {
		t.Fatalf("ApplyService direct L4 failed: %v", err)
	}
	if exec.tests != 0 || exec.reloads != 0 {
		t.Fatalf("expected 0 nginx test/reload calls when no config existed, got tests=%d reloads=%d", exec.tests, exec.reloads)
	}
	if err := rb(); err != nil {
		t.Fatalf("noop rollback failed: %v", err)
	}

	// 2. L7 + 附加 L4 端口：先以 Nginx Stream 应用，再切换为直通上游，旧 stream.d 文件必须被删除并触发重载
	cert := &models.Certificate{CertPath: "/tmp/c.pem", KeyPath: "/tmp/k.pem"}
	hybrid := &models.Service{
		ID: 31, Name: "RustDeskAPI", Protocol: models.ProtocolL7, Domain: "rd.mycontrol.vip",
		ListenPort: 443, UpstreamHost: "192.168.10.186", UpstreamPort: 21121, ForceHTTPS: true,
		ExtraPorts: []models.ServicePortMapping{
			{Proto: models.L4ProtoTCPUDP, WANPort: 21116, UpstreamPort: 21116},
		},
	}
	if _, err := mgr.ApplyService(context.Background(), hybrid, cert); err != nil {
		t.Fatalf("ApplyService hybrid non-direct failed: %v", err)
	}
	l7File := filepath.Join(confDir, "app_31.conf")
	l4File := filepath.Join(streamDir, "app_31.conf")
	if _, err := os.Stat(l4File); err != nil {
		t.Fatalf("expected initial stream file %s to exist: %v", l4File, err)
	}

	testsBefore := exec.tests
	reloadsBefore := exec.reloads
	hybrid.L4DirectForward = true
	if _, err := mgr.ApplyService(context.Background(), hybrid, cert); err != nil {
		t.Fatalf("ApplyService hybrid direct failed: %v", err)
	}
	if _, err := os.Stat(l7File); err != nil {
		t.Fatalf("expected L7 conf %s to remain: %v", l7File, err)
	}
	if _, err := os.Stat(l4File); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected old stream file %s to be deleted after enabling L4DirectForward", l4File)
	}
	if exec.tests != testsBefore+1 || exec.reloads != reloadsBefore+1 {
		t.Fatalf("expected 1 test and 1 reload when removing old stream file, got tests=%d reloads=%d", exec.tests-testsBefore, exec.reloads-reloadsBefore)
	}
}

func TestRenderL7PathRoutesAndValidation(t *testing.T) {
	// 1. 相对证书路径当本地文件存在时应自动转为绝对路径
	tmpDir := t.TempDir()
	relDir := filepath.Join(tmpDir, "certs")
	if err := os.MkdirAll(relDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relDir, "fullchain.pem"), []byte("cert"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(relDir, "privkey.pem"), []byte("key"), 0o600); err != nil {
		t.Fatal(err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	cert := &models.Certificate{
		CertPath: filepath.Join("certs", "fullchain.pem"),
		KeyPath:  filepath.Join("certs", "privkey.pem"),
	}
	svc := &models.Service{
		ID:             40,
		Name:           "RustDesk",
		Protocol:       models.ProtocolL7,
		Domain:         "rd.mycontrol.vip",
		ListenPort:     443,
		UpstreamHost:   "192.168.10.186",
		UpstreamPort:   21121,
		UpstreamScheme: "http",
		ForceHTTPS:     true,
		RealIPEnabled:  true,
		PathRoutes: []models.ServicePathRoute{
			{
				Label:            "ID WS",
				Path:             "/ws/id",
				MatchType:        models.PathMatchPrefix,
				UpstreamPort:     21118,
				WebSocketEnabled: true,
				ReadTimeoutSec:   120,
			},
			{
				Label:            "Relay WS",
				Path:             "/ws/relay",
				MatchType:        models.PathMatchPreferPrefix,
				UpstreamHost:     "192.168.10.187",
				UpstreamPort:     21119,
				WebSocketEnabled: true,
			},
			{
				Label:        "Strip API",
				Path:         "/api",
				MatchType:    models.PathMatchPrefix,
				UpstreamPort: 9000,
				StripPrefix:  true,
			},
			{
				Label:          "Health Exact",
				Path:           "/health",
				MatchType:      models.PathMatchExact,
				UpstreamScheme: "https",
				UpstreamPort:   8443,
			},
		},
	}

	out, err := RenderServiceConfig(svc, cert)
	if err != nil {
		t.Fatalf("RenderServiceConfig with path routes failed: %v", err)
	}
	absCert, _ := filepath.Abs(cert.CertPath)
	absKey, _ := filepath.Abs(cert.KeyPath)
	for _, want := range []string{
		"ssl_certificate " + absCert + ";",
		"ssl_certificate_key " + absKey + ";",
		"location /ws/id {",
		"proxy_pass http://192.168.10.186:21118;",
		"proxy_read_timeout 120s;",
		"location ^~ /ws/relay {",
		"proxy_pass http://192.168.10.187:21119;",
		"location /api/ {",
		"proxy_pass http://192.168.10.186:9000/;",
		"location = /health {",
		"proxy_pass https://192.168.10.186:8443;",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected rendered config to contain %q, got:\n%s", want, out)
		}
	}
	if strings.Contains(out, "proxy_pass http://192.168.10.186:21118/;") {
		t.Fatalf("expected non-strip_prefix /ws/id not to append trailing slash, got:\n%s", out)
	}

	// 2. 非法路径校验
	for _, badPath := range []string{"ws/id", "/", "/ws;drop"} {
		badSvc := *svc
		badSvc.PathRoutes = []models.ServicePathRoute{{Path: badPath, UpstreamPort: 21118}}
		if _, err := RenderServiceConfig(&badSvc, cert); err == nil {
			t.Fatalf("expected error for invalid path %q", badPath)
		}
	}

	// 3. 重复 (match_type, path) 校验
	dupSvc := *svc
	dupSvc.PathRoutes = []models.ServicePathRoute{
		{Path: "/ws/id", MatchType: models.PathMatchPrefix, UpstreamPort: 21118},
		{Path: "/ws/id", MatchType: models.PathMatchPrefix, UpstreamPort: 21119},
	}
	if _, err := RenderServiceConfig(&dupSvc, cert); err == nil || !strings.Contains(err.Error(), "冲突") {
		t.Fatalf("expected duplicate path route conflict error, got %v", err)
	}
}

func TestSyncAllServicesPruneAndRollback(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf.d")
	streamDir := filepath.Join(dir, "stream.d")
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(streamDir, 0o755); err != nil {
		t.Fatal(err)
	}

	certFile := filepath.Join(dir, "fullchain.pem")
	keyFile := filepath.Join(dir, "privkey.pem")
	_ = os.WriteFile(certFile, []byte("cert"), 0o644)
	_ = os.WriteFile(keyFile, []byte("key"), 0o600)

	// 预置一个孤立旧配置和一个将被保留覆盖的配置
	orphanPath := filepath.Join(confDir, "app_999.conf")
	_ = os.WriteFile(orphanPath, []byte("# orphan"), 0o644)

	exec := &mockExecutor{}
	mgr := NewManager(confDir, streamDir, exec, false)

	services := []models.Service{
		{
			ID: 1, Name: "WebApp", ExposeWAN: true, Protocol: models.ProtocolL7, Domain: "app.example.com",
			ListenPort: 8443, UpstreamHost: "192.168.1.10", UpstreamPort: 8080, CertID: 10, ForceHTTPS: true,
			Status: models.ServiceStatusRunning,
		},
		{
			ID: 2, Name: "MissingCertApp", ExposeWAN: true, Protocol: models.ProtocolL7, Domain: "bad.example.com",
			ListenPort: 8443, UpstreamHost: "192.168.1.11", UpstreamPort: 8081, CertID: 99, ForceHTTPS: true,
			Status: models.ServiceStatusRunning,
		},
		{
			ID: 3, Name: "GameTCP", ExposeWAN: true, Protocol: models.ProtocolL4, L4Proto: models.L4ProtoTCP,
			ListenPort: 25565, UpstreamHost: "192.168.1.12", UpstreamPort: 25565, Status: models.ServiceStatusRunning,
		},
	}
	certs := map[int64]*models.Certificate{
		10: {ID: 10, CertPath: certFile, KeyPath: keyFile},
	}

	applied, warnings, err := mgr.SyncAllServices(context.Background(), services, certs, true)
	if err != nil {
		t.Fatalf("SyncAllServices failed: %v", err)
	}
	if applied != 2 {
		t.Fatalf("expected 2 applied services, got %d", applied)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "MissingCertApp") {
		t.Fatalf("expected 1 warning for MissingCertApp, got %+v", warnings)
	}
	if _, err := os.Stat(orphanPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected orphan config to be pruned, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(confDir, "app_1.conf")); err != nil {
		t.Fatalf("expected app_1.conf to exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(streamDir, "app_3.conf")); err != nil {
		t.Fatalf("expected stream app_3.conf to exist: %v", err)
	}

	// 预检失败必须整体回滚（保留 app_1.conf 与 app_3.conf，且新建的 app_4.conf 应被清除）
	exec.testErr = errors.New("bad syntax")
	services = append(services, models.Service{
		ID: 4, Name: "NewTCP", ExposeWAN: true, Protocol: models.ProtocolL4, L4Proto: models.L4ProtoTCP,
		ListenPort: 25566, UpstreamHost: "192.168.1.13", UpstreamPort: 25566, Status: models.ServiceStatusRunning,
	})
	if _, _, err := mgr.SyncAllServices(context.Background(), services, certs, true); err == nil {
		t.Fatalf("expected SyncAllServices to fail on nginx -t error")
	}
	if _, err := os.Stat(filepath.Join(streamDir, "app_4.conf")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected new app_4.conf to be rolled back")
	}
	if _, err := os.Stat(filepath.Join(confDir, "app_1.conf")); err != nil {
		t.Fatalf("expected original app_1.conf to remain after rollback: %v", err)
	}
}

func TestRenderL7CrossPortMapping(t *testing.T) {
	cert := &models.Certificate{
		CertPath: "/data/certs/cert_1/fullchain.pem",
		KeyPath:  "/data/certs/cert_1/privkey.pem",
	}

	crossSvc := &models.Service{
		ID:               50,
		Name:             "WebAppCrossPort",
		Protocol:         models.ProtocolL7,
		Domain:           "app.home.example.com",
		WANPort:          443,
		ListenPort:       8443,
		UpstreamHost:     "192.168.10.30",
		UpstreamPort:     3000,
		UpstreamScheme:   "http",
		ForceHTTPS:       true,
		WebSocketEnabled: true,
		RealIPEnabled:    true,
		PathRoutes: []models.ServicePathRoute{
			{
				Label:        "WS",
				Path:         "/ws",
				MatchType:    models.PathMatchPrefix,
				UpstreamPort: 3001,
			},
		},
	}

	out, err := RenderServiceConfig(crossSvc, cert)
	if err != nil {
		t.Fatalf("RenderServiceConfig cross-port failed: %v", err)
	}
	for _, want := range []string{
		"# Port Mapping: WAN :443 -> Nginx :8443",
		"listen 8443 ssl;",
		"listen [::]:8443 ssl;",
		"absolute_redirect off;",
		"proxy_set_header X-Forwarded-Port 443;",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected cross-port config to contain %q, got:\n%s", want, out)
		}
	}
	if strings.Contains(out, "X-Forwarded-Port $server_port;") {
		t.Fatalf("expected cross-port config not to use $server_port in X-Forwarded-Port, got:\n%s", out)
	}

	samePortSvc := *crossSvc
	samePortSvc.WANPort = 8443
	samePortSvc.ListenPort = 8443
	sameOut, err := RenderServiceConfig(&samePortSvc, cert)
	if err != nil {
		t.Fatalf("RenderServiceConfig same-port failed: %v", err)
	}
	if strings.Contains(sameOut, "absolute_redirect off;") || strings.Contains(sameOut, "# Port Mapping:") {
		t.Fatalf("expected same-port config not to emit cross-port directives, got:\n%s", sameOut)
	}
	if !strings.Contains(sameOut, "proxy_set_header X-Forwarded-Port $server_port;") {
		t.Fatalf("expected same-port config to keep X-Forwarded-Port $server_port;, got:\n%s", sameOut)
	}
}

func TestRenderMultiEndpointsAndSaveDeleteRawConfig(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf.d")
	streamDir := filepath.Join(dir, "stream.d")
	exec := &mockExecutor{}
	mgr := NewManager(confDir, streamDir, exec, false)

	certA := &models.Certificate{ID: 1, CertPath: "/tmp/a.crt", KeyPath: "/tmp/a.key"}
	certB := &models.Certificate{ID: 2, CertPath: "/tmp/b.crt", KeyPath: "/tmp/b.key"}
	certs := map[int64]*models.Certificate{1: certA, 2: certB}

	mailSvc := &models.Service{
		ID:        88,
		Name:      "MailSuite",
		ExposeWAN: true,
		Endpoints: []models.ServiceEndpoint{
			{
				ID:               "webmail",
				Name:             "Webmail",
				IsPrimary:        true,
				Protocol:         models.ProtocolL7,
				Domain:           "mail.home.example.com",
				WANPort:          443,
				ListenPort:       8443,
				UpstreamScheme:   "http",
				UpstreamHost:     "192.168.1.50",
				UpstreamPort:     8080,
				CertID:           1,
				ForceHTTPS:       true,
				WebSocketEnabled: true,
				RealIPEnabled:    true,
			},
			{
				ID:               "admin",
				Name:             "MailAdmin",
				Protocol:         models.ProtocolL7,
				Domain:           "mail-admin.home.example.com",
				WANPort:          443,
				ListenPort:       8443,
				UpstreamScheme:   "https",
				UpstreamHost:     "192.168.1.50",
				UpstreamPort:     8443,
				CertID:           2,
				ForceHTTPS:       true,
				WebSocketEnabled: false,
				RealIPEnabled:    true,
			},
			{
				ID:           "mail-l4",
				Name:         "MailPorts",
				Protocol:     models.ProtocolL4,
				L4Proto:      models.L4ProtoTCP,
				WANPort:      25,
				ListenPort:   25,
				UpstreamHost: "192.168.1.50",
				UpstreamPort: 25,
				ExtraPorts: []models.ServicePortMapping{
					{Label: "IMAPS", Proto: models.L4ProtoTCP, WANPort: 993, ListenPort: 993, UpstreamPort: 993},
				},
			},
		},
	}

	if _, err := mgr.ApplyServiceWithCerts(context.Background(), mailSvc, certs); err != nil {
		t.Fatalf("ApplyServiceWithCerts failed: %v", err)
	}
	l7Bytes, err := os.ReadFile(filepath.Join(confDir, "app_88.conf"))
	if err != nil {
		t.Fatalf("read app_88.conf failed: %v", err)
	}
	l7Text := string(l7Bytes)
	for _, want := range []string{
		"server_name mail.home.example.com;",
		"server_name mail-admin.home.example.com;",
		"ssl_certificate /tmp/a.crt;",
		"ssl_certificate /tmp/b.crt;",
		"listen 8443 ssl;",
	} {
		if !strings.Contains(l7Text, want) {
			t.Fatalf("expected multi-endpoint L7 config to contain %q, got:\n%s", want, l7Text)
		}
	}
	l4Bytes, err := os.ReadFile(filepath.Join(streamDir, "app_88.conf"))
	if err != nil {
		t.Fatalf("read stream app_88.conf failed: %v", err)
	}
	l4Text := string(l4Bytes)
	if !strings.Contains(l4Text, "listen 25;") || !strings.Contains(l4Text, "listen 993;") {
		t.Fatalf("expected multi-endpoint L4 config to contain 25 and 993, got:\n%s", l4Text)
	}

	// ListConfigs 应标记 Managed 与 ServiceID
	listed, err := mgr.ListConfigs()
	if err != nil || len(listed) != 2 {
		t.Fatalf("expected 2 listed files, got %+v err=%v", listed, err)
	}
	for _, f := range listed {
		if !f.Managed || f.ServiceID != 88 {
			t.Fatalf("expected managed ServiceID=88, got %+v", f)
		}
	}

	// 手动保存自定义配置，并验证失败时自动回滚
	created, err := mgr.SaveRawConfig(context.Background(), "l7", "custom_test.conf", "server {\n listen 8081;\n}\n", true)
	if err != nil || created.Managed {
		t.Fatalf("SaveRawConfig create failed: %+v err=%v", created, err)
	}
	exec.testErr = errors.New("syntax error on line 1")
	if _, err := mgr.SaveRawConfig(context.Background(), "l7", "custom_test.conf", "bad syntax", false); err == nil {
		t.Fatalf("expected SaveRawConfig to fail on nginx -t error")
	}
	exec.testErr = nil
	afterRollback, _ := os.ReadFile(filepath.Join(confDir, "custom_test.conf"))
	if !strings.Contains(string(afterRollback), "listen 8081;") {
		t.Fatalf("expected custom_test.conf rolled back to original content, got %q", string(afterRollback))
	}

	// 非法文件名、顶层指令与删除 app_*.conf 均必须拦截
	if _, err := mgr.SaveRawConfig(context.Background(), "l7", "../evil.conf", "server {}", false); err == nil {
		t.Fatalf("expected path traversal rejection")
	}
	if _, err := mgr.SaveRawConfig(context.Background(), "l7", "custom_test.conf", "http { server {} }", false); err == nil {
		t.Fatalf("expected top-level directive rejection")
	}
	if err := mgr.DeleteRawConfig(context.Background(), "l7", "app_88.conf"); err == nil {
		t.Fatalf("expected app_88.conf direct deletion rejection")
	}
	if err := mgr.DeleteRawConfig(context.Background(), "l7", "custom_test.conf"); err != nil {
		t.Fatalf("expected custom_test.conf deletion success, got %v", err)
	}
}
