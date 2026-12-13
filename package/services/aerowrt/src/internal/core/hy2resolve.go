package core

import (
	"aerowrt/internal/model"
	"context"
	"net"
	"sort"
	"sync"
	"time"
)

// HY2 sidecar 的节点地址在 AeroWrt 侧预先解析成真实 IP, 并让 sing-box 对这些 IP 直连。
//
// 问题 (2026-12-13 分析, YouTube 几乎无速度, PassWall 正常):
//   1. hysteria 是路由器本机进程, 用系统解析器 (dnsmasq -> sing-box) 解析节点域名。
//      非 CN 域名在 Fake-IP 开启时拿到 198.18.x.x 假 IP, hysteria 连的是假 IP。
//   2. TUN auto_route 会接管本机流量: hysteria 发往节点的 QUIC 包进 tun0, 被
//      sing-box 当成普通流量按 fakeip/final 规则送去 proxy 出站 —— 选中别的节点时
//      HY2 被套在另一个代理里 (极慢), 选中自己时自环。开「拒绝 QUIC」还会把
//      未混淆的 HY2 包按 QUIC 拒掉。
//   PassWall 不接管本机 hysteria 进程的流量, 所以没有这个问题。
//
// 做法: 通过 223.5.5.5 直连解析 (该 IP 已排除在 TUN 之外, 走物理 WAN), hysteria
// 配置 server 写 IP 字面量 (SNI 保持原域名), 路由规则首条把这些 IP 直连。

const hy2ResolveTTL = 10 * time.Minute

var hy2ResolveCache = struct {
	sync.Mutex
	m map[string]hy2ResolveEntry
}{m: map[string]hy2ResolveEntry{}}

type hy2ResolveEntry struct {
	ips []net.IP
	at  time.Time
}

// hy2LookupIP 可在测试中替换, 默认经 223.5.5.5 直连解析。
var hy2LookupIP = func(host string) ([]net.IP, error) {
	r := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 2 * time.Second}
			return d.DialContext(ctx, "udp", "223.5.5.5:53")
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	addrs, err := r.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	ips := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		ips = append(ips, a.IP)
	}
	return ips, nil
}

// resolveHy2Server 返回节点地址的真实 IP (IP 字面量原样返回)。失败返回 nil。
func resolveHy2Server(host string) []net.IP {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}
	}
	if host == "" {
		return nil
	}
	hy2ResolveCache.Lock()
	e, ok := hy2ResolveCache.m[host]
	hy2ResolveCache.Unlock()
	if ok && time.Since(e.at) < hy2ResolveTTL {
		return e.ips
	}
	ips, err := hy2LookupIP(host)
	if err != nil || len(ips) == 0 {
		if ok {
			return e.ips // 解析失败沿用上次结果
		}
		return nil
	}
	hy2ResolveCache.Lock()
	hy2ResolveCache.m[host] = hy2ResolveEntry{ips: ips, at: time.Now()}
	hy2ResolveCache.Unlock()
	return ips
}

// hy2DialIP 选给 hysteria 连接的 IP: 有 IPv4 优先 IPv4, 否则第一个 IPv6。
func hy2DialIP(ips []net.IP) string {
	for _, ip := range ips {
		if ip.To4() != nil {
			return ip.String()
		}
	}
	if len(ips) > 0 {
		return ips[0].String()
	}
	return ""
}

// hy2SidecarDirectCIDRs 返回所有走 sidecar 的 HY2 节点服务器 IP (/32 或 /128), 供路由直连。
func hy2SidecarDirectCIDRs(settings model.SystemSettings, nodes []model.Node) []string {
	ports := Hy2SidecarPorts(settings, nodes)
	if len(ports) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, n := range nodes {
		if _, ok := ports[n.ID]; !ok {
			continue
		}
		for _, ip := range resolveHy2Server(n.Server) {
			cidr := ip.String() + "/32"
			if ip.To4() == nil {
				cidr = ip.String() + "/128"
			}
			if !seen[cidr] {
				seen[cidr] = true
				out = append(out, cidr)
			}
		}
	}
	sort.Strings(out)
	return out
}
