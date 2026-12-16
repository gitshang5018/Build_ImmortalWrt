package parser

import (
	"encoding/base64"
	"testing"
	"aerowrt/internal/model"
)

func TestParseVLESSLink(t *testing.T) {
	link := "vless://a8b1c2d3-0000-0000-0000-000000000001@hk.node.com:443?security=reality&sni=hk.node.com&fp=chrome&pbk=testpubkey#%E9%A6%99%E6%B8%AF01"
	node, err := ParseNodeLink(link)
	if err != nil {
		t.Fatalf("ParseNodeLink error: %v", err)
	}

	if node.Protocol != model.ProtocolVLESS || node.Port != 443 || node.Tag != "香港01" {
		t.Errorf("unexpected parsed node: %+v", node)
	}
}

func TestParseBase64Subscription(t *testing.T) {
	raw := "vless://a8b1c2d3-0000-0000-0000-000000000001@hk.node.com:443?security=reality&sni=hk.node.com&fp=chrome&pbk=testpubkey#%E9%A6%99%E6%B8%AF01\ntrojan://mypw@jp.node.com:443#%E6%97%A5%E6%9C%AC02"
	content := base64.StdEncoding.EncodeToString([]byte(raw))

	nodes, err := ParseSubscriptionContent(content)
	if err != nil {
		t.Fatalf("ParseSubscriptionContent error: %v", err)
	}

	if len(nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(nodes))
	}
	if nodes[1].Protocol != model.ProtocolTrojan || nodes[1].Tag != "日本02" {
		t.Errorf("second node mismatch: %+v", nodes[1])
	}
}

func TestParseVMessAndSSLink(t *testing.T) {
	// VMess test
	vmessJSON := `{"v":"2","ps":"新加坡01","add":"sg.node.com","port":443,"id":"11111111-2222-3333-4444-555555555555","net":"ws","path":"/ws","tls":"tls","host":"sg.node.com"}`
	vmessLink := "vmess://" + base64.StdEncoding.EncodeToString([]byte(vmessJSON))

	vNode, err := ParseNodeLink(vmessLink)
	if err != nil {
		t.Fatalf("Parse VMess error: %v", err)
	}
	if vNode.Protocol != model.ProtocolVMess || vNode.Tag != "新加坡01" || vNode.Server != "sg.node.com" || vNode.Path != "/ws" {
		t.Errorf("unexpected vmess node: %+v", vNode)
	}

	// SS test
	ssLink := "ss://YWVzLTEyOC1nY206cGFzczEyMw==@ss.node.com:8388#%E7%BE%8E%E5%9B%BD01"
	sNode, err := ParseNodeLink(ssLink)
	if err != nil {
		t.Fatalf("Parse SS error: %v", err)
	}
	if sNode.Protocol != model.ProtocolSS || sNode.Method != "aes-128-gcm" || sNode.Password != "pass123" || sNode.Tag != "美国01" {
		t.Errorf("unexpected SS node: %+v", sNode)
	}
}


func TestParseVlessVisionAndVmessHost(t *testing.T) {
	n, err := ParseNodeLink("vless://uuid@a.com:443?security=reality&flow=xtls-rprx-vision&pbk=k&sid=1&sni=www.apple.com&fp=safari&type=tcp#HK")
	if err != nil || n.Flow != "xtls-rprx-vision" || n.Fingerprint != "safari" || n.Network != "" {
		t.Fatalf("vless parse: %+v %v", n, err)
	}
	// vmess ws 非 TLS 节点: host 只是 Host 头, 不能被当成开启 TLS
	raw := base64.StdEncoding.EncodeToString([]byte(`{"ps":"x","add":"v.com","port":"80","id":"u","net":"ws","host":"cdn.com","path":"/p","tls":""}`))
	n, err = ParseNodeLink("vmess://" + raw)
	if err != nil || n.Security != "" || n.Host != "cdn.com" {
		t.Fatalf("vmess parse: %+v %v", n, err)
	}
	n, err = ParseNodeLink("hysteria2://pw@h.com:443?insecure=1&obfs=salamander&obfs-password=o#H")
	if err != nil || !n.Insecure || n.ObfsPassword != "o" {
		t.Fatalf("hy2 parse: %+v %v", n, err)
	}
}

