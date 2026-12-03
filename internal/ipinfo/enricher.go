package ipinfo

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"homelab-portal/internal/models"
)

const (
	defaultGeoSuccessTTL  = 7 * 24 * time.Hour
	defaultGeoFailTTL     = 5 * time.Minute
	defaultGeoMinInterval = 1500 * time.Millisecond
	defaultGeoQueueCap    = 1024
	defaultMemCacheMax    = 2048
)

// GeoStore 定义持久化 IP 归属地缓存与历史日志回填接口
type GeoStore interface {
	GetIPGeoCache(ctx context.Context, ip string) (*models.IPGeoCache, error)
	UpsertIPGeoCache(ctx context.Context, rec models.IPGeoCache) error
	BackfillAccessLogGeo(ctx context.Context, rec models.IPGeoCache) error
}

// Provider 描述一个外部 GeoIP 查询服务源
type Provider struct {
	Kind    string
	BaseURL string
}

// DefaultProviders 返回与门户 IP 查询一致的多源降级链
func DefaultProviders() []Provider {
	return []Provider{
		{Kind: "ip-api", BaseURL: "http://ip-api.com"},
		{Kind: "ipwhois", BaseURL: "https://ipwho.is"},
		{Kind: "ipsb", BaseURL: "https://api.ip.sb"},
	}
}

// Option 允许在测试中自定义 Enricher 依赖与参数
type Option func(*Enricher)

// WithHTTPClient 注入自定义 HTTP 客户端
func WithHTTPClient(c *http.Client) Option {
	return func(e *Enricher) {
		if c != nil {
			e.httpClient = c
		}
	}
}

// WithProviders 注入自定义 GeoIP 查询源列表
func WithProviders(p []Provider) Option {
	return func(e *Enricher) {
		if len(p) > 0 {
			e.providers = append([]Provider(nil), p...)
		}
	}
}

// WithMinInterval 注入限速间隔
func WithMinInterval(d time.Duration) Option {
	return func(e *Enricher) {
		if d >= 0 {
			e.minInterval = d
		}
	}
}

// Enricher 提供不阻塞请求热路径的公网 IP 归属地缓存与异步回填能力
type Enricher struct {
	store       GeoStore
	httpClient  *http.Client
	providers   []Provider
	minInterval time.Duration
	successTTL  time.Duration
	failTTL     time.Duration

	memMu sync.RWMutex
	mem   map[string]models.IPGeoCache

	inflightMu sync.Mutex
	inflight   map[string]struct{}

	queue     chan string
	startOnce sync.Once
	stopOnce  sync.Once
	stopCh    chan struct{}
	doneCh    chan struct{}
}

// NewEnricher 创建异步公网 IP 归属地补全器
func NewEnricher(st GeoStore, opts ...Option) *Enricher {
	e := &Enricher{
		store: st,
		httpClient: &http.Client{
			Timeout: 3 * time.Second,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				TLSClientConfig: &tls.Config{
					CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384},
				},
			},
		},
		providers:   DefaultProviders(),
		minInterval: defaultGeoMinInterval,
		successTTL:  defaultGeoSuccessTTL,
		failTTL:     defaultGeoFailTTL,
		mem:         make(map[string]models.IPGeoCache),
		inflight:    make(map[string]struct{}),
		queue:       make(chan string, defaultGeoQueueCap),
		stopCh:      make(chan struct{}),
		doneCh:      make(chan struct{}),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	return e
}

// Start 启动后台限速 GeoIP 查询与回填协程
func (e *Enricher) Start(ctx context.Context) {
	if e == nil {
		return
	}
	e.startOnce.Do(func() {
		go e.run(ctx)
	})
}

// Close 停止后台 GeoIP 查询协程
func (e *Enricher) Close() {
	if e == nil {
		return
	}
	e.stopOnce.Do(func() {
		close(e.stopCh)
	})
	// 若未调用过 Start，则不必阻塞等待 doneCh
	e.startOnce.Do(func() {
		close(e.doneCh)
	})
	<-e.doneCh
}

// LookupCached 仅从内存与 SQLite 缓存读取公网 IP 归属地，不发起任何外网请求
func (e *Enricher) LookupCached(ctx context.Context, rawIP string) (models.IPGeoCache, bool) {
	if e == nil {
		return models.IPGeoCache{}, false
	}
	ip, ok := IsPublicUnicastIP(rawIP)
	if !ok {
		return models.IPGeoCache{}, false
	}
	now := time.Now().UTC()

	e.memMu.RLock()
	cached, exists := e.mem[ip]
	e.memMu.RUnlock()
	if exists && now.Before(cached.ExpiresAt) {
		return cached, true
	}

	if e.store != nil {
		rec, err := e.store.GetIPGeoCache(ctx, ip)
		if err == nil && rec != nil && now.Before(rec.ExpiresAt) {
			e.putMem(*rec)
			return *rec, true
		}
	}
	return models.IPGeoCache{}, false
}

