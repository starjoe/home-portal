package nginx

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"homelab-portal/internal/config"
	"homelab-portal/internal/middleware"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

const (
	ingestorMaxReadBytes = 4 << 20 // 单轮最多增量读取 4 MiB，避免积压日志一次撑爆内存
	ingestorBatchSize    = 500
)

var combinedLogPattern = regexp.MustCompile(`^(\S+) \S+ (\S+) \[([^\]]+)\] "([A-Z]+) ([^"\s]+)(?: [^"]*)?" (\d{3}) (\d+|-) "([^"]*)" "([^"]*)"`)

type nginxJSONLine struct {
	Time         string  `json:"time"`
	RemoteAddr   string  `json:"remote_addr"`
	XFF          string  `json:"xff"`
	CFIP         string  `json:"cf_ip"`
	Host         string  `json:"host"`
	ServerPort   int     `json:"server_port"`
	Method       string  `json:"method"`
	URI          string  `json:"uri"`
	Status       int     `json:"status"`
	BytesSent    int64   `json:"bytes_sent"`
	RequestTime  float64 `json:"request_time"`
	UpstreamAddr string  `json:"upstream_addr"`
	Referer      string  `json:"referer"`
	UserAgent    string  `json:"user_agent"`
}

// AccessLogIngestor 增量解析 Nginx 结构化访问日志并入库
type AccessLogIngestor struct {
	store      *store.Store
	cfg        *config.Config
	mu         sync.Mutex
	lastRun    time.Time
	onIngested func(ctx context.Context, entries []models.AccessLog)
}

// SetOnIngested 设置增量日志批量落库后的回调（如自动拉黑分析引擎）
func (ing *AccessLogIngestor) SetOnIngested(fn func(ctx context.Context, entries []models.AccessLog)) {
	if ing == nil {
		return
	}
	ing.mu.Lock()
	ing.onIngested = fn
	ing.mu.Unlock()
}

// NewAccessLogIngestor 创建 Nginx 访问日志采集器
func NewAccessLogIngestor(st *store.Store, cfg *config.Config) *AccessLogIngestor {
	return &AccessLogIngestor{
		store: st,
		cfg:   cfg,
	}
}

// LogFileExists 检测配置路径的 Nginx 访问日志文件是否存在
func (ing *AccessLogIngestor) LogFileExists() bool {
	if ing == nil || ing.cfg == nil || strings.TrimSpace(ing.cfg.NginxAccessLogPath) == "" {
		return false
	}
	info, err := os.Stat(ing.cfg.NginxAccessLogPath)
	return err == nil && !info.IsDir()
}

// IngestIfStale 在超过 minInterval 节流窗口时触发一次增量采集（供查询 API 按需刷新）
func (ing *AccessLogIngestor) IngestIfStale(ctx context.Context, minInterval time.Duration) (int, error) {
	if ing == nil {
		return 0, nil
	}
	ing.mu.Lock()
	stale := time.Since(ing.lastRun) >= minInterval
	ing.mu.Unlock()
	if !stale {
		return 0, nil
	}
	return ing.IngestOnce(ctx)
}

