package parser

import (
	"testing"

	"aerowrt/internal/model"
)

func TestParseClashYAMLXhttp(t *testing.T) {
	content := `
proxies:
  - name: "xhttp-cdn"
    type: vless
    server: cdn.example.com
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
    network: xhttp
    tls: true
    udp: true
    flow: ""
    encryption: none
    servername: cdn.example.com
    client-fingerprint: chrome
    alpn: [h2, http/1.1]
    xhttp-opts:
      path: /cdn-path
      host: cdn.example.com
      mode: auto
  - name: reality-node
    type: vless
    server: 203.0.113.10
    port: 443
    uuid: 11111111-2222-3333-4444-555555555555
    network: tcp
    tls: true
    flow: xtls-rprx-vision
    servername: www.example.com
    reality-opts:
      public-key: fakepubkey
      short-id: abcd
proxy-groups:
  - name: auto
    type: url-test
`
	nodes, err := ParseSubscriptionContent(content)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("Clash YAML 应解析 2 节点, got %d err=%v", len(nodes), err)
	}
	n := nodes[0]
	if n.Network != "xhttp" || n.Mode != "auto" || n.Path != "/cdn-path" || n.Host != "cdn.example.com" {
		t.Fatalf("xhttp 参数丢失: %+v", n)
	}
	if n.Security != "tls" || n.SNI != "cdn.example.com" || len(n.ALPN) != 2 || n.ALPN[0] != "h2" || n.ALPN[1] != "http/1.1" {
		t.Fatalf("xhttp TLS/ALPN 丢失: %+v", n)
	}
	if nodes[1].Security != "reality" || nodes[1].PublicKey != "fakepubkey" || nodes[1].Flow != "xtls-rprx-vision" {
		t.Fatalf("reality 参数丢失: %+v", nodes[1])
	}
}

func TestParseXhttpLinkEncodedParams(t *testing.T) {
	// alpn 逗号编码、path 含编码斜杠与查询串、encryption=none
	link := "vless://11111111-2222-3333-4444-555555555555@cdn.example.com:443?encryption=none&security=tls&sni=cdn.example.com&alpn=h2%2Chttp%2F1.1&type=xhttp&host=cdn.example.com&path=%2Fcdn%3Fed%3D2048&mode=auto#xhttp-cdn"
	n, err := ParseNodeLink(link)
	if err != nil {
		t.Fatalf("xhttp 链接解析失败: %v", err)
	}
	if n.Network != "xhttp" || n.Mode != "auto" || n.Path != "/cdn?ed=2048" || len(n.ALPN) != 2 {
		t.Fatalf("xhttp 编码参数丢失: %+v", n)
	}
}

func TestParseClashYAMLSocks5(t *testing.T) {
	content := "proxies:\n  - name: HK-SOCKS\n    type: socks5\n    server: hk.example.com\n    port: 1080\n    username: alice\n    password: secret\n    udp: true\n  - name: JP-SOCKS\n    type: socks5\n    server: jp.example.com\n    port: 2080\n    udp: false\n"
	nodes, err := ParseSubscriptionContent(content)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("clash socks5 parse: %d nodes err=%v", len(nodes), err)
	}
	if nodes[0].Protocol != model.ProtocolSocks || nodes[0].Username != "alice" || nodes[0].Password != "secret" || nodes[0].DisableUDP {
		t.Errorf("clash socks5 auth node: %+v", nodes[0])
	}
	if nodes[1].Protocol != model.ProtocolSocks || !nodes[1].DisableUDP || nodes[1].Port != 2080 {
		t.Errorf("clash socks5 no-udp node: %+v", nodes[1])
	}
}
