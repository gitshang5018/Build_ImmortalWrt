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
		node.PublicKey = q.Get("pbk")
		node.ShortID = q.Get("sid")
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
		node.ObfsPassword = q.Get("obfs-password")
		node.Network = ""
		return node, nil
	default:
		return nil, fmt.Errorf("unsupported protocol: %s", u.Scheme)
	}
}

func parseVMessLink(link string) (*model.Node, error) {
	b64 := strings.TrimPrefix(link, "vmess://")
	decoded, ok := decodeBase64(strings.TrimSpace(b64))
	if !ok {
		return nil, fmt.Errorf("invalid vmess base64")
	}
	var data struct {
		V    interface{} `json:"v"`
		PS   string      `json:"ps"`
		Add  string      `json:"add"`
		Port interface{} `json:"port"`
		ID   string      `json:"id"`
		Net  string      `json:"net"`
		Type string      `json:"type"`
		Host string      `json:"host"`
		Path string      `json:"path"`
		TLS  string      `json:"tls"`
		SNI  string      `json:"sni"`
		ALPN string      `json:"alpn"`
		FP   string      `json:"fp"`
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
	// 注意: host 是 ws/h2 的 Host 头, 不代表启用 TLS; 只有 tls 字段为 "tls" 时才开 TLS
	sec := ""
	if strings.EqualFold(data.TLS, "tls") {
		sec = "tls"
	}
	sni := data.SNI
	if sni == "" && sec == "tls" {
		sni = data.Host
	}
	network := data.Net
	if network == "tcp" {
		network = ""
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
	}, nil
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