// IngestOnce 执行一轮增量读取、解析与入库，并持久化游标
func (ing *AccessLogIngestor) IngestOnce(ctx context.Context) (int, error) {
	if ing == nil || ing.store == nil || ing.cfg == nil {
		return 0, nil
	}
	logPath := strings.TrimSpace(ing.cfg.NginxAccessLogPath)
	if logPath == "" {
		return 0, nil
	}

	ing.mu.Lock()
	defer ing.mu.Unlock()
	ing.lastRun = time.Now()

	f, err := os.Open(logPath)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if info.IsDir() {
		return 0, nil
	}
	fileSize := info.Size()

	offset, _, err := ing.store.GetAccessLogCursor(ctx, logPath)
	if err != nil {
		return 0, err
	}
	if offset < 0 || fileSize < offset {
		// 日志发生轮转或截断，重置游标到文件开头
		offset = 0
	}
	if fileSize == offset {
		return 0, nil
	}

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return 0, err
	}

	allowCSV := strings.Join(ing.cfg.AdminAllowCIDRs, ",")
	if settings, sErr := ing.store.GetSettings(ctx); sErr == nil && settings != nil && strings.TrimSpace(settings.AdminAllowCIDRs) != "" {
		allowCSV = settings.AdminAllowCIDRs
	}
	svcByHost := ing.loadServiceDomainMap(ctx)
	trustedProxies := buildTrustedProxySet(ing.cfg.TrustedProxies)

	reader := bufio.NewReaderSize(io.LimitReader(f, ingestorMaxReadBytes), 64*1024)
	var (
		batch        = make([]models.AccessLog, 0, ingestorBatchSize)
		totalWritten int
		newOffset    = offset
	)

	flushBatch := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := ing.store.BatchInsertAccessLogs(ctx, batch); err != nil {
			return err
		}
		if ing.onIngested != nil {
			copied := make([]models.AccessLog, len(batch))
			copy(copied, batch)
			ing.onIngested(ctx, copied)
		}
		totalWritten += len(batch)
		batch = batch[:0]
		return nil
	}

	for {
		lineBytes, readErr := reader.ReadBytes('\n')
		if len(lineBytes) > 0 && lineBytes[len(lineBytes)-1] == '\n' {
			newOffset += int64(len(lineBytes))
			line := strings.TrimSpace(string(lineBytes))
			if line != "" {
				if entry, ok := ing.parseLine(line, allowCSV, trustedProxies, svcByHost); ok {
					batch = append(batch, entry)
					if len(batch) >= ingestorBatchSize {
						if err := flushBatch(); err != nil {
							return totalWritten, err
						}
					}
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return totalWritten, readErr
		}
	}

	if err := flushBatch(); err != nil {
		return totalWritten, err
	}
	if newOffset != offset {
		if err := ing.store.SaveAccessLogCursor(ctx, logPath, newOffset, fileSize); err != nil {
			return totalWritten, err
		}
	}
	return totalWritten, nil
}

func (ing *AccessLogIngestor) loadServiceDomainMap(ctx context.Context) map[string]models.Service {
	out := make(map[string]models.Service)
	services, err := ing.store.ListServices(ctx)
	if err != nil {
		return out
	}
	for _, svc := range services {
		for _, dom := range svc.AllDomains() {
			d := middleware.NormalizeLogHost(dom)
			if d != "" {
				out[d] = svc
			}
		}
	}
	return out
}

func (ing *AccessLogIngestor) parseLine(line, allowCSV string, trustedProxies []netip.Prefix, svcByHost map[string]models.Service) (models.AccessLog, bool) {
	if strings.HasPrefix(line, "{") {
		var raw nginxJSONLine
		if err := json.Unmarshal([]byte(line), &raw); err == nil && raw.Method != "" {
			ts, err := time.Parse(time.RFC3339, raw.Time)
			if err != nil {
				ts = time.Now().UTC()
			}
			host := middleware.NormalizeLogHost(raw.Host)
			pathOnly := stripQuery(raw.URI)
			clientIP := resolveIngestClientIP(raw.RemoteAddr, raw.CFIP, raw.XFF, trustedProxies)
			isLAN := middleware.IsIPInCIDRCSV(clientIP, allowCSV)
			entry := models.AccessLog{
				Source:       models.AccessLogSourceNginx,
				Host:         host,
				Method:       strings.ToUpper(raw.Method),
				Path:         pathOnly,
				StatusCode:   raw.Status,
				BytesSent:    raw.BytesSent,
				LatencyMs:    int64(math.Round(raw.RequestTime * 1000)),
				ClientIP:     clientIP,
				IsLAN:        isLAN,
				Referer:      truncateIngestStr(raw.Referer, 256),
				UserAgent:    truncateIngestStr(raw.UserAgent, 256),
				UpstreamAddr: truncateIngestStr(raw.UpstreamAddr, 128),
				CreatedAt:    ts.UTC(),
			}
			if svc, ok := matchServiceByHost(svcByHost, host); ok {
				entry.ServiceID = svc.ID
				entry.ServiceName = svc.Name
			}
			return entry, true
		}
	}

	m := combinedLogPattern.FindStringSubmatch(line)
	if len(m) != 10 {
		return models.AccessLog{}, false
	}
	ts, err := time.Parse("02/Jan/2006:15:04:05 -0700", m[3])
	if err != nil {
		ts = time.Now().UTC()
	}
	status, _ := strconv.Atoi(m[6])
	var bytesSent int64
	if m[7] != "-" {
		bytesSent, _ = strconv.ParseInt(m[7], 10, 64)
	}
	clientIP := resolveIngestClientIP(m[1], "", "", trustedProxies)
	return models.AccessLog{
		Source:     models.AccessLogSourceNginx,
		Method:     strings.ToUpper(m[4]),
		Path:       stripQuery(m[5]),
		StatusCode: status,
		BytesSent:  bytesSent,
		ClientIP:   clientIP,
		IsLAN:      middleware.IsIPInCIDRCSV(clientIP, allowCSV),
		Referer:    truncateIngestStr(m[8], 256),
		UserAgent:  truncateIngestStr(m[9], 256),
		CreatedAt:  ts.UTC(),
	}, true
}

func matchServiceByHost(svcByHost map[string]models.Service, host string) (models.Service, bool) {
	if host == "" {
		return models.Service{}, false
	}
	if svc, ok := svcByHost[host]; ok {
		return svc, true
	}
	if hostOnly, _, err := net.SplitHostPort(host); err == nil {
		if svc, ok := svcByHost[hostOnly]; ok {
			return svc, true
		}
	}
	return models.Service{}, false
}

func stripQuery(uri string) string {
	if uri == "" {
		return "/"
	}
	if idx := strings.IndexByte(uri, '?'); idx >= 0 {
		uri = uri[:idx]
	}
	if uri == "" {
		return "/"
	}
	return uri
}

func buildTrustedProxySet(entries []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(entries))
	for _, raw := range entries {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			if p, err := netip.ParsePrefix(s); err == nil {
				out = append(out, p)
			}
		} else if a, err := netip.ParseAddr(s); err == nil {
			a = a.Unmap()
			bits := 32
			if a.Is6() {
				bits = 128
			}
			out = append(out, netip.PrefixFrom(a, bits))
		}
	}
	return out
}

