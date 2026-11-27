package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"homelab-portal/internal/acme"
	"homelab-portal/internal/backup"
	"homelab-portal/internal/config"
	appcrypto "homelab-portal/internal/crypto"
	"homelab-portal/internal/models"
	"homelab-portal/internal/nginx"
	"homelab-portal/internal/orchestrator"
	"homelab-portal/internal/router"
	"homelab-portal/internal/scheduler"
	"homelab-portal/internal/store"
)

func setupBackupTestServer(t *testing.T) (http.Handler, *store.Store, []*http.Cookie) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Load()
	cfg.DataDir = dir
	cfg.CertsDir = filepath.Join(dir, "certs")
	cfg.ACMEDir = filepath.Join(dir, "acme")
	cfg.BackupsDir = filepath.Join(dir, "backups")
	cfg.NginxConfDir = filepath.Join(dir, "conf.d")
	cfg.NginxStreamDir = filepath.Join(dir, "stream.d")
	cfg.TrustedProxies = []string{"127.0.0.1"}
	_ = cfg.EnsureDirs()

	st, err := store.Open(":memory:", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	cipher, _ := appcrypto.NewCipher(make([]byte, 32))
	nginxMgr := nginx.NewManager(cfg.NginxConfDir, cfg.NginxStreamDir, &noopNginxExec{}, true)
	acmeMgr := acme.NewManager(st, cipher, cfg.CertsDir, cfg.ACMEDir)
	rf := &router.DefaultFactory{Cipher: cipher}
	orch := orchestrator.New(st, nginxMgr, acmeMgr, rf)
	sched := scheduler.New(st, acmeMgr, nginxMgr, orch)
	h := NewRouter(cfg, st, cipher, nginxMgr, acmeMgr, rf, orch, sched)

	setupBody, _ := json.Marshal(map[string]any{
		"username":    "admin",
		"password":    "Secret#2026",
		"site_title":  "BackupLab",
		"ddns_domain": "lab.example.com",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/auth/setup", bytes.NewReader(setupBody))
	req.RemoteAddr = "192.168.1.50:12345"
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("setup failed: %d %s", w.Code, w.Body.String())
	}
	return h, st, w.Result().Cookies()
}

func doLANReq(h http.Handler, cookies []*http.Cookie, method, target string, body []byte, contentType string) *httptest.ResponseRecorder {
	var r *bytes.Reader
	if body != nil {
		r = bytes.NewReader(body)
	} else {
		r = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, target, r)
	req.RemoteAddr = "192.168.1.50:12345"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestBackupAPIFlowAndSecurity(t *testing.T) {
	h, st, cookies := setupBackupTestServer(t)
	ctx := context.Background()

	if err := st.CreateService(ctx, &models.Service{
		Name: "Immich", Visibility: models.VisibilityMember, LANURL: "http://192.168.1.15:2283",
	}); err != nil {
		t.Fatal(err)
	}

	// 1. 公网 IP 访问备份接口必须被 LAN Guard 拦截
	reqPub := httptest.NewRequest(http.MethodGet, "/api/admin/backups", nil)
	reqPub.RemoteAddr = "203.0.113.5:1234"
	wPub := httptest.NewRecorder()
	h.ServeHTTP(wPub, reqPub)
	if wPub.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for public IP on /api/admin/backups, got %d", wPub.Code)
	}

	// 2. 导出加密备份下载
	exportPayload, _ := json.Marshal(backup.ExportOptions{
		IncludeSettings: true,
		IncludeServices: true,
		IncludeUsers:    true,
		IncludeSecrets:  true,
		EncryptMode:     backup.EncryptModePassphrase,
		Passphrase:      "Pass#2026",
		Note:            "API导出测试",
	})
	wExp := doLANReq(h, cookies, http.MethodPost, "/api/admin/backup/export", exportPayload, "application/json")
	if wExp.Code != http.StatusOK {
		t.Fatalf("export failed: %d %s", wExp.Code, wExp.Body.String())
	}
	if !strings.Contains(wExp.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatalf("expected Content-Disposition attachment header")
	}
	exportedBytes := wExp.Body.Bytes()

	// 3. 删除服务后，通过 multipart inspect + import 恢复
	svcs, _ := st.ListServices(ctx)
	if len(svcs) != 1 {
		t.Fatalf("expected 1 service before delete")
	}
	_ = st.DeleteService(ctx, svcs[0].ID)

	// inspect 未带密码应返回 unlocked=false
	var inspectBuf bytes.Buffer
	mw := multipart.NewWriter(&inspectBuf)
	part, _ := mw.CreateFormFile("file", "backup.json")
	_, _ = part.Write(exportedBytes)
	_ = mw.Close()
	wInsp := doLANReq(h, cookies, http.MethodPost, "/api/admin/backup/inspect", inspectBuf.Bytes(), mw.FormDataContentType())
	if wInsp.Code != http.StatusOK {
		t.Fatalf("inspect failed: %d %s", wInsp.Code, wInsp.Body.String())
	}
	var inspRes backup.InspectResult
	_ = json.Unmarshal(wInsp.Body.Bytes(), &inspRes)
	if inspRes.Unlocked || inspRes.Summary.Counts.Services != 1 {
		t.Fatalf("unexpected inspect response: %+v", inspRes)
	}

	// import 恢复（带密码 + 自动保护快照）
	optsBytes, _ := json.Marshal(backup.RestoreOptions{
		Passphrase:      "Pass#2026",
		Mode:            backup.RestoreModeMerge,
		RestoreSettings: true,
		RestoreServices: true,
		CreatePreBackup: true,
		RebuildNginx:    true,
	})
	var importBuf bytes.Buffer
	imw := multipart.NewWriter(&importBuf)
	fpart, _ := imw.CreateFormFile("file", "backup.json")
	_, _ = fpart.Write(exportedBytes)
	_ = imw.WriteField("options", string(optsBytes))
	_ = imw.Close()

	wImp := doLANReq(h, cookies, http.MethodPost, "/api/admin/backup/import", importBuf.Bytes(), imw.FormDataContentType())
	if wImp.Code != http.StatusOK {
		t.Fatalf("import failed: %d %s", wImp.Code, wImp.Body.String())
	}
	var res backup.RestoreResult
	_ = json.Unmarshal(wImp.Body.Bytes(), &res)
	if res.Counts.Services.Created != 1 || res.PreBackupFilename == "" {
		t.Fatalf("unexpected import result: %+v", res)
	}

	// 4. 服务器本地快照创建、列表、下载、恢复、删除
	snapReq, _ := json.Marshal(backup.ExportOptions{
		IncludeSettings: true,
		IncludeServices: true,
		EncryptMode:     backup.EncryptModeMasterKey,
		Note:            "本地快照",
	})
	wSnap := doLANReq(h, cookies, http.MethodPost, "/api/admin/backups", snapReq, "application/json")
	if wSnap.Code != http.StatusOK {
		t.Fatalf("create local snapshot failed: %d %s", wSnap.Code, wSnap.Body.String())
	}
	var snapCreated struct {
		Backup backup.LocalSnapshotInfo `json:"backup"`
	}
	_ = json.Unmarshal(wSnap.Body.Bytes(), &snapCreated)

	wList := doLANReq(h, cookies, http.MethodGet, "/api/admin/backups", nil, "")
	if wList.Code != http.StatusOK || !strings.Contains(wList.Body.String(), snapCreated.Backup.Filename) {
		t.Fatalf("list local snapshots failed: %d %s", wList.Code, wList.Body.String())
	}

	wDown := doLANReq(h, cookies, http.MethodGet, "/api/admin/backups/"+snapCreated.Backup.Filename+"/download", nil, "")
	if wDown.Code != http.StatusOK || !strings.Contains(wDown.Body.String(), backup.FormatID) || !strings.Contains(wDown.Body.String(), backup.EncryptModeMasterKey) {
		t.Fatalf("download local snapshot failed: %d body=%s", wDown.Code, wDown.Body.String())
	}

	restoreSnapBody, _ := json.Marshal(backup.RestoreOptions{
		Mode:              backup.RestoreModeMerge,
		RestoreServices:   true,
		OverwriteExisting: true,
		RebuildNginx:      true,
	})
	wRest := doLANReq(h, cookies, http.MethodPost, "/api/admin/backups/"+snapCreated.Backup.Filename+"/restore", restoreSnapBody, "application/json")
	if wRest.Code != http.StatusOK {
		t.Fatalf("restore local snapshot failed: %d %s", wRest.Code, wRest.Body.String())
	}

	wDel := doLANReq(h, cookies, http.MethodDelete, "/api/admin/backups/"+snapCreated.Backup.Filename, nil, "")
	if wDel.Code != http.StatusOK {
		t.Fatalf("delete local snapshot failed: %d %s", wDel.Code, wDel.Body.String())
	}

	// 5. 验证审计日志已记录且绝不包含密码明文
	logs, _, err := st.QueryAuditLogs(ctx, store.AuditQueryFilter{Page: 1, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	foundExport := false
	for _, l := range logs {
		if l.Action == "backup.export" {
			foundExport = true
		}
		if strings.Contains(l.DetailJSON, "Pass#2026") {
			t.Fatalf("audit log must never contain backup passphrase: %s", l.DetailJSON)
		}
	}
	if !foundExport {
		t.Fatalf("expected backup.export audit log")
	}
}
