package main

import (
	"net"
	"strings"
	"testing"
)

func TestFormatStartupBanner_WildcardListen(t *testing.T) {
	info := hostNetInfo{
		Hostname: "homelab-nas",
		Primary:  "192.168.10.186",
		LANIPs:   []string{"192.168.10.186", "10.0.0.5"},
		OtherIPs: []string{"172.17.0.1"},
	}

	for _, addr := range []string{":8080", "0.0.0.0:8080", "[::]:8080"} {
		out := formatStartupBanner(addr, false, info)
		for _, want := range []string{
			"监听地址 " + addr + " (Nginx dry-run=false)",
			"当前主机: homelab-nas | 主机 IP: 192.168.10.186, 10.0.0.5（虚拟/网桥网卡: 172.17.0.1）",
			"本机访问: http://127.0.0.1:8080",
			"局域网访问: http://192.168.10.186:8080",
			"局域网访问: http://10.0.0.5:8080",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("addr=%s banner missing %q:\n%s", addr, want, out)
			}
		}
	}
}

func TestFormatStartupBanner_SpecificBindIP(t *testing.T) {
	info := hostNetInfo{
		Hostname: "homelab-nas",
		Primary:  "192.168.10.186",
		LANIPs:   []string{"192.168.10.186"},
	}
	out := formatStartupBanner("192.168.10.186:9090", true, info)
	for _, want := range []string{
		"监听地址 192.168.10.186:9090 (Nginx dry-run=true)",
		"当前主机: homelab-nas | 主机 IP: 192.168.10.186",
		"绑定访问: http://192.168.10.186:9090",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("banner missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "http://127.0.0.1:9090") {
		t.Fatalf("specific bind should not emit loopback url:\n%s", out)
	}
}

func TestIsVirtualInterfaceAndPromotePrimary(t *testing.T) {
	if !isVirtualInterface("docker0") || !isVirtualInterface("br-abc123") || !isVirtualInterface("veth1a2b") {
		t.Fatal("expected virtual interfaces to be detected")
	}
	if isVirtualInterface("eth0") || isVirtualInterface("enp3s0") || isVirtualInterface("ens18") {
		t.Fatal("expected physical interfaces not to be treated as virtual")
	}

	got := promotePrimary([]string{"10.0.0.2", "192.168.1.10"}, "192.168.1.10")
	if len(got) != 2 || got[0] != "192.168.1.10" || got[1] != "10.0.0.2" {
		t.Fatalf("unexpected promotePrimary result: %v", got)
	}
}

func TestExtractIPv4(t *testing.T) {
	v4 := &net.IPNet{IP: net.ParseIP("192.168.1.50"), Mask: net.CIDRMask(24, 32)}
	v6 := &net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)}
	if got := extractIPv4(v4); got == nil || got.String() != "192.168.1.50" {
		t.Fatalf("expected IPv4, got %v", got)
	}
	if got := extractIPv4(v6); got != nil {
		t.Fatalf("expected nil for IPv6, got %v", got)
	}
}
