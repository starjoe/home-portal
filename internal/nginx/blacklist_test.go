package nginx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type spyExecutor struct {
	testCalls   int
	reloadCalls int
	failTest    bool
}

func (s *spyExecutor) Test(ctx context.Context) (string, error) {
	s.testCalls++
	if s.failTest {
		return "syntax error", errors.New("exit 1")
	}
	return "ok", nil
}

func (s *spyExecutor) Reload(ctx context.Context) (string, error) {
	s.reloadCalls++
	return "ok", nil
}

func TestRenderBlacklistAndInjectionPrevention(t *testing.T) {
	if _, err := RenderBlacklistConfig("l7", []string{"1.2.3.4; allow all"}); err == nil {
		t.Fatalf("expected invalid IP with semicolon to be rejected")
	}
	if _, err := RenderBlacklistConfig("l7", []string{"not-an-ip"}); err == nil {
		t.Fatalf("expected malformed IP to be rejected")
	}

	conf, err := RenderBlacklistConfig("l7", []string{"203.0.113.5", "203.0.113.5", "198.51.100.10/24"})
	if err != nil {
		t.Fatalf("RenderBlacklistConfig failed: %v", err)
	}
	if !strings.Contains(conf, "deny 198.51.100.0/24;\n") || !strings.Contains(conf, "deny 203.0.113.5;\n") {
		t.Fatalf("unexpected rendered blacklist:\n%s", conf)
	}
	if strings.Count(conf, "203.0.113.5") != 1 {
		t.Fatalf("expected deduplicated IP, got:\n%s", conf)
	}
}

func TestSyncBlacklistIdempotentRollbackAndProtection(t *testing.T) {
	dir := t.TempDir()
	confDir := filepath.Join(dir, "conf.d")
	streamDir := filepath.Join(dir, "stream.d")
	exec := &spyExecutor{}
	mgr := NewManager(confDir, streamDir, exec, false)
	ctx := context.Background()

	// 1. 首次同步应写入 L7/L4 两份文件并触发 1 次 test + reload
	if err := mgr.SyncBlacklist(ctx, []string{"203.0.113.9"}); err != nil {
		t.Fatalf("SyncBlacklist failed: %v", err)
	}
	if exec.testCalls != 1 || exec.reloadCalls != 1 {
		t.Fatalf("expected 1 test and 1 reload, got test=%d reload=%d", exec.testCalls, exec.reloadCalls)
	}

	// 2. 相同列表再次同步应幂等跳过
	if err := mgr.SyncBlacklist(ctx, []string{"203.0.113.9"}); err != nil {
		t.Fatalf("second SyncBlacklist failed: %v", err)
	}
	if exec.testCalls != 1 || exec.reloadCalls != 1 {
		t.Fatalf("expected idempotent skip, got test=%d reload=%d", exec.testCalls, exec.reloadCalls)
	}

	// 3. 预检失败时必须自动回滚旧文件
	exec.failTest = true
	if err := mgr.SyncBlacklist(ctx, []string{"203.0.113.9", "198.51.100.8"}); err == nil {
		t.Fatalf("expected error when nginx -t fails")
	}
	l7Data, err := os.ReadFile(filepath.Join(confDir, BlacklistFileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(l7Data), "198.51.100.8") {
		t.Fatalf("expected failed sync to roll back old blacklist, got:\n%s", string(l7Data))
	}
	exec.failTest = false

	// 4. RawConfig 接口禁止手工编辑或删除托管黑名单文件
	if _, err := mgr.SaveRawConfig(ctx, "l7", BlacklistFileName, "deny 1.2.3.4;", false); err == nil {
		t.Fatalf("expected SaveRawConfig to reject editing %s", BlacklistFileName)
	}
	if err := mgr.DeleteRawConfig(ctx, "l7", BlacklistFileName); err == nil {
		t.Fatalf("expected DeleteRawConfig to reject deleting %s", BlacklistFileName)
	}

	// 5. ListConfigs 应将 00_homelab_blacklist.conf 标记为 managed=true
	cfgs, err := mgr.ListConfigs()
	if err != nil {
		t.Fatal(err)
	}
	foundManaged := 0
	for _, cfg := range cfgs {
		if cfg.Name == BlacklistFileName && cfg.Managed {
			foundManaged++
		}
	}
	if foundManaged != 2 {
		t.Fatalf("expected 2 managed blacklist files (l7 & l4), got %d", foundManaged)
	}

	// 6. RemoveBlacklist 可安全移除
	if err := mgr.RemoveBlacklist(ctx); err != nil {
		t.Fatalf("RemoveBlacklist failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(confDir, BlacklistFileName)); !os.IsNotExist(err) {
		t.Fatalf("expected l7 blacklist file removed, err=%v", err)
	}
}