func isTrustedProxyAddr(ipStr string, trusted []netip.Prefix) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(ipStr))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func resolveIngestClientIP(remoteAddr, cfIP, xff string, trusted []netip.Prefix) string {
	base := strings.TrimSpace(remoteAddr)
	fromCloudflare := middleware.IsCloudflareIP(base)
	fromTrusted := isTrustedProxyAddr(base, trusted)
	if !fromCloudflare && !fromTrusted {
		return base
	}

	if cfIP != "" {
		if addr, err := netip.ParseAddr(strings.TrimSpace(cfIP)); err == nil {
			addr = addr.Unmap()
			if isPublicUnicastAddr(addr) {
				return addr.String()
			}
		}
	}

	if xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			addr, err := netip.ParseAddr(strings.TrimSpace(parts[i]))
			if err != nil {
				continue
			}
			addr = addr.Unmap()
			if middleware.IsCloudflareIP(addr.String()) || isTrustedProxyAddr(addr.String(), trusted) {
				continue
			}
			if fromCloudflare && !isPublicUnicastAddr(addr) {
				break
			}
			return addr.String()
		}
	}

	return base
}

func isPublicUnicastAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() {
		return false
	}
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	cgnat := netip.MustParsePrefix("100.64.0.0/10")
	if addr.Is4() && cgnat.Contains(addr) {
		return false
	}
	return true
}

func truncateIngestStr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if s == "-" {
		return ""
	}
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
