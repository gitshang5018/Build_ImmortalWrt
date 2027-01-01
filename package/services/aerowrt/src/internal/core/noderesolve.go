package core

import (
	"context"
	"net"
	"sync"
	"time"
)

// 节点服务器域名预解析: 目前只服务 tsubasa 节点的直连 CIDR 清单
// (tsubasaServerDirectCIDRs), 给原生 wire 流量防 TUN 回环作兜底。
// 原生 HY2/xhttp outbound 直接把域名交给 sing-box 解析, 不依赖这里。
//
// 不能用系统解析器: dnsmasq 转发到 sing-box 后, 非 CN 域名在 Fake-IP
// 开启时拿到 198.18.x.x 假 IP, 直连清单写假 IP 毫无意义。改经
// 223.5.5.5 直连解析 (该 IP 已排除在 TUN 之外, 走物理 WAN)。

const nodeResolveTTL = 10 * time.Minute

var nodeResolveCache = struct {
	sync.Mutex
	m map[string]nodeResolveEntry
}{m: map[string]nodeResolveEntry{}}

type nodeResolveEntry struct {
	ips []net.IP
	at  time.Time
}

// nodeLookupIP 可在测试中替换, 默认经 223.5.5.5 直连解析。
var nodeLookupIP = func(host string) ([]net.IP, error) {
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

// resolveNodeServer 返回节点地址的真实 IP (IP 字面量原样返回)。失败返回 nil。
func resolveNodeServer(host string) []net.IP {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}
	}
	if host == "" {
		return nil
	}
	nodeResolveCache.Lock()
	e, ok := nodeResolveCache.m[host]
	nodeResolveCache.Unlock()
	if ok && time.Since(e.at) < nodeResolveTTL {
		return e.ips
	}
	ips, err := nodeLookupIP(host)
	if err != nil || len(ips) == 0 {
		if ok {
			return e.ips // 解析失败沿用上次结果
		}
		return nil
	}
	nodeResolveCache.Lock()
	nodeResolveCache.m[host] = nodeResolveEntry{ips: ips, at: time.Now()}
	nodeResolveCache.Unlock()
	return ips
}
