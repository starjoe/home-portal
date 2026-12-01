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
			if l.ClientIP != "198.51.100.22" || l.IsLAN || l.ServiceName != "Jellyfin" || l.Host != "media.example.com:8443" {
				t.Fatalf("unexpected parsed CF entry: %+v", l)
			}
		}
	}
	if !foundCF {
		t.Fatalf("expected parsed CF JSON line in DB")
	}
}
