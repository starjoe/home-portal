package middleware

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
	"homelab-portal/internal/ipinfo"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

const (
	accessLogChanCap     = 512
	accessLogBatchSize   = 50
	accessLogFlushPeriod = 1500 * time.Millisecond
)

var skippedAccessLogExt = map[string]struct{}{
	".js":    {},
	".css":   {},
	".map":   {},
	".png":   {},
	".jpg":   {},
	".jpeg":  {},
	".gif":   {},
	".webp":  {},
	".svg":   {},
	".ico":   {},
	".woff":  {},
	".woff2": {},
	".ttf":   {},
}

// AccessLogRecorder 异步批量落库门户自身处理的所有访问请求
type AccessLogRecorder struct {
	store    *store.Store
	cfg      *config.Config
	enricher *ipinfo.Enricher
	ch       chan models.AccessLog
	stopOnce sync.Once
	stopCh   chan struct{}
	doneCh   chan struct{}
	closeMu  sync.RWMutex
	closed   bool
}

// NewAccessLogRecorder 创建异步访问日志记录器并注册到 Store 关闭钩子
func NewAccessLogRecorder(st *store.Store, cfg *config.Config) *AccessLogRecorder {
	r := &AccessLogRecorder{
		store:  st,
		cfg:    cfg,
		ch:     make(chan models.AccessLog, accessLogChanCap),
		stopCh: make(chan struct{}),
		doneCh: make(chan struct{}),
	}
	go r.run()
	if st != nil {
		st.RegisterCloser(r.Close)
	}
	return r
}

// SetIPEnricher 配置公网访客 IP 归属地异步补全器
func (r *AccessLogRecorder) SetIPEnricher(e *ipinfo.Enricher) {
	if r == nil {
		return
	}
	r.closeMu.Lock()
	r.enricher = e
	r.closeMu.Unlock()
}

// Close 停止后台写入协程并把缓冲区剩余日志刷盘
func (r *AccessLogRecorder) Close() {
	if r == nil {
		return
	}
	r.stopOnce.Do(func() {
		r.closeMu.Lock()
		r.closed = true
		close(r.stopCh)
		r.closeMu.Unlock()
		<-r.doneCh
	})
}

func (r *AccessLogRecorder) run() {
	defer close(r.doneCh)
	ticker := time.NewTicker(accessLogFlushPeriod)
	defer ticker.Stop()

	batch := make([]models.AccessLog, 0, accessLogBatchSize)
	flush := func() {
		if len(batch) == 0 || r.store == nil {
			batch = batch[:0]
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if r.enricher != nil {
			for i := range batch {
				r.enricher.EnrichEntry(ctx, &batch[i])
			}
		}
		_ = r.store.BatchInsertAccessLogs(ctx, batch)
		cancel()
		batch = batch[:0]
	}

	for {
		select {
		case item := <-r.ch:
			batch = append(batch, item)
			if len(batch) >= accessLogBatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-r.stopCh:
			for {
				select {
				case item := <-r.ch:
					batch = append(batch, item)
					if len(batch) >= accessLogBatchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		}
	}
}

func (r *AccessLogRecorder) enqueue(entry models.AccessLog) {
	r.closeMu.RLock()
	defer r.closeMu.RUnlock()
	if r.closed {
		return
	}
	select {
	case r.ch <- entry:
	default:
		// 高并发写满缓冲时直接丢弃非关键访问日志，避免阻塞业务请求
	}
}

// Middleware 返回记录门户自身 HTTP 访问轨迹的 Gin 中间件
func (r *AccessLogRecorder) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqPath := c.Request.URL.Path
		if shouldSkipAccessLog(reqPath) {
			c.Next()
			return
		}

		start := time.Now()
		c.Next()

		latency := time.Since(start).Milliseconds()
		if latency < 0 {
			latency = 0
		}

		_, isLAN, _, _, clientIP := CheckAdminLANAccess(c, r.store, r.cfg)
		var username string
		if u := CurrentUser(c); u != nil {
			username = u.Username
		}

		bytesSent := int64(c.Writer.Size())
		if bytesSent < 0 {
			bytesSent = 0
		}

		remoteAddr := extractRemoteIPOnly(c.Request.RemoteAddr)
		trustedHop := isTrustedHop(remoteAddr, r.cfg)
		xff := truncateStr(c.GetHeader("X-Forwarded-For"), 256)
		cfIP := truncateStr(c.GetHeader("CF-Connecting-IP"), 64)
		ipVersion, networkScope := ipinfo.ClassifyIP(clientIP, isLAN)
		cfCountry := ""
		if trustedHop {
			cfCountry = ipinfo.NormalizeCountryCode(c.GetHeader("CF-IPCountry"))
		}

		scheme, serverPort := resolveRequestSchemeAndPort(c, trustedHop)
		tlsVersion := formatTLSVersion(c.Request.TLS)
		rawQuery := c.Request.URL.RawQuery
		sanitizedQuery := ipinfo.SanitizeQueryString(rawQuery, 512)
		referer := truncateStr(c.Request.Referer(), 512)
		refererHost := ipinfo.ExtractRefererHost(referer)
		ua := truncateStr(c.Request.UserAgent(), 256)
		hasCookie := strings.TrimSpace(c.GetHeader("Cookie")) != ""
		authType := ipinfo.NormalizeAuthType(c.GetHeader("Authorization"), hasCookie)
		statusCode := c.Writer.Status()
		reqLen := c.Request.ContentLength
		if reqLen < 0 {
			reqLen = 0
		}
		requestID := truncateStr(c.GetHeader("X-Request-ID"), 64)

		riskLevel, secFlags := ipinfo.AnalyzeSecurity(ipinfo.SecurityInput{
			Source:       models.AccessLogSourcePortal,
			Method:       c.Request.Method,
			Path:         reqPath,
			QueryString:  rawQuery,
			Protocol:     c.Request.Proto,
			StatusCode:   statusCode,
			ClientIP:     clientIP,
			RemoteAddr:   remoteAddr,
			XFF:          xff,
			CFIP:         cfIP,
			UserAgent:    ua,
			IsLAN:        isLAN,
			TrustedProxy: trustedHop,
		})

		r.enqueue(models.AccessLog{
			Source:        models.AccessLogSourcePortal,
			ServiceName:   "Portal",
			Host:          NormalizeLogHost(c.Request.Host),
			Scheme:        scheme,
			ServerPort:    serverPort,
			Method:        c.Request.Method,
			Path:          reqPath,
			QueryString:   sanitizedQuery,
			Protocol:      truncateStr(c.Request.Proto, 32),
			TLSVersion:    tlsVersion,
			StatusCode:    statusCode,
			RequestLength: reqLen,
			BytesSent:     bytesSent,
			LatencyMs:     latency,
			ClientIP:      clientIP,
			RemoteAddr:    remoteAddr,
			XFF:           xff,
			IPVersion:     ipVersion,
			NetworkScope:  networkScope,
			IPCountryCode: cfCountry,
			IsLAN:         isLAN,
			Username:      username,
			AuthType:      authType,
			Referer:       referer,
			RefererHost:   refererHost,
			Origin:        truncateStr(c.GetHeader("Origin"), 256),
			UserAgent:     ua,
			ContentType:   truncateStr(c.GetHeader("Content-Type"), 128),
			RequestID:     requestID,
			RiskLevel:     riskLevel,
			SecurityFlags: secFlags,
			CreatedAt:     time.Now().UTC(),
		})
	}
}

func extractRemoteIPOnly(remoteAddr string) string {
	s := strings.TrimSpace(remoteAddr)
	if s == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		return strings.TrimSpace(host)
	}
	return s
}

