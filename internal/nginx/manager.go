package nginx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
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

const BlacklistFileName = "00_homelab_blacklist.conf"

var (
	managedAppFilePattern = regexp.MustCompile(`^app_(\d+)\.conf$`)
	rawConfigNamePattern  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,80}\.conf$`)
)

// ConfigFileInfo 描述一个由本系统托管或自定义的 Nginx 配置文件
type ConfigFileInfo struct {
	Layer     string `json:"layer"` // l7 或 l4
	Name      string `json:"name"`
	Path      string `json:"path"`
	Content   string `json:"content"`
	ServiceID int64  `json:"service_id,omitempty"`
	Managed   bool   `json:"managed"`
}

// RawConfigError 携带 nginx -t / reload 原始输出，便于上层 API 原样返回排查细节
type RawConfigError struct {
	Err    error
	Output string
}

func (e *RawConfigError) Error() string { return e.Err.Error() }
func (e *RawConfigError) Unwrap() error { return e.Err }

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
func (m *Manager) ApplyService(ctx context.Context, svc *models.Service, cert *models.Certificate) (rollback func() error, err error) {
	var certsByID map[int64]*models.Certificate
	if cert != nil && cert.ID > 0 {
		certsByID = map[int64]*models.Certificate{cert.ID: cert}
	}
	return m.applyServiceInternal(ctx, svc, certsByID, cert)
}

// ApplyServiceWithCerts 支持多业务组分别关联不同 SSL 证书，生成服务 Nginx 配置并执行原子替换、预检、重载与回滚。
func (m *Manager) ApplyServiceWithCerts(ctx context.Context, svc *models.Service, certsByID map[int64]*models.Certificate) (rollback func() error, err error) {
	return m.applyServiceInternal(ctx, svc, certsByID, nil)
}

func (m *Manager) applyServiceInternal(ctx context.Context, svc *models.Service, certsByID map[int64]*models.Certificate, fallbackCert *models.Certificate) (rollback func() error, err error) {
	l7Conf, l4Conf, err := RenderServiceConfigsWithCerts(svc, certsByID, fallbackCert)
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
			var svcID int64
			managed := false
			if entry.Name() == BlacklistFileName {
				managed = true
			} else if match := managedAppFilePattern.FindStringSubmatch(entry.Name()); len(match) == 2 {
				if parsed, pErr := strconv.ParseInt(match[1], 10, 64); pErr == nil && parsed > 0 {
					svcID = parsed
					managed = true
				}
			}
			result = append(result, ConfigFileInfo{
				Layer:     layer,
				Name:      entry.Name(),
				Path:      fullPath,
				Content:   string(data),
				ServiceID: svcID,
				Managed:   managed,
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

// SaveRawConfig 手动写入或新建指定的 Nginx 配置文件（执行严格文件名与顶层指令校验、原子写盘、nginx -t 预检、reload，失败自动回滚）
func (m *Manager) SaveRawConfig(ctx context.Context, layer, name, content string, createOnly bool) (*ConfigFileInfo, error) {
	dir, normalizedLayer, err := m.resolveConfigDir(layer)
	if err != nil {
		return nil, err
	}
	cleanName, err := validateConfigFileName(name)
	if err != nil {
		return nil, err
	}
	if cleanName == BlacklistFileName {
		return nil, errors.New("禁止手动修改自动拉黑托管文件 00_homelab_blacklist.conf（请前往「自动拉黑与防护」管理）")
	}
	if createOnly && strings.HasPrefix(cleanName, "app_") {
		return nil, errors.New("自定义配置文件名不能以 app_ 开头（app_ 为应用编排保留前缀）")
	}
	if strings.TrimSpace(content) == "" {
		return nil, errors.New("Nginx 配置内容不能为空")
	}
	if len(content) > 256*1024 {
		return nil, errors.New("Nginx 配置文件大小不能超过 256KB")
	}
	if err := ValidateCustomSnippet(content); err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	fullPath := filepath.Join(dir, cleanName)
	backup, existed, err := readBackup(fullPath)
	if err != nil {
		return nil, err
	}
	if createOnly && existed {
		return nil, fmt.Errorf("配置文件 %q 已存在", cleanName)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建 Nginx 配置目录失败: %w", err)
	}
	normalizedContent := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasSuffix(normalizedContent, "\n") {
		normalizedContent += "\n"
	}
	if err := writeAtomic(fullPath, []byte(normalizedContent)); err != nil {
		_ = restoreFile(fullPath, backup, existed)
		return nil, err
	}

	if out, tErr := m.exec.Test(ctx); tErr != nil {
		_ = restoreFile(fullPath, backup, existed)
		return nil, &RawConfigError{
			Err:    fmt.Errorf("Nginx 配置语法预检失败（已自动回滚）: %w", tErr),
			Output: out,
		}
	}
	if out, rErr := m.exec.Reload(ctx); rErr != nil {
		_ = restoreFile(fullPath, backup, existed)
		return nil, &RawConfigError{
			Err:    fmt.Errorf("Nginx 热重载失败（已自动回滚）: %w", rErr),
			Output: out,
		}
	}

	var svcID int64
	managed := false
	if match := managedAppFilePattern.FindStringSubmatch(cleanName); len(match) == 2 {
		if parsed, pErr := strconv.ParseInt(match[1], 10, 64); pErr == nil && parsed > 0 {
			svcID = parsed
			managed = true
		}
	}
	return &ConfigFileInfo{
		Layer:     normalizedLayer,
		Name:      cleanName,
		Path:      fullPath,
		Content:   normalizedContent,
		ServiceID: svcID,
		Managed:   managed,
	}, nil
}

// DeleteRawConfig 安全删除自定义 Nginx 配置文件（禁止直接删除应用托管的 app_*.conf），并在校验或重载失败时回滚
func (m *Manager) DeleteRawConfig(ctx context.Context, layer, name string) error {
	dir, _, err := m.resolveConfigDir(layer)
	if err != nil {
		return err
	}
	cleanName, err := validateConfigFileName(name)
	if err != nil {
		return err
	}
	if cleanName == BlacklistFileName {
		return errors.New("禁止直接删除自动拉黑托管文件 00_homelab_blacklist.conf（请前往「自动拉黑与防护」管理）")
	}
	if strings.HasPrefix(cleanName, "app_") {
		return errors.New("禁止直接删除应用编排生成的 app_*.conf（请通过应用服务页面停用或删除对应应用）")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	fullPath := filepath.Join(dir, cleanName)
	backup, existed, err := readBackup(fullPath)
	if err != nil {
		return err
	}
	if !existed {
		return os.ErrNotExist
	}
	if err := os.Remove(fullPath); err != nil {
		return err
	}
	if out, tErr := m.exec.Test(ctx); tErr != nil {
		_ = restoreFile(fullPath, backup, existed)
		return &RawConfigError{
			Err:    fmt.Errorf("删除配置后 nginx -t 校验失败（已自动恢复）: %w", tErr),
			Output: out,
		}
	}
	if out, rErr := m.exec.Reload(ctx); rErr != nil {
		_ = restoreFile(fullPath, backup, existed)
		return &RawConfigError{
			Err:    fmt.Errorf("删除配置后 Nginx 热重载失败（已自动恢复）: %w", rErr),
			Output: out,
		}
	}
	return nil
}

func (m *Manager) resolveConfigDir(layer string) (string, string, error) {
	switch strings.ToLower(strings.TrimSpace(layer)) {
	case models.ProtocolL7:
		return m.confDir, models.ProtocolL7, nil
	case models.ProtocolL4:
		return m.streamDir, models.ProtocolL4, nil
	default:
		return "", "", fmt.Errorf("无效的配置层级 %q（仅支持 l7 或 l4）", layer)
	}
}

func validateConfigFileName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || strings.ContainsAny(trimmed, "/\\") || strings.Contains(trimmed, "..") {
		return "", errors.New("配置文件名不合法")
	}
	if !rawConfigNamePattern.MatchString(trimmed) {
		return "", errors.New("配置文件名必须以字母或数字开头，仅允许字母、数字、点、短横线与下划线，且以 .conf 结尾")
	}
	return trimmed, nil
}

// SyncAllServices 依据数据库最新服务与证书状态批量同步生成或清理 app_*.conf，并在失败时原子回滚全部变更
func (m *Manager) SyncAllServices(ctx context.Context, services []models.Service, certsByID map[int64]*models.Certificate, pruneOrphans bool) (int, []string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := os.MkdirAll(m.confDir, 0o755); err != nil {
		return 0, nil, fmt.Errorf("创建 Nginx L7 配置目录失败: %w", err)
	}
	if err := os.MkdirAll(m.streamDir, 0o755); err != nil {
		return 0, nil, fmt.Errorf("创建 Nginx L4 配置目录失败: %w", err)
	}

	backupDir := func(dir string) (map[string][]byte, error) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		out := make(map[string][]byte)
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasPrefix(name, "app_") || !strings.HasSuffix(name, ".conf") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			out[name] = data
		}
		return out, nil
	}

	origL7, err := backupDir(m.confDir)
	if err != nil {
		return 0, nil, fmt.Errorf("备份现有 L7 Nginx 配置失败: %w", err)
	}
	origL4, err := backupDir(m.streamDir)
	if err != nil {
		return 0, nil, fmt.Errorf("备份现有 L4 Nginx 配置失败: %w", err)
	}

	restoreDir := func(dir string, orig map[string][]byte) {
		entries, err := os.ReadDir(dir)
		if err == nil {
			for _, entry := range entries {
				name := entry.Name()
				if entry.IsDir() || !strings.HasPrefix(name, "app_") || !strings.HasSuffix(name, ".conf") {
					continue
				}
				if _, existed := orig[name]; !existed {
					_ = os.Remove(filepath.Join(dir, name))
				}
			}
		}
		for name, data := range orig {
			_ = writeAtomic(filepath.Join(dir, name), data)
		}
	}

	keptL7 := make(map[string]bool)
	keptL4 := make(map[string]bool)
	var warnings []string
	applied := 0

	for i := range services {
		svc := services[i]
		if !svc.ExposeWAN || svc.Status == models.ServiceStatusDisabled {
			continue
		}

		certMissing := false
		for _, ep := range svc.EffectiveEndpoints() {
			if ep.Protocol != models.ProtocolL7 || !ep.ForceHTTPS {
				continue
			}
			c := certsByID[ep.CertID]
			if c == nil || c.CertPath == "" || c.KeyPath == "" {
				warnings = append(warnings, fmt.Sprintf("服务「%s」缺少有效 SSL 证书配置，已跳过 Nginx 配置生成", svc.Name))
				certMissing = true
				break
			}
			if _, sErr := os.Stat(c.CertPath); sErr != nil {
				warnings = append(warnings, fmt.Sprintf("服务「%s」证书公钥文件不存在 (%s)，已跳过 Nginx 配置生成", svc.Name, c.CertPath))
				certMissing = true
				break
			}
			if _, sErr := os.Stat(c.KeyPath); sErr != nil {
				warnings = append(warnings, fmt.Sprintf("服务「%s」证书私钥文件不存在 (%s)，已跳过 Nginx 配置生成", svc.Name, c.KeyPath))
				certMissing = true
				break
			}
		}
		if certMissing {
			continue
		}

		l7Conf, l4Conf, rErr := RenderServiceConfigsWithCerts(&svc, certsByID, nil)
		if rErr != nil {
			warnings = append(warnings, fmt.Sprintf("服务「%s」渲染 Nginx 配置失败，已跳过: %v", svc.Name, rErr))
			continue
		}

		fileName := fmt.Sprintf("app_%d.conf", svc.ID)
		wrote := false
		if l7Conf != "" {
			if wErr := writeAtomic(filepath.Join(m.confDir, fileName), []byte(l7Conf)); wErr != nil {
				restoreDir(m.confDir, origL7)
				restoreDir(m.streamDir, origL4)
				return 0, warnings, wErr
			}
			keptL7[fileName] = true
			wrote = true
		}
		if l4Conf != "" {
			if wErr := writeAtomic(filepath.Join(m.streamDir, fileName), []byte(l4Conf)); wErr != nil {
				restoreDir(m.confDir, origL7)
				restoreDir(m.streamDir, origL4)
				return 0, warnings, wErr
			}
			keptL4[fileName] = true
			wrote = true
		}
		if wrote {
			applied++
		}
	}

	if pruneOrphans {
		for name := range origL7 {
			if !keptL7[name] {
				_ = os.Remove(filepath.Join(m.confDir, name))
			}
		}
		for name := range origL4 {
			if !keptL4[name] {
				_ = os.Remove(filepath.Join(m.streamDir, name))
			}
		}
	}

	if out, tErr := m.exec.Test(ctx); tErr != nil {
		restoreDir(m.confDir, origL7)
		restoreDir(m.streamDir, origL4)
		return 0, warnings, fmt.Errorf("重建 Nginx 配置语法预检失败: %w (%s)", tErr, out)
	}
	if out, rErr := m.exec.Reload(ctx); rErr != nil {
		restoreDir(m.confDir, origL7)
		restoreDir(m.streamDir, origL4)
		return 0, warnings, fmt.Errorf("重建 Nginx 热重载失败: %w (%s)", rErr, out)
	}
	return applied, warnings, nil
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
