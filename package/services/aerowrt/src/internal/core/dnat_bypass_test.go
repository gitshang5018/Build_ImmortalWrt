package core

import (
	"strings"
	"testing"
)

func TestNftChainHasDnatBypassRule(t *testing.T) {
	withRule := "table inet fw4 {\n" +
		"\tchain mangle_prerouting {\n" +
		"\t\ttype filter hook prerouting priority mangle; policy accept;\n" +
		"\t\tct direction reply meta mark set 0x100 comment \"aerowrt-dnat-bypass\"\n" +
		"\t}\n" +
		"}\n"
	if !nftChainHasDnatBypassRule(withRule) {
		t.Fatalf("expected rule to be detected")
	}
	withoutRule := "table inet fw4 {\n" +
		"\tchain mangle_prerouting {\n" +
		"\t\ttype filter hook prerouting priority mangle; policy accept;\n" +
		"\t}\n" +
		"}\n"
	if nftChainHasDnatBypassRule(withoutRule) {
		t.Fatalf("expected no rule to be detected")
	}
	// 其他工具的标记规则 (不同注释) 不应误认
	otherMark := "\t\tct direction reply meta mark set 0x200 comment \"other-tool\"\n"
	if nftChainHasDnatBypassRule(otherMark) {
		t.Fatalf("other tool's mark rule must not match")
	}
}

func TestNftDnatBypassRuleHandle(t *testing.T) {
	out := "table inet fw4 {\n" +
		"\tchain mangle_prerouting {\n" +
		"\t\ttype filter hook prerouting priority mangle; policy accept;\n" +
		"\t\tct direction reply meta mark set 0x100 comment \"aerowrt-dnat-bypass\" # handle 7\n" +
		"\t}\n" +
		"}\n"
	if got := nftDnatBypassRuleHandle(out); got != "7" {
		t.Fatalf("handle = %q, want \"7\"", got)
	}
	if got := nftDnatBypassRuleHandle("table inet fw4 {\n\tchain mangle_prerouting {\n\t}\n}\n"); got != "" {
		t.Fatalf("handle = %q, want empty", got)
	}
}

func TestNftOldDnatBypassRuleHandle(t *testing.T) {
	// 60 版旧规则与新规则共存时, 只应找到旧规则的 handle
	out := "table inet fw4 {\n" +
		"\tchain mangle_prerouting {\n" +
		"\t\tct direction reply meta mark set 0x100 comment \"aerowrt-dnat-bypass\" # handle 9\n" +
		"\t\tct status dnat meta mark set 0x100 comment \"aerowrt-dnat-bypass\" # handle 7\n" +
		"\t}\n" +
		"}\n"
	if got := nftOldDnatBypassRuleHandle(out); got != "7" {
		t.Fatalf("old handle = %q, want \"7\"", got)
	}
	newOnly := "\t\tct direction reply meta mark set 0x100 comment \"aerowrt-dnat-bypass\" # handle 9\n"
	if got := nftOldDnatBypassRuleHandle(newOnly); got != "" {
		t.Fatalf("old handle = %q, want empty", got)
	}
}

func TestIpRuleHasFwmark(t *testing.T) {
	out := "0:\tfrom all lookup local\n" +
		"30:\tfrom all fwmark 0x100 lookup main\n" +
		"40:\tfrom all iif pppoe-wan lookup main\n" +
		"50:\tfrom all lookup main\n" +
		"32766:\tfrom all lookup main\n" +
		"32767:\tfrom all lookup default\n"
	if !ipRuleHasFwmark(out) {
		t.Fatalf("expected fwmark rule to be detected")
	}
	otherMark := "30:\tfrom all fwmark 0x200 lookup main\n"
	if ipRuleHasFwmark(otherMark) {
		t.Fatalf("other mark must not match")
	}
	otherTable := "30:\tfrom all fwmark 0x100 lookup 202\n"
	if ipRuleHasFwmark(otherTable) {
		t.Fatalf("same mark to another table must not match")
	}
}

func TestDnatBypassNftRuleArgs(t *testing.T) {
	args := dnatBypassNftRuleArgs()
	want := []string{"insert", "rule", "inet", "fw4", "mangle_prerouting",
		"ct", "direction", "reply", "meta", "mark", "set", "0x100",
		"comment", "aerowrt-dnat-bypass"}
	if len(args) != len(want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("args = %v, want %v", args, want)
		}
	}
}

func TestDnatBypassNftRuleText(t *testing.T) {
	// include 文件内容与运行时规则必须是同一条规则 (文本形式)
	text := dnatBypassNftRuleText()
	if !strings.Contains(text, "ct direction reply") || !strings.Contains(text, "meta mark set 0x100") {
		t.Fatalf("rule text = %q", text)
	}
	if !strings.Contains(text, "aerowrt-dnat-bypass") {
		t.Fatalf("rule text must carry the identifying comment: %q", text)
	}
}