func isTrustedHop(remoteIP string, cfg *config.Config) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(remoteIP))
	if err != nil || !addr.IsValid() {
		return false
	}
	addr = addr.Unmap()
	if isCloudflareAddr(addr) {
		return true
	}
	if cfg == nil {
		return false
	}
	for _, raw := range cfg.TrustedProxies {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if p, pErr := netip.ParsePrefix(entry); pErr == nil && p.Contains(addr) {
				return true
			}
		} else if a, aErr := netip.ParseAddr(entry); aErr == nil && a.Unmap() == addr {
			return true
		}
	}
	return false
}

func resolveRequestSchemeAndPort(c *gin.Context, trustedHop bool) (string, int) {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if trustedHop {
		if xfp := strings.ToLower(strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))); xfp == "http" || xfp == "https" {
			scheme = xfp
		}
	}

	var port int
	if trustedHop {
		if p, err := strconv.Atoi(strings.TrimSpace(c.GetHeader("X-Forwarded-Port"))); err == nil && p > 0 && p <= 65535 {
			port = p
		}
	}
	if port == 0 {
		if _, portStr, err := net.SplitHostPort(strings.TrimSpace(c.Request.Host)); err == nil {
			if p, pErr := strconv.Atoi(portStr); pErr == nil && p > 0 && p <= 65535 {
				port = p
			}
		}
	}
	if port == 0 {
		if scheme == "https" {
			port = 443
		} else {
			port = 80
		}
	}
	return scheme, port
}

func formatTLSVersion(state *tls.ConnectionState) string {
	if state == nil {
		return ""
	}
	switch state.Version {
	case tls.VersionTLS13:
		return "TLSv1.3"
	case tls.VersionTLS12:
		return "TLSv1.2"
	case tls.VersionTLS11:
		return "TLSv1.1"
	case tls.VersionTLS10:
		return "TLSv1.0"
	default:
		return ""
	}
}

func shouldSkipAccessLog(reqPath string) bool {
	if reqPath == "/favicon.ico" || reqPath == "/robots.txt" || reqPath == "/api/public/lan-probe" || reqPath == "/api/portal/wallpaper/bing/image" || reqPath == "/api/portal/wallpaper/online/image" {
		return true
	}
	if strings.HasPrefix(reqPath, "/assets/") || strings.HasPrefix(reqPath, "/api/admin/access-logs") {
		return true
	}
	if strings.HasPrefix(reqPath, "/api/portal/services/") && strings.HasSuffix(reqPath, "/favicon") {
		return true
	}
	ext := strings.ToLower(path.Ext(reqPath))
	if ext != "" {
		if _, ok := skippedAccessLogExt[ext]; ok {
			return true
		}
	}
	return false
}

// NormalizeLogHost 规范化请求 Host（小写并去掉默认 80/443 端口）
func NormalizeLogHost(raw string) string {
	h := strings.ToLower(strings.TrimSpace(raw))
	if h == "" {
		return ""
	}
	if hostOnly, port, err := net.SplitHostPort(h); err == nil {
		if port == "80" || port == "443" {
			return hostOnly
		}
		return h
	}
	return h
}

func truncateStr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
