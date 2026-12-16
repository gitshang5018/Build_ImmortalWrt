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
			cur = &clashProxy{fields: map[string]string{}, opts: map[string]map[string]string{}}
			proxies = append(proxies, cur)
			curOpt = ""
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
		if val == "" && (strings.HasSuffix(key, "-opts") || key == "headers") {
			curOpt = key
			if _, exists := cur.opts[curOpt]; !exists {
				cur.opts[curOpt] = map[string]string{}
			}
			continue
		}
		// opts 子键缩进更深; 回到节点字段层级时清除 curOpt
		// 节点字段一般为 proxiesIndent+4, opts 子键 +6 以上, headers 子键更深
		if curOpt != "" && indent >= proxiesIndent+6 {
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
	default:
		return nil, false
	}
	return node, true
}

func parseClashList(v string) []string {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(v, "["), "]"))
	if v == "" {
		return nil
	}
	return splitList(strings.ReplaceAll(v, `"`, ""))
}
