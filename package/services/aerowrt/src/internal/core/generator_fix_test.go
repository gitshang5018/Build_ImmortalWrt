package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aerowrt/internal/model"
)

func init() {
	// 测试默认: MosDNS 在线, 无本地规则集
	MosDNSAvailable = func(int) bool { return true }
	RuleSetDirs = []string{"/nonexistent"}
}

func gen(t *testing.T, s model.SystemSettings, nodes []model.Node, groups []model.OutboundGroup) map[string]interface{} {
	t.Helper()
	out, err := NewGenerator().GenerateSingboxConfig(s, nodes, groups)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

var twoNodes = []model.Node{
	{ID: "a", Tag: "A", Protocol: model.ProtocolVLESS, Server: "a.com", Port: 443, UUID: "u", Security: "tls", Flow: "xtls-rprx-vision"},
	{ID: "b", Tag: "B", Protocol: model.ProtocolSS, Server: "b.com", Port: 8388, Password: "p"},
}

func TestWebTrafficNotForcedDirect(t *testing.T) {
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", HttpPort: 9099}, twoNodes, nil)
	route := m["route"].(map[string]interface{})
	for _, r := range route["rules"].([]interface{}) {
		if _, ok := r.(map[string]interface{})["port"]; ok {
			t.Fatalf("destination port rule found, web traffic would bypass proxy: %v", r)
		}
	}
	if route["auto_detect_interface"] != true {
		t.Fatal("auto_detect_interface must be true with auto_route to avoid routing loops")
	}
	if route["default_domain_resolver"] != dnsDirectTag {
		t.Fatal("node domains must be resolved by direct DNS")
	}
}

func TestMosDNSLinkageAndFallback(t *testing.T) {
	s := model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeMosDNS, MosDNSPort: 5335}
	m := gen(t, s, twoNodes, nil)
	dns := m["dns"].(map[string]interface{})
	if dns["final"] != dnsMosTag {
		t.Fatalf("expected MosDNS as final dns, got %v", dns["final"])
	}
	raw, _ := json.Marshal(m["route"])
	if !strings.Contains(string(raw), `"invert":true`) || !strings.Contains(string(raw), tunAddr) {
		t.Fatalf("MosDNS upstream queries from router must not be hijacked back: %s", raw)
	}

	MosDNSAvailable = func(int) bool { return false }
	defer func() { MosDNSAvailable = func(int) bool { return true } }()
	m = gen(t, s, twoNodes, nil)
	if m["dns"].(map[string]interface{})["final"] != dnsRemoteTag {
		t.Fatal("expected fallback to built-in smart DNS when MosDNS is down")
	}
}

func TestGroupsValid(t *testing.T) {
	groups := []model.OutboundGroup{
		{ID: "1", Tag: "lb", Type: model.GroupTypeLoadBalance, Nodes: []string{"a", "b"}},
		{ID: "2", Tag: "empty", Type: model.GroupTypeSelector, Nodes: []string{"missing"}},
	}
	m := gen(t, model.SystemSettings{}, twoNodes, groups)
	raw, _ := json.Marshal(m["outbounds"])
	if strings.Contains(string(raw), "loadbalance") {
		t.Fatal("sing-box has no loadbalance outbound")
	}
	if strings.Contains(string(raw), "group-empty") {
		t.Fatal("empty group must not be referenced")
	}
}

func TestRuleSetsUsedWhenPresent(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"geoip-cn", "geosite-cn"} {
		os.WriteFile(filepath.Join(dir, n+".srs"), []byte("SRS\x01data"), 0644)
	}
	old := RuleSetDirs
	RuleSetDirs = []string{dir}
	defer func() { RuleSetDirs = old }()
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), `"geoip":`) {
		t.Fatal("legacy geoip field removed in sing-box 1.12")
	}
	if !strings.Contains(string(raw), `"rule_set":["geoip-cn"]`) || !strings.Contains(string(raw), `"rule_set":["geosite-cn"]`) {
		t.Fatalf("expected rule_set rules: %s", raw)
	}
}

func TestCustomDNSParse(t *testing.T) {
	s := parseDNSServer("https://dns.google/dns-query", "x")
	if s["type"] != "https" || s["server"] != "dns.google" || s["domain_resolver"] != dnsDirectTag {
		t.Fatalf("bad doh parse: %v", s)
	}
	s = parseDNSServer("tls://1.1.1.1:853", "y")
	if s["type"] != "tls" || s["server"] != "1.1.1.1" || s["server_port"] != 853 {
		t.Fatalf("bad dot parse: %v", s)
	}
}

func TestRealityKeyNormalizeAndSkip(t *testing.T) {
	good := "Z84J2IelR9ch3k8VtlVhhs5ycBUlXA7wHBWcBrjqnAw"
	for _, in := range []string{good, good + "=", strings.NewReplacer("-", "+", "_", "/").Replace(good) + "=", "%20" + good} {
		if k, err := NormalizeRealityKey(in); err != nil || k != good {
			t.Fatalf("%q -> %q %v", in, k, err)
		}
	}
	nodes := []model.Node{
		{ID: "bad", Tag: "BAD", Protocol: model.ProtocolVLESS, Server: "x.com", Port: 443, UUID: "u", Security: "reality", PublicKey: "abc"},
		twoNodes[1],
	}
	m := gen(t, model.SystemSettings{ActiveNodeID: "bad"}, nodes, nil)
	raw, _ := json.Marshal(m["outbounds"])
	if strings.Contains(string(raw), "BAD") {
		t.Fatal("invalid reality node must be skipped")
	}
}
