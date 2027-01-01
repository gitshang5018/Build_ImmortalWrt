package model

import "strings"

type ProtocolType string

const (
	ProtocolVLESS     ProtocolType = "vless"
	ProtocolVMess     ProtocolType = "vmess"
	ProtocolTrojan    ProtocolType = "trojan"
	ProtocolSS        ProtocolType = "shadowsocks"
	ProtocolHysteria2 ProtocolType = "hysteria2"
	ProtocolTUIC      ProtocolType = "tuic"
	ProtocolAnyTLS    ProtocolType = "anytls"
	ProtocolWireGuard ProtocolType = "wireguard"
	ProtocolSocks     ProtocolType = "socks"
	ProtocolTsubasa   ProtocolType = "tsubasa"
)

type Node struct {
	ID            string       `json:"id"`
	Tag           string       `json:"tag"`
	Protocol      ProtocolType `json:"protocol"`
	Server        string       `json:"server"`
	Port          int          `json:"port"`
	UUID          string       `json:"uuid,omitempty"`
	Username      string       `json:"username,omitempty"`    // SOCKS 用户名 (密码复用 Password)
	DisableUDP    bool         `json:"disable_udp,omitempty"` // SOCKS 关闭 UDP (Clash udp: false), 生成器映射 network: tcp
	Password      string       `json:"password,omitempty"`
	Method        string       `json:"method,omitempty"`
	Cipher        string       `json:"cipher,omitempty"`      // VMess 加密方式 (scy), 如 aes-128-gcm; 为空时 sing-box 用 auto
	Plugin        string       `json:"plugin,omitempty"`      // SS 插件, 如 v2ray-plugin / obfs-local
	PluginOpts    string       `json:"plugin_opts,omitempty"` // SS 插件参数, 如 tls;host=example.com
	Network       string       `json:"network,omitempty"`
	Path          string       `json:"path,omitempty"`
	Security      string       `json:"security,omitempty"`
	SNI           string       `json:"sni,omitempty"`
	PublicKey     string       `json:"public_key,omitempty"`
	ShortID       string       `json:"short_id,omitempty"`
	Flow          string       `json:"flow,omitempty"`        // VLESS 流控, 如 xtls-rprx-vision
	Mode          string       `json:"mode,omitempty"`        // xhttp 模式 (auto/stream-one/stream-up/packet-up), 原样透传不改
	Encryption    string       `json:"encryption,omitempty"`  // VLESS encryption (none 或 mlkem768...), 原样透传
	SpiderX       string       `json:"spider_x,omitempty"`    // Reality spiderX (链接 spx 参数)
	Host          string       `json:"host,omitempty"`        // ws/http 传输的 Host 头
	Insecure      bool         `json:"insecure,omitempty"`    // 跳过证书校验 (allowInsecure)
	ALPN          []string     `json:"alpn,omitempty"`        // TLS ALPN
	Fingerprint   string       `json:"fingerprint,omitempty"` // uTLS 指纹
	Obfs          string       `json:"obfs,omitempty"`        // hysteria2 混淆类型 (salamander)
	ObfsPassword  string       `json:"obfs_password,omitempty"`
	PinSHA256     string       `json:"pin_sha256,omitempty"`         // HY2 证书指纹锁定: 部分机场服务端强制 pin, 不带 pin 连不上 (2026-12-12 实机); xray 映射 pinnedPeerCertSha256
	Congestion    string       `json:"congestion_control,omitempty"` // TUIC 拥塞控制 (cubic/new_reno/bbr)
	UDPRelayMode  string       `json:"udp_relay_mode,omitempty"`     // TUIC UDP 中继模式 (native/quic)
	ZeroRTT       bool         `json:"zero_rtt,omitempty"`           // TUIC 0-RTT 握手
	ServerPorts   string       `json:"server_ports,omitempty"`       // HY2 端口跳跃范围, 如 20000-30000 或 8443,8444
	HopInterval   string       `json:"hop_interval,omitempty"`       // HY2 跳跃间隔, 如 30s
	UpMbps        int          `json:"up_mbps,omitempty"`            // HY2 上行带宽 Mbps, >0 启用 Brutal 拥塞控制
	DownMbps      int          `json:"down_mbps,omitempty"`          // HY2 下行带宽 Mbps
	PrivateKey    string       `json:"private_key,omitempty"`        // WireGuard 本机私钥
	PeerPublicKey string       `json:"peer_public_key,omitempty"`    // WireGuard 对端公钥
	PreSharedKey  string       `json:"pre_shared_key,omitempty"`     // WireGuard 预共享密钥 (可选)
	LocalAddress  string       `json:"local_address,omitempty"`      // WireGuard 本机隧道地址, 如 172.16.0.2/32
	Reserved      []int        `json:"reserved,omitempty"`           // WireGuard reserved 字节 (WARP 必需, 3 字节)
	MTU           int          `json:"mtu,omitempty"`                // WireGuard MTU
	// tsubasa (AFK-in-RL UDP 抗丢包隧道, fork 内核原生 outbound; 回退模式由 yamabiko sidecar 承载):
	// 密码复用 Password, look 的站点名复用 SNI。字段对应官方 tsubasa:// 链接 query。
	TsubasaTransport string `json:"tsubasa_transport,omitempty"` // udp(默认) / faketcp / faketcp-auto
	TsubasaObfs      string `json:"tsubasa_obfs,omitempty"`      // 空 / none / tls (非空非 none 即开启混淆; 不能复用 Obfs, 那是 HY2 的且会被清)
	TsubasaLook      string `json:"tsubasa_look,omitempty"`      // 空 / quic / tls, 与 obfs 互斥
	TsubasaHello     string `json:"tsubasa_hello,omitempty"`     // browser 标记 (socks 模式无对应配置, 仅保存)
	TsubasaIP        string `json:"tsubasa_ip,omitempty"`        // 隧道内地址或网段, 如 10.9.0.5/24 或 10.9.0.0/24
	TsubasaAlso      string `json:"tsubasa_also,omitempty"`      // 同服务器其它地址 (逗号分隔; socks 模式不支持, 节点阻断)
	TsubasaPorts     string `json:"tsubasa_ports,omitempty"`     // 服务器 UDP 端口列表 (逗号分隔; socks 模式不支持, 节点阻断)
	TsubasaVia       string `json:"tsubasa_via,omitempty"`       // 中继链密码 (socks 模式不支持, 节点阻断)
	DelayMs          int64  `json:"delay_ms"`
	ChainNode        string `json:"chain_node,omitempty"` // 前置链式代理节点ID
	SubID            string `json:"sub_id,omitempty"`     // 来源订阅 ID, 手动添加/文本导入的节点为空
}

