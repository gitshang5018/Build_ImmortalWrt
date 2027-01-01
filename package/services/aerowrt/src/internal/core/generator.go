package core

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"aerowrt/internal/dnsmasq"
	"aerowrt/internal/model"
	"aerowrt/internal/updater"
)

// 生成的配置只使用 sing-box 1.12+ 的新格式 (新 DNS server 结构、rule action、rule_set),
// 不依赖任何 ENABLE_DEPRECATED_* 开关, 已用 sing-box 1.12.25 / 1.14.8 的 `sing-box check` 校验。

const (
	dnsDirectTag  = "dns-direct" // 直连国内 DNS, 同时作为节点域名解析器, 避免"解析节点要先走节点"的死循环
	dnsRemoteTag  = "dns-remote" // 经代理的海外 DoH
	dnsMosTag     = "dns-upstream"
	dnsFakeIPTag  = "dns-fakeip"  // Fake-IP 服务器
	adsRuleSetTag = "geosite-ads" // 广告拦截规则集 (geosite-category-ads-all.srs)
)

// fakeIPv4Range 为 Fake-IP 的 IPv4 段 (CGNAT 保留段, 与真实公网 IP 不冲突)。
// 只做 IPv4: TUN 的 route_exclude_address 排除了整个 fc00::/7, IPv6 假 IP 无法进入 TUN,
// 所以不开 inet6_range, IPv6 查询仍走真实解析 (strategy 已是 prefer_ipv4)。
const fakeIPv4Range = "198.18.0.0/15"

// RuleSetDirs 为本地 .srs 规则集的查找目录 (可在测试中覆盖)。
// AeroWrt 不在 sing-box 中使用 remote rule_set: 首次下载失败会让 sing-box 直接启动失败。
// 规则集由 AeroWrt 自己下载到 /etc/aerowrt/rules, 存在才启用, 不存在时退化为不分流, 保证核心能起来。
var RuleSetDirs = []string{"/etc/aerowrt/rules", "/usr/share/sing-box", "/etc/sing-box"}

// ProcNetDir 为 /proc/net 的位置 (可在测试中覆盖): 用于枚举本机监听端口。
var ProcNetDir = "/proc/net"

// FirewallConfigPath 为 OpenWrt 防火墙配置文件的位置 (可在测试中覆盖):
// 用于枚举端口转发 (redirect) 的内部服务端口。
var FirewallConfigPath = "/etc/config/firewall"

