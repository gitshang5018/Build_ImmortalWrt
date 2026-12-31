package parser

import (
	"aerowrt/internal/model"
	"strings"
	"testing"
)

func TestParseTsubasaLink(t *testing.T) {
	n, err := ParseNodeLink("tsubasa://secret123@203.0.113.7:15300?transport=faketcp-auto&obfs=tls&ip=10.9.0.0/24#HK1")
	if err != nil {
		t.Fatal(err)
	}
	if n.Protocol != model.ProtocolTsubasa || n.Tag != "HK1" || n.Server != "203.0.113.7" || n.Port != 15300 {
		t.Fatalf("node = %+v", n)
	}
	if n.Password != "secret123" || n.TsubasaTransport != "faketcp-auto" || n.TsubasaObfs != "tls" || n.TsubasaIP != "10.9.0.0/24" {
		t.Fatalf("tsubasa fields = %+v", n)
	}
}

func TestParseTsubasaLinkLook(t *testing.T) {
	n, err := ParseNodeLink("tsubasa://pw@host.example.com:15300?look=quic&sni=www.example.com&hello=browser#look-node")
	if err != nil {
		t.Fatal(err)
	}
	if n.TsubasaLook != "quic" || n.SNI != "www.example.com" || n.TsubasaHello != "browser" {
		t.Fatalf("look fields = %+v", n)
	}
	// look 为空时官方解析清掉 sni
	n, err = ParseNodeLink("tsubasa://pw@203.0.113.7:15300?sni=www.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if n.SNI != "" {
		t.Fatalf("sni 应被清掉: %+v", n)
	}
}

func TestParseTsubasaLinkInvalid(t *testing.T) {
	cases := []string{
		"tsubasa://@203.0.113.7:15300",                                  // 无密码
		"tsubasa://pw@203.0.113.7:15300?transport=bogus",                // transport 不支持
		"tsubasa://pw@203.0.113.7:15300?obfs=quic",                      // obfs 不支持
		"tsubasa://pw@203.0.113.7:15300?look=quic&obfs=tls",             // look/obfs 互斥
		"tsubasa://pw@203.0.113.7:15300?look=tls",                       // look=tls 只配 faketcp
		"tsubasa://pw@203.0.113.7:15300?look=quic&transport=faketcp",    // look=quic 不配 faketcp
		"tsubasa://pw@203.0.113.7:15300?via=relaypw&also=203.0.113.8",   // via 与 also 并存
		"tsubasa://pw@203.0.113.7:15300?transport=faketcp&ports=15301",  // ports 只配 udp/faketcp-auto
		"tsubasa://pw@203.0.113.7:15300?ports=1,2,3,4,5,6,7,8,9",        // ports 超过 8 个
		"tsubasa://pw@203.0.113.7:15300?ports=99999",                    // ports 端口不合法
	}
	for _, link := range cases {
		if _, err := ParseNodeLink(link); err == nil {
			t.Fatalf("应拒绝: %s", link)
		}
	}
}

func TestParseTsubasaSubscriptionList(t *testing.T) {
	content := "tsubasa://pw1@203.0.113.7:15300?obfs=tls&ip=10.9.0.0/24#HK1\ntsubasa://pw2@203.0.113.8:15300?obfs=tls#HK2\n"
	nodes, err := ParseSubscriptionContent(content)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 || nodes[0].Tag != "HK1" || nodes[1].Tag != "HK2" {
		t.Fatalf("nodes = %+v", nodes)
	}
}

func TestParseClashTsubasa(t *testing.T) {
	content := strings.Join([]string{
		"proxies:",
		"  - name: HK1-tsubasa",
		"    type: tsubasa",
		"    server: 203.0.113.7",
		"    port: 15300",
		"    password: secret123",
		"    transport: faketcp-auto",
		"    obfs: tls",
		"    ip: 10.9.0.0/24",
		"  - name: other",
		"    type: trojan",
		"    server: 203.0.113.9",
		"    port: 443",
		"    password: x",
	}, "\n")
	nodes, err := ParseSubscriptionContent(content)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 {
		t.Fatalf("nodes = %+v", nodes)
	}
	n := nodes[0]
	if n.Protocol != model.ProtocolTsubasa || n.TsubasaTransport != "faketcp-auto" || n.TsubasaObfs != "tls" || n.TsubasaIP != "10.9.0.0/24" || n.Password != "secret123" {
		t.Fatalf("clash tsubasa = %+v", n)
	}
}