type GroupType string

const (
	GroupTypeUrlTest     GroupType = "urltest"
	GroupTypeFailover    GroupType = "failover"
	GroupTypeLoadBalance GroupType = "loadbalance"
	GroupTypeSelector    GroupType = "selector"
)

type OutboundGroup struct {
	ID        string    `json:"id"`
	Tag       string    `json:"tag"`
	Type      GroupType `json:"type"`
	Nodes     []string  `json:"nodes"` // 包含的 Node ID 列表
	Selected  string    `json:"selected,omitempty"`
	Interval  int       `json:"interval,omitempty"` // 测速间隔(秒)
	Tolerance int       `json:"tolerance,omitempty"`
}

type DNSMode string

const (
	DNSModeMosDNS DNSMode = "mosdns" // 接入本地 MosDNS 端口
	DNSModeSmart  DNSMode = "smart"  // 内置智能分流
	DNSModeCustom DNSMode = "custom" // 自定义上游 DNS
)

type SystemSettings struct {
	ActiveNodeID         string   `json:"active_node_id"`
	ActiveGroup          string   `json:"active_group"`
	RoutingMode          string   `json:"routing_mode"`        // bypass_cn, global, direct
	InboundMode          string   `json:"inbound_mode"`        // tun (默认), tproxy (nft 劫持, CPU 更低)
	TunStack             string   `json:"tun_stack,omitempty"` // mixed(默认) / system / gvisor
	TunMTU               int      `json:"tun_mtu,omitempty"`   // TUN MTU, 0=1400 (原 9000 内层大包分片拖慢 UDP)
	DNSMode              DNSMode  `json:"dns_mode"`
	MosDNSPort           int      `json:"mosdns_port"`                   // 默认 5335
	HttpPort             int      `json:"http_port"`                     // 默认 9099
	TestURL              string   `json:"test_url"`                      // 测速URL
	StrategyMode         string   `json:"strategy_mode"`                 // manual, urltest
	UrlTestIntervalMins  int      `json:"urltest_interval_mins"`         // 自动优选测速周期 (分钟)
	AutoUpdateSubHours   int      `json:"auto_update_sub_hours"`         // 订阅自动更新周期 (小时，0为禁用)
	CustomDnsServers     []string `json:"custom_dns_servers"`            // DNSMode=custom 时使用的上游 DNS（如 8.8.8.8 / tls://1.1.1.1 / https://dns.google/dns-query）
	DirectDomains        []string `json:"direct_domains"`                // 自定义直连域名后缀
	ProxyDomains         []string `json:"proxy_domains"`                 // 自定义代理域名后缀
	DirectIPs            []string `json:"direct_ips"`                    // 自定义直连 IP/CIDR
	ProxyIPs             []string `json:"proxy_ips"`                     // 自定义代理 IP/CIDR
	DeviceDirectIPs      []string `json:"device_direct_ips,omitempty"`   // 按设备直连: 源 IP/CIDR (如 NAS 10.10.10.102)
	DeviceProxyIPs       []string `json:"device_proxy_ips,omitempty"`    // 按设备代理: 源 IP/CIDR (如电视盒子)
	HostsEntries         []string `json:"hosts_entries,omitempty"`       // 本地 hosts: 每行 域名=IP (如 nas.lan=10.10.10.102)
	RemoteRuleSets       []string `json:"remote_rule_sets,omitempty"`    // 远程规则集: 每行 .srs 地址, 可加 |direct 或 |proxy (默认 proxy), 本地下载后注册
	BtDirect             bool     `json:"bt_direct,omitempty"`           // BT 协议直连 (sniff 识别 bittorrent)
	QuicReject           bool     `json:"quic_reject,omitempty"`         // 拒绝 QUIC, 迫使浏览器回落 TCP (便于域名分流)
	ProxyIPv6            bool     `json:"proxy_ipv6,omitempty"`          // false(默认)=IPv4 优先: 非 CN 域名 AAAA 回空, 客户端走 IPv4/Fake-IP
	TsEnabled            bool     `json:"ts_enabled,omitempty"`          // Tailscale endpoint (sing-box 内置, 路由器自己做子网路由/出口节点)
	TsAuthKey            string   `json:"ts_auth_key,omitempty"`         // Tailscale auth key (tskey-auth-...), 不回显前端
	TsHostname           string   `json:"ts_hostname,omitempty"`         // Tailscale 节点名, 空=系统主机名
	TsControlURL         string   `json:"ts_control_url,omitempty"`      // 自建 Headscale 地址, 空=官方
	TsAdvertiseRoutes    []string `json:"ts_advertise_routes,omitempty"` // 通告子网, 如 10.10.10.0/24
	TsAdvertiseExitNode  bool     `json:"ts_advertise_exit_node,omitempty"`
	TsAcceptRoutes       bool     `json:"ts_accept_routes,omitempty"`
	TsExitNode           string   `json:"ts_exit_node,omitempty"` // 使用的出口节点名/IP, 空=不用
	AcmeEnabled          bool     `json:"acme_enabled,omitempty"` // ACME 自动证书: sing-box 申请/续期, DoT 853 由 sing-box 终止 TLS
	AcmeDomain           string   `json:"acme_domain,omitempty"`  // 证书域名 (Android 私人 DNS 填的那个)
	AcmeEmail            string   `json:"acme_email,omitempty"`
	AcmeDnsToken         string   `json:"acme_dns_token,omitempty"`         // Cloudflare API Token (DNS-01), 不回显前端
	DnsOptimisticCache   bool     `json:"dns_optimistic_cache"`             // sing-box 乐观 DNS 缓存 (1.14+): 命中缓存立即返回、后台刷新; 仅 smart/custom 模式生效, MosDNS 模式由 MosDNS 自身缓存接管
	FakeIP               bool     `json:"fake_ip"`                          // Fake-IP (仅 IPv4): 非国内域名返回 198.18.0.0/15 假 IP, 路由层按 IP 段走代理; 仅 smart/custom 模式, 与 MosDNS 真实 IP 分流互斥
	AdBlock              bool     `json:"adblock"`                          // 广告拦截: geosite-category-ads-all 规则集, DNS 层 + 路由层拦截; 全部 DNS 模式生效
	AdBlockSources       []string `json:"adblock_sources,omitempty"`        // 广告拦截自定义规则来源: 每行一个 .srs 或 .txt 订阅地址 (.txt 为 MosDNS v5/纯域名列表), 下载后与内置规则集一起拦截
	AdBlockCustomDomains []string `json:"adblock_custom_domains,omitempty"` // 广告拦截自定义域名: 每行一个域名 (含子域名), DNS 层 + 路由层直接拦截
	BlockType65          bool     `json:"block_type65"`                     // 禁用 HTTPS 记录 (Type 65/SVCB): DNS 层直接拒绝, 客户端回退到 A/AAAA; 同时阻断 ECH 配置发现
	BlockDoH             bool     `json:"block_doh"`                        // 拦截 DoH 端点: 内置知名公共 DoH 服务商域名, DNS 层 + 路由层 (SNI) 同时拦截, 迫使客户端走路由器 DNS
	BlockDoT             bool     `json:"block_dot"`                        // 拦截 DoT (853 端口): 路由层拒绝所有发往 853 的连接, 迫使客户端回落到明文 DNS (53 端口, 会被 hijack-dns 接管)
	DotPort              int      `json:"dot_port"`                         // DoT 入口端口 (0=关闭): 明文 DNS 入口, 供 NAS 反代把解密后的 DoT 转发到 路由器IP:端口; 仅 TCP, 仅供局域网 (NAS) 访问, 不要转发到外网
	DotTLS               bool     `json:"dot_tls"`                          // DoT 服务 (853 端口, TLS 终止): Lucky 端口转发是原始字节转发, 不能终止 TLS, 所以 TLS 在路由器上终止; 证书需从 Lucky 复制到路由器 (dot-cert.pem/dot-key.pem), 续期后替换文件即可 (自动重载)
	AdgPort              int      `json:"adg_port"`                         // 供其他设备上的 AdGuard Home 做上游的 DNS 端口: 0 为关闭, 建议 5353 (53 已被 dnsmasq 占用不可用); 监听 0.0.0.0, 局域网可达, WAN 默认被防火墙拦截
	KernelCNBypass       *bool    `json:"kernel_cn_bypass,omitempty"`       // 已废弃: 内核级 CN 绕过写死常开 (仅 bypass_cn 模式生效), 此字段仅为兼容存量 store 保留, 值被忽略
	DNSHijack            bool     `json:"dns_hijack"`                       // DNS 转发 (DNS 劫持): dnsmasq 把本地查询转发到 AeroWrt (127.0.0.1:5354), 强制所有本地 DNS 走 AeroWrt; 所有 DNS 模式均可用, MosDNS 模式下 dnsmasq -> AeroWrt -> MosDNS, 与 MosDNS 共存; 关闭时 dnsmasq 恢复正常上游
	LocalServicePorts    string   `json:"local_service_ports"`              // 路由器本机服务端口 (逗号分隔, 如 8080,8443): 手动补充直连; 本机监听端口会自动枚举直连, 这里只需填服务尚未启动、当时未监听的端口
	Hy2HysteriaCore      *bool    `json:"hy2_hysteria_core,omitempty"`      // 已废弃: HY2 改走 xray sidecar, 此字段仅兼容存量 store, 值被忽略
	XrayCore             bool     `json:"xray_core,omitempty"`              // 仅 SidecarFallback 时生效: VLESS/VMess/Trojan 节点走 xray 核心 sidecar; 原生模式下忽略
	SidecarFallback      bool     `json:"sidecar_fallback,omitempty"`       // 回退三核模式: xhttp/HY2 走 xray sidecar、tsubasa 走 yamabiko sidecar; 默认关 = fork 内核原生承载 (xhttp/tsubasa/HY2 全在 sing-box 一个进程)
	ConsolePasswordHash  string   `json:"console_password_hash,omitempty"`  // 控制中心登录密码, 格式 saltHex:sha256Hex; 为空表示未设置密码 (不鉴权, 保持旧行为)
}

