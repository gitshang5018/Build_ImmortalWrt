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
		"tproxy ip to :12345 meta mark set 0x200 accept",
		"tproxy ip6 to :12345 meta mark set 0x200 accept",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("chain text missing %q:\n%s", want, text)
		}
	}
}