// EnrichEntry 使用本地缓存补全日志条目的 IP 归属地；未命中时入队后台异步查询
func (e *Enricher) EnrichEntry(ctx context.Context, entry *models.AccessLog) {
	if e == nil || entry == nil || entry.IsLAN {
		return
	}
	ip, ok := IsPublicUnicastIP(entry.ClientIP)
	if !ok {
		return
	}
	if cached, hit := e.LookupCached(ctx, ip); hit {
		if cached.LookupOK {
			applyGeoToEntry(entry, cached)
		}
		return
	}
	e.Enqueue(ip)
}

// Enqueue 将需要补全归属地的公网 IP 加入异步队列（自动去重并忽略非公网或已缓存 IP）
func (e *Enricher) Enqueue(rawIP string) {
	if e == nil {
		return
	}
	ip, ok := IsPublicUnicastIP(rawIP)
	if !ok {
		return
	}
	now := time.Now().UTC()
	e.memMu.RLock()
	cached, exists := e.mem[ip]
	e.memMu.RUnlock()
	if exists && now.Before(cached.ExpiresAt) {
		return
	}

	e.inflightMu.Lock()
	if _, pending := e.inflight[ip]; pending {
		e.inflightMu.Unlock()
		return
	}
	e.inflight[ip] = struct{}{}
	e.inflightMu.Unlock()

	select {
	case e.queue <- ip:
	default:
		e.inflightMu.Lock()
		delete(e.inflight, ip)
		e.inflightMu.Unlock()
	}
}

func (e *Enricher) run(ctx context.Context) {
	defer close(e.doneCh)
	var lastReqAt time.Time

	for {
		select {
		case <-ctx.Done():
			return
		case <-e.stopCh:
			return
		case ip := <-e.queue:
			func() {
				defer func() {
					e.inflightMu.Lock()
					delete(e.inflight, ip)
					e.inflightMu.Unlock()
				}()

				if _, hit := e.LookupCached(ctx, ip); hit {
					return
				}

				if e.minInterval > 0 && !lastReqAt.IsZero() {
					wait := e.minInterval - time.Since(lastReqAt)
					if wait > 0 {
						timer := time.NewTimer(wait)
						select {
						case <-timer.C:
						case <-ctx.Done():
							timer.Stop()
							return
						case <-e.stopCh:
							timer.Stop()
							return
						}
					}
				}

				lastReqAt = time.Now()
				rec := e.fetchFromProviders(ctx, ip)
				e.putMem(rec)
				if e.store != nil {
					dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					_ = e.store.UpsertIPGeoCache(dbCtx, rec)
					if rec.LookupOK {
						_ = e.store.BackfillAccessLogGeo(dbCtx, rec)
					}
					cancel()
				}
			}()
		}
	}
}

func (e *Enricher) putMem(rec models.IPGeoCache) {
	e.memMu.Lock()
	defer e.memMu.Unlock()
	if len(e.mem) >= defaultMemCacheMax {
		now := time.Now().UTC()
		for k, v := range e.mem {
			if now.After(v.ExpiresAt) {
				delete(e.mem, k)
			}
		}
		if len(e.mem) >= defaultMemCacheMax {
			clear(e.mem)
		}
	}
	e.mem[rec.IP] = rec
}

func (e *Enricher) fetchFromProviders(ctx context.Context, ip string) models.IPGeoCache {
	now := time.Now().UTC()
	for _, provider := range e.providers {
		if rec, ok := queryProvider(ctx, e.httpClient, provider, ip); ok {
			rec.IP = ip
			rec.UpdatedAt = now
			rec.ExpiresAt = now.Add(e.successTTL)
			return rec
		}
	}
	return models.IPGeoCache{
		IP:        ip,
		LookupOK:  false,
		UpdatedAt: now,
		ExpiresAt: now.Add(e.failTTL),
	}
}

func applyGeoToEntry(entry *models.AccessLog, rec models.IPGeoCache) {
	if entry.IPCountry == "" {
		entry.IPCountry = rec.Country
	}
	if entry.IPCountryCode == "" {
		entry.IPCountryCode = rec.CountryCode
	}
	if entry.IPRegion == "" {
		entry.IPRegion = rec.Region
	}
	if entry.IPCity == "" {
		entry.IPCity = rec.City
	}
	if entry.IPISP == "" {
		entry.IPISP = rec.ISP
	}
	if entry.IPASN == "" {
		entry.IPASN = rec.ASN
	}
}

