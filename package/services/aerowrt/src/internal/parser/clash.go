package parser

import (
	"aerowrt/internal/model"
	"strconv"
	"strings"
)

// Clash/Mihomo YAML 订阅解析 (最小子集, 无 yaml 依赖)。
// 此前只认 base64 链接列表, 返回 Clash YAML 的订阅整份解析为 0 节点,
// 其中 network: xhttp 的节点自然"不识别"。这里解析 proxies: 列表的
// 常用字段与 *-opts 嵌套块, 参数原样保留。

type clashProxy struct {
	fields map[string]string
	opts   map[string]map[string]string // xhttp-opts / ws-opts / reality-opts 等
}

func parseClashYAML(content string) ([]model.Node, bool) {
	lines := strings.Split(strings.ReplaceAll(content, "\r", ""), "\n")
	inProxies := false
	var proxies []*clashProxy
	var cur *clashProxy
	curOpt := ""
	proxiesIndent := -1
	proxyIndent := -1 // proxies 列表项缩进, 更深的 "- " 是节点内嵌列表 (allowed-ips/reserved/peers)
	curListKey := ""
	inPeers := false

	for _, raw := range lines {
		if strings.TrimSpace(raw) == "" || strings.HasPrefix(strings.TrimSpace(raw), "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		line := strings.TrimSpace(raw)

		if !inProxies {
			if line == "proxies:" {
				inProxies = true
				proxiesIndent = indent
			}
			continue
		}
		// proxies 段结束: 回到同级或更外层的非列表键
		if indent <= proxiesIndent && !strings.HasPrefix(line, "- ") && line != "-" {
			break
		}
		if strings.HasPrefix(line, "- ") || line == "-" {
			if proxyIndent < 0 {
				proxyIndent = indent
			}
			if indent > proxyIndent {
				// 节点内嵌列表项, 不是新节点 (此前 allowed-ips/reserved/peers 的
				// 列表项会被当成新节点, 后续字段全串到假节点上)
				item := strings.TrimSpace(strings.TrimPrefix(line, "-"))
				if cur != nil && curListKey == "peers" {
					inPeers = true
					if k, v, ok := splitYAMLKV(item); ok {
						setPeerField(cur, k, v)
					}
				} else if cur != nil && curListKey != "" && item != "" {
					if cur.fields[curListKey] == "" {
						cur.fields[curListKey] = item
					} else {
						cur.fields[curListKey] += "," + item
					}
				}
				continue
			}
			cur = &clashProxy{fields: map[string]string{}, opts: map[string]map[string]string{}}
			proxies = append(proxies, cur)
			curOpt = ""
			curListKey = ""
			inPeers = false
			line = strings.TrimSpace(strings.TrimPrefix(line, "-"))
			if line == "" {
				continue
			}
			// 行内 flow 映射: - {name: x, type: vless, ...}
			if strings.HasPrefix(line, "{") {
				parseClashFlowMap(cur, line)
				continue
			}
		}
		if cur == nil {
			continue
		}
		key, val, ok := splitYAMLKV(line)
		if !ok {
			continue
		}
		if proxyIndent >= 0 && indent <= proxyIndent+2 {
			inPeers = false
			if val != "" {
				curListKey = ""
			}
		}
		if val == "" {
			switch key {
			case "allowed-ips", "dns", "reserved", "peers", "alpn", "also", "ports":
				curListKey = key
				curOpt = ""
				continue
			}
		}
		if inPeers && indent > proxyIndent+2 {
			curListKey = ""
			setPeerField(cur, key, val)
			continue
		}
		if val == "" && (strings.HasSuffix(key, "-opts") || key == "headers") {
			curOpt = key
			if _, exists := cur.opts[curOpt]; !exists {
				cur.opts[curOpt] = map[string]string{}
			}
			continue
		}
		// opts 子键缩进更深; 回到节点字段层级时清除 curOpt
		// 节点字段为列表项缩进+2, opts 子键 +4 以上, headers 子键更深
		if curOpt != "" && indent >= proxyIndent+4 {
			cur.opts[curOpt][key] = val
			continue
		}
		curOpt = ""
		if strings.HasPrefix(val, "{") {
			// reality-opts: {public-key: xxx, short-id: yyy} 行内写法
			sub := &clashProxy{fields: map[string]string{}, opts: map[string]map[string]string{}}
			parseClashFlowMap(sub, val)
			cur.opts[key] = sub.fields
			continue
		}
		cur.fields[key] = val
	}
	if !inProxies || len(proxies) == 0 {
		return nil, false
	}

	var nodes []model.Node
	for _, p := range proxies {
		if node, ok := clashProxyToNode(p); ok {
			nodes = append(nodes, *node)
		}
	}
	return nodes, true
}

func splitYAMLKV(line string) (string, string, bool) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", "", false
	}
	key := strings.Trim(strings.TrimSpace(line[:idx]), `"'`)
	val := strings.TrimSpace(line[idx+1:])
	// 去掉行尾注释 (值未加引号时)
	if !strings.HasPrefix(val, `"`) && !strings.HasPrefix(val, "'") {
		if c := strings.Index(val, " #"); c >= 0 {
			val = strings.TrimSpace(val[:c])
		}
	}
	return key, strings.Trim(val, `"'`), true
}