type Subscription struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	UpdatedAt string `json:"updated_at"`
	NodeCount int    `json:"node_count"`
}

// KernelCNBypassEnabled 内核级 CN 绕过写死常开, 不再提供开关;
// 存量 store 里的 kernel_cn_bypass=false 也忽略 (是否实际生效仍取决于
// 分流模式为 bypass_cn, 见 supervisor.ApplyConfigWithGroups)。
func (s SystemSettings) KernelCNBypassEnabled() bool {
	return true
}

// AcmeActive reports whether ACME may take over the DoT 853 listener.
// DNS-01 (Cloudflare token) is required: without it sing-box would fall back
// to HTTP-01 (port 80) / TLS-ALPN-01 (port 443), neither of which reaches
// the 853 DoT inbound, so issuance would fail while the manual certificate
// is already disabled. Until those challenge paths are wired up (443
// forwarding), a missing token keeps the manual certificate in service.
func (s SystemSettings) AcmeActive() bool {
	return s.AcmeEnabled && strings.TrimSpace(s.AcmeDomain) != "" && strings.TrimSpace(s.AcmeDnsToken) != ""
}

// IsXHTTP 节点是否为 xhttp 传输 (fork 内核原生支持; 回退模式由 xray 承载)。
func (n Node) IsXHTTP() bool {
	return n.Network == "xhttp" || n.Network == "splithttp"
}