func queryProvider(ctx context.Context, client *http.Client, provider Provider, targetIP string) (models.IPGeoCache, bool) {
	base := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if base == "" {
		return models.IPGeoCache{}, false
	}
	escapedIP := url.PathEscape(targetIP)
	var reqURL string
	switch provider.Kind {
	case "ip-api":
		reqURL = fmt.Sprintf("%s/json/%s?fields=status,country,countryCode,regionName,city,isp,org,as,timezone,query&lang=zh-CN", base, escapedIP)
	case "ipwhois":
		reqURL = fmt.Sprintf("%s/%s?lang=zh-CN", base, escapedIP)
	case "ipsb":
		reqURL = fmt.Sprintf("%s/geoip/%s", base, escapedIP)
	default:
		return models.IPGeoCache{}, false
	}

	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL, nil)
	if err != nil {
		return models.IPGeoCache{}, false
	}
	req.Header.Set("User-Agent", "HomeLabPortal/1.0")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return models.IPGeoCache{}, false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return models.IPGeoCache{}, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if err != nil || len(body) == 0 {
		return models.IPGeoCache{}, false
	}

	switch provider.Kind {
	case "ip-api":
		var payload struct {
			Status      string `json:"status"`
			Country     string `json:"country"`
			CountryCode string `json:"countryCode"`
			RegionName  string `json:"regionName"`
			City        string `json:"city"`
			ISP         string `json:"isp"`
			Org         string `json:"org"`
			AS          string `json:"as"`
			Timezone    string `json:"timezone"`
		}
		if err := json.Unmarshal(body, &payload); err != nil || strings.ToLower(payload.Status) != "success" {
			return models.IPGeoCache{}, false
		}
		return models.IPGeoCache{
			Country:     strings.TrimSpace(payload.Country),
			CountryCode: NormalizeCountryCode(payload.CountryCode),
			Region:      strings.TrimSpace(payload.RegionName),
			City:        strings.TrimSpace(payload.City),
			ISP:         strings.TrimSpace(payload.ISP),
			Org:         strings.TrimSpace(payload.Org),
			ASN:         strings.TrimSpace(payload.AS),
			Timezone:    strings.TrimSpace(payload.Timezone),
			Source:      "ip-api.com",
			LookupOK:    true,
		}, true

	case "ipwhois":
		var payload struct {
			Success     bool   `json:"success"`
			Country     string `json:"country"`
			CountryCode string `json:"country_code"`
			Region      string `json:"region"`
			City        string `json:"city"`
			Connection  struct {
				ASN int    `json:"asn"`
				Org string `json:"org"`
				ISP string `json:"isp"`
			} `json:"connection"`
			Timezone struct {
				ID string `json:"id"`
			} `json:"timezone"`
		}
		if err := json.Unmarshal(body, &payload); err != nil || !payload.Success {
			return models.IPGeoCache{}, false
		}
		asnStr := ""
		if payload.Connection.ASN > 0 {
			asnStr = "AS" + strconv.Itoa(payload.Connection.ASN)
		}
		return models.IPGeoCache{
			Country:     strings.TrimSpace(payload.Country),
			CountryCode: NormalizeCountryCode(payload.CountryCode),
			Region:      strings.TrimSpace(payload.Region),
			City:        strings.TrimSpace(payload.City),
			ISP:         strings.TrimSpace(payload.Connection.ISP),
			Org:         strings.TrimSpace(payload.Connection.Org),
			ASN:         asnStr,
			Timezone:    strings.TrimSpace(payload.Timezone.ID),
			Source:      "ipwho.is",
			LookupOK:    true,
		}, true

	case "ipsb":
		var payload struct {
			IP           string `json:"ip"`
			Country      string `json:"country"`
			CountryCode  string `json:"country_code"`
			Region       string `json:"region"`
			City         string `json:"city"`
			ISP          string `json:"isp"`
			Organization string `json:"organization"`
			ASN          int    `json:"asn"`
			Timezone     string `json:"timezone"`
		}
		if err := json.Unmarshal(body, &payload); err != nil || strings.TrimSpace(payload.IP) == "" {
			return models.IPGeoCache{}, false
		}
		asnStr := ""
		if payload.ASN > 0 {
			asnStr = "AS" + strconv.Itoa(payload.ASN)
		}
		return models.IPGeoCache{
			Country:     strings.TrimSpace(payload.Country),
			CountryCode: NormalizeCountryCode(payload.CountryCode),
			Region:      strings.TrimSpace(payload.Region),
			City:        strings.TrimSpace(payload.City),
			ISP:         strings.TrimSpace(payload.ISP),
			Org:         strings.TrimSpace(payload.Organization),
			ASN:         asnStr,
			Timezone:    strings.TrimSpace(payload.Timezone),
			Source:      "api.ip.sb",
			LookupOK:    true,
		}, true
	}
	return models.IPGeoCache{}, false
}
