package ipinfo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"homelab-portal/internal/models"
)

func TestClassifyAndSanitizeHelpers(t *testing.T) {
	if v, scope := ClassifyIP("192.168.1.10", true); v != "IPv4" || scope != "lan" {
		t.Fatalf("expected IPv4/lan, got %s/%s", v, scope)
	}
	if v, scope := ClassifyIP("100.64.0.5", false); v != "IPv4" || scope != "cgnat" {
		t.Fatalf("expected IPv4/cgnat, got %s/%s", v, scope)
	}
	if v, scope := ClassifyIP("2001:4860:4860::8888", false); v != "IPv6" || scope != "wan" {
		t.Fatalf("expected IPv6/wan, got %s/%s", v, scope)
	}
	if _, ok := IsPublicUnicastIP("10.0.0.1"); ok {
		t.Fatalf("private IP must not be public unicast")
	}
	if ip, ok := IsPublicUnicastIP("::ffff:203.0.113.5"); !ok || ip != "203.0.113.5" {
		t.Fatalf("expected unmapped IPv4 203.0.113.5, got %s %v", ip, ok)
	}

	if got := NormalizeCountryCode("cn"); got != "CN" {
		t.Fatalf("expected CN, got %s", got)
	}
	if got := NormalizeCountryCode("XX"); got != "" {
		t.Fatalf("expected empty for XX, got %s", got)
	}

	if got := ExtractRefererHost("https://Search.Google.com:443/search?q=1"); got != "search.google.com" {
		t.Fatalf("expected search.google.com, got %s", got)
	}
	if got := ExtractRefererHost("http://app.local:8080/home"); got != "app.local:8080" {
		t.Fatalf("expected app.local:8080, got %s", got)
	}

	qs := SanitizeQueryString("?id=1%20union%20select%201&token=secret123&password=abc&page=2", 512)
	if qs != "id=1%20union%20select%201&token=[REDACTED]&password=[REDACTED]&page=2" {
		t.Fatalf("unexpected sanitized query string: %s", qs)
	}

	if got := NormalizeAuthType("Bearer eyJabc", true); got != "bearer" {
		t.Fatalf("expected bearer, got %s", got)
	}
	if got := NormalizeAuthType("", true); got != "cookie" {
		t.Fatalf("expected cookie, got %s", got)
	}
	if got := NormalizeAuthType("", false); got != "none" {
		t.Fatalf("expected none, got %s", got)
	}
}

func TestAnalyzeSecurityRules(t *testing.T) {
	risk, flags := AnalyzeSecurity(SecurityInput{
		Method:      "GET",
		Path:        "/search",
		QueryString: "q=1%20UNION%20SELECT%20password%20FROM%20users",
		StatusCode:  200,
		UserAgent:   "Mozilla/5.0",
	})
	if risk != models.RiskLevelHigh || flags != "sqli" {
		t.Fatalf("expected high/sqli, got %s/%s", risk, flags)
	}

	risk, flags = AnalyzeSecurity(SecurityInput{
		Method:      "GET",
		Path:        "/.env",
		StatusCode:  404,
		UserAgent:   "sqlmap/1.7",
		ClientIP:    "203.0.113.10",
		RemoteAddr:  "203.0.113.10",
		XFF:         "127.0.0.1",
		Protocol:    "HTTP/1.0",
		Source:      models.AccessLogSourceNginx,
		IsLAN:       false,
		TrustedProxy: false,
	})
	if risk != models.RiskLevelHigh {
		t.Fatalf("expected high risk, got %s (%s)", risk, flags)
	}
	for _, expect := range []string{"vuln_scan", "scanner_ua", "xff_spoof", "http10"} {
		if !containsWord(flags, expect) {
			t.Fatalf("expected flag %s in %q", expect, flags)
		}
	}

	risk, flags = AnalyzeSecurity(SecurityInput{
		Method:     "GET",
		Path:       "/admin/dashboard",
		StatusCode: 403,
		ClientIP:   "203.0.113.20",
		UserAgent:  "curl/8.0",
	})
	if risk != models.RiskLevelMedium || flags != "admin_probe" {
		t.Fatalf("expected medium/admin_probe, got %s/%s", risk, flags)
	}

	risk, flags = AnalyzeSecurity(SecurityInput{
		Method:     "TRACE",
		Path:       "/",
		StatusCode: 200,
		ClientIP:   "203.0.113.20",
	})
	if risk != models.RiskLevelLow || !containsWord(flags, "empty_ua") || !containsWord(flags, "unusual_method") {
		t.Fatalf("expected low/empty_ua+unusual_method, got %s/%s", risk, flags)
	}
}

func containsWord(csv, target string) bool {
	for _, p := range splitVulnPatterns(csv) {
		if p == target {
			return true
		}
	}
	return false
}

type mockGeoStore struct {
	mu       sync.Mutex
	cache    map[string]models.IPGeoCache
	backfill []models.IPGeoCache
}

func (m *mockGeoStore) GetIPGeoCache(_ context.Context, ip string) (*models.IPGeoCache, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rec, ok := m.cache[ip]; ok {
		cp := rec
		return &cp, nil
	}
	return nil, nil
}

func (m *mockGeoStore) UpsertIPGeoCache(_ context.Context, rec models.IPGeoCache) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cache[rec.IP] = rec
	return nil
}

func (m *mockGeoStore) BackfillAccessLogGeo(_ context.Context, rec models.IPGeoCache) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.backfill = append(m.backfill, rec)
	return nil
}

func TestEnricherAsyncLookupAndCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"status":"success",
			"country":"中国",
			"countryCode":"CN",
			"regionName":"广东省",
			"city":"深圳市",
			"isp":"China Telecom",
			"org":"Chinanet",
			"as":"AS4134 Chinanet",
			"timezone":"Asia/Shanghai",
			"query":"203.0.113.88"
		}`))
	}))
	defer srv.Close()

	st := &mockGeoStore{cache: make(map[string]models.IPGeoCache)}
	enricher := NewEnricher(
		st,
		WithHTTPClient(srv.Client()),
		WithProviders([]Provider{{Kind: "ip-api", BaseURL: srv.URL}}),
		WithMinInterval(0),
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	enricher.Start(ctx)
	defer enricher.Close()

	entry := &models.AccessLog{ClientIP: "203.0.113.88", IsLAN: false}
	enricher.EnrichEntry(ctx, entry)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cached, hit := enricher.LookupCached(ctx, "203.0.113.88"); hit && cached.LookupOK {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	cached, hit := enricher.LookupCached(ctx, "203.0.113.88")
	if !hit || !cached.LookupOK || cached.CountryCode != "CN" || cached.City != "深圳市" {
		t.Fatalf("expected cached geo CN/深圳市, got hit=%v rec=%+v", hit, cached)
	}

	entry2 := &models.AccessLog{ClientIP: "203.0.113.88", IsLAN: false}
	enricher.EnrichEntry(ctx, entry2)
	if entry2.IPCountry != "中国" || entry2.IPCountryCode != "CN" || entry2.IPISP != "China Telecom" || entry2.IPASN != "AS4134 Chinanet" {
		t.Fatalf("expected entry2 enriched synchronously from cache, got %+v", entry2)
	}

	st.mu.Lock()
	backfillCount := len(st.backfill)
	st.mu.Unlock()
	if backfillCount != 1 {
		t.Fatalf("expected 1 backfill call, got %d", backfillCount)
	}
}
