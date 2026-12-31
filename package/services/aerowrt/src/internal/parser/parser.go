package parser

import (
	"aerowrt/internal/model"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func ParseSubscriptionContent(content string) ([]model.Node, error) {
	trimmed := strings.TrimSpace(content)
	rawText := trimmed
	if decoded, ok := decodeBase64(strings.ReplaceAll(strings.ReplaceAll(trimmed, "\r", ""), "\n", "")); ok {
		rawText = string(decoded)
	}

	// Clash/Mihomo YAML 订阅 (proxies: 列表, 含 network: xhttp 节点)
	if clashNodes, ok := parseClashYAML(rawText); ok && len(clashNodes) > 0 {
		for i := range clashNodes {
			if clashNodes[i].ID == "" {
				clashNodes[i].ID = fmt.Sprintf("node-%d", i+1)
			}
		}
		return clashNodes, nil
	}

	var nodes []model.Node
	lines := strings.Split(strings.ReplaceAll(rawText, "\r", ""), "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		node, err := ParseNodeLink(line)
		if err == nil {
			if node.ID == "" {
				node.ID = fmt.Sprintf("node-%d", i+1)
			}
			nodes = append(nodes, *node)
		}
	}
	return nodes, nil
}

func ParseNodeLink(link string) (*model.Node, error) {
	link = strings.TrimSpace(link)
	if strings.HasPrefix(link, "vmess://") {
		return parseVMessLink(link)
	}

	u, err := url.Parse(link)
	if err != nil {
		return nil, err
	}

	tag, _ := url.QueryUnescape(u.Fragment)
	if tag == "" {
		tag = u.Host
	}

	port := 443
	host := u.Hostname()
	if p, err := strconv.Atoi(u.Port()); err == nil {
		port = p
	}

	q := u.Query()
	node := &model.Node{
		Tag:         tag,
		Server:      host,
		Port:        port,
		Security:    q.Get("security"),
		SNI:         firstNonEmpty(q.Get("sni"), q.Get("peer")),
		Host:        q.Get("host"),
		Flow:        q.Get("flow"),
		Mode:        q.Get("mode"),
		Encryption:  q.Get("encryption"),
		SpiderX:     q.Get("spx"),
		PublicKey:   q.Get("pbk"),
		ShortID:     q.Get("sid"),
		Fingerprint: q.Get("fp"),
		Insecure:    linkInsecure(q),
		ALPN:        splitList(q.Get("alpn")),
	}

	network := q.Get("type")
	if network == "" {
		network = q.Get("network")
	}
	if network == "tcp" || network == "raw" {
		network = ""
	}
	if network == "splithttp" {
		network = "xhttp" // splithttp 是 xhttp 旧名, xray 现行网络名为 xhttp; mode/path/host/alpn 等参数原样保留
	}
	node.Network = network
	node.Path = q.Get("path")
	if network == "grpc" {
		node.Path = firstNonEmpty(q.Get("serviceName"), q.Get("path"))
	}

	switch u.Scheme {
	case "vless":
		node.Protocol = model.ProtocolVLESS
		if u.User != nil {
			node.UUID = u.User.Username()
		}
		return node, nil
	case "trojan":
		node.Protocol = model.ProtocolTrojan
		if u.User != nil {
			node.Password = u.User.Username()
		}
		return node, nil
	case "ss":
		node.Protocol = model.ProtocolSS
		if u.User != nil {
			rawInfo := u.User.Username()
			if pwd, ok := u.User.Password(); ok && pwd != "" {
				rawInfo = fmt.Sprintf("%s:%s", u.User.Username(), pwd)
			}
			if strings.Contains(rawInfo, ":") {
				parts := strings.SplitN(rawInfo, ":", 2)
				node.Method = parts[0]
				node.Password = parts[1]
			} else if dec, ok := decodeBase64(rawInfo); ok && strings.Contains(string(dec), ":") {
				parts := strings.SplitN(string(dec), ":", 2)
				node.Method = parts[0]
				node.Password = parts[1]
			} else {
				node.Password = rawInfo
				node.Method = "aes-128-gcm"
			}
		}
		if node.Method == "" {
			node.Method = "aes-128-gcm"
		}
		// SS 插件 (v2ray-plugin / obfs-local): 链接里 plugin=v2ray-plugin;tls;host=...,
		// 之前直接丢弃, 导致带插件的 SS 节点用明文 SS 握手, 必然不通
		if plugin := q.Get("plugin"); plugin != "" {
			if parts := strings.SplitN(plugin, ";", 2); len(parts) > 0 {
				node.Plugin = strings.TrimSpace(parts[0])
				if len(parts) == 2 {
					node.PluginOpts = strings.TrimSpace(parts[1])
				}
			}
		}
		return node, nil
	case "hy2", "hysteria2":
		node.Protocol = model.ProtocolHysteria2
		if u.User != nil {
			node.Password = u.User.Username()
			// 兼容 hy2://user:pass@ 形式
			if pwd, ok := u.User.Password(); ok && pwd != "" {
				node.Password = u.User.Username() + ":" + pwd
			}
		}
		node.Obfs = q.Get("obfs")
		node.ObfsPassword = firstNonEmpty(q.Get("obfs-password"), q.Get("obfs_password"))
		node.PinSHA256 = firstNonEmpty(q.Get("pinSHA256"), q.Get("pinsha256"), q.Get("pin-sha256"))
		node.ServerPorts = firstNonEmpty(q.Get("mport"), q.Get("ports"), q.Get("server_ports"))
		node.HopInterval = firstNonEmpty(q.Get("hop-interval"), q.Get("hop_interval"))
		// 带宽参数: up/down (Mbps), 填了才启用 Brutal, 不填 sing-box 用 BBR, 丢包线路上慢很多
		if v, err := strconv.Atoi(firstNonEmpty(q.Get("up"), q.Get("up_mbps"), q.Get("upmbps"))); err == nil {
			node.UpMbps = v
		}
		if v, err := strconv.Atoi(firstNonEmpty(q.Get("down"), q.Get("down_mbps"), q.Get("downmbps"))); err == nil {
			node.DownMbps = v
		}
		node.Network = ""
		// HY2 必需开跳过证书验证才通: 机场 HY2 普遍是自签证书, 订阅链接里又常常不带
		// insecure 参数, 之前默认 false, sing-box 按 CA 校验会报
		// "x509: certificate signed by unknown authority"; 只有链接明确写了
		// insecure=0/false 时才尊重关闭
		node.Insecure = linkInsecure(q)
		if !linkInsecureExplicitFalse(q) {
			node.Insecure = true
		}
		return node, nil
	case "tuic":
		// tuic://uuid:password@host:port?congestion_control=bbr&udp_relay_mode=native&alpn=h3&sni=..&allow_insecure=1
		node.Protocol = model.ProtocolTUIC
		if u.User != nil {
			node.UUID = u.User.Username()
			if pwd, ok := u.User.Password(); ok {
				node.Password = pwd
			}
		}
		node.Congestion = firstNonEmpty(q.Get("congestion_control"), q.Get("congestion-control"))
		node.UDPRelayMode = firstNonEmpty(q.Get("udp_relay_mode"), q.Get("udp-relay-mode"))
		node.ZeroRTT = isTrue(firstNonEmpty(q.Get("zero_rtt_handshake"), q.Get("zero-rtt"), q.Get("reduce_rtt")))
		node.Network = ""
		node.Security = "tls"
		return node, nil
	case "wireguard", "wg":
		// wireguard://私钥@host:port?publickey=..&presharedkey=..&address=172.16.0.2/32&mtu=1280
		node.Protocol = model.ProtocolWireGuard
		if u.User != nil {
			node.PrivateKey = u.User.Username()
			if pwd, ok := u.User.Password(); ok && pwd != "" {
				node.PrivateKey = u.User.Username() + ":" + pwd
			}
		}
		node.PeerPublicKey = firstNonEmpty(q.Get("publickey"), q.Get("public_key"), q.Get("peer_public_key"))
		node.PreSharedKey = firstNonEmpty(q.Get("presharedkey"), q.Get("pre_shared_key"), q.Get("psk"))
		node.LocalAddress = firstNonEmpty(q.Get("address"), q.Get("local_address"), q.Get("ip"))
		node.Reserved = parseReserved(q.Get("reserved"))
		if mtu, err := strconv.Atoi(q.Get("mtu")); err == nil {
			node.MTU = mtu
		}
		node.Network = ""
		node.Security = ""
		return node, nil
	case "anytls":
		// anytls://password@host:port?sni=..&insecure=1&fp=chrome
		node.Protocol = model.ProtocolAnyTLS
		if u.User != nil {
			node.Password = u.User.Username()
			if pwd, ok := u.User.Password(); ok && pwd != "" {
				node.Password = u.User.Username() + ":" + pwd
			}
		}
		node.Network = ""
		node.Security = "tls"
		return node, nil
	case "socks", "socks5", "socks5h":
		// socks://user:pass@host:port#名称; 兼容 base64(user:pass)@host:port 与无认证
		node.Protocol = model.ProtocolSocks
		if u.Port() == "" {
			node.Port = 1080
		}
		if u.User != nil {
			if pwd, ok := u.User.Password(); ok {
				node.Username = u.User.Username()
				node.Password = pwd
			} else if dec, ok := decodeBase64(u.User.Username()); ok && strings.Contains(string(dec), ":") {
				parts := strings.SplitN(string(dec), ":", 2)
				node.Username = parts[0]
				node.Password = parts[1]
			} else {
				node.Username = u.User.Username()
			}
		}
		node.Network = ""
		node.Security = ""
		node.SNI = ""
		node.Host = ""
		node.Path = ""
		node.ALPN = nil
		node.Fingerprint = ""
		node.Insecure = false
		if q.Get("udp") == "false" || q.Get("udp") == "0" {
			node.DisableUDP = true
		}
		return node, nil
	case "tsubasa":
		// tsubasa://密码@host:port?transport=udp&obfs=tls&ip=10.9.0.0/24#名称
		// (AFK-in-RL 官方链接格式, 见其 subscribe 包; 密码在 userinfo, 非字母数字需 percent-encode)
		node.Protocol = model.ProtocolTsubasa
		if u.User != nil {
			node.Password = u.User.Username()
			if pwd, ok := u.User.Password(); ok && pwd != "" {
				node.Password = u.User.Username() + ":" + pwd
			}
		}
		node.TsubasaTransport = strings.ToLower(q.Get("transport"))
		node.TsubasaObfs = strings.ToLower(q.Get("obfs"))
		node.TsubasaLook = strings.ToLower(q.Get("look"))
		node.TsubasaHello = q.Get("hello")
		node.TsubasaIP = q.Get("ip")
		node.TsubasaAlso = q.Get("also")
		node.TsubasaPorts = q.Get("ports")
		node.TsubasaVia = q.Get("via")
		node.Network = ""
		node.Security = ""
		node.Host = ""
		node.Path = ""
		node.ALPN = nil
		node.Fingerprint = ""
		node.Insecure = false
		if node.TsubasaLook == "" {
			node.SNI = "" // 官方解析: look 为空时清掉 sni
		}
		if err := ValidateTsubasaFields(node); err != nil {
			return nil, err
		}
		return node, nil
	default:
		return nil, fmt.Errorf("unsupported protocol: %s", u.Scheme)
	}
}

// ValidateTsubasaFields 按官方 subscribe 解析规则校验 tsubasa 节点字段组合
// (链接解析与 Clash 映射共用)。只校验格式, 不判断 socks 模式能否承载
// (via/also/ports 的阻断在生成器里)。
func ValidateTsubasaFields(n *model.Node) error {
	if strings.TrimSpace(n.Server) == "" {
		return fmt.Errorf("tsubasa: 服务器地址为空")
	}
	if n.Port <= 0 || n.Port > 65535 {
		return fmt.Errorf("tsubasa: 端口不合法")
	}
	if n.Password == "" {
		return fmt.Errorf("tsubasa: 密码为空")
	}
	transport := n.TsubasaTransport
	switch transport {
	case "", "udp", "faketcp", "faketcp-auto":
	case "tcp":
		// 官方: 旧值 tcp 按 udp 处理, look=tls 时改 quic
		if n.TsubasaLook == "tls" {
			n.TsubasaTransport = "faketcp"
		} else {
			n.TsubasaTransport = "udp"
		}
		transport = n.TsubasaTransport
	default:
		return fmt.Errorf("tsubasa: transport 不支持: %s", transport)
	}
	switch n.TsubasaObfs {
	case "", "none", "tls":
	default:
		return fmt.Errorf("tsubasa: obfs 不支持: %s", n.TsubasaObfs)
	}
	switch n.TsubasaLook {
	case "", "quic", "tls":
	default:
		return fmt.Errorf("tsubasa: look 不支持: %s", n.TsubasaLook)
	}
	if n.TsubasaLook != "" && n.TsubasaObfs != "" && n.TsubasaObfs != "none" {
		return fmt.Errorf("tsubasa: look 与 obfs 互斥")
	}
	if n.TsubasaLook == "quic" && transport == "faketcp" {
		return fmt.Errorf("tsubasa: look=quic 只配 udp/faketcp-auto")
	}
	if n.TsubasaLook == "tls" && transport != "faketcp" {
		return fmt.Errorf("tsubasa: look=tls 只配 faketcp")
	}
	if n.TsubasaVia != "" && (n.TsubasaAlso != "" || n.TsubasaPorts != "") {
		return fmt.Errorf("tsubasa: via 不能与 also/ports 并存")
	}
	if (n.TsubasaAlso != "" || n.TsubasaPorts != "") && transport == "faketcp" {
		return fmt.Errorf("tsubasa: also/ports 只配 udp/faketcp-auto")
	}
	if ports := splitList(n.TsubasaPorts); len(ports) > 8 {
		return fmt.Errorf("tsubasa: ports 最多 8 个")
	} else {
		for _, p := range ports {
			if v, err := strconv.Atoi(p); err != nil || v <= 0 || v > 65535 {
				return fmt.Errorf("tsubasa: ports 含不合法端口")
			}
		}
	}
	return nil
}

// linkInsecureExplicitFalse 判断链接是否明确关闭了跳过证书校验
func linkInsecureExplicitFalse(q url.Values) bool {
	for _, k := range []string{"allowInsecure", "allow_insecure", "insecure", "skip-cert-verify", "skip_cert_verify", "allowinsecure"} {
		v := strings.ToLower(strings.TrimSpace(q.Get(k)))
		if v == "0" || v == "false" || v == "no" || v == "off" {
			return true
		}
	}
	return false
}

func parseVMessLink(link string) (*model.Node, error) {
	b64 := strings.TrimPrefix(link, "vmess://")
	decoded, ok := decodeBase64(strings.TrimSpace(b64))
	if !ok {
		return nil, fmt.Errorf("invalid vmess base64")
	}
	var data struct {
		V             interface{} `json:"v"`
		PS            string      `json:"ps"`
		Add           string      `json:"add"`
		Port          interface{} `json:"port"`
		ID            string      `json:"id"`
		Net           string      `json:"net"`
		Type          string      `json:"type"`
		Host          string      `json:"host"`
		Path          string      `json:"path"`
		TLS           interface{} `json:"tls"`
		SNI           string      `json:"sni"`
		ALPN          string      `json:"alpn"`
		FP            string      `json:"fp"`
		Scy           string      `json:"scy"`
		Mode          string      `json:"mode"`
		Encryption    string      `json:"encryption"`
		Insecure      interface{} `json:"insecure"`
		AllowInsecure interface{} `json:"allowInsecure"`
	}
	if err := json.Unmarshal(decoded, &data); err != nil {
		return nil, err
	}
	port := 443
	switch v := data.Port.(type) {
	case float64:
		port = int(v)
	case string:
		if p, err := strconv.Atoi(v); err == nil {
			port = p
		}
	}
	tag := data.PS
	if tag == "" {
		tag = data.Add
	}
	// 注意: host 是 ws/h2 的 Host 头, 不代表启用 TLS; 只有 tls 字段为 "tls"/true/1 时才开 TLS
	// (tls 在订阅里有字符串、布尔、数字三种写法, 之前只认字符串 "tls",
	//  写成 true/1 的节点会被当成明文, 往 443 发明文 ws 必然不通)
	sec := ""
	if tlsTruthy(data.TLS) {
		sec = "tls"
	}
	sni := data.SNI
	if sni == "" && sec == "tls" {
		sni = data.Host
	}
	network := data.Net
	if network == "tcp" || network == "raw" {
		network = ""
	}
	if network == "splithttp" {
		network = "xhttp"
	}
	return &model.Node{
		Tag:         tag,
		Protocol:    model.ProtocolVMess,
		Server:      data.Add,
		Port:        port,
		UUID:        data.ID,
		Network:     network,
		Path:        data.Path,
		Host:        data.Host,
		Security:    sec,
		SNI:         sni,
		ALPN:        splitList(data.ALPN),
		Fingerprint: data.FP,
		// scy 是 VMess 加密方式 (如 aes-128-gcm): 之前直接丢弃、生成器硬编码 auto,
		// 部分只认指定加密的服务端会握手失败; insecure/allowInsecure 同理, 之前也丢了,
		// SNI 与证书对不上的节点 (如 CDN 前置) 会因 x509 校验失败而不通
		Cipher:     data.Scy,
		Mode:       data.Mode,
		Encryption: data.Encryption,
		Insecure: tlsTruthy(data.Insecure) || tlsTruthy(data.AllowInsecure),
	}, nil
}

// tlsTruthy 兼容 VMess JSON 里 tls/insecure 的字符串、布尔、数字三种写法
func tlsTruthy(v interface{}) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return strings.EqualFold(strings.TrimSpace(t), "tls") || isTrue(t)
	case float64:
		return t != 0
	case nil:
		return false
	default:
		return false
	}
}

// decodeBase64 依次尝试标准/无填充/URL 安全编码 (订阅常见的三种写法)
func decodeBase64(s string) ([]byte, bool) {
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, true
		}
	}
	return nil, false
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func isTrue(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "1" || v == "true" || v == "yes"
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// linkInsecure 兼容各家客户端的"跳过证书校验"写法。
// Hysteria2 的 pinSHA256 (证书指纹锁定) 在 sing-box 中没有等价字段, 按惯例退化为跳过校验,
// 否则自签证书节点会报 "x509: certificate signed by unknown authority"。
func linkInsecure(q url.Values) bool {
	for _, k := range []string{"allowInsecure", "allow_insecure", "insecure", "skip-cert-verify", "skip_cert_verify", "allowinsecure"} {
		if isTrue(q.Get(k)) {
			return true
		}
	}
	for _, k := range []string{"pinSHA256", "pinsha256", "pin-sha256"} {
		if strings.TrimSpace(q.Get(k)) != "" {
			return true
		}
	}
	return false
}