func parseClashFlowMap(p *clashProxy, s string) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(s, "{"), "}"))
	// 按逗号切分, 但跳过 [] 内的逗号 (alpn: [h2, http/1.1])
	var parts []string
	depth := 0
	start := 0
	for i, r := range s {
		switch r {
		case '[':
			depth++
		case ']':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, s[start:])
	for _, part := range parts {
		if key, val, ok := splitYAMLKV(strings.TrimSpace(part)); ok {
			p.fields[key] = val
		}
	}
}

func clashProxyToNode(p *clashProxy) (*model.Node, bool) {
	f := p.fields
	typ := strings.ToLower(f["type"])
	server := f["server"]
	if typ == "" || server == "" {
		return nil, false
	}
	port := 443
	if v, err := strconv.Atoi(f["port"]); err == nil {
		port = v
	}
	network := strings.ToLower(firstNonEmpty(f["network"], "tcp"))
	if network == "tcp" || network == "raw" {
		network = ""
	}
	if network == "splithttp" {
		network = "xhttp"
	}
	node := &model.Node{
		Tag:         firstNonEmpty(f["name"], server),
		Server:      server,
		Port:        port,
		UUID:        f["uuid"],
		Password:    f["password"],
		Network:     network,
		Flow:        f["flow"],
		Encryption:  f["encryption"],
		SNI:         firstNonEmpty(f["servername"], f["sni"]),
		Fingerprint: firstNonEmpty(f["client-fingerprint"], f["fingerprint"]),
		Insecure:    isTrue(firstNonEmpty(f["skip-cert-verify"], f["insecure"])),
		ALPN:        parseClashList(f["alpn"]),
	}
	if isTrue(f["tls"]) {
		node.Security = "tls"
	}
	if ro, ok := p.opts["reality-opts"]; ok {
		node.Security = "reality"
		node.PublicKey = ro["public-key"]
		node.ShortID = ro["short-id"]
	}
	// 传输 opts: path/host/mode 原样保留 (xhttp 参数改动会导致不通)
	for _, optName := range []string{"xhttp-opts", "ws-opts", "h2-opts", "http-opts", "grpc-opts"} {
		if o, ok := p.opts[optName]; ok {
			node.Path = firstNonEmpty(node.Path, o["path"], o["grpc-service-name"])
			node.Host = firstNonEmpty(node.Host, o["host"])
			node.Mode = firstNonEmpty(node.Mode, o["mode"])
		}
	}
	if h, ok := p.opts["headers"]; ok {
		node.Host = firstNonEmpty(node.Host, h["Host"], h["host"])
	}
	node.Host = firstNonEmpty(node.Host, f["host"])

	switch typ {
	case "vless":
		node.Protocol = model.ProtocolVLESS
	case "vmess":
		node.Protocol = model.ProtocolVMess
		node.Cipher = f["cipher"]
	case "trojan":
		node.Protocol = model.ProtocolTrojan
		if node.Security == "" {
			node.Security = "tls"
		}
	case "ss", "shadowsocks":
		node.Protocol = model.ProtocolSS
		node.Method = firstNonEmpty(f["cipher"], "aes-128-gcm")
		node.Plugin = f["plugin"]
	case "hysteria2", "hy2":
		node.Protocol = model.ProtocolHysteria2
		node.Network = ""
		node.Obfs = f["obfs"]
		node.ObfsPassword = f["obfs-password"]
		node.ServerPorts = firstNonEmpty(f["ports"], f["mport"])
		node.HopInterval = f["hop-interval"]
		if v, err := strconv.Atoi(strings.TrimSuffix(f["up"], " Mbps")); err == nil {
			node.UpMbps = v
		}
		if v, err := strconv.Atoi(strings.TrimSuffix(f["down"], " Mbps")); err == nil {
			node.DownMbps = v
		}
		if !isTrue(f["skip-cert-verify"]) && f["skip-cert-verify"] == "" {
			node.Insecure = true // 与链接解析一致: HY2 默认跳过校验
		}
	case "tuic":
		node.Protocol = model.ProtocolTUIC
		node.Network = ""
		node.Security = "tls"
		node.Congestion = f["congestion-controller"]
		node.UDPRelayMode = f["udp-relay-mode"]
	case "anytls":
		node.Protocol = model.ProtocolAnyTLS
		node.Network = ""
		node.Security = "tls"
	case "socks5", "socks":
		node.Protocol = model.ProtocolSocks
		node.Network = ""
		node.Security = ""
		node.Username = f["username"]
		if f["udp"] == "false" || f["udp"] == "0" {
			node.DisableUDP = true
		}
	case "wireguard", "wg":
		// WARP 订阅就是这类节点: 此前没有这个 case, 整份订阅解析为 0 节点,
		// 界面报 "No valid proxy nodes found in content"
		node.Protocol = model.ProtocolWireGuard
		node.Network = ""
		node.Security = ""
		node.PrivateKey = firstNonEmpty(f["private-key"], f["private_key"])
		node.PeerPublicKey = firstNonEmpty(f["public-key"], f["public_key"])
		node.PreSharedKey = firstNonEmpty(f["pre-shared-key"], f["preshared-key"], f["pre_shared_key"])
		node.LocalAddress = clashWGAddress(f)
		node.Reserved = parseReserved(f["reserved"])
		if v, err := strconv.Atoi(f["mtu"]); err == nil {
			node.MTU = v
		}
		if node.PrivateKey == "" || node.PeerPublicKey == "" {
			return nil, false
		}
	case "tsubasa":
		// 非标准格式 (mihomo 不支持 tsubasa): 字段与官方 tsubasa:// 链接 query 一一对应
		node.Protocol = model.ProtocolTsubasa
		node.Network = ""
		node.Security = ""
		node.TsubasaTransport = strings.ToLower(f["transport"])
		node.TsubasaObfs = strings.ToLower(f["obfs"])
		node.TsubasaLook = strings.ToLower(f["look"])
		node.TsubasaHello = f["hello"]
		node.TsubasaIP = firstNonEmpty(f["ip"], f["tun-addr"])
		node.TsubasaAlso = strings.Join(parseClashList(f["also"]), ",")
		node.TsubasaPorts = strings.Join(parseClashList(f["ports"]), ",")
		node.TsubasaVia = f["via"]
		node.SNI = firstNonEmpty(node.SNI, f["look-name"])
		if node.TsubasaLook == "" {
			node.SNI = ""
		}
		if err := ValidateTsubasaFields(node); err != nil {
			return nil, false
		}
	default:
		return nil, false
	}
	return node, true
}

