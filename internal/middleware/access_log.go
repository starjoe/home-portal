package middleware

import (
	"context"
	"net"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"homelab-portal/internal/config"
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
	store     *store.Store
	cfg       *config.Config
	ch        chan models.AccessLog
	stopOnce  sync.Once
	stopCh    chan struct{}
	doneCh    chan struct{}
	closeMu   sync.RWMutex
	closed    bool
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

		r.enqueue(models.AccessLog{
			Source:      models.AccessLogSourcePortal,
			ServiceName: "Portal",
			Host:        NormalizeLogHost(c.Request.Host),
			Method:      c.Request.Method,
			Path:        reqPath,
			StatusCode:  c.Writer.Status(),
			BytesSent:   bytesSent,
			LatencyMs:   latency,
			ClientIP:    clientIP,
			IsLAN:       isLAN,
			Username:    username,
			Referer:     truncateStr(c.Request.Referer(), 256),
			UserAgent:   truncateStr(c.Request.UserAgent(), 256),
			CreatedAt:   time.Now().UTC(),
		})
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