// forwardedServicePorts 枚举防火墙端口转发 (config redirect, DNAT) 的内部服务端口:
// 反代装在 NAS 等其他设备上时, 其监听端口不在本机 /proc/net/tcp 里, 自动枚举不到;
// 但端口转发的 dest_port 就是该服务的监听端口, 其回包的源端口正是它, 自动放行直连。
// dest_port 缺失时用 src_dport; 端口段只展开 <=64 个, 更大的段跳过; 读不到文件返回空。
func forwardedServicePorts() []int {
	data, err := os.ReadFile(FirewallConfigPath)
	if err != nil {
		return nil
	}
	seen := map[int]bool{}
	var out []int
	add := func(p int) {
		if p >= 1 && p <= 65535 && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	inRedirect := false
	target := ""
	enabled := true
	destPort := ""
	srcPort := ""
	flush := func() {
		if !inRedirect || !enabled || (target != "" && target != "DNAT") {
			return
		}
		spec := destPort
		if spec == "" {
			spec = srcPort
		}
		if spec == "" {
			return
		}
		if strings.Contains(spec, "-") {
			parts := strings.SplitN(spec, "-", 2)
			lo, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err1 != nil || err2 != nil || lo < 1 || hi > 65535 || hi < lo || hi-lo+1 > 64 {
				return
			}
			for p := lo; p <= hi; p++ {
				add(p)
			}
			return
		}
		if p, err := strconv.Atoi(strings.TrimSpace(spec)); err == nil {
			add(p)
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "config ") {
			flush()
			parts := strings.Fields(line)
			inRedirect = len(parts) >= 2 && parts[1] == "redirect"
			target, enabled, destPort, srcPort = "", true, "", ""
			continue
		}
		if !inRedirect || !strings.HasPrefix(line, "option ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		val := strings.Trim(strings.Join(fields[2:], " "), `'"`)
		switch fields[1] {
		case "target":
			target = val
		case "enabled":
			enabled = val != "0"
		case "dest_port":
			destPort = val
		case "src_dport":
			srcPort = val
		}
	}
	flush()
	return out
}

// listeningTCPPorts 枚举本机正在监听的 TCP 端口 (读 /proc/net/tcp 与 tcp6, 只取 LISTEN 状态):
// 路由器上跑的服务 (LuCI、反代 nginx/caddy、其他 WebUI) 回包的源端口就是这些端口,
// 自动放行直连, 自定义管理端口、反代端口不用手动填。读不到时返回空 (不影响已有规则)。
func listeningTCPPorts() []int {
	seen := map[int]bool{}
	var out []int
	for _, name := range []string{"tcp", "tcp6"} {
		data, err := os.ReadFile(filepath.Join(ProcNetDir, name))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 4 || fields[0] == "sl" {
				continue
			}
			// fields[1] 是本地地址 "IP:端口(16进制)", fields[3] 是状态, 0A 为 LISTEN
			if fields[3] != "0A" {
				continue
			}
			parts := strings.Split(fields[1], ":")
			if len(parts) != 2 {
				continue
			}
			p, err := strconv.ParseInt(parts[1], 16, 32)
			if err != nil || p < 1 || p > 65535 || seen[int(p)] {
				continue
			}
			seen[int(p)] = true
			out = append(out, int(p))
		}
	}
	return out
}

// dedupeInts 去重并保持首次出现顺序。
func dedupeInts(in []int) []int {
	seen := map[int]bool{}
	out := make([]int, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// defaultInterface 读 /proc/net/route 取默认路由 (Destination 00000000) 的出口:
// sing-box 的 auto_detect_interface 在 TUN auto_route 已改写路由表后可能拿到 tun0,
// 导致 direct 出站 (含 dns-direct 到 223.5.5.5 的查询) 被绑进 TUN 自环, Smart
// 模式 DNS 全 REFUSED。配置生成时 sing-box 尚未启动、路由表还是原始状态,
// 此时读到的默认口 (如 pppoe-wan) 就是正确的物理 WAN 口。读不到返回 ""。
func defaultInterface() string {
	data, err := os.ReadFile(filepath.Join(ProcNetDir, "route"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 || fields[0] == "Iface" {
			continue
		}
		// 默认路由: 目标 00000000 且掩码 00000000; 取 Flags 含 RTF_UP (0x1) 的第一条。
		if fields[1] == "00000000" && fields[7] == "00000000" {
			if flags, err := strconv.ParseUint(fields[3], 16, 32); err == nil && flags&0x1 != 0 {
				iface := strings.TrimSpace(fields[0])
				if iface != "" && iface != "tun0" {
					return iface
				}
			}
		}
	}
	return ""
}

// defaultInterface6 读 /proc/net/ipv6_route 取 IPv6 默认路由 (::/0) 的出口, 读不到返回 ""。
func defaultInterface6() string {
	data, err := os.ReadFile(filepath.Join(ProcNetDir, "ipv6_route"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || f[0] != strings.Repeat("0", 32) || f[1] != "00" {
			continue
		}
		iface := f[9]
		if iface != "lo" && !strings.HasPrefix(iface, "tun") {
			return iface
		}
	}
	return ""
}

// MosDNSAvailable 检测本机 MosDNS 端口是否在监听 (可在测试中覆盖)。
var MosDNSAvailable = func(port int) bool {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

type Generator struct{}

func NewGenerator() *Generator {
	return &Generator{}
}

func findRuleSet(name string) string {
	for _, dir := range RuleSetDirs {
		p := filepath.Join(dir, name+".srs")
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
	}
	return ""
}

// dnsRejects 为 DNS 层与路由层的拒绝条件, 由 Generate 一次算好传给 buildRouteRules/buildDNS,
// 避免两个 builder 各读一次磁盘。开关关闭时对应字段为空。
// 广告拦截 (ruleSets/suffix/full/keyword) 与 DNS 加固 (blockType65/dohDomains) 共用这组拒绝规则,
// 位置相同: 自定义规则之后、分流规则之前; DNS 层插在规则最前面。
type dnsRejects struct {
	ruleSets    []string // .srs 规则集 tag (内置 geosite-ads + 自定义来源)
	suffix      []string // domain_suffix: 设置里的自定义域名 + 文本来源的 domain:/裸域名
	full        []string // domain: 文本来源的 full:
	keyword     []string // domain_keyword: 文本来源的 keyword:
	blockType65 bool     // 禁用 HTTPS 记录 (Type 65/SVCB): 仅 DNS 层 (路由层无法按查询类型匹配)
	dohDomains  []string // 拦截 DoH 端点: 内置知名公共 DoH 服务商域名 (DNS 层 + 路由层 SNI)
	blockDoT    bool     // 拦截 DoT (853 端口): 仅路由层 (按目的端口匹配)
}

// dohBlockDomains 为内置的知名公共 DoH 服务商域名 (拦截 DoH 端点时使用):
// DNS 层拒绝解析 + 路由层按 SNI 拒绝连接, 迫使客户端走路由器 DNS。
// 用 domain_suffix 匹配 (含子域名)。自定义 DoH 域名可用广告拦截的自定义域名补充
// (同样 DNS 层 + 路由层拦截)。
var dohBlockDomains = []string{
	// Cloudflare
	"dns.cloudflare.com", "cloudflare-dns.com", "one.one.one.one", "chrome.cloudflare-dns.com",
	// Google
	"dns.google", "dns.google.com",
	// Quad9
	"dns.quad9.net", "dns9.quad9.net", "dns10.quad9.net", "dns11.quad9.net",
	// OpenDNS / Cisco
	"doh.opendns.com", "doh.sandbox.opendns.com",
	// AdGuard
	"dns.adguard.com", "dns.adguard-dns.com", "dns-unfiltered.adguard-dns.com", "dns-family.adguard-dns.com",
	// NextDNS / Control D
	"dns.nextdns.io", "dns.controld.com",
	// CleanBrowsing / Mullvad / LibreDNS
	"doh.cleanbrowsing.org", "dns.mullvad.net", "doh.mullvad.net", "doh.libredns.gr",
	// 其他常见公共 DoH
	"doh.applied-privacy.net", "doh.blahdns.com", "doh.nic.cz", "doh.powerdns.org",
	"dns.digitale-gesellschaft.ch", "doh.digitale-gesellschaft.ch",
	"dns.ffmuc.net", "doh.ffmuc.net", "doh.fi", "doh.tiarap.org",
	"common.dot.dns.yandex.net", "dns.alidns.com", "dot.360.cn",
	"doh.onedns.net", "doh.pub", "dot.pub", "ordns.he.net",
	"doh.ahadns.net", "basic.rethinkdns.com", "max.rethinkdns.com",
	"dns.decloudus.com", "dns.njalla.net", "dns.switch.ch", "doh.switch.ch",
	"doh.sunet.se", "public.dns.iij.jp",
	"doh.canadianshield.cira.ca", "private.canadianshield.cira.ca", "protected.canadianshield.cira.ca",
	"doh.keweon.center", "doh.dns.sb", "doh.securedns.eu", "doh.safedns.com",
}

// dohBlockRegexes 匹配被搜索域拼坏的 DoH 域名: 客户端把 doh.pub 与搜索域
// default 无点拼接成 doh.pubdefault 时, domain_suffix 匹配不上, 连接会经
// 代理反复重试不存在的域名 (服务端拨号失败, 日志刷 stream reset)。
// 正则要求 DoH 域名后紧跟非点后缀直到结尾, 不误伤 doh.pub.example.com
// 这类正常子域名结构 (那类由 domain_suffix 按原意处理)。
func dohBlockRegexes(domains []string) []string {
	regexes := make([]string, 0, len(domains))
	for _, d := range domains {
		regexes = append(regexes, `(^|\.)`+strings.ReplaceAll(d, ".", `\.`)+`[^.]+$`)
	}
	return regexes
}

// findCustomAdBlockText 在规则集目录里找 <tag>.txt (文本广告来源的规范化文件)。
func findCustomAdBlockText(tag string) string {
	for _, dir := range RuleSetDirs {
		p := filepath.Join(dir, tag+".txt")
		if st, err := os.Stat(p); err == nil && st.Size() > 0 {
			return p
		}
	}
	return ""
}

// loadAdBlockTextFile 读回规范化的文本广告来源; 读不到或解析失败返回空,
// 绝不因脏文件让配置生成失败。
func loadAdBlockTextFile(path string) (full, suffix, keyword []string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil
	}
	return updater.ParseAdBlockTextList(data)
}

// appendUnique 合并去重保序。
func appendUnique(dst, src []string) []string {
	seen := map[string]bool{}
	for _, d := range dst {
		seen[d] = true
	}
	for _, d := range src {
		if !seen[d] {
			seen[d] = true
			dst = append(dst, d)
		}
	}
	return dst
}

// EffectiveDNSMode 返回实际使用的 DNS 模式: 选了 MosDNS 但 MosDNS 没在跑时自动回退到内置分流, 避免全网断解析。
func EffectiveDNSMode(settings model.SystemSettings) model.DNSMode {
	switch settings.DNSMode {
	case model.DNSModeCustom:
		return model.DNSModeCustom
	case model.DNSModeMosDNS:
		port := settings.MosDNSPort
		if port <= 0 {
			port = 5335
		}
		if MosDNSAvailable(port) {
			return model.DNSModeMosDNS
		}
		return model.DNSModeSmart
	default:
		return model.DNSModeSmart
	}
}

func (g *Generator) GenerateSingboxConfig(settings model.SystemSettings, nodes []model.Node, groups ...[]model.OutboundGroup) (string, error) {
	var effectiveGroups []model.OutboundGroup
	if len(groups) > 0 && groups[0] != nil {
		effectiveGroups = groups[0]
	}

	ruleSets := []map[string]interface{}{}
	geositeCN, geoipCN := "", ""
	if settings.RoutingMode != "global" && settings.RoutingMode != "direct" {
		geositeCN = findRuleSet("geosite-cn")
		geoipCN = findRuleSet("geoip-cn")
	}
	if geositeCN != "" {
		ruleSets = append(ruleSets, map[string]interface{}{"type": "local", "tag": "geosite-cn", "format": "binary", "path": geositeCN})
	}
	if geoipCN != "" {
		ruleSets = append(ruleSets, map[string]interface{}{"type": "local", "tag": "geoip-cn", "format": "binary", "path": geoipCN})
	}
	// 广告拦截规则集: 开关打开且文件已下载才注册, 文件缺失时静默不启用 (后台会继续下载),
	// 绝不因规则集缺失让 sing-box 启动失败。内置规则集 + 自定义来源走同一条路:
	// 每个自定义来源按 URL 派生 tag (updater.CustomAdBlockTag); .srs 来源有文件才注册规则集,
	// .txt 来源有文件则解析出域名列表并入拒绝条件。
	rej := dnsRejects{}
	if settings.AdBlock {
		if p := findRuleSet("geosite-category-ads-all"); p != "" {
			ruleSets = append(ruleSets, map[string]interface{}{"type": "local", "tag": adsRuleSetTag, "format": "binary", "path": p})
			rej.ruleSets = append(rej.ruleSets, adsRuleSetTag)
		}
		rej.suffix = cleanRuleList(settings.AdBlockCustomDomains)
		for _, raw := range settings.AdBlockSources {
			tag := updater.CustomAdBlockTag(raw)
			if updater.IsAdBlockTextSource(raw) {
				if p := findCustomAdBlockText(tag); p != "" {
					f, s, k := loadAdBlockTextFile(p)
					rej.full = appendUnique(rej.full, f)
					rej.suffix = appendUnique(rej.suffix, s)
					rej.keyword = appendUnique(rej.keyword, k)
				}
			} else if p := findRuleSet(tag); p != "" {
				ruleSets = append(ruleSets, map[string]interface{}{"type": "local", "tag": tag, "format": "binary", "path": p})
				rej.ruleSets = append(rej.ruleSets, tag)
			}
		}
	}
	// 远程规则集 (用户 .srs): 本地下载后以 local 注册, 文件缺失静默跳过 (后台继续下载),
	// 不用 sing-box remote 类型: 首次下载失败会让核心启动失败。
	for _, rs := range ParseRemoteRuleSets(settings.RemoteRuleSets) {
		if p := findRuleSet(rs.Tag); p != "" {
			ruleSets = append(ruleSets, map[string]interface{}{"type": "local", "tag": rs.Tag, "format": "binary", "path": p})
		}
	}
	// DNS 加固开关与广告拦截相互独立: 不开广告拦截也能单独启用。
	if settings.BlockType65 {
		rej.blockType65 = true
	}
	if settings.BlockDoH {
		rej.dohDomains = dohBlockDomains
	}
	if settings.BlockDoT {
		rej.blockDoT = true
	}

	route := map[string]interface{}{
		"default_domain_resolver": dnsDirectTag,
		// auto_route 下必须开启: sing-box 自身出站绑定到物理默认网卡 (pppoe-wan/wan),
		// 否则节点连接和 dns-direct 查询会被路由回 tun0 形成自环, 表现为"开了就断网"
		"auto_detect_interface": true,
		"final":                 finalOutbound(settings),
		"rules":                 g.buildRouteRules(settings, nodes, EffectiveDNSMode(settings), geositeCN != "", geoipCN != "", rej, settings.FakeIP),
	}
	if len(ruleSets) > 0 {
		route["rule_set"] = ruleSets
	}

	cfg := map[string]interface{}{
		"log": map[string]interface{}{
			// info 级别每条连接都会打日志, 在路由器上浪费 CPU 与内存
			"level":     "warn",
			"timestamp": true,
		},
		"experimental": g.buildExperimental(settings),
		"endpoints":    buildEndpoints(settings, nodes),
		"dns":          g.buildDNS(settings, geositeCN != "", rej, settings.FakeIP),
		"inbounds": append([]map[string]interface{}{
			primaryInbound(settings),
			{
				// 给 MosDNS 用的 socks5 入口: MosDNS 国外上游 (DoH/DoT/TCP) 经此走代理, 强制走 proxy 不受分流影响
				"type":        "socks",
				"tag":         mosdnsInTag,
				"listen":      "127.0.0.1",
				"listen_port": MosDNSSocksPort,
			},
			{
				"type":        "mixed",
				"tag":         "mixed-in",
				"listen":      "127.0.0.1",
				"listen_port": 2080,
			},
		}, optionalInbounds(settings)...),
		"outbounds": g.buildOutbounds(settings, nodes, effectiveGroups),
		"route":     route,
	}
	if eps, _ := cfg["endpoints"].([]map[string]interface{}); len(eps) == 0 {
		delete(cfg, "endpoints")
	}
	if settings.AcmeActive() {
		provider := map[string]interface{}{
			"type":           "acme",
			"tag":            "acme",
			"domain":         []string{settings.AcmeDomain},
			"data_directory": "/etc/aerowrt/acme",
		}
		if settings.AcmeEmail != "" {
			provider["email"] = settings.AcmeEmail
		}
		provider["dns01_challenge"] = map[string]interface{}{
			"provider":  "cloudflare",
			"api_token": settings.AcmeDnsToken,
		}
		cfg["certificate_providers"] = []map[string]interface{}{provider}
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// primaryInbound 主入站: TUN (默认) 或 TProxy (nft 劫持, 内核协议栈, CPU 更低)。
// TProxy 的 nft 劫持规则由 Supervisor 维护 (tproxy.go), 这里只生成监听入站。
func primaryInbound(settings model.SystemSettings) map[string]interface{} {
	if settings.InboundMode == "tproxy" {
		return map[string]interface{}{
			"type":        "tproxy",
			"tag":         "tproxy-in",
			"listen":      "::",
			"listen_port": TProxyPort,
		}
	}
	mtu := settings.TunMTU
	if mtu <= 0 {
		mtu = 1400
	}
	stack := settings.TunStack
	if stack != "system" && stack != "gvisor" {
		stack = "mixed"
	}
	return map[string]interface{}{
		"type":           "tun",
		"tag":            "tun-in",
		"interface_name": "tun0",
		// 必须同时配 IPv6 地址, 否则 auto_route 只接管 IPv4, IPv6 流量绕过代理直连
		"address":      []string{tunAddr, tunAddr6},
		"mtu":          mtu,
		"auto_route":   true,
		"strict_route": false,
		// mixed 栈: TCP 走 system 栈, UDP 走 gvisor; 路由器上 CPU 与内存占用最低
		"stack": stack,
		"route_exclude_address": []string{
			"192.168.0.0/16",
			"10.0.0.0/8",
			"172.16.0.0/12",
			"127.0.0.0/8",
			"100.64.0.0/10",
			"169.254.0.0/16",
			"224.0.0.0/4",
			"::1/128",
			"fc00::/7",
			"fe80::/10",
			"ff00::/8",
			// Bootstrap DNS 直连上游必须绕过 TUN: auto_detect_interface 在个别
			// 路由器上取不到正确 WAN 口时, dns-direct 到 223.5.5.5 的查询会被
			// 路由回 tun0 自环, 表现为 Smart 模式下 DNS 全 REFUSED (直连
			// nslookup 223.5.5.5 能通, 经 sing-box 就 REFUSED)。把上游 IP
			// 排除在 TUN 之外, 查询强制走物理口直出, 不依赖接口探测。
			"223.5.5.5/32",
			"223.6.6.6/32",
			"1.1.1.1/32",
			"8.8.8.8/32",
		},
	}
}

func tlsBlock(n model.Node, sni string) map[string]interface{} {
	t := map[string]interface{}{
		"enabled":     true,
		"server_name": sni,
	}
	if n.Insecure {
		t["insecure"] = true
	}
	if len(n.ALPN) > 0 {
		t["alpn"] = n.ALPN
	}
	if n.Fingerprint != "" {
		t["utls"] = map[string]interface{}{"enabled": true, "fingerprint": n.Fingerprint}
	}
	return t
}

func transportBlock(n model.Node, sni string) map[string]interface{} {
	host := n.Host
	if host == "" {
		host = sni
	}
	switch n.Network {
	case "ws":
		path := n.Path
		if path == "" {
			path = "/"
		}
		t := map[string]interface{}{"type": "ws"}
		// v2rayN/Xray 习惯把 0-RTT 早期数据写进路径 (如 /ws?ed=2048), sing-box 不解析这种写法,
		// 会把 "?ed=2048" 原样发给服务端导致路径不匹配 (HTTP 404), 这里拆成 sing-box 的专用字段。
		path, ed, edHeader := splitEarlyData(path)
		t["path"] = path
		if ed > 0 {
			t["max_early_data"] = ed
			t["early_data_header_name"] = edHeader
		}
		if host != "" {
			t["headers"] = map[string]string{"Host": host}
		}
		return t
	case "grpc":
		return map[string]interface{}{"type": "grpc", "service_name": n.Path}
	case "xhttp", "splithttp":
		// fork 内核原生 XHTTP 传输; host/path/mode/ALPN 原样透传不改
		// (CDN 节点 ALPN h2,http/1.1 + mode auto 是唯一能通的组合)
		t := map[string]interface{}{"type": "xhttp"}
		if host != "" {
			t["host"] = host
		}
		if n.Path != "" {
			t["path"] = n.Path
		}
		if n.Mode != "" {
			t["mode"] = n.Mode
		}
		return t
	case "httpupgrade":
		t := map[string]interface{}{"type": "httpupgrade", "path": n.Path}
		if host != "" {
			t["host"] = host
		}
		return t
	case "http", "h2":
		t := map[string]interface{}{"type": "http", "path": n.Path}
		if host != "" {
			t["host"] = []string{host}
		}
		return t
	}
	return nil
}

func (g *Generator) buildOutbounds(settings model.SystemSettings, nodes []model.Node, groups []model.OutboundGroup) []map[string]interface{} {
	directOutbound := map[string]interface{}{"type": "direct", "tag": "direct"}
	// direct 出站明确绑物理 WAN 口: auto_detect_interface 在 TUN auto_route
	// 已改写路由表后可能拿到 tun0, 导致直连流量 (含 dns-direct 查询) 进 TUN
	// 自环、Smart 模式 DNS 全 REFUSED。配置生成时路由表尚未被改写, 此时读到
	// 的默认口 (如 pppoe-wan) 可靠；读不到则不设, 退化为自动探测。
	// IPv6 默认路由走的是另一张网卡时 (如 IPv4 走 pppoe-wan、IPv6 走 wan), 绑 IPv4 的口会让
	// IPv6 直连全部超时, 此时不绑, 交给 auto_detect_interface 按地址族分别选口。
	if iface := defaultInterface(); iface != "" {
		if v6 := defaultInterface6(); v6 == "" || v6 == iface {
			directOutbound["bind_interface"] = iface
		}
	}
	outbounds := []map[string]interface{}{
		directOutbound,
	}

	// 标签唯一性处理，避免因重复标签导致 sing-box 解析失败; 保留字也要避开
	usedTags := reservedTags()
	// 剔除参数不合法的节点 (如 Reality 公钥错误), 单个坏节点不能拖垮整个核心
	processedNodes := validNodes(nodes, true)
	xrayPorts := XraySidecarPorts(settings, nodes)
	tsubasaPorts := TsubasaSidecarPorts(settings, nodes)
	nodeTagMap := assignNodeTags(processedNodes, usedTags)
	for i := range processedNodes {
		processedNodes[i].Tag = nodeTagMap[processedNodes[i].ID]
	}

	for _, n := range processedNodes {
		ob := map[string]interface{}{
			"tag":         n.Tag,
			"server":      n.Server,
			"server_port": n.Port,
		}

		if n.ChainNode != "" && n.ChainNode != n.ID {
			if parentTag, exists := nodeTagMap[n.ChainNode]; exists && parentTag != n.Tag {
				ob["detour"] = parentTag
			}
		}

		if n.Protocol == model.ProtocolWireGuard {
			continue // endpoint 已生成, tag 进 selector 即可
		}
		sni := n.SNI
		if sni == "" {
			sni = n.Server
		}

		if port, ok := xrayPorts[n.ID]; ok {
			// 走 xray 核心 sidecar: sing-box 以 socks 转发 (含 UDP)
			outbounds = append(outbounds, map[string]interface{}{
				"tag":         n.Tag,
				"type":        "socks",
				"server":      "127.0.0.1",
				"server_port": port,
				"version":     "5",
			})
			continue
		}
		if n.Protocol == model.ProtocolTsubasa {
			if port, ok := tsubasaPorts[n.ID]; ok {
				// 回退模式: 经 yamabiko sidecar 本地 socks 转发
				outbounds = append(outbounds, map[string]interface{}{
					"tag":         n.Tag,
					"type":        "socks",
					"server":      "127.0.0.1",
					"server_port": port,
					"version":     "5",
				})
			} else if settings.SidecarFallback {
				// 回退模式无 yamabiko 二进制/链式/via/also/ports 时明确阻断, 不静默失败
				reason := tsubasaBlockReason(n)
				if reason == "" {
					reason = "未安装 yamabiko 客户端 (/usr/bin/yamabiko)"
				}
				log.Printf("[WARN] tsubasa 节点 %q 已阻断: %s", n.Tag, reason)
				outbounds = append(outbounds, map[string]interface{}{"tag": n.Tag, "type": "block"})
			} else if reason := tsubasaNativeBlockReason(n); reason != "" {
				log.Printf("[WARN] tsubasa 节点 %q 已阻断: %s", n.Tag, reason)
				outbounds = append(outbounds, map[string]interface{}{"tag": n.Tag, "type": "block"})
			} else {
				// 原生模式 (默认): fork 内核 tsubasa outbound
				outbounds = append(outbounds, tsubasaNativeOutbound(n))
			}
			continue
		}
		if n.IsXHTTP() && settings.SidecarFallback {
			// 回退模式无 xray 核心/链式节点时明确阻断, 不生成跑不了的配置;
			// 原生模式走下方 transportBlock 的 xhttp 传输
			log.Printf("[WARN] xhttp 节点 %q 未走 xray sidecar (未装 xray 或链式节点), 回退模式下该节点已阻断", n.Tag)
			outbounds = append(outbounds, map[string]interface{}{"tag": n.Tag, "type": "block"})
			continue
		}

		switch n.Protocol {
		case model.ProtocolVLESS:
			ob["type"] = "vless"
			ob["uuid"] = n.UUID
			if n.Flow != "" {
				ob["flow"] = n.Flow
			}
			if n.Security == "reality" || n.PublicKey != "" {
				t := tlsBlock(n, sni)
				t["reality"] = map[string]interface{}{
					"enabled":    true,
					"public_key": n.PublicKey,
					"short_id":   n.ShortID,
				}
				// reality 必须启用 uTLS
				fp := n.Fingerprint
				if fp == "" {
					fp = "chrome"
				}
				t["utls"] = map[string]interface{}{"enabled": true, "fingerprint": fp}
				ob["tls"] = t
			} else if n.Security == "tls" {
				ob["tls"] = tlsBlock(n, sni)
			}
			if tr := transportBlock(n, sni); tr != nil {
				ob["transport"] = tr
			}

		case model.ProtocolTrojan:
			ob["type"] = "trojan"
			ob["password"] = n.Password
			ob["tls"] = tlsBlock(n, sni)
			if tr := transportBlock(n, sni); tr != nil {
				ob["transport"] = tr
			}

		case model.ProtocolVMess:
			ob["type"] = "vmess"
			ob["uuid"] = n.UUID
			// VMess 加密方式: 订阅里 scy=aes-128-gcm 时必须原样传给 sing-box,
			// 之前硬编码 auto, 部分只认指定加密的服务端 (如 ArgoX) 会握手失败
			if n.Cipher != "" {
				ob["security"] = n.Cipher
			} else {
				ob["security"] = "auto"
			}
			if n.Security == "tls" {
				ob["tls"] = tlsBlock(n, sni)
			}
			if tr := transportBlock(n, sni); tr != nil {
				ob["transport"] = tr
			}

		case model.ProtocolHysteria2:
			// 原生模式走 sing-box 内置 HY2; 回退模式正常 HY2 已在上方经
			// xray sidecar socks 转发, 走到这里的是带 obfs / 链式 / 未装 xray 的
			if n.PinSHA256 != "" && !settings.SidecarFallback {
				// pinSHA256 是证书指纹 (xray pinnedPeerCertSha256), sing-box 的
				// certificate_public_key_sha256 是 SPKI 指纹, 两者不可互换;
				// 原生模式靠 insecure 跳过校验连通, pin 不生效, 明确提示不静默
				log.Printf("[WARN] HY2 节点 %q 带 pinSHA256: 原生模式 pin 不生效 (insecure 跳过校验), 需要 pin 校验请开 sidecar 回退模式", n.Tag)
			}
			ob["type"] = "hysteria2"
			ob["password"] = n.Password
			t := tlsBlock(n, sni)
			delete(t, "utls") // QUIC 不支持 uTLS 指纹
			// HY2 必需开跳过证书验证才通 (自签证书): 最后一道兜底, 即使存量节点
			// Insecure 字段是 false, 生成的配置也跳过校验, 避免 x509 unknown authority
			t["insecure"] = true
			ob["tls"] = t
			// 带宽填了才启用 Brutal; 不填走 BBR, 丢包线路上速度差很多 (PassWall 的 hysteria 核心默认带带宽)
			if n.UpMbps > 0 {
				ob["up_mbps"] = n.UpMbps
			}
			if n.DownMbps > 0 {
				ob["down_mbps"] = n.DownMbps
			}
			if n.Obfs != "" && n.ObfsPassword != "" {
				ob["obfs"] = map[string]interface{}{"type": n.Obfs, "password": n.ObfsPassword}
			}
			if ports := splitList(n.ServerPorts); len(ports) > 0 {
				// sing-box 端口范围用冒号 (40000:50000), 机场链接 mport 用连字符, 必须转换,
				// 否则内核 FATAL bad port range 直接起不来 (2026-12-12 实机)
				for i, pr := range ports {
					ports[i] = strings.ReplaceAll(pr, "-", ":")
				}
				ob["server_ports"] = ports
				if n.HopInterval != "" {
					// 用户常填纯数字 30, sing-box 要 duration 30s, 缺单位内核 FATAL 拒绝整份配置
					hop := strings.TrimSpace(n.HopInterval)
					if _, err := strconv.Atoi(hop); err == nil {
						hop += "s"
					}
					ob["hop_interval"] = hop
				}
			}

		case model.ProtocolTUIC:
			ob["type"] = "tuic"
			ob["uuid"] = n.UUID
			ob["password"] = n.Password
			if n.Congestion != "" {
				ob["congestion_control"] = n.Congestion
			}
			if n.UDPRelayMode != "" {
				ob["udp_relay_mode"] = n.UDPRelayMode
			}
			if n.ZeroRTT {
				ob["zero_rtt_handshake"] = true
			}
			t := tlsBlock(n, sni)
			delete(t, "utls") // QUIC 不支持 uTLS 指纹
			if len(n.ALPN) == 0 {
				t["alpn"] = []string{"h3"}
			}
			ob["tls"] = t

		case model.ProtocolAnyTLS:
			ob["type"] = "anytls"
			ob["password"] = n.Password
			ob["tls"] = tlsBlock(n, sni)

		case model.ProtocolSocks:
			ob["type"] = "socks"
			ob["version"] = "5"
			if n.Username != "" {
				ob["username"] = n.Username
			}
			if n.Password != "" {
				ob["password"] = n.Password
			}
			if n.DisableUDP {
				ob["network"] = "tcp"
			}

		case model.ProtocolSS:
			ob["type"] = "shadowsocks"
			ob["password"] = n.Password
			method := n.Method
			if method == "" {
				method = "aes-128-gcm"
			}
			ob["method"] = method
			if n.Plugin != "" {
				ob["plugin"] = n.Plugin
			}
			if n.PluginOpts != "" {
				ob["plugin_opts"] = n.PluginOpts
			}

		default:
			ob["type"] = "vless"
			ob["uuid"] = n.UUID
		}
		outbounds = append(outbounds, ob)
	}

	allTags := make([]string, 0, len(processedNodes))
	for _, n := range processedNodes {
		allTags = append(allTags, n.Tag)
	}

	// 与 pinger.NormalizeTestURL 一致: http 升 https (核心 delay 接口对
	// http 参数改测 gstatic), 非 http(s) 回落 https cp.cloudflare.com
	testURL := strings.TrimSpace(settings.TestURL)
	if strings.HasPrefix(testURL, "http://") {
		testURL = "https://" + strings.TrimPrefix(testURL, "http://")
	} else if !strings.HasPrefix(testURL, "https://") {
		testURL = "https://cp.cloudflare.com/generate_204"
	}
	intervalMins := settings.UrlTestIntervalMins
	if intervalMins <= 0 {
		intervalMins = 10
	}

	// 自动测速优选分组 (auto-best)
	if len(allTags) > 0 {
		outbounds = append(outbounds, map[string]interface{}{
			"type":      "urltest",
			"tag":       "auto-best",
			"outbounds": allTags,
			"url":       testURL,
			"interval":  fmt.Sprintf("%dm", intervalMins),
			"tolerance": 50,
		})
	}

	// 用户自定义出站分组: 只有成功生成的分组才能被主 selector 引用, 否则 sing-box 报 outbound not found
	groupTags := []string{}
	for _, grp := range groups {
		if strings.TrimSpace(grp.Tag) == "" {
			continue
		}
		perGroupTags := make([]string, 0, len(grp.Nodes))
		for _, nid := range grp.Nodes {
			if tag, ok := nodeTagMap[nid]; ok {
				perGroupTags = append(perGroupTags, tag)
			}
		}
		if len(perGroupTags) == 0 {
			continue
		}
		grpTag := "group-" + strings.TrimSpace(grp.Tag)
		if _, dup := usedTags[grpTag]; dup {
			continue
		}
		usedTags[grpTag] = 1
		interval := grp.Interval
		if interval <= 0 {
			interval = 300
		}
		tolerance := grp.Tolerance
		if tolerance <= 0 {
			tolerance = 50
		}
		switch grp.Type {
		case model.GroupTypeSelector:
			ob := map[string]interface{}{
				"type":      "selector",
				"tag":       grpTag,
				"outbounds": perGroupTags,
			}
			if tag, ok := nodeTagMap[grp.Selected]; ok && grp.Selected != "" {
				ob["default"] = tag
			}
			outbounds = append(outbounds, ob)
		case model.GroupTypeFailover:
			// sing-box 没有 failover, 用极高容差的 urltest 近似: 当前节点不挂就不切换
			outbounds = append(outbounds, map[string]interface{}{
				"type":      "urltest",
				"tag":       grpTag,
				"outbounds": perGroupTags,
				"url":       testURL,
				"interval":  fmt.Sprintf("%ds", interval),
				"tolerance": 5000,
			})
		default:
			// urltest 与 loadbalance (sing-box 无 loadbalance 出站, 统一按 urltest 处理)
			outbounds = append(outbounds, map[string]interface{}{
				"type":      "urltest",
				"tag":       grpTag,
				"outbounds": perGroupTags,
				"url":       testURL,
				"interval":  fmt.Sprintf("%ds", interval),
				"tolerance": tolerance,
			})
		}
		groupTags = append(groupTags, grpTag)
	}

	proxyOutbounds := make([]string, 0, len(allTags)+len(groupTags)+2)
	if len(allTags) > 0 {
		proxyOutbounds = append(proxyOutbounds, "auto-best")
	}
	proxyOutbounds = append(proxyOutbounds, groupTags...)
	proxyOutbounds = append(proxyOutbounds, allTags...)
	if len(proxyOutbounds) == 0 {
		proxyOutbounds = append(proxyOutbounds, "direct")
	}

	defaultTag := proxyOutbounds[0]
	if len(allTags) > 0 {
		defaultTag = allTags[0]
		if mappedTag, ok := nodeTagMap[settings.ActiveNodeID]; ok {
			defaultTag = mappedTag
		}
		if settings.StrategyMode == "urltest" || settings.ActiveNodeID == "auto" {
			defaultTag = "auto-best"
		}
	}
	if settings.ActiveGroup != "" {
		for _, gt := range groupTags {
			if gt == "group-"+settings.ActiveGroup || gt == settings.ActiveGroup {
				defaultTag = gt
			}
		}
	}

	outbounds = append(outbounds, map[string]interface{}{
		"type":      "selector",
		"tag":       "proxy",
		"outbounds": proxyOutbounds,
		"default":   defaultTag,
	})

	return outbounds
}

const mosdnsInTag = "mosdns-in"

// adgInboundTag 为供其他设备上的 AdGuard Home 做上游的 DNS 入口
const adgInboundTag = "dns-adg"

// adgPortEnabled 返回 ADG 上游端口是否生效: 0 为关闭; 53 已被 dnsmasq 占用, 绝不监听。
func adgPortEnabled(settings model.SystemSettings) bool {
	return settings.AdgPort > 0 && settings.AdgPort != 53
}

// adgInbound 生成供 AdGuard Home 做上游的 DNS 入口: direct 入站同时收 TCP/UDP,
// 查询由路由层的 hijack-dns 接到 sing-box DNS (走当前 DNS 模式: MosDNS/smart/custom)。
// 未开启时返回空, 不改变现有入站列表。
func adgInbound(settings model.SystemSettings) []map[string]interface{} {
	if !adgPortEnabled(settings) {
		return nil
	}
	return []map[string]interface{}{
		{
			"type":        "direct",
			"tag":         adgInboundTag,
			"listen":      "0.0.0.0",
			"listen_port": settings.AdgPort,
		},
	}
}

// dotInboundTag 为供 NAS 反代转发明文 DNS (解密后的 DoT) 的入口
const dotInboundTag = "dns-dot"

// dotPortEnabled 返回 DoT 入口端口是否生效: 0 为关闭; 53 (dnsmasq)、MosDNS 监听端口、
// ADG 上游端口都绝不监听 (抢了会让对应服务起不来或端口冲突)。
func dotPortEnabled(settings model.SystemSettings) bool {
	if settings.DotPort <= 0 || settings.DotPort == 53 {
		return false
	}
	mosPort := settings.MosDNSPort
	if mosPort <= 0 {
		mosPort = 5335
	}
	if settings.DotPort == mosPort || settings.DotPort == settings.AdgPort {
		return false
	}
	return true
}

// dotInbound 生成 DoT 入口: direct 入站仅收 TCP (NAS 反代转发的是解密后的 DoT, 走 TCP),
// 查询由路由层的 hijack-dns 接到 sing-box DNS (走当前 DNS 模式: MosDNS/smart/custom)。
// 未开启或端口冲突时返回空, 不改变现有入站列表。
func dotInbound(settings model.SystemSettings) []map[string]interface{} {
	if settings.AcmeActive() && settings.DotPort <= 0 {
		return []map[string]interface{}{{
			"type": "direct", "tag": dotInboundTag, "listen": "127.0.0.1", "listen_port": 8853, "network": "tcp",
		}}
	}
	if settings.DotPort > 0 && !dotPortEnabled(settings) {
		log.Printf("[WARN] DoT 入口端口 %d 与 53/MosDNS/ADG 端口冲突, 已忽略", settings.DotPort)
		return nil
	}
	if !dotPortEnabled(settings) {
		return nil
	}
	return []map[string]interface{}{
		{
			"type":        "direct",
			"tag":         dotInboundTag,
			"listen":      "0.0.0.0",
			"listen_port": settings.DotPort,
			"network":     "tcp",
		},
	}
}

// dnsmasqInbound 生成 dnsmasq 转发目标 DNS 入口 (仅 DNSHijack 开关打开时):
// direct 入站同时收 TCP/UDP, 只监听 127.0.0.1 (dnsmasq 在本机转发),
// 查询由路由层的 hijack-dns 接到 sing-box DNS (走当前 DNS 模式: MosDNS/smart/custom)。
// MosDNS 模式下 dnsmasq -> AeroWrt -> MosDNS, 与 MosDNS 共存。
// 未开启时返回空, 不改变现有入站列表。
func dnsmasqInbound(settings model.SystemSettings) []map[string]interface{} {
	if !DNSForwardEnabled(settings) {
		return nil
	}
	return []map[string]interface{}{
		{
			"type":        "direct",
			"tag":         dnsmasq.ForwardTag,
			"listen":      "127.0.0.1",
			"listen_port": dnsmasq.ForwardPort,
		},
	}
}

// DNSForwardEnabled 返回是否让 dnsmasq 把本地查询转发到 AeroWrt (127.0.0.1:5354)。
// 用户打开 DNS 转发开关时当然要转; 此外, 只要实际 DNS 模式不是 MosDNS (选了 Smart/自定义,
// 或选了 MosDNS 但它没在跑) 就强制转发:
// LAN 设备的 DNS 都发给路由器上的 dnsmasq, 而 dnsmasq 的上游常常还指着 MosDNS
// (127.0.0.1#5335, 由 luci-app-mosdns 的 DNS 重定向或手动设置写入)。MosDNS 一关,
// dnsmasq 就无处转发, 全网解析失败 (REFUSED/超时), 表现为"不开 MosDNS 就上不了网"——
// sing-box 的 Smart DNS 根本收不到这些查询。强制转发后 dnsmasq 直接问 sing-box,
// 不再依赖 dnsmasq 原来的上游, 也不依赖本机 DNS 包经 TUN 被劫持。
func DNSForwardEnabled(settings model.SystemSettings) bool {
	return settings.DNSHijack || EffectiveDNSMode(settings) != model.DNSModeMosDNS
}

// optionalInbounds 合并所有可选的 direct DNS 入站 (ADG 上游 / DoT 入口 / dnsmasq 转发)。
func optionalInbounds(settings model.SystemSettings) []map[string]interface{} {
	out := []map[string]interface{}{}
	out = append(out, adgInbound(settings)...)
	out = append(out, dotInbound(settings)...)
	out = append(out, dnsmasqInbound(settings)...)
	out = append(out, acmeDotInbound(settings)...)
	return out
}

// acmeDotInbound: ACME 开启时 DoT 853 由 sing-box 终止 TLS (证书自动申请/续期),
// 解密后转发到本地明文 DNS 入口 (DotPort, 未设时 8853 并自动生成对应 dns-dot 入站)。
func acmeDotInbound(settings model.SystemSettings) []map[string]interface{} {
	if !settings.AcmeActive() {
		return nil
	}
	backend := settings.DotPort
	if backend <= 0 {
		backend = 8853
	}
	return []map[string]interface{}{{
		"type":             "direct",
		"tag":              "dot-acme",
		"listen":           "::",
		"listen_port":      853,
		"override_address": "127.0.0.1",
		"override_port":    backend,
		"tls": map[string]interface{}{
			"enabled":              true,
			"server_name":          settings.AcmeDomain,
			"alpn":                 []string{"dot"},
			"certificate_provider": "acme",
		},
	}}
}

// MosDNSSocksPort 为提供给 MosDNS 国外上游使用的本地 socks5 端口
var MosDNSSocksPort = 1080

// tunAddr 为 TUN 网卡地址; 路由器本机进程 (如 MosDNS) 发出、被 auto_route 送进 TUN 的包以它为源地址
const tunAddr = "172.19.0.1/30"

// tunAddr6 为 TUN 网卡 IPv6 地址 (ULA), 作用同 tunAddr
const tunAddr6 = "fdfe:dcba:9876::1/126"

func (g *Generator) buildRouteRules(settings model.SystemSettings, nodes []model.Node, dnsMode model.DNSMode, hasGeosite, hasGeoip bool, rej dnsRejects, fakeIP bool) []map[string]interface{} {
	// 只按"源端口"放行路由器自身服务的回包 (LuCI/SSH/控制台被外网访问时)。
	// 注意不能按目的端口放行 80/443: 那样所有网页流量都会直连, 代理形同虚设。
	srcPorts := []int{22, 80, 443}
	if settings.HttpPort > 0 {
		srcPorts = append(srcPorts, settings.HttpPort)
	}
	// 自动过滤: 本机正在监听的 TCP 端口 (LuCI、反代 nginx/caddy、其他 WebUI) 的回包直连,
	// 自定义管理端口、反代端口不用手动填; 读不到监听列表时静默退化为手动设置。
	autoPorts := listeningTCPPorts()
	if len(autoPorts) > 0 {
		log.Printf("[INFO] 本机监听端口自动直连: %v", autoPorts)
	}
	srcPorts = append(srcPorts, autoPorts...)
	// 端口转发自动过滤: 反代装在 NAS 等其他设备上时, 其端口不在本机监听列表里,
	// 但防火墙 redirect 的 dest_port 就是它的监听端口, 回包源端口正是它, 同样直连。
	fwdPorts := forwardedServicePorts()
	if len(fwdPorts) > 0 {
		log.Printf("[INFO] 端口转发服务端口自动直连: %v", fwdPorts)
	}
	srcPorts = append(srcPorts, fwdPorts...)
	// 手动补充: 服务尚未启动、或端口当时未监听时用 (如 LuCI 自定义管理端口)
	srcPorts = append(srcPorts, parseLocalPorts(settings.LocalServicePorts)...)
	srcPorts = dedupeInts(srcPorts)

	// 本机发出、经 TUN 的 DNS 包 (源地址为 TUN 地址) 不劫持, 所有模式一致:
	//   - MosDNS 模式: MosDNS 自己的上游查询若被劫持回 sing-box, 会 sing-box -> MosDNS -> sing-box 无限循环;
	//   - Smart/自定义模式: dnsmasq 已强制转发到 sing-box (DNSForwardEnabled), 本机 DNS 不需要再靠 TUN 劫持;
	//     sing-box 自己的 dns-direct 查询万一漏进 TUN, 劫持回来就是自环 (全网解析超时)。
	// 这些查询按普通流量走路由: 国内上游 (geoip-cn) 直连, 海外上游经代理。LAN 设备直接发往外部 DNS 的查询照常劫持。
	hijack := map[string]interface{}{
		"type": "logical",
		"mode": "and",
		"rules": []map[string]interface{}{
			{"protocol": "dns"},
			{"source_ip_cidr": []string{tunAddr, tunAddr6}, "invert": true},
		},
		"action": "hijack-dns",
	}
	_ = dnsMode
	rules := []map[string]interface{}{}
	// HY2 sidecar (hysteria 本机进程) 发往节点的流量必须直连: 放在 sniff 之前,
	// 不嗅探、不被「拒绝 QUIC」误伤、不落入 fakeip/final 代理 (TUN 下会套娃或自环)
	sidecarCIDRs := xraySidecarDirectCIDRs(settings, nodes)
	sidecarCIDRs = append(sidecarCIDRs, tsubasaDirectCIDRs(nodes)...)
	if len(sidecarCIDRs) > 0 {
		rules = append(rules, map[string]interface{}{"ip_cidr": sidecarCIDRs, "outbound": "direct"})
	}
	rules = append(rules, map[string]interface{}{"action": "sniff"})
	if adgPortEnabled(settings) {
		// AdGuard Home 上游入口的查询明确走 hijack-dns (不依赖通用 DNS 劫持规则)。
		rules = append(rules, map[string]interface{}{"inbound": []string{adgInboundTag}, "action": "hijack-dns"})
	}
	if dotPortEnabled(settings) {
		// DoT 入口 (NAS 反代解密后的 DoT 转发) 的查询明确走 hijack-dns (不依赖通用 DNS 劫持规则)。
		rules = append(rules, map[string]interface{}{"inbound": []string{dotInboundTag}, "action": "hijack-dns"})
	}
	// dnsmasq 转发入口的查询明确走 hijack-dns (不依赖通用 DNS 劫持规则)。
	if DNSForwardEnabled(settings) {
		rules = append(rules, map[string]interface{}{"inbound": []string{dnsmasq.ForwardTag}, "action": "hijack-dns"})
	}
	if settings.TsEnabled {
		// Tailscale 地址段走 endpoint (必须排在 ip_is_private 直连之前, 100.64/10 属私有段)
		rules = append(rules, map[string]interface{}{
			"ip_cidr":  []string{"100.64.0.0/10", "fd7a:115c:a1e0::/48"},
			"outbound": "ts-ep",
		})
	}
	rules = append(rules,
		hijack,
		map[string]interface{}{"inbound": []string{mosdnsInTag}, "outbound": finalOutbound(settings)},
		map[string]interface{}{"ip_is_private": true, "outbound": "direct"},
		map[string]interface{}{"source_port": srcPorts, "outbound": "direct"},
	)

	// 按设备分流 (源 IP): 优先级高于域名/IP 段规则, 设备级意图最明确
	if ips := normalizeSourceCIDRs(settings.DeviceDirectIPs); len(ips) > 0 {
		rules = append(rules, map[string]interface{}{"source_ip_cidr": ips, "outbound": "direct"})
	}
	if ips := normalizeSourceCIDRs(settings.DeviceProxyIPs); len(ips) > 0 {
		rules = append(rules, map[string]interface{}{"source_ip_cidr": ips, "outbound": "proxy"})
	}
	if directDomains := normalizeDomainList(settings.DirectDomains); len(directDomains) > 0 {
		rules = append(rules, map[string]interface{}{"domain_suffix": directDomains, "outbound": "direct"})
	}
	if directIPs := cleanRuleList(settings.DirectIPs); len(directIPs) > 0 {
		rules = append(rules, map[string]interface{}{"ip_cidr": directIPs, "outbound": "direct"})
	}
	if proxyDomains := normalizeDomainList(settings.ProxyDomains); len(proxyDomains) > 0 {
		rules = append(rules, map[string]interface{}{"domain_suffix": proxyDomains, "outbound": "proxy"})
	}
	if proxyIPs := cleanRuleList(settings.ProxyIPs); len(proxyIPs) > 0 {
		rules = append(rules, map[string]interface{}{"ip_cidr": proxyIPs, "outbound": "proxy"})
	}
	// 远程规则集分流 (文件已下载才生效, 与注册条件一致)
	for _, rs := range ParseRemoteRuleSets(settings.RemoteRuleSets) {
		if findRuleSet(rs.Tag) != "" {
			rules = append(rules, map[string]interface{}{"rule_set": []string{rs.Tag}, "outbound": rs.Outbound})
		}
	}
	// 按协议分流 (sniff 识别): BT 直连省代理流量; 拒绝 QUIC 迫使回落 TCP
	if settings.BtDirect {
		rules = append(rules, map[string]interface{}{"protocol": []string{"bittorrent"}, "outbound": "direct"})
	}
	if settings.QuicReject {
		rules = append(rules, map[string]interface{}{"protocol": []string{"quic"}, "action": "reject", "no_drop": true})
	}

	if len(rej.ruleSets) > 0 {
		// 广告拦截 (内置 + 自定义来源规则集): 放在自定义规则之后 (用户显式规则优先)、分流规则之前;
		// no_drop: 避免触发 50 次/30 秒后自动改静默丢弃, 广告拦截要稳定拒绝而不是时有时无。
		rules = append(rules, map[string]interface{}{"rule_set": rej.ruleSets, "action": "reject", "no_drop": true})
	}
	// 广告拦截自定义域名与文本来源域名: 与规则集同位置拦截。
	if len(rej.suffix) > 0 {
		rules = append(rules, map[string]interface{}{"domain_suffix": rej.suffix, "action": "reject", "no_drop": true})
	}
	if len(rej.full) > 0 {
		rules = append(rules, map[string]interface{}{"domain": rej.full, "action": "reject", "no_drop": true})
	}
	if len(rej.keyword) > 0 {
		rules = append(rules, map[string]interface{}{"domain_keyword": rej.keyword, "action": "reject", "no_drop": true})
	}
	if len(rej.dohDomains) > 0 {
		// 拦截 DoH 端点 (路由层, 按 SNI): 客户端绕过 DNS 直连 DoH 服务商 IP 时,
		// 仍可凭 TLS SNI 识别并拒绝; 与 DNS 层拦截互为补充。ECH 加密了 SNI 时此层失效,
		// 但 DNS 层拦截 (DoH 域名无法解析) 与 Type 65 禁用 (ECH 配置无法发现) 仍能兜底。
		// Type 65 没有路由层等价物 (路由规则无法按查询类型匹配), 只在 DNS 层处理。
		rules = append(rules, map[string]interface{}{"domain_suffix": rej.dohDomains, "action": "reject", "no_drop": true})
		rules = append(rules, map[string]interface{}{"domain_regex": dohBlockRegexes(rej.dohDomains), "action": "reject", "no_drop": true})
	}
	if rej.blockDoT {
		// 拦截 DoT (853 端口): hijack-dns 只劫持 53 端口, 客户端的 DoT 查询会绕过它
		// (如 Android 私人 DNS、Stubby)。拒绝发往 853 的连接, 迫使客户端回落到明文 DNS
		// (53 端口, 会被劫持进 sing-box)。sing-box 自身的 DNS 上游连接不走路由规则,
		// 所以自定义 tls:// 上游不受影响; 但改过 MosDNS 配置、让 MosDNS 用 DoT 上游时会被拦。
		rules = append(rules, map[string]interface{}{"port": 853, "action": "reject", "no_drop": true})
	}
	if fakeIP && dnsMode != model.DNSModeMosDNS && settings.RoutingMode != "direct" {
		// Fake-IP: 命中假 IP 段的连接走代理。放在广告拦截之后 (sniff 出的广告域名先被拦截),
		// 分流规则之前 (假 IP 不在 geoip-cn 里, 但顺序上必须先于直连规则)。
		rules = append(rules, map[string]interface{}{"ip_cidr": []string{fakeIPv4Range}, "outbound": "proxy"})
	}

	switch settings.RoutingMode {
	case "direct", "global":
		// direct: final=direct; global: final=proxy
	default:
		// 绕过中国大陆: 先按域名 (sniff 得到), 再按目的 IP
		if hasGeosite {
			rules = append(rules, map[string]interface{}{"rule_set": []string{"geosite-cn"}, "outbound": "direct"})
		}
		if hasGeoip {
			rules = append(rules, map[string]interface{}{"rule_set": []string{"geoip-cn"}, "outbound": "direct"})
		}
	}

	return rules
}

func finalOutbound(settings model.SystemSettings) string {
	if settings.RoutingMode == "direct" {
		return "direct"
	}
	return "proxy"
}

func cleanRuleList(items []string) []string {
	result := make([]string, 0, len(items))
	for _, it := range items {
		trimmed := strings.TrimSpace(it)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			result = append(result, trimmed)
		}
	}
	return result
}

// parseLocalPorts 解析逗号/空格分隔的本机服务端口 (如 "8080, 8443"):
// 非法项 (非数字、越界、重复) 静默丢弃, 绝不因用户填错让配置生成失败。
func parseLocalPorts(raw string) []int {
	seen := map[int]bool{}
	var out []int
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' }) {
		p, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || p < 1 || p > 65535 || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// parseDNSServer 把用户填写的 8.8.8.8 / udp://x / tls://x[:port] / https://host/path 转成 sing-box 1.12+ 的 DNS server
func parseDNSServer(raw, tag string) map[string]interface{} {
	sv := strings.TrimSpace(raw)
	typ := "udp"
	for _, p := range []string{"https", "tls", "quic", "h3", "tcp", "udp"} {
		if strings.HasPrefix(sv, p+"://") {
			typ = p
			sv = strings.TrimPrefix(sv, p+"://")
			break
		}
	}
	path := ""
	if typ == "https" || typ == "h3" {
		if u, err := url.Parse("https://" + sv); err == nil {
			sv = u.Host
			if u.Path != "" && u.Path != "/dns-query" {
				path = u.Path
			}
		}
	}
	host, portStr, err := net.SplitHostPort(sv)
	if err != nil {
		host = strings.Trim(sv, "[]")
		portStr = ""
	}
	server := map[string]interface{}{"type": typ, "tag": tag, "server": host}
	if p, err := strconv.Atoi(portStr); err == nil && p > 0 {
		server["server_port"] = p
	}
	if path != "" {
		server["path"] = path
	}
	if net.ParseIP(host) == nil {
		server["domain_resolver"] = dnsDirectTag
	}
	return server
}

// buildDNS 生成 sing-box DNS 配置:
//   - mosdns: 全部请求交给本机 MosDNS (MosDNS 未运行时自动回退 smart);
//     乐观缓存与 Fake-IP 在此模式下不生效 (MosDNS 自身有 cache 插件, 且做真实 IP 分流)。
//   - smart:  国内域名走 223.5.5.5 直连, 其余走 1.1.1.1 DoH (经代理)
//   - custom: 用户自定义上游
//
// 所有模式都保留 dns-direct, 作为节点域名的解析器 (route.default_domain_resolver)。
// 必须显式 detour direct: 它是启动解析器, 绝不能走代理——若按路由规则走,
// geoip-cn.srs 缺失时 223.5.5.5 会落到 final=proxy, 解析节点域名要先连节点、
// 连节点又要先解析域名, 死循环, 表现为 Smart 模式下全网断网 (MosDNS 模式
// 因 MosDNS 自己分流而不依赖它, 所以只在不开 MosDNS 时暴露)。
// 广告拦截 (ads) 在所有模式的 DNS 层先生效: 命中规则集/域名的查询直接 REFUSED, 不再发给上游。
func (g *Generator) buildDNS(settings model.SystemSettings, hasGeosite bool, rej dnsRejects, fakeIP bool) map[string]interface{} {
	// dns-direct 不再挂 detour: v76 的 detour + v78 的 domain_resolver 组合在
	// 个别环境下让 sing-box DNS 直接 REFUSED (直连 223.5.5.5 能通, 经 sing-box
	// 就 REFUSED, 且与广告拦截/Type 65 无关)。223.5.5.5 走直连由两层保障:
	// 路由规则 geoip-cn -> direct (223.5.5.5 属 CN IP) + TUN
	// route_exclude_address 含 223.5.5.5/32 (v79), 不再依赖 detour。
	direct := map[string]interface{}{"type": "udp", "tag": dnsDirectTag, "server": "223.5.5.5"}
	// dns-direct 没有 detour, 用的是 sing-box 默认拨号器而不是 direct 出站, direct 出站上的
	// bind_interface 管不到它; 这里同样绑物理 WAN 口, 保证 Bootstrap/国内解析永远不进 TUN。
	if iface := defaultInterface(); iface != "" {
		direct["bind_interface"] = iface
	}
	mode := EffectiveDNSMode(settings)
	// Fake-IP 与 MosDNS 互斥: MosDNS 的 remote_then_check 依赖真实 IP, 假 IP 会让它误判;
	// 全局直连模式下开 Fake-IP 也没有意义 (最终全部直连)。
	useFakeIP := fakeIP && mode != model.DNSModeMosDNS && settings.RoutingMode != "direct"

	// 在 DNS 规则最前面插入拒绝规则 (sing-box 1.14: {"action": "reject"} 默认回 REFUSED,
	// no_drop 避免触发限流后改静默丢弃)。广告拦截 (规则集、后缀域名、精确域名、关键字各一条)
	// 与 DNS 加固 (Type 65、DoH 端点) 共用这组前置拒绝规则, 所有 DNS 模式都生效。
	prependRejects := func(cfg map[string]interface{}) map[string]interface{} {
		var prepend []map[string]interface{}
		if len(rej.ruleSets) > 0 {
			prepend = append(prepend, map[string]interface{}{"rule_set": rej.ruleSets, "action": "reject", "no_drop": true})
		}
		if len(rej.suffix) > 0 {
			prepend = append(prepend, map[string]interface{}{"domain_suffix": rej.suffix, "action": "reject", "no_drop": true})
		}
		if len(rej.full) > 0 {
			prepend = append(prepend, map[string]interface{}{"domain": rej.full, "action": "reject", "no_drop": true})
		}
		if len(rej.keyword) > 0 {
			prepend = append(prepend, map[string]interface{}{"domain_keyword": rej.keyword, "action": "reject", "no_drop": true})
		}
		if rej.blockType65 {
			// 禁用 HTTPS/SVCB 记录 (Type 65, sing-box query_type 接受整数或类型名):
			// 查询直接 REFUSED, 客户端回退到 A/AAAA; 同时阻断 ECH 配置发现
			// (ECH 配置正是通过 HTTPS 记录下发的)。
			prepend = append(prepend, map[string]interface{}{"query_type": []int{65}, "action": "reject", "no_drop": true})
		}
		if len(rej.dohDomains) > 0 {
			// 拦截 DoH 端点 (DNS 层): DoH 服务商域名无法解析, 客户端建不起 DoH 连接。
			prepend = append(prepend, map[string]interface{}{"domain_suffix": rej.dohDomains, "action": "reject", "no_drop": true})
			prepend = append(prepend, map[string]interface{}{"domain_regex": dohBlockRegexes(rej.dohDomains), "action": "reject", "no_drop": true})
		}
		// 本地 hosts (nas.lan=10.10.10.102): 优先级最高, 排在拒绝规则之前
		if predefined, domains := parseHostsEntries(settings.HostsEntries); len(domains) > 0 {
			servers, _ := cfg["servers"].([]map[string]interface{})
			cfg["servers"] = append(servers, map[string]interface{}{
				"type": "hosts", "tag": "dns-hosts", "predefined": predefined,
			})
			prepend = append([]map[string]interface{}{{"domain": domains, "server": "dns-hosts"}}, prepend...)
		}
		if len(prepend) == 0 {
			return cfg
		}
		rules, _ := cfg["rules"].([]map[string]interface{})
		cfg["rules"] = append(prepend, rules...)
		return cfg
	}
	// 乐观缓存只在 sing-box 自己做解析的模式下生效; MosDNS 模式由 MosDNS 的 cache 插件接管。
	applyOptimisticCache := func(cfg map[string]interface{}) map[string]interface{} {
		if settings.DnsOptimisticCache && mode != model.DNSModeMosDNS {
			cfg["optimistic"] = map[string]interface{}{"enabled": true}
		}
		return cfg
	}

	switch mode {
	case model.DNSModeMosDNS:
		port := settings.MosDNSPort
		if port <= 0 {
			port = 5335
		}
		mosCfg := map[string]interface{}{
			"servers": []map[string]interface{}{
				// auto_detect_interface 会把出站绑到 WAN 网卡, 绑定后 127.0.0.1 不可达, 必须显式绑 lo
				{"type": "udp", "tag": dnsMosTag, "server": "127.0.0.1", "server_port": port, "bind_interface": "lo"},
				direct,
			},
			"final":    dnsMosTag,
			"strategy": "prefer_ipv4",
		}
		return prependRejects(mosCfg)

	case model.DNSModeCustom:
		servers := []map[string]interface{}{direct}
		first := ""
		for i, s := range settings.CustomDnsServers {
			if strings.TrimSpace(s) == "" {
				continue
			}
			tag := fmt.Sprintf("dns-custom-%d", i)
			servers = append(servers, parseDNSServer(s, tag))
			if first == "" {
				first = tag
			}
		}
		if first == "" {
			servers = append(servers, parseDNSServer("8.8.8.8", "dns-custom-0"))
			first = "dns-custom-0"
		}
		final := first
		// sing-box 禁止 final (默认服务器) 为 fakeip (default server cannot be fakeip)，
		// 所以 fakeip 只通过 invert 规则接管非 CN 域名，final 保持为真实上游。
		// 没有 geosite-cn 就分不出国内外，Fake-IP 无法正确应用，退回真实解析。
		if useFakeIP && hasGeosite {
			servers = append(servers, map[string]interface{}{"type": "fakeip", "tag": dnsFakeIPTag, "inet4_range": fakeIPv4Range})
		}
		dnsCfg := map[string]interface{}{
			"servers":  servers,
			"final":    final,
			"strategy": "prefer_ipv4",
		}
		if useFakeIP && hasGeosite {
			// Fake-IP 下国内域名仍走真实解析, 用用户自定义的第一个上游; 非 CN 域名走 fakeip
			// 自定义直连域名排在 fakeip 之前真实解析 (见 directDomainDNSRule)
			rules := append(directDomainDNSRule(settings, first), []map[string]interface{}{
				{"rule_set": []string{"geosite-cn"}, "server": first},
				reservedDomainRule(),
			}...)
			if !settings.ProxyIPv6 {
				rules = append(rules, ipv4FirstDNSRule())
			}
			dnsCfg["rules"] = append(rules, fakeIPDNSRule())
		} else {
			rules := directDomainDNSRule(settings, first)
			if len(rules) > 0 {
				dnsCfg["rules"] = rules
			}
		}
		return applyOptimisticCache(prependRejects(dnsCfg))

	default: // smart
		if settings.RoutingMode == "direct" {
			return prependRejects(map[string]interface{}{
				"servers":  []map[string]interface{}{direct},
				"final":    dnsDirectTag,
				"strategy": "prefer_ipv4",
			})
		}
		servers := []map[string]interface{}{
			direct,
			{"type": "https", "tag": dnsRemoteTag, "server": "1.1.1.1", "detour": "proxy"},
		}
		final := dnsRemoteTag
		// sing-box 禁止 final (默认服务器) 为 fakeip (default server cannot be fakeip)，
		// 所以 fakeip 只通过 invert 规则接管非 CN 域名，final 保持为真实上游 dns-remote。
		// 没有 geosite-cn 就分不出国内外，Fake-IP 无法正确应用，退回真实解析。
		if useFakeIP && hasGeosite {
			// 仅 IPv4: TUN 的 route_exclude_address 排除了整个 fc00::/7, IPv6 假 IP 进不了 TUN;
			// 不开 inet6_range, IPv6 查询仍走真实解析。
			servers = append(servers, map[string]interface{}{"type": "fakeip", "tag": dnsFakeIPTag, "inet4_range": fakeIPv4Range})
		}
		dnsCfg := map[string]interface{}{
			"servers":  servers,
			"final":    final,
			"strategy": "prefer_ipv4",
		}
		// 自定义直连域名真实解析 (dns-direct), 排在 geosite-cn 与 fakeip 之前
		rules := directDomainDNSRule(settings, dnsDirectTag)
		if hasGeosite {
			rules = append(rules, map[string]interface{}{"rule_set": []string{"geosite-cn"}, "server": dnsDirectTag})
			if useFakeIP {
				rules = append(rules, reservedDomainRule())
			}
			if useFakeIP && !settings.ProxyIPv6 {
				rules = append(rules, ipv4FirstDNSRule())
			}
			if useFakeIP {
				rules = append(rules, fakeIPDNSRule())
			}
		}
		if len(rules) > 0 {
			dnsCfg["rules"] = rules
		}
		return applyOptimisticCache(prependRejects(dnsCfg))
	}
}

// CacheFilePath 为 sing-box cache_file 路径。放在 /etc (闪存) 而非 /tmp: 路由器重启后
// 局域网 (如 NAS 上的 AdGuard Home) 仍可能缓存着假 IP, 映射必须跨重启保留, 否则报
// missing fakeip record。bbolt 只在新分配假 IP 时写入, 写入量很小。
var CacheFilePath = "/etc/aerowrt/cache.db"

func (g *Generator) buildExperimental(settings model.SystemSettings) map[string]interface{} {
	exp := map[string]interface{}{
		"clash_api": map[string]interface{}{
			"external_controller": "127.0.0.1:9090",
			"default_mode":        "rule",
		},
	}
	if settings.FakeIP {
		exp["cache_file"] = map[string]interface{}{
			"enabled":      true,
			"path":         CacheFilePath,
			"store_fakeip": true,
		}
	}
	return exp
}

// buildEndpoints 生成 Tailscale endpoint (sing-box 1.12+ 内置, 无需单独 tailscaled)。
// 状态存 /etc/aerowrt/tailscale 跨重启保留; auth key 只在首次注册时用。
func buildEndpoints(settings model.SystemSettings, nodes []model.Node) []map[string]interface{} {
	var out []map[string]interface{}
	// WireGuard 节点: 每个节点一个 endpoint, tag 与节点 tag 一致, selector 可直接引用
	for _, n := range validNodes(nodes, false) {
		if n.Protocol != model.ProtocolWireGuard {
			continue
		}
		tag := assignNodeTags(validNodes(nodes, false), reservedTags())[n.ID]
		addr := n.LocalAddress
		if addr == "" {
			addr = "172.16.0.2/32"
		}
		peer := map[string]interface{}{
			"address":                       n.Server,
			"port":                          n.Port,
			"public_key":                    n.PeerPublicKey,
			"allowed_ips":                   []string{"0.0.0.0/0", "::/0"},
			"persistent_keepalive_interval": 25,
		}
		if n.PreSharedKey != "" {
			peer["pre_shared_key"] = n.PreSharedKey
		}
		if len(n.Reserved) == 3 {
			peer["reserved"] = n.Reserved
		}
		ep := map[string]interface{}{
			"type":        "wireguard",
			"tag":         tag,
			"address":     splitList(addr),
			"private_key": n.PrivateKey,
			"peers":       []map[string]interface{}{peer},
		}
		if n.MTU > 0 {
			ep["mtu"] = n.MTU
		}
		out = append(out, ep)
	}
	if !settings.TsEnabled {
		return out
	}
	ep := map[string]interface{}{
		"type":            "tailscale",
		"tag":             "ts-ep",
		"state_directory": "/etc/aerowrt/tailscale",
	}
	if settings.TsAuthKey != "" {
		ep["auth_key"] = settings.TsAuthKey
	}
	if settings.TsHostname != "" {
		ep["hostname"] = settings.TsHostname
	}
	if settings.TsControlURL != "" {
		ep["control_url"] = settings.TsControlURL
	}
	if routes := cleanRuleList(settings.TsAdvertiseRoutes); len(routes) > 0 {
		ep["advertise_routes"] = routes
	}
	if settings.TsAdvertiseExitNode {
		ep["advertise_exit_node"] = true
	}
	if settings.TsAcceptRoutes {
		ep["accept_routes"] = true
	}
	if settings.TsExitNode != "" {
		ep["exit_node"] = settings.TsExitNode
		ep["exit_node_allow_lan_access"] = true
	}
	return append(out, ep)
}

// RemoteRuleSet 一条用户远程规则集: .srs 地址 + 出站 (direct/proxy)。
type RemoteRuleSet struct {
	URL      string
	Tag      string
	Outbound string
}

// ParseRemoteRuleSets 解析 "地址|direct" / "地址|proxy" / "地址"(默认 proxy) 行。
func ParseRemoteRuleSets(lines []string) []RemoteRuleSet {
	var out []RemoteRuleSet
	seen := map[string]bool{}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		url, outbound := line, "proxy"
		if i := strings.LastIndex(line, "|"); i > 0 {
			if v := strings.ToLower(strings.TrimSpace(line[i+1:])); v == "direct" || v == "proxy" {
				url, outbound = strings.TrimSpace(line[:i]), v
			}
		}
		if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
			continue
		}
		tag := updater.CustomAdBlockTag(url)
		if seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, RemoteRuleSet{URL: url, Tag: tag, Outbound: outbound})
	}
	return out
}

// RemoteRuleSetURLs 提取远程规则集的下载地址列表 (供下载维护)。
func RemoteRuleSetURLs(lines []string) []string {
	var urls []string
	for _, rs := range ParseRemoteRuleSets(lines) {
		urls = append(urls, rs.URL)
	}
	return urls
}

// normalizeSourceCIDRs 把裸 IP 补成 /32 或 /128, 已带掩码的原样保留。
func normalizeSourceCIDRs(list []string) []string {
	var out []string
	for _, s := range cleanRuleList(list) {
		if strings.Contains(s, "/") {
			out = append(out, s)
		} else if strings.Contains(s, ":") {
			out = append(out, s+"/128")
		} else {
			out = append(out, s+"/32")
		}
	}
	return out
}

// splitList 按逗号拆分并去空 (端口跳跃范围等)。
func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseHostsEntries 解析 "域名=IP" 行, 同域名多 IP 合并。
func parseHostsEntries(list []string) (map[string][]string, []string) {
	predefined := map[string][]string{}
	var domains []string
	for _, line := range list {
		parts := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(parts) != 2 {
			continue
		}
		domain := strings.ToLower(strings.TrimSpace(parts[0]))
		ip := strings.TrimSpace(parts[1])
		if domain == "" || ip == "" {
			continue
		}
		if _, ok := predefined[domain]; !ok {
			domains = append(domains, domain)
		}
		predefined[domain] = append(predefined[domain], ip)
	}
	return predefined, domains
}

// directDomainDNSRule: 自定义直连域名必须真实解析, 不能进 Fake-IP。
// 否则客户端拿到 198.18 假 IP, 路由层 domain_suffix 虽命中 direct,
// direct 出站却去拨假 IP, 表现为"加了直连域名反而连不上"。
func directDomainDNSRule(settings model.SystemSettings, serverTag string) []map[string]interface{} {
	domains := normalizeDomainList(settings.DirectDomains)
	if len(domains) == 0 {
		return nil
	}
	// disable_cache: 域名加入直连前可能已被 Fake-IP 分配并缓存 (乐观缓存/cache_file),
	// 不禁用缓存时旧假 IP 应答会绕过本规则继续命中, 表现为"加了直连还是 198.18"。
	return []map[string]interface{}{{"domain_suffix": domains, "server": serverTag, "disable_cache": true}}
}

// normalizeDomainList 规范化用户填写的域名后缀列表: 去 scheme/路径/端口/通配符/
// 前导点/尾点并转小写, 去重。用户常粘贴 https://cf.example.com/ 或 *.example.com,
// 原样写进 domain_suffix 永远匹配不上, 直连/Fake-IP 排除静默失效。
func normalizeDomainList(items []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, it := range cleanRuleList(items) {
		d := strings.ToLower(strings.TrimSpace(it))
		if i := strings.Index(d, "://"); i >= 0 {
			d = d[i+3:]
		}
		if i := strings.IndexAny(d, "/?#"); i >= 0 {
			d = d[:i]
		}
		if i := strings.LastIndex(d, "@"); i >= 0 {
			d = d[i+1:]
		}
		if host, _, err := net.SplitHostPort(d); err == nil {
			d = host
		}
		d = strings.TrimPrefix(d, "*.")
		d = strings.Trim(d, ".")
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		result = append(result, d)
	}
	return result
}

// reservedDomainRule: RFC 6761/6762/8375 保留域名直接回 NXDOMAIN, 不进 fakeip。
// AdGuard Home 检测上游时查询 "test." 的 A 记录并要求应答为空; 被 fakeip 分到假 IP
// 就判为 wrong response, 表现为 ADG 里“上游测试失败”。这些域名在公网本来就不存在。
func reservedDomainRule() map[string]interface{} {
	return map[string]interface{}{
		"domain_suffix": []string{"test", "invalid", "localhost", "local", "example", "home.arpa"},
		"action":        "predefined",
		"rcode":         "NXDOMAIN",
	}
}

// fakeIPDNSRule: 非 CN 域名的 A/AAAA 查询走 fakeip。
// 必须限定查询类型: fakeip 只能回答 A/AAAA, PTR/NS/MX/TXT 等落到 fakeip 会直接报错
// ("only IP queries are supported by fakeip") 且不给客户端任何回应, 反向解析、
// AdGuard Home 的上游检测、邮件 MX 等全部卡住超时。其余类型走 final (真实上游)。
// 用 logical: 单条规则上的 invert 会把整条规则 (含 query_type) 一起取反。
// ipv4FirstDNSRule: IPv4 优先 —— 非 CN 域名的 AAAA 查询直接回空应答 (NOERROR, 无记录),
// 客户端只拿到 Fake-IP 走代理, 不再因 Happy Eyeballs 优先 IPv6 而走到不稳定的 IPv6 路径。
// 只在 Fake-IP 开启时使用: 此时每个非 CN 域名 (包括只有 IPv6 的站点) 都会拿到一个假 IPv4,
// 连接由代理端按域名解析, 纯 IPv6 站点照样能访问。没有 Fake-IP 时 sing-box 无法做到
// "有 A 才丢 AAAA", 盲目回空会让纯 IPv6 站点打不开, 所以不加。MosDNS 模式由 mosdns 的
// prefer_ipv4 处理 (有 A 记录才丢 AAAA)。国内域名照常返回 IPv6。
func ipv4FirstDNSRule() map[string]interface{} {
	return map[string]interface{}{
		"type": "logical",
		"mode": "and",
		"rules": []map[string]interface{}{
			{"rule_set": []string{"geosite-cn"}, "invert": true},
			{"query_type": []string{"AAAA"}},
		},
		"action": "predefined",
		"rcode":  "NOERROR",
	}
}

func fakeIPDNSRule() map[string]interface{} {
	return map[string]interface{}{
		"type": "logical",
		"mode": "and",
		"rules": []map[string]interface{}{
			{"rule_set": []string{"geosite-cn"}, "invert": true},
			{"query_type": []string{"A", "AAAA"}},
		},
		"server": dnsFakeIPTag,
		// 短 TTL: 局域网里 AdGuard Home 等下游会按 TTL 缓存假 IP; sing-box 重启后映射
		// 若丢失, 客户端拿旧假 IP 连接就报 missing fakeip record。TTL 压短让缓存很快过期。
		"rewrite_ttl": 60,
	}
}

// NormalizeRealityKey 把订阅里常见的各种公钥写法统一成 sing-box 要求的 RawURL Base64 (43 字符, 32 字节)
func NormalizeRealityKey(k string) (string, error) {
	if u, err := url.PathUnescape(strings.TrimSpace(k)); err == nil {
		k = u
	}
	// 链接里未转义的 "+" 经 query 解码会变成空格, 这里还原
	k = strings.TrimRight(strings.TrimSpace(k), "=")
	k = strings.NewReplacer("+", "-", "/", "_", " ", "-").Replace(k)
	b, err := base64.RawURLEncoding.DecodeString(k)
	if err != nil || len(b) != 32 {
		if hb, herr := hex.DecodeString(k); herr == nil && len(hb) == 32 {
			b = hb
		} else {
			return "", fmt.Errorf("Reality 公钥无效 (%q), 应为 43 位 Base64", k)
		}
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func sanitizeNode(n *model.Node) error {
	if n.Server == "" || n.Port <= 0 || n.Port > 65535 {
		return fmt.Errorf("服务器地址或端口无效")
	}
	if n.Protocol == model.ProtocolVLESS && (n.Security == "reality" || n.PublicKey != "") {
		k, err := NormalizeRealityKey(n.PublicKey)
		if err != nil {
			return err
		}
		n.PublicKey = k
		sid := strings.TrimSpace(n.ShortID)
		if _, err := hex.DecodeString(sid); err != nil || len(sid) > 16 {
			sid = ""
		}
		n.ShortID = sid
	}
	return nil
}

func reservedTags() map[string]int {
	return map[string]int{"direct": 1, "proxy": 1, "auto-best": 1}
}

func validNodes(nodes []model.Node, logSkip bool) []model.Node {
	out := make([]model.Node, 0, len(nodes))
	for _, n := range nodes {
		if err := sanitizeNode(&n); err != nil {
			if logSkip {
				log.Printf("[WARN] 跳过节点 %q: %v", n.Tag, err)
			}
			continue
		}
		out = append(out, n)
	}
	return out
}

func assignNodeTags(nodes []model.Node, used map[string]int) map[string]string {
	m := make(map[string]string, len(nodes))
	for i, n := range nodes {
		tag := strings.TrimSpace(n.Tag)
		if tag == "" {
			tag = fmt.Sprintf("node-%d", i+1)
		}
		if count, exists := used[tag]; exists {
			used[tag] = count + 1
			tag = fmt.Sprintf("%s-%d", tag, count+1)
		}
		used[tag] = 1
		m[n.ID] = tag
	}
	return m
}

// NodeTags 返回节点 ID 到 sing-box 出站标签的映射 (与生成的配置完全一致), 供测速通过 Clash API 定位节点
func NodeTags(nodes []model.Node) map[string]string {
	return assignNodeTags(validNodes(nodes, false), reservedTags())
}

// splitEarlyData 从 ws 路径中取出 ed (早期数据长度) / eh (头名) 参数, 返回剩余路径。
func splitEarlyData(path string) (string, int, string) {
	i := strings.Index(path, "?")
	if i < 0 {
		return path, 0, ""
	}
	q, err := url.ParseQuery(path[i+1:])
	if err != nil {
		return path, 0, ""
	}
	ed, _ := strconv.Atoi(q.Get("ed"))
	if ed <= 0 {
		return path, 0, ""
	}
	header := q.Get("eh")
	if header == "" {
		header = "Sec-WebSocket-Protocol"
	}
	q.Del("ed")
	q.Del("eh")
	rest := path[:i]
	if enc := q.Encode(); enc != "" {
		rest += "?" + enc
	}
	if rest == "" {
		rest = "/"
	}
	return rest, ed, header
}
