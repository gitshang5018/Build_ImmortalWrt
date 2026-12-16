package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aerowrt/internal/model"
)

// 直连域名必须排在 Fake-IP 规则之前走真实 DNS, 且禁用缓存 (旧假 IP 应答不能绕过)。
// 用户证据: 优选域名加入直连后 nslookup 仍返回 198.18.4.94, 关 Fake-IP 才返回真实 IP。
func TestDirectDomainBypassesFakeIP(t *testing.T) {
	ruleDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(ruleDir, "geosite-cn.srs"), []byte("SRS"), 0644); err != nil {
		t.Fatal(err)
	}
	old := RuleSetDirs
	RuleSetDirs = []string{ruleDir}
	defer func() { RuleSetDirs = old }()

	for _, mode := range []model.DNSMode{model.DNSModeSmart, model.DNSModeCustom} {
		s := model.SystemSettings{
			RoutingMode: "bypass_cn", DNSMode: mode, FakeIP: true,
			// 用户粘贴的各种写法都应规范化为 cf.example.com
			DirectDomains: []string{"https://CF.Example.com:443/path", "*.cf.example.com", ".cf.example.com."},
		}
		m := gen(t, s, twoNodes, nil)
		rules := m["dns"].(map[string]interface{})["rules"].([]interface{})
		directIdx, fakeIdx := -1, -1
		for i, r := range rules {
			rm := r.(map[string]interface{})
			if suffix, ok := rm["domain_suffix"].([]interface{}); ok && len(suffix) == 1 && suffix[0] == "cf.example.com" {
				directIdx = i
				if rm["server"] == dnsFakeIPTag || rm["server"] == nil {
					t.Fatalf("mode %s: direct domain must use real DNS, got %v", mode, rm)
				}
				if rm["disable_cache"] != true {
					t.Fatalf("mode %s: direct domain DNS rule must disable cache (stale fakeip answer), got %v", mode, rm)
				}
			}
			if rm["server"] == dnsFakeIPTag {
				fakeIdx = i
			}
		}
		if directIdx < 0 {
			t.Fatalf("mode %s: normalized direct domain DNS rule missing: %v", mode, rules)
		}
		if fakeIdx < 0 {
			t.Fatalf("mode %s: non-direct domains must still use fakeip: %v", mode, rules)
		}
		if directIdx > fakeIdx {
			t.Fatalf("mode %s: direct domain rule (%d) must precede fakeip rule (%d)", mode, directIdx, fakeIdx)
		}
	}

	// Fake-IP 关闭: 无 fakeip 服务器/规则, 直连域名仍真实解析
	m := gen(t, model.SystemSettings{
		RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, FakeIP: false,
		DirectDomains: []string{"cf.example.com"},
	}, twoNodes, nil)
	rules := m["dns"].(map[string]interface{})["rules"].([]interface{})
	found := false
	for _, r := range rules {
		rm := r.(map[string]interface{})
		if rm["server"] == dnsFakeIPTag {
			t.Fatalf("fakeip rule present while FakeIP disabled: %v", rm)
		}
		if suffix, ok := rm["domain_suffix"].([]interface{}); ok && len(suffix) == 1 && suffix[0] == "cf.example.com" {
			found = true
		}
	}
	if !found {
		t.Fatalf("direct domain DNS rule missing with FakeIP disabled: %v", rules)
	}
}

func TestNormalizeDomainList(t *testing.T) {
	got := normalizeDomainList([]string{
		"Example.COM", "https://a.b.com:8443/x?y=1", "*.c.com", ".d.com.",
		"example.com", "# comment", "", "user@e.com",
	})
	want := "example.com,a.b.com,c.com,d.com,e.com"
	if strings.Join(got, ",") != want {
		t.Fatalf("normalizeDomainList = %v, want %s", got, want)
	}
}
