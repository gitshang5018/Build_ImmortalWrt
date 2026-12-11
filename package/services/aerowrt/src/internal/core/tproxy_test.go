package core

import (
	"strings"
	"testing"

	"aerowrt/internal/model"
)

func TestPrimaryInboundModes(t *testing.T) {
	tun := primaryInbound(model.SystemSettings{})
	if tun["type"] != "tun" || tun["interface_name"] != "tun0" {
		t.Fatalf("default must be tun: %v", tun)
	}
	tp := primaryInbound(model.SystemSettings{InboundMode: "tproxy"})
	if tp["type"] != "tproxy" || tp["listen_port"] != TProxyPort {
		t.Fatalf("tproxy inbound wrong: %v", tp)
	}
}

func TestTProxyChainText(t *testing.T) {
	text := tproxyChainText()
	for _, want := range []string{
		"chain aerowrt_tproxy",
		"priority mangle + 10",
		"meta mark 0x100 return", // CN 绕过/回包不劫持
		"fib daddr type local return",
		"ip daddr 255.255.255.255 return",
		"udp dport { 67, 68 } return",
		"tproxy ip to :12345 meta mark set 0x200 accept",
		"tproxy ip6 to :12345 meta mark set 0x200 accept",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("chain text missing %q:\n%s", want, text)
		}
	}
}

func TestDirectDomainRealDNS(t *testing.T) {
	// 自定义直连域名必须真实解析 (dns-direct), 不能进 Fake-IP:
	// 假 IP + direct 出站 = 连不上
	m := gen(t, model.SystemSettings{
		RoutingMode:   "bypass_cn",
		DNSMode:       model.DNSModeSmart,
		FakeIP:        true,
		DirectDomains: []string{"a.com"},
	}, twoNodes, nil)
	dns := m["dns"].(map[string]interface{})
	rules, _ := dns["rules"].([]interface{})
	found := false
	for _, r := range rules {
		rm := r.(map[string]interface{})
		if suffix, ok := rm["domain_suffix"].([]interface{}); ok && len(suffix) == 1 && suffix[0] == "a.com" {
			if rm["server"] != dnsDirectTag {
				t.Fatalf("direct domain must resolve via dns-direct, got %v", rm)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("direct domain DNS rule missing: %v", rules)
	}
}
