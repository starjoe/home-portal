package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"sort"
	"strings"
	"time"
)

type hostNetInfo struct {
	Hostname string
	Primary  string
	LANIPs   []string
	OtherIPs []string
}

var virtualIfacePrefixes = []string{
	"docker", "br-", "veth", "virbr", "cni", "flannel", "cali",
	"kube", "podman", "zt", "tailscale", "utun", "wg",
}

// logStartupInfo 输出启动横幅、当前主机名、宿主机 IP 与可直接访问的 URL（便于 host 网络模式排查）
func logStartupInfo(listenAddr string, dryRun bool) {
	info := probeHostNetInfo()
	for _, line := range strings.Split(formatStartupBanner(listenAddr, dryRun, info), "\n") {
		log.Println(line)
	}
}

func probeHostNetInfo() hostNetInfo {
	hostname, err := os.Hostname()
	if err != nil || strings.TrimSpace(hostname) == "" {
		hostname = "unknown"
	}
	primary, lanIPs, otherIPs := collectHostIPv4s()
	return hostNetInfo{
		Hostname: strings.TrimSpace(hostname),
		Primary:  primary,
		LANIPs:   lanIPs,
		OtherIPs: otherIPs,
	}
}

func detectOutboundIP() string {
	for _, target := range []string{"1.1.1.1:80", "223.5.5.5:80"} {
		conn, err := net.DialTimeout("udp4", target, 200*time.Millisecond)
		if err != nil {
			continue
		}
		localAddr, ok := conn.LocalAddr().(*net.UDPAddr)
		_ = conn.Close()
		if ok && localAddr != nil && localAddr.IP != nil {
			if ip4 := localAddr.IP.To4(); ip4 != nil && !ip4.IsLoopback() && !ip4.IsLinkLocalUnicast() {
				return ip4.String()
			}
		}
	}
	return ""
}

func collectHostIPv4s() (primary string, lanIPs []string, otherIPs []string) {
	primary = detectOutboundIP()
	ifaces, err := net.Interfaces()
	if err != nil {
		if primary != "" {
			return primary, []string{primary}, nil
		}
		return "", nil, nil
	}

	lanSeen := make(map[string]struct{})
	otherSeen := make(map[string]struct{})

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, addrErr := iface.Addrs()
		if addrErr != nil {
			continue
		}
		isVirtual := isVirtualInterface(iface.Name)
		for _, addr := range addrs {
			ip := extractIPv4(addr)
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			ipStr := ip.String()
			if isVirtual {
				if _, ok := otherSeen[ipStr]; !ok {
					otherSeen[ipStr] = struct{}{}
					otherIPs = append(otherIPs, ipStr)
				}
			} else {
				if _, ok := lanSeen[ipStr]; !ok {
					lanSeen[ipStr] = struct{}{}
					lanIPs = append(lanIPs, ipStr)
				}
			}
		}
	}

	sort.Strings(lanIPs)
	sort.Strings(otherIPs)

	if len(lanIPs) == 0 && len(otherIPs) > 0 {
		lanIPs = append(lanIPs, otherIPs...)
		otherIPs = nil
	}

	if primary != "" {
		lanIPs = promotePrimary(lanIPs, primary)
	} else if len(lanIPs) > 0 {
		primary = lanIPs[0]
	}

	return primary, lanIPs, otherIPs
}

func isVirtualInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, prefix := range virtualIfacePrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func extractIPv4(addr net.Addr) net.IP {
	switch v := addr.(type) {
	case *net.IPNet:
		return v.IP.To4()
	case *net.IPAddr:
		return v.IP.To4()
	default:
		return nil
	}
}

func promotePrimary(ips []string, primary string) []string {
	out := make([]string, 0, len(ips)+1)
	out = append(out, primary)
	for _, ip := range ips {
		if ip != primary {
			out = append(out, ip)
		}
	}
	return out
}

func formatStartupBanner(listenAddr string, dryRun bool, info hostNetInfo) string {
	var b strings.Builder
	fmt.Fprintf(&b, "HomeLab Portal 已启动，监听地址 %s (Nginx dry-run=%v)\n", listenAddr, dryRun)

	hostIPStr := "未检测到非回环 IPv4"
	if len(info.LANIPs) > 0 {
		hostIPStr = strings.Join(info.LANIPs, ", ")
	}
	if len(info.OtherIPs) > 0 {
		fmt.Fprintf(&b, "当前主机: %s | 主机 IP: %s（虚拟/网桥网卡: %s）", info.Hostname, hostIPStr, strings.Join(info.OtherIPs, ", "))
	} else {
		fmt.Fprintf(&b, "当前主机: %s | 主机 IP: %s", info.Hostname, hostIPStr)
	}

	bindHost, port := splitListenHostPort(listenAddr)
	if port != "" {
		b.WriteString("\n访问地址:")
		if isWildcardBind(bindHost) {
			fmt.Fprintf(&b, "\n  - 本机访问: http://127.0.0.1:%s", port)
			for _, ip := range info.LANIPs {
				fmt.Fprintf(&b, "\n  - 局域网访问: http://%s:%s", ip, port)
			}
		} else {
			fmt.Fprintf(&b, "\n  - 绑定访问: http://%s", net.JoinHostPort(bindHost, port))
		}
	}
	return b.String()
}

func splitListenHostPort(listenAddr string) (host, port string) {
	trimmed := strings.TrimSpace(listenAddr)
	if trimmed == "" {
		return "", "8080"
	}
	if strings.HasPrefix(trimmed, ":") {
		return "", strings.TrimPrefix(trimmed, ":")
	}
	h, p, err := net.SplitHostPort(trimmed)
	if err != nil {
		return "", ""
	}
	return strings.TrimSpace(h), strings.TrimSpace(p)
}

func isWildcardBind(host string) bool {
	return host == "" || host == "0.0.0.0" || host == "::"
}
