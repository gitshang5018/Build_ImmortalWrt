package core

import (
	"strings"
	"testing"

	"aerowrt/internal/model"
)

func TestParseCNList(t *testing.T) {
	v4, v6 := parseCNList("1.1.8.0/24\n\n# comment\n2001:250::/30\n8.8.8.8\nnot-an-ip\n2400:3200::1\n")
	if len(v4) != 2 || v4[0] != "1.1.8.0/24" || v4[1] != "8.8.8.8/32" {
		t.Fatalf("v4 parse wrong: %v", v4)
	}
	if len(v6) != 2 || v6[0] != "2001:250::/30" || v6[1] != "2400:3200::1/128" {
		t.Fatalf("v6 parse wrong: %v", v6)
	}
}

func TestCNBypassNftText(t *testing.T) {
	text := cnSetsNftText([]string{"1.1.8.0/24"}, []string{"2001:250::/30"})
	for _, want := range []string{"set aerowrt_cn4", "type ipv4_addr", "set aerowrt_cn6", "type ipv6_addr", "elements = { 1.1.8.0/24 }", "flags interval"} {
		if !strings.Contains(text, want) {
			t.Fatalf("sets text missing %q:\n%s", want, text)
		}
	}
	rules := cnBypassRuleTexts()
	if len(rules) != 4 {
		t.Fatalf("want 4 mark rules, got %d", len(rules))
	}
	for _, r := range rules {
		if !strings.Contains(r, "meta mark set 0x100") || !strings.Contains(r, cnBypassComment) {
			t.Fatalf("rule missing mark/comment: %s", r)
		}
	}
	// DNS 必须排除, 否则国内 DNS 服务器绕过 hijack-dns
	if !strings.Contains(rules[0], "th dport != 53") || !strings.Contains(rules[2], "th dport != 53") {
		t.Fatalf("tcp/udp rules must exclude dport 53: %v", rules)
	}
}

func TestKernelCNBypassAlwaysOn(t *testing.T) {
	if !(model.SystemSettings{}).KernelCNBypassEnabled() {
		t.Fatal("nil must be enabled")
	}
	// 写死常开: 存量 store 的显式 false 也忽略
	off := false
	if !(model.SystemSettings{KernelCNBypass: &off}).KernelCNBypassEnabled() {
		t.Fatal("explicit false must be ignored (always on)")
	}
	on := true
	if !(model.SystemSettings{KernelCNBypass: &on}).KernelCNBypassEnabled() {
		t.Fatal("explicit true must enable")
	}
}
