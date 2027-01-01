package core

import (
	"aerowrt/internal/model"
	"sort"
	"strconv"
	"strings"
)

// tsubasa 节点由 fork 内核原生 outbound 承载 (type=tsubasa,
// with_tsubasa 标签), 与 xhttp/HY2 一样全在 sing-box 一个进程里。
// 本文件只负责原生 outbound 生成、参数校验与服务器直连清单。

// tsubasaNativeBlockReason 返回节点不能走 fork 内核原生 outbound 的原因,
// 空串表示可走。支持 via/also/ports/hello; 链式 detour 不支持
// (wire 直拨, 防回环靠 dialer 标记)。
func tsubasaNativeBlockReason(n model.Node) string {
	if n.ChainNode != "" {
		return "链式节点不支持 tsubasa 原生 outbound (detour 不支持)"
	}
	if strings.TrimSpace(n.Server) == "" {
		return "server 为空"
	}
	if n.Port <= 0 || n.Port > 65535 {
		return "port 不合法"
	}
	if n.Password == "" {
		return "password 为空"
	}
	switch n.TsubasaTransport {
	case "", "udp", "faketcp", "faketcp-auto":
	default:
		return "transport 不支持: " + n.TsubasaTransport
	}
	switch n.TsubasaObfs {
	case "", "none", "tls":
	default:
		return "obfs 不支持: " + n.TsubasaObfs
	}
	switch n.TsubasaLook {
	case "", "quic", "tls":
	default:
		return "look 不支持: " + n.TsubasaLook
	}
	if n.TsubasaLook != "" && n.TsubasaObfs != "" && n.TsubasaObfs != "none" {
		return "look 与 obfs 互斥"
	}
	if n.TsubasaLook == "quic" && n.TsubasaTransport == "faketcp" {
		return "look=quic 只配 udp/faketcp-auto"
	}
	if n.TsubasaLook == "tls" && n.TsubasaTransport != "faketcp" && n.TsubasaTransport != "faketcp-auto" {
		return "look=tls 只配 faketcp/faketcp-auto"
	}
	if (n.TsubasaAlso != "" || n.TsubasaPorts != "") && n.TsubasaVia != "" {
		return "also/ports 与 via 互斥"
	}
	if n.TsubasaPorts != "" {
		for _, p := range splitList(n.TsubasaPorts) {
			v, err := strconv.Atoi(p)
			if err != nil || v <= 0 || v > 65535 {
				return "ports 不合法"
			}
		}
	}
	return ""
}

// tsubasaNativeOutbound 生成 fork 内核原生 tsubasa outbound。
// 字段与 tsubasa:// 分享链接对齐; ip 原样透传 (网段由内核处理)。
func tsubasaNativeOutbound(n model.Node) map[string]interface{} {
	ob := map[string]interface{}{
		"tag":         n.Tag,
		"type":        "tsubasa",
		"server":      n.Server,
		"server_port": n.Port,
		"password":    n.Password,
	}
	if n.TsubasaTransport != "" {
		ob["transport"] = n.TsubasaTransport
	}
	if n.TsubasaObfs != "" {
		ob["obfs"] = n.TsubasaObfs
	}
	if n.TsubasaLook != "" {
		ob["look"] = n.TsubasaLook
		if n.SNI != "" {
			ob["sni"] = n.SNI
		}
	}
	if n.TsubasaHello != "" {
		ob["hello"] = n.TsubasaHello
	}
	if n.TsubasaIP != "" {
		ob["ip"] = n.TsubasaIP
	}
	if also := splitList(n.TsubasaAlso); len(also) > 0 {
		ob["also"] = also
	}
	if ports := splitList(n.TsubasaPorts); len(ports) > 0 {
		list := make([]int, 0, len(ports))
		for _, p := range ports {
			v, _ := strconv.Atoi(p)
			list = append(list, v)
		}
		ob["ports"] = list
	}
	if n.TsubasaVia != "" {
		ob["via"] = n.TsubasaVia
	}
	return ob
}

// tsubasaServerDirectCIDRs 返回全部 tsubasa 节点服务器 IP, 供路由首条直连:
// 原生 wire 流量靠 dialer 标记防回环, 直连清单作兜底, 避免发往节点的
// 包进 TUN 被当普通流量送去 proxy 出站套娃/自环 (also 地址由内核拨号标记覆盖)。
func tsubasaServerDirectCIDRs(nodes []model.Node) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range nodes {
		if n.Protocol != model.ProtocolTsubasa {
			continue
		}
		for _, ip := range resolveNodeServer(n.Server) {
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