// setPeerField 把 Mihomo wireguard peers: 列表里的对端字段并到节点字段
// (只取第一个对端, 与生成器单 peer 一致; 已有值不覆盖)。
func setPeerField(p *clashProxy, key, val string) {
	switch key {
	case "server", "port", "public-key", "pre-shared-key", "reserved":
		if p.fields[key] == "" {
			p.fields[key] = val
		}
	}
}

// clashWGAddress 拼隧道地址: Mihomo 写 ip/ipv6 两个字段且常不带前缀长度,
// sing-box endpoint address 要求 CIDR, 缺前缀时 IPv4 补 /32、IPv6 补 /128。
func clashWGAddress(f map[string]string) string {
	var addrs []string
	for _, item := range []struct{ v, suffix string }{
		{firstNonEmpty(f["ip"], f["address"]), "/32"},
		{f["ipv6"], "/128"},
	} {
		v := strings.TrimSpace(item.v)
		if v == "" {
			continue
		}
		if !strings.Contains(v, "/") {
			v += item.suffix
		}
		addrs = append(addrs, v)
	}
	return strings.Join(addrs, ",")
}

// parseReserved 解析 reserved: [12, 34, 56] / "12,34,56" / 块列表拼成的逗号串。
// 只认恰好 3 个 0-255 字节 (WARP client_id), 其它写法返回 nil 不带坏配置。
func parseReserved(v string) []int {
	parts := parseClashList(v)
	if len(parts) != 3 {
		return nil
	}
	out := make([]int, 0, 3)
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 || n > 255 {
			return nil
		}
		out = append(out, n)
	}
	return out
}

func parseClashList(v string) []string {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(v, "["), "]"))
	if v == "" {
		return nil
	}
	return splitList(strings.ReplaceAll(v, `"`, ""))
}