func TestParseTUICAndAnyTLS(t *testing.T) {
	n, err := ParseNodeLink("tuic://11111111-2222-3333-4444-555555555555:secret@hk.example.com:443?congestion_control=bbr&udp_relay_mode=quic&alpn=h3&sni=hk.example.com&allow_insecure=1#TUIC-HK")
	if err != nil { t.Fatal(err) }
	if n.Protocol != "tuic" || n.UUID == "" || n.Password != "secret" || n.Congestion != "bbr" || n.UDPRelayMode != "quic" || !n.Insecure {
		t.Fatalf("tuic parse wrong: %+v", n)
	}
	n, err = ParseNodeLink("anytls://secret2@jp.example.com:8443?sni=jp.example.com&insecure=1&fp=chrome#AnyTLS-JP")
	if err != nil { t.Fatal(err) }
	if n.Protocol != "anytls" || n.Password != "secret2" || n.Port != 8443 || n.Fingerprint != "chrome" || !n.Insecure {
		t.Fatalf("anytls parse wrong: %+v", n)
	}
}

func TestParseXHTTPLinkPreservesParams(t *testing.T) {
	link := "vless://11111111-2222-3333-4444-555555555555@cdn.example.com:443?encryption=none&security=tls&sni=cdn.example.com&fp=chrome&alpn=h2,http/1.1&type=xhttp&host=cdn.example.com&path=%2Fcdn-path&mode=auto#xhttp-node"
	n, err := ParseNodeLink(link)
	if err != nil {
		t.Fatal(err)
	}
	if n.Network != "xhttp" || n.Mode != "auto" || n.Path != "/cdn-path" || n.Host != "cdn.example.com" {
		t.Fatalf("xhttp 参数丢失: %+v", n)
	}
	if len(n.ALPN) != 2 || n.ALPN[0] != "h2" || n.ALPN[1] != "http/1.1" {
		t.Fatalf("ALPN 必须原样保留: %v", n.ALPN)
	}
	if n.Security != "tls" || n.SNI != "cdn.example.com" || n.Fingerprint != "chrome" || n.Encryption != "none" {
		t.Fatalf("tls 参数丢失: %+v", n)
	}
}

func TestParseSplithttpAndReality(t *testing.T) {
	link := "vless://11111111-2222-3333-4444-555555555555@203.0.113.10:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=www.example.com&fp=chrome&pbk=pubkey&sid=abcd&spx=%2F&type=splithttp&mode=stream-one#reality-xhttp"
	n, err := ParseNodeLink(link)
	if err != nil {
		t.Fatal(err)
	}
	if n.Network != "xhttp" || n.Mode != "stream-one" {
		t.Fatalf("splithttp 应归一为 xhttp 且保留 mode: %+v", n)
	}
	if n.PublicKey != "pubkey" || n.ShortID != "abcd" || n.SpiderX != "/" || n.Flow != "xtls-rprx-vision" {
		t.Fatalf("reality 参数丢失: %+v", n)
	}
}

func TestParseSocksLink(t *testing.T) {
	// 认证
	n, err := ParseNodeLink("socks5://alice:secret@hk.example.com:1080#HK-SOCKS")
	if err != nil || n.Protocol != model.ProtocolSocks || n.Username != "alice" || n.Password != "secret" || n.Server != "hk.example.com" || n.Port != 1080 || n.Tag != "HK-SOCKS" {
		t.Fatalf("socks auth parse: %+v err=%v", n, err)
	}
	// 无认证 + 默认端口
	n, err = ParseNodeLink("socks://jp.example.com#JP")
	if err != nil || n.Username != "" || n.Password != "" || n.Port != 1080 {
		t.Fatalf("socks no-auth parse: %+v err=%v", n, err)
	}
	// base64 userinfo
	b64 := base64.StdEncoding.EncodeToString([]byte("bob:hunter2"))
	n, err = ParseNodeLink("socks://" + b64 + "@sg.example.com:2080#SG")
	if err != nil || n.Username != "bob" || n.Password != "hunter2" || n.Port != 2080 {
		t.Fatalf("socks base64 parse: %+v err=%v", n, err)
	}
	// IPv6
	n, err = ParseNodeLink("socks5://u:p@[2001:db8::1]:1080#V6")
	if err != nil || n.Server != "2001:db8::1" || n.Port != 1080 {
		t.Fatalf("socks ipv6 parse: %+v err=%v", n, err)
	}
	// udp=false
	n, err = ParseNodeLink("socks://u:p@hk.example.com:1080?udp=false#NOUDP")
	if err != nil || !n.DisableUDP {
		t.Fatalf("socks udp=false parse: %+v err=%v", n, err)
	}
}
