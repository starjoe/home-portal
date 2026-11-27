package nginx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"homelab-portal/internal/models"
)

// Executor 抽象 Nginx 控制命令执行器（便于真实运行、sudo、dry-run 及单元测试 mock）
type Executor interface {
	Test(ctx context.Context) (string, error)
	Reload(ctx context.Context) (string, error)
}

// OSExecutor 调用宿主机或容器内的 nginx 二进制执行 -t 与 -s reload
type OSExecutor struct {
	Bin     string
	UseSudo bool
	DryRun  bool
}

func (e *OSExecutor) Test(ctx context.Context) (string, error) {
	if e.DryRun {
		return "nginx: [dry-run] syntax is ok", nil
	}
	return e.run(ctx, "-t")
}

func (e *OSExecutor) Reload(ctx context.Context) (string, error) {
	if e.DryRun {
		return "nginx: [dry-run] signal process started", nil
	}
	return e.run(ctx, "-s", "reload")
}

func (e *OSExecutor) run(ctx context.Context, args ...string) (string, error) {
	bin := e.Bin
	if bin == "" {
		bin = "nginx"
	}
	var cmd *exec.Cmd
	if e.UseSudo {
		fullArgs := append([]string{"-n", bin}, args...)
		cmd = exec.CommandContext(ctx, "sudo", fullArgs...)
	} else {
		cmd = exec.CommandContext(ctx, bin, args...)
	}
	out, err := cmd.CombinedOutput()
	output := strings.TrimSpace(string(out))
	if err != nil {
		if output != "" {
			return output, fmt.Errorf("nginx %s 失败: %s", strings.Join(args, " "), output)
		}
		return output, fmt.Errorf("nginx %s 失败: %w", strings.Join(args, " "), err)
	}
	return output, nil
}

// ConfigFileInfo 描述一个由本系统托管的 Nginx 配置文件
type ConfigFileInfo struct {
	Layer   string `json:"layer"` // l7 或 l4
	Name    string `json:"name"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Manager 负责配置文件隔离写入、预检、原子替换、自动回滚与热重载
type Manager struct {
	mu        sync.Mutex
	confDir   string
	streamDir string
	exec      Executor
	dryRun    bool
}

// NewManager 创建托管 Nginx 管理器
func NewManager(confDir, streamDir string, executor Executor, dryRun bool) *Manager {
	return &Manager{
		confDir:   confDir,
		streamDir: streamDir,
		exec:      executor,
		dryRun:    dryRun,
	}
}

func (m *Manager) DryRun() bool {
	return m.dryRun
}

func (m *Manager) configPathFor(serviceID int64, protocol string) string {
	fileName := fmt.Sprintf("app_%d.conf", serviceID)
	if protocol == models.ProtocolL4 {
		return filepath.Join(m.streamDir, fileName)
	}
	return filepath.Join(m.confDir, fileName)
}

// ApplyService 生成服务 Nginx 配置并执行原子替换、nginx -t 预检与平滑重载；任一步失败立即恢复旧配置。
// 同时支持纯 L4 多端口以及 L7 + 附加 L4 端口混合写盘。
// 返回的 rollback 函数供上层编排引擎在后续步骤（如路由器放行）失败时逆序回滚 Nginx 变更。
func (m *Manager) ApplyService(ctx context.Context, svc *models.Service, cert *models.Certificate) (rollback func() error, err error) {
	l7Conf, l4Conf, err := RenderServiceConfigs(svc, cert)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	l7Path := m.configPathFor(svc.ID, models.ProtocolL7)
	l4Path := m.configPathFor(svc.ID, models.ProtocolL4)

	b7, ex7, err := readBackup(l7Path)
	if err != nil {
		return nil, err
	}
	b4, ex4, err := readBackup(l4Path)
	if err != nil {
		return nil, err
	}
	if l7Conf == "" && l4Conf == "" && !ex7 && !ex4 {
		return func() error { return nil }, nil
	}

	restoreLocked := func() error {
		var errs []error
		if err := restoreFile(l7Path, b7, ex7); err != nil {
			errs = append(errs, err)
		}
		if err := restoreFile(l4Path, b4, ex4); err != nil {
			errs = append(errs, err)
		}
		if _, rErr := m.exec.Reload(context.Background()); rErr != nil {
			errs = append(errs, rErr)
		}
		return errors.Join(errs...)
	}

	applySingle := func(path, content string, existed bool) error {
		if content == "" {
			if existed {
				if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("创建 Nginx 配置目录失败: %w", err)
		}
		return writeAtomic(path, []byte(content))
	}

	if err := applySingle(l7Path, l7Conf, ex7); err != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return nil, err
	}
	if err := applySingle(l4Path, l4Conf, ex4); err != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return nil, err
	}

	if out, err := m.exec.Test(ctx); err != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return nil, fmt.Errorf("Nginx 配置语法预检失败: %w (%s)", err, out)
	}

	if out, err := m.exec.Reload(ctx); err != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return nil, fmt.Errorf("Nginx 热重载失败: %w (%s)", err, out)
	}

	return func() error {
		m.mu.Lock()
		defer m.mu.Unlock()
		return restoreLocked()
	}, nil
}

// RemoveService 安全移除服务对应的 L7/L4 配置文件并重载 Nginx
func (m *Manager) RemoveService(ctx context.Context, serviceID int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	l7Path := m.configPathFor(serviceID, models.ProtocolL7)
	l4Path := m.configPathFor(serviceID, models.ProtocolL4)

	b7, ex7, err := readBackup(l7Path)
	if err != nil {
		return err
	}
	b4, ex4, err := readBackup(l4Path)
	if err != nil {
		return err
	}
	if !ex7 && !ex4 {
		return nil
	}

	if ex7 {
		if err := os.Remove(l7Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if ex4 {
		if err := os.Remove(l4Path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}

	if _, err := m.exec.Test(ctx); err != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return err
	}
	if _, err := m.exec.Reload(ctx); err != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return err
	}
	return nil
}

// TestConfig 仅运行 nginx -t 校验当前所有配置文件
func (m *Manager) TestConfig(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.exec.Test(ctx)
}

// Reload 先预检再执行 nginx -s reload
func (m *Manager) Reload(ctx context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if out, err := m.exec.Test(ctx); err != nil {
		return out, err
	}
	return m.exec.Reload(ctx)
}

// ListConfigs 列出 conf.d 与 stream.d 下所有由系统生成的配置文件内容
func (m *Manager) ListConfigs() ([]ConfigFileInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var result []ConfigFileInfo
	collect := func(dir, layer string) error {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".conf") {
				continue
			}
			fullPath := filepath.Join(dir, entry.Name())
			data, err := os.ReadFile(fullPath)
			if err != nil {
				continue
			}
			result = append(result, ConfigFileInfo{
				Layer:   layer,
				Name:    entry.Name(),
				Path:    fullPath,
				Content: string(data),
			})
		}
		return nil
	}

	if err := collect(m.confDir, "l7"); err != nil {
		return nil, err
	}
	if err := collect(m.streamDir, "l4"); err != nil {
		return nil, err
	}
	return result, nil
}

func otherProtocol(proto string) string {
	if proto == models.ProtocolL4 {
		return models.ProtocolL7
	}
	return models.ProtocolL4
}

func readBackup(path string) ([]byte, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return data, true, nil
}

func restoreFile(path string, data []byte, existed bool) error {
	if !existed {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return writeAtomic(path, data)
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("写入临时 Nginx 配置失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("原子替换 Nginx 配置失败: %w", err)
	}
	return nil
}
