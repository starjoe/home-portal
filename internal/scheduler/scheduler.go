package scheduler

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"homelab-portal/internal/acme"
	"homelab-portal/internal/autoban"
	"homelab-portal/internal/ipinfo"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/orchestrator"
	"homelab-portal/internal/store"
)

// Scheduler 负责后台定时健康检查、证书到期自动续期、路由漂移巡检、自动拉黑清理和过期会话清理
type Scheduler struct {
	store        *store.Store
	acmeMgr      *acme.Manager
	nginxMgr     *nginx.Manager
	orch         *orchestrator.Orchestrator
	logIngestor  *nginx.AccessLogIngestor
	autoBan      *autoban.Manager
	ipEnricher   *ipinfo.Enricher
	logRetention int
	httpClient   *http.Client

	stopOnce sync.Once
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// SetAccessLogIngestor 配置 Nginx 访问日志增量采集器与日志保留天数
func (s *Scheduler) SetAccessLogIngestor(ingestor *nginx.AccessLogIngestor, retentionDays int) {
	s.logIngestor = ingestor
	if retentionDays > 0 {
		s.logRetention = retentionDays
	}
}

// AccessLogIngestor 返回当前关联的 Nginx 访问日志采集器
func (s *Scheduler) AccessLogIngestor() *nginx.AccessLogIngestor {
	if s == nil {
		return nil
	}
	return s.logIngestor
}

// SetAutoBanManager 配置自动拉黑与双层防火墙引擎
func (s *Scheduler) SetAutoBanManager(mgr *autoban.Manager) {
	if s == nil {
		return
	}
	s.autoBan = mgr
}

// AutoBanManager 返回当前关联的自动拉黑引擎
func (s *Scheduler) AutoBanManager() *autoban.Manager {
	if s == nil {
		return nil
	}
	return s.autoBan
}

// SetIPEnricher 配置异步公网 IP 归属地补全器
func (s *Scheduler) SetIPEnricher(e *ipinfo.Enricher) {
	if s == nil {
		return
	}
	s.ipEnricher = e
}

// IPEnricher 返回当前关联的公网 IP 归属地补全器
func (s *Scheduler) IPEnricher() *ipinfo.Enricher {
	if s == nil {
		return nil
	}
	return s.ipEnricher
}

// New 创建后台定时调度器
func New(st *store.Store, acmeMgr *acme.Manager, nginxMgr *nginx.Manager, orch *orchestrator.Orchestrator) *Scheduler {
	return &Scheduler{
		store:    st,
		acmeMgr:  acmeMgr,
		nginxMgr: nginxMgr,
		orch:     orch,
		httpClient: &http.Client{
			Timeout: 6 * time.Second,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				TLSClientConfig: &tls.Config{
					InsecureSkipVerify: true,
					CurvePreferences:   []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384},
				},
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Start 启动所有后台周期任务
func (s *Scheduler) Start(parentCtx context.Context) {
	ctx, cancel := context.WithCancel(parentCtx)
	s.cancel = cancel

	// 启动后延迟 5 秒做一次首轮健康检查
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		select {
		case <-time.After(5 * time.Second):
			s.RunHealthChecks(ctx)
		case <-ctx.Done():
			return
		}
		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.RunHealthChecks(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()

	// 证书自动续期巡检（每 12 小时）
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(12 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.RunCertRenewal(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()

	// 路由器配置漂移巡检（每 30 分钟）
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.RunDriftScan(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()

	// 自动拉黑到期解封与滑动窗口清理（每 60 秒）
	if s.autoBan != nil {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			ticker := time.NewTicker(60 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					s.autoBan.ExpireAndCleanup(ctx)
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	// 过期会话与过期邮箱验证码清理（每小时）
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_, _ = s.store.CleanupExpiredSessions(ctx)
				_, _ = s.store.CleanupExpiredVerificationCodes(ctx)
			case <-ctx.Done():
				return
			}
		}
	}()

	// Nginx 结构化访问日志增量入库（每 10 秒）
	if s.logIngestor != nil {
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			_, _ = s.logIngestor.IngestOnce(ctx)
			ticker := time.NewTicker(10 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ticker.C:
					_, _ = s.logIngestor.IngestOnce(ctx)
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	// 访问日志过期与容量上限清理（每 24 小时）
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		retention := s.logRetention
		if retention <= 0 {
			retention = 30
		}
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_, _ = s.store.CleanupAccessLogs(ctx, retention, 100000)
			case <-ctx.Done():
				return
			}
		}
	}()
}

// Stop 优雅停止所有后台协程
func (s *Scheduler) Stop() {
	s.stopOnce.Do(func() {
		if s.cancel != nil {
			s.cancel()
		}
		s.wg.Wait()
	})
}

// RunHealthChecks 并发探测所有已注册应用（限流 8 个并发）
func (s *Scheduler) RunHealthChecks(ctx context.Context) {
	services, err := s.store.ListServices(ctx)
	if err != nil || len(services) == 0 {
		return
	}

	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i := range services {
		svc := services[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s.CheckServiceNow(ctx, &svc)
		}()
	}
	wg.Wait()
}

// CheckServiceNow 立即对单个服务执行轻量级健康探测并持久化结果
func (s *Scheduler) CheckServiceNow(ctx context.Context, svc *models.Service) (string, int64) {
	start := time.Now()
	online := false

	if svc.Protocol == models.ProtocolL4 {
		target := ""
		if svc.UpstreamHost != "" && svc.UpstreamPort > 0 {
			target = net.JoinHostPort(svc.UpstreamHost, fmt.Sprintf("%d", svc.UpstreamPort))
		}
		if target != "" {
			if svc.L4Proto == models.L4ProtoUDP {
				conn, err := net.DialTimeout("udp", target, 2*time.Second)
				if err == nil {
					_ = conn.Close()
					online = true
				}
			} else {
				conn, err := net.DialTimeout("tcp", target, 3*time.Second)
				if err == nil {
					_ = conn.Close()
					online = true
				}
			}
		}
	} else {
		probeURL := strings.TrimSpace(svc.LANURL)
		extURL := strings.TrimSpace(svc.ExternalURL)
		if probeURL == "" && (strings.HasPrefix(extURL, "http://") || strings.HasPrefix(extURL, "https://")) {
			probeURL = extURL
		}
		if probeURL == "" && svc.UpstreamHost != "" && svc.UpstreamPort > 0 {
			scheme := svc.UpstreamScheme
			if scheme != "https" {
				scheme = "http"
			}
			probeURL = fmt.Sprintf("%s://%s:%d", scheme, svc.UpstreamHost, svc.UpstreamPort)
			if strings.HasPrefix(extURL, "/") && extURL != "/" {
				probeURL += extURL
			}
		}
		if probeURL != "" {
			online = s.probeHTTP(ctx, probeURL)
		}
	}

	latency := time.Since(start).Milliseconds()
	status := models.HealthOffline
	if online {
		status = models.HealthOnline
	}
	now := time.Now().UTC()
	_ = s.store.UpdateServiceHealth(ctx, svc.ID, status, latency, now)
	svc.HealthStatus = status
	svc.HealthLatencyMs = latency
	svc.HealthCheckedAt = &now
	return status, latency
}

func (s *Scheduler) probeHTTP(ctx context.Context, targetURL string) bool {
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	const ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, targetURL, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", ua)
	resp, err := s.httpClient.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		if resp.StatusCode < 500 || resp.StatusCode == http.StatusMethodNotAllowed {
			return true
		}
	}
	// 部分内部服务或外部站点不支持 HEAD，回退 GET 探测一次
	reqGet, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return false
	}
	reqGet.Header.Set("User-Agent", ua)
	respGet, err := s.httpClient.Do(reqGet)
	if err != nil {
		return false
	}
	_ = respGet.Body.Close()
	return respGet.StatusCode < 500
}

// RunCertRenewal 巡检将在 30 天内到期的自动续期证书，成功后触发 Nginx 热加载
func (s *Scheduler) RunCertRenewal(ctx context.Context) {
	renewed, errs := s.acmeMgr.RenewExpiringCertificates(ctx, 30)
	if renewed > 0 {
		out, rErr := s.nginxMgr.Reload(ctx)
		status := models.AuditSuccess
		if rErr != nil {
			status = models.AuditFailed
		}
		s.store.RecordAudit(ctx, 0, "system", "cert.auto_renew", "certificate", "batch", "127.0.0.1", status, map[string]any{
			"renewed":      renewed,
			"nginx_output": out,
			"reload_error": errString(rErr),
		})
	}
	for _, e := range errs {
		s.store.RecordAudit(ctx, 0, "system", "cert.auto_renew", "certificate", "batch", "127.0.0.1", models.AuditFailed, map[string]any{
			"error": e.Error(),
		})
	}
}

// RunDriftScan 对所有已启用路由器扫描配置漂移，并在开启路由器黑名单联动时对账 PF Table
func (s *Scheduler) RunDriftScan(ctx context.Context) {
	routers, err := s.store.ListRouterConfigs(ctx)
	if err != nil {
		return
	}
	for _, r := range routers {
		if !r.Enabled {
			continue
		}
		_, _ = s.orch.DetectDrift(ctx, r.ID)
	}
	if s.autoBan != nil {
		s.autoBan.ReconcileRouterIfEnabled(ctx)
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
