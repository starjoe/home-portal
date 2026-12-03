package nginx

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"homelab-portal/internal/config"
	"homelab-portal/internal/models"
	"homelab-portal/internal/store"
)

func TestAccessLogIngestorIncrementalAndFormats(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "homelab-access.log")

	cfg := config.Load()
	cfg.NginxAccessLogPath = logFile
	cfg.TrustedProxies = []string{"127.0.0.1"}

	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	if err := st.CreateService(ctx, &models.Service{
		Name:   "Jellyfin",
		Domain: "media.example.com",
		LANURL: "http://192.168.1.20:8096",
	}); err != nil {
		t.Fatal(err)
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	lines := "" +
		`{"time":"` + nowStr + `","remote_addr":"173.245.48.10","xff":"198.51.100.22, 173.245.48.10","cf_ip":"198.51.100.22","host":"media.example.com:8443","server_port":8443,"method":"GET","uri":"/web/index.html?foo=1","protocol":"HTTP/2.0","status":200,"bytes_sent":1234,"request_time":0.042,"upstream_time":"0.040","upstream_addr":"192.168.1.20:8096","referer":"","user_agent":"Mozilla/5.0"}` + "\n" +
		`192.168.1.88 - - [01/Dec/2026:12:00:00 +0000] "GET /health HTTP/1.1" 200 15 "-" "curl/8.0"` + "\n"

	if err := os.WriteFile(logFile, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	ing := NewAccessLogIngestor(st, cfg)
	if !ing.LogFileExists() {
		t.Fatalf("expected LogFileExists() = true")
	}

	n, err := ing.IngestOnce(ctx)
	if err != nil || n != 2 {
		t.Fatalf("expected 2 ingested lines, got n=%d err=%v", n, err)
	}

	// 再次调用应幂等（无新行）
	n2, err := ing.IngestOnce(ctx)
	if err != nil || n2 != 0 {
		t.Fatalf("expected 0 new lines on second pass, got n=%d err=%v", n2, err)
	}

	// 写入一行新的未换行内容，应等待换行；补全换行后再入库
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"` + nowStr + `","remote_addr":"192.168.1.99","host":"media.example.com","method":"POST","uri":"/Sessions","status":401,"bytes_sent":64,"request_time":0.010}`)
	_ = f.Close()

	n3, err := ing.IngestOnce(ctx)
	if err != nil || n3 != 0 {
		t.Fatalf("expected 0 lines for incomplete trailing line, got n=%d err=%v", n3, err)
	}

	f2, _ := os.OpenFile(logFile, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f2.WriteString("\n")
	_ = f2.Close()

	n4, err := ing.IngestOnce(ctx)
	if err != nil || n4 != 1 {
		t.Fatalf("expected 1 line after newline completed, got n=%d err=%v", n4, err)
	}

	logs, total, err := st.QueryAccessLogs(ctx, store.AccessLogQueryFilter{Page: 1, PageSize: 10})
	if err != nil || total != 3 {
		t.Fatalf("expected total=3 logs, got total=%d err=%v", total, err)
	}

	var foundCF bool
	for _, l := range logs {
		if l.Path == "/web/index.html" {
			foundCF = true
			if l.ClientIP != "198.51.100.22" || l.IsLAN || l.ServiceName != "Jellyfin" || l.Host != "media.example.com:8443" || l.QueryString != "foo=1" {
				t.Fatalf("unexpected parsed CF entry: %+v", l)
			}
		}
	}
	if !foundCF {
		t.Fatalf("expected parsed CF JSON line in DB")
	}
}

func TestAccessLogIngestorExtendedSecurityAndRefFields(t *testing.T) {
	dir := t.TempDir()
	logFile := filepath.Join(dir, "homelab-access.log")

	cfg := config.Load()
	cfg.NginxAccessLogPath = logFile
	cfg.TrustedProxies = []string{"127.0.0.1"}

	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	nowStr := time.Now().UTC().Format(time.RFC3339)
	lines := `{"time":"` + nowStr + `","remote_addr":"173.245.48.10","xff":"203.0.113.45, 173.245.48.10","cf_ip":"203.0.113.45","cf_country":"SG","host":"app.example.com","scheme":"https","server_port":8443,"method":"GET","uri":"/api/search?q=1%20union%20select%201&token=abc123","args":"q=1%20union%20select%201&token=abc123","protocol":"HTTP/2.0","tls_version":"TLSv1.3","status":403,"request_length":512,"bytes_sent":1024,"request_time":0.035,"upstream_status":"502, 403","upstream_time":"0.010, 0.020","upstream_addr":"192.168.1.30:8080","referer":"https://Portal.Example.com:443/home","origin":"https://portal.example.com","content_type":"application/json","request_id":"rid-999","auth_type":"bearer","has_cookie":"1","user_agent":"sqlmap/1.8"}` + "\n" +
		`{"time":"` + nowStr + `","remote_addr":"198.51.100.77","xff":"127.0.0.1","host":"app.example.com","scheme":"http","server_port":80,"method":"GET","uri":"/.env","protocol":"HTTP/1.0","status":404,"request_length":128,"bytes_sent":64,"request_time":0.005,"referer":"","user_agent":""}` + "\n"

	if err := os.WriteFile(logFile, []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	ing := NewAccessLogIngestor(st, cfg)
	n, err := ing.IngestOnce(ctx)
	if err != nil || n != 2 {
		t.Fatalf("expected 2 ingested lines, got n=%d err=%v", n, err)
	}

	logs, total, err := st.QueryAccessLogs(ctx, store.AccessLogQueryFilter{Page: 1, PageSize: 10})
	if err != nil || total != 2 {
		t.Fatalf("expected total=2, got total=%d err=%v", total, err)
	}

	byPath := make(map[string]models.AccessLog)
	for _, l := range logs {
		byPath[l.Path] = l
	}

	l1 := byPath["/api/search"]
	if l1.IPCountryCode != "SG" || l1.Scheme != "https" || l1.TLSVersion != "TLSv1.3" || l1.ServerPort != 8443 ||
		l1.UpstreamLatencyMs != 30 || l1.RefererHost != "portal.example.com" || l1.AuthType != "bearer" ||
		l1.RequestID != "rid-999" || l1.RiskLevel != models.RiskLevelHigh {
		t.Fatalf("unexpected extended entry l1: %+v", l1)
	}
	if l1.QueryString != "q=1%20union%20select%201&token=[REDACTED]" {
		t.Fatalf("expected token redacted in query string, got %q", l1.QueryString)
	}

	l2 := byPath["/.env"]
	if l2.RiskLevel != models.RiskLevelHigh || l2.RemoteAddr != "198.51.100.77" || l2.IPVersion != "IPv4" || l2.NetworkScope != "wan" {
		t.Fatalf("unexpected extended entry l2: %+v", l2)
	}
	for _, expectedFlag := range []string{"vuln_scan", "xff_spoof", "empty_ua", "http10"} {
		if !stringsContains(l2.SecurityFlags, expectedFlag) {
			t.Fatalf("expected flag %s in %q", expectedFlag, l2.SecurityFlags)
		}
	}
}

func stringsContains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
