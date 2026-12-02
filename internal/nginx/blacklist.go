package nginx

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// NormalizeBlacklistTargets 严格校验并规范化待写入 Nginx deny 指令的 IP / CIDR 列表，防止任何配置注入
func NormalizeBlacklistTargets(ips []string) ([]string, error) {
	seen := make(map[string]struct{}, len(ips))
	out := make([]string, 0, len(ips))
	for _, raw := range ips {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		var normalized string
		if strings.Contains(s, "/") {
			prefix, err := netip.ParsePrefix(s)
			if err != nil || !prefix.IsValid() {
				return nil, fmt.Errorf("无效的黑名单网段 %q", raw)
			}
			addr := prefix.Addr().Unmap()
			if addr.Is4() && prefix.Addr().Is4In6() {
				bits := prefix.Bits() - 96
				if bits < 0 {
					bits = 0
				}
				prefix = netip.PrefixFrom(addr, bits)
			} else {
				prefix = netip.PrefixFrom(addr, prefix.Bits())
			}
			normalized = prefix.Masked().String()
		} else {
			addr, err := netip.ParseAddr(s)
			if err != nil || !addr.IsValid() {
				return nil, fmt.Errorf("无效的黑名单 IP %q", raw)
			}
			normalized = addr.Unmap().String()
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		out = append(out, normalized)
	}
	sort.Strings(out)
	return out, nil
}

// RenderBlacklistConfig 生成供 Nginx http {} 或 stream {} 上下文加载的独立黑名单配置内容
func RenderBlacklistConfig(layer string, ips []string) (string, error) {
	normalized, err := NormalizeBlacklistTargets(ips)
	if err != nil {
		return "", err
	}
	layerLabel := "L7 HTTP/HTTPS"
	if strings.EqualFold(strings.TrimSpace(layer), "l4") {
		layerLabel = "L4 Stream"
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("# Managed by HomeLab Portal - Auto-Ban IP Blacklist (%s)\n", layerLabel))
	b.WriteString("# Do not edit manually; changes are overwritten automatically.\n")
	if len(normalized) == 0 {
		b.WriteString("# (no active blocked IPs)\n")
		return b.String(), nil
	}
	for _, target := range normalized {
		b.WriteString("deny ")
		b.WriteString(target)
		b.WriteString(";\n")
	}
	return b.String(), nil
}

// SyncBlacklist 将最新活跃黑名单原子同步至 L7/L4 托管黑名单文件；若内容无变化则跳过 nginx -t 与 reload
func (m *Manager) SyncBlacklist(ctx context.Context, ips []string) error {
	l7Content, err := RenderBlacklistConfig("l7", ips)
	if err != nil {
		return err
	}
	l4Content, err := RenderBlacklistConfig("l4", ips)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	l7Path := filepath.Join(m.confDir, BlacklistFileName)
	l4Path := filepath.Join(m.streamDir, BlacklistFileName)

	b7, ex7, err := readBackup(l7Path)
	if err != nil {
		return err
	}
	b4, ex4, err := readBackup(l4Path)
	if err != nil {
		return err
	}

	if ex7 && ex4 && string(b7) == l7Content && string(b4) == l4Content {
		return nil
	}

	if err := os.MkdirAll(m.confDir, 0o755); err != nil {
		return fmt.Errorf("创建 Nginx L7 配置目录失败: %w", err)
	}
	if err := os.MkdirAll(m.streamDir, 0o755); err != nil {
		return fmt.Errorf("创建 Nginx L4 配置目录失败: %w", err)
	}

	if err := writeAtomic(l7Path, []byte(l7Content)); err != nil {
		_ = restoreFile(l7Path, b7, ex7)
		return err
	}
	if err := writeAtomic(l4Path, []byte(l4Content)); err != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return err
	}

	if out, tErr := m.exec.Test(ctx); tErr != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return fmt.Errorf("Nginx 黑名单配置语法预检失败（已回滚）: %w (%s)", tErr, out)
	}
	if out, rErr := m.exec.Reload(ctx); rErr != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return fmt.Errorf("Nginx 黑名单热重载失败（已回滚）: %w (%s)", rErr, out)
	}
	return nil
}

// RemoveBlacklist 移除 L7/L4 托管黑名单文件并热重载（在关闭 Nginx 黑名单联动时调用）
func (m *Manager) RemoveBlacklist(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	l7Path := filepath.Join(m.confDir, BlacklistFileName)
	l4Path := filepath.Join(m.streamDir, BlacklistFileName)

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

	if out, tErr := m.exec.Test(ctx); tErr != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return fmt.Errorf("移除 Nginx 黑名单后语法校验失败（已恢复）: %w (%s)", tErr, out)
	}
	if out, rErr := m.exec.Reload(ctx); rErr != nil {
		_ = restoreFile(l7Path, b7, ex7)
		_ = restoreFile(l4Path, b4, ex4)
		return fmt.Errorf("移除 Nginx 黑名单后热重载失败（已恢复）: %w (%s)", rErr, out)
	}
	return nil
}
