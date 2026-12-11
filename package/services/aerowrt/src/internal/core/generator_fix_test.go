package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aerowrt/internal/model"
	"aerowrt/internal/updater"
)

func init() {
	// 测试默认: MosDNS 在线, 无本地规则集, 无本机监听端口、无端口转发 (避免 CI 机器的状态干扰精确断言)
	MosDNSAvailable = func(int) bool { return true }
	RuleSetDirs = []string{"/nonexistent"}
	ProcNetDir = "/nonexistent"
	FirewallConfigPath = "/nonexistent"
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

func TestOptionalDnsFeatures(t *testing.T) {
	// 默认全关: 不出现任何可选功能, 行为与旧版一致
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	for _, s := range []string{"dns-fakeip", "geosite-ads", `"optimistic"`, "dns-adg"} {
		if strings.Contains(string(raw), s) {
			t.Fatalf("optional feature %s must be off by default: %s", s, raw)
		}
	}

	// Fake-IP + 乐观缓存 (smart 模式): fakeip 服务器 + 非 CN 域名走 fakeip (invert 规则)
	// + final 为真实上游 (sing-box 禁止 final=fakeip: default server cannot be fakeip)
	// + 假 IP 段走代理 + optimistic; 只做 IPv4 (TUN 排除了 fc00::/7, IPv6 假 IP 进不了 TUN)。
	// Fake-IP 需要 geosite-cn 才能分国内外, 先放一个占位规则集文件。
	ruleDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(ruleDir, "geosite-cn.srs"), []byte("SRS"), 0644); err != nil {
		t.Fatal(err)
	}
	oldRuleSetDirs := RuleSetDirs
	RuleSetDirs = []string{ruleDir}
	defer func() { RuleSetDirs = oldRuleSetDirs }()
	MosDNSAvailable = func(int) bool { return false }
	defer func() { MosDNSAvailable = func(int) bool { return true } }()
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, FakeIP: true, DnsOptimisticCache: true}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if !strings.Contains(string(raw), `"type":"fakeip"`) || !strings.Contains(string(raw), `"tag":"dns-fakeip"`) {
		t.Fatalf("expected fakeip dns server: %s", raw)
	}
	if strings.Contains(string(raw), "inet6_range") {
		t.Fatalf("fake-ip must be IPv4-only (TUN excludes fc00::/7): %s", raw)
	}
	if m["dns"].(map[string]interface{})["final"] != dnsRemoteTag {
		t.Fatalf("dns final must be a real server (sing-box forbids final=fakeip), got %v", m["dns"].(map[string]interface{})["final"])
	}
	if !strings.Contains(string(raw), `"mode":"and","rewrite_ttl":60,"rules":[{"invert":true,"rule_set":["geosite-cn"]},{"query_type":["A","AAAA"]}],"server":"dns-fakeip"`) {
		t.Fatalf("expected only non-CN A/AAAA queries routed to fakeip: %s", raw)
	}
	if !strings.Contains(string(raw), `"ip_cidr":["198.18.0.0/15"]`) {
		t.Fatalf("expected fake-ip range routed to proxy: %s", raw)
	}
	if !strings.Contains(string(raw), `"optimistic":{"enabled":true}`) {
		t.Fatalf("expected optimistic dns cache: %s", raw)
	}

	// 没有 geosite-cn 时 Fake-IP 无法分国内外, 退回真实解析 (不出现 fakeip 服务器)
	RuleSetDirs = []string{"/nonexistent"}
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, FakeIP: true}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if strings.Contains(string(raw), "dns-fakeip") {
		t.Fatalf("fake-ip must be disabled without geosite-cn (cannot split CN/non-CN): %s", raw)
	}
	if m["dns"].(map[string]interface{})["final"] != dnsRemoteTag {
		t.Fatalf("dns final must be dns-remote without geosite-cn, got %v", m["dns"].(map[string]interface{})["final"])
	}

	// Fake-IP + 乐观缓存在 MosDNS 模式下必须被忽略 (MosDNS 做真实 IP 分流 + 自身缓存)
	MosDNSAvailable = func(int) bool { return true }
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeMosDNS, MosDNSPort: 5335, FakeIP: true, DnsOptimisticCache: true}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if strings.Contains(string(raw), "dns-fakeip") || strings.Contains(string(raw), `"optimistic"`) {
		t.Fatalf("fake-ip/optimistic cache must be ignored in mosdns mode: %s", raw)
	}

	// 广告拦截: 文件不存在时静默不启用; 文件存在时 DNS 层 + 路由层同时拦截
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, AdBlock: true}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if strings.Contains(string(raw), "geosite-ads") {
		t.Fatalf("adblock must stay off when the rule-set file is missing: %s", raw)
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "geosite-category-ads-all.srs"), []byte("SRS\x01data"), 0644)
	old := RuleSetDirs
	RuleSetDirs = []string{dir}
	defer func() { RuleSetDirs = old }()
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, AdBlock: true}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if !strings.Contains(string(raw), `"tag":"geosite-ads"`) {
		t.Fatalf("expected ads rule-set registered: %s", raw)
	}
	if !strings.Contains(string(raw), `"rule_set":["geosite-ads"]`) || strings.Count(string(raw), `"action":"reject"`) < 2 {
		t.Fatalf("expected ads reject in both dns and route rules: %s", raw)
	}
}

func TestCustomAdBlockSources(t *testing.T) {
	srcURL := "https://example.com/my-ads.srs"
	missingURL := "https://example.com/not-downloaded.srs"
	tag := updater.CustomAdBlockTag(srcURL)

	// 默认关闭: 自定义来源与自定义域名都不出现
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, AdBlockSources: []string{srcURL}, AdBlockCustomDomains: []string{"ads.example.com"}}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), "adblock-custom") || strings.Contains(string(raw), "ads.example.com") {
		t.Fatalf("custom adblock must stay off when AdBlock is off: %s", raw)
	}

	// 开关打开但文件未下载: 自定义来源静默跳过, 自定义域名照常拦截 (不需要下载)
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, AdBlock: true, AdBlockSources: []string{srcURL}, AdBlockCustomDomains: []string{"ads.example.com"}}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if strings.Contains(string(raw), tag) {
		t.Fatalf("custom source must be skipped when its file is missing: %s", raw)
	}
	if !strings.Contains(string(raw), `"domain_suffix":["ads.example.com"]`) || strings.Count(string(raw), `"action":"reject"`) < 2 {
		t.Fatalf("expected custom domains rejected in both dns and route rules: %s", raw)
	}

	// 文件已下载: 内置 + 自定义来源一起注册, 一条 rule_set 拒绝规则同时覆盖两者
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "geosite-category-ads-all.srs"), []byte("SRS\x01data"), 0644)
	os.WriteFile(filepath.Join(dir, updater.CustomAdBlockFileName(srcURL)), []byte("SRS\x01data"), 0644)
	old := RuleSetDirs
	RuleSetDirs = []string{dir}
	defer func() { RuleSetDirs = old }()
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, AdBlock: true, AdBlockSources: []string{srcURL, missingURL}, AdBlockCustomDomains: []string{"ads.example.com"}}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if !strings.Contains(string(raw), `"tag":"`+tag+`"`) {
		t.Fatalf("expected custom rule-set registered: %s", raw)
	}
	if !strings.Contains(string(raw), `"rule_set":["geosite-ads","`+tag+`"]`) {
		t.Fatalf("expected one reject rule covering built-in and custom rule-sets: %s", raw)
	}
	if strings.Contains(string(raw), updater.CustomAdBlockTag(missingURL)) {
		t.Fatalf("missing custom source must not be registered: %s", raw)
	}

	// 文本来源: .txt 文件解析出的 full/domain/keyword 各进一条拒绝规则;
	// .txt 来源不注册为规则集 (tag 不出现在配置里)
	txtURL := "https://example.com/list.txt"
	txtTag := updater.CustomAdBlockTag(txtURL)
	os.WriteFile(filepath.Join(dir, txtTag+".txt"), []byte("full:x.example.com\ndomain:y.example.com\nkeyword:-ad.z.com\n"), 0644)
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, AdBlock: true, AdBlockSources: []string{txtURL}}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if strings.Contains(string(raw), txtTag) {
		t.Fatalf("text source must not be registered as a rule-set: %s", raw)
	}
	for _, want := range []string{`"domain":["x.example.com"]`, `"domain_suffix":["y.example.com"]`, `"domain_keyword":["-ad.z.com"]`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("expected text-source reject rule %s: %s", want, raw)
		}
	}
}

func TestDNSHardening(t *testing.T) {
	// 默认全关: 没有 Type 65 规则, 没有 DoH 域名, 没有 853 端口拦截
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), "query_type") || strings.Contains(string(raw), "dns.google") || strings.Contains(string(raw), `"port":853`) {
		t.Fatalf("type65/doh/dot blocking must be off by default: %s", raw)
	}

	// 禁用 Type 65: DNS 层拒绝查询 (query_type 65, sing-box 接受整数或类型名),
	// 路由层没有等价物, 所以整份配置里只出现一次
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, BlockType65: true}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if n := strings.Count(string(raw), `"query_type":[65]`); n != 1 {
		t.Fatalf("expected exactly one query_type 65 reject (dns only), got %d: %s", n, raw)
	}
	if !strings.Contains(string(raw), `"action":"reject"`) {
		t.Fatalf("expected reject action for type 65: %s", raw)
	}

	// 拦截 DoH 端点: DNS 层 + 路由层 (SNI) 各一条, 与广告拦截相互独立 (不开广告拦截也生效)
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, BlockDoH: true}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if n := strings.Count(string(raw), `"dns.google"`); n != 2 {
		t.Fatalf("expected doh domains in both dns and route rules, got %d: %s", n, raw)
	}
	for _, want := range []string{"one.one.one.one", "dns.quad9.net", "doh.opendns.com", "dns.nextdns.io"} {
		if !strings.Contains(string(raw), `"`+want+`"`) {
			t.Fatalf("expected built-in doh domain %s: %s", want, raw)
		}
	}

	// 拦截 DoT (853 端口): 只有路由层一条 (按目的端口匹配), DNS 层没有等价物
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, BlockDoT: true}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if n := strings.Count(string(raw), `"port":853`); n != 1 {
		t.Fatalf("expected exactly one port 853 reject (route only), got %d: %s", n, raw)
	}

	// MosDNS 模式下同样生效 (DNS 拒绝规则在 MosDNS 分支也会前置; 路由规则与 DNS 模式无关)
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeMosDNS, MosDNSPort: 5335, BlockType65: true, BlockDoH: true, BlockDoT: true}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if n := strings.Count(string(raw), `"query_type":[65]`); n != 1 {
		t.Fatalf("expected type 65 reject in mosdns mode, got %d: %s", n, raw)
	}
	if n := strings.Count(string(raw), `"dns.google"`); n != 2 {
		t.Fatalf("expected doh domains in mosdns mode, got %d: %s", n, raw)
	}
	if n := strings.Count(string(raw), `"port":853`); n != 1 {
		t.Fatalf("expected port 853 reject in mosdns mode, got %d: %s", n, raw)
	}
}

func TestAdgUpstreamPort(t *testing.T) {
	// 默认关闭: 没有 dns-adg 入站
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), "dns-adg") {
		t.Fatalf("adg inbound must be off by default: %s", raw)
	}
	// 5353: direct 入站 (TCP+UDP) + 专属 hijack-dns 规则
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, AdgPort: 5353}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if !strings.Contains(string(raw), `"tag":"dns-adg"`) || !strings.Contains(string(raw), `"listen_port":5353`) {
		t.Fatalf("expected dns-adg inbound on 5353: %s", raw)
	}
	if !strings.Contains(string(raw), `"inbound":["dns-adg"]`) || !strings.Contains(string(raw), `"action":"hijack-dns"`) {
		t.Fatalf("expected hijack-dns rule for dns-adg: %s", raw)
	}
	// 53 被 dnsmasq 占用: 生成器绝不监听
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, AdgPort: 53}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if strings.Contains(string(raw), "dns-adg") {
		t.Fatalf("adg inbound must never bind port 53: %s", raw)
	}
}

func TestLocalServicePorts(t *testing.T) {
	// 默认: 只有 22/80/443 (+控制台端口, 未设置时不加)
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	if !strings.Contains(string(raw), `"source_port":[22,80,443]`) {
		t.Fatalf("expected default source_port [22,80,443]: %s", raw)
	}
	// 自定义管理端口 8080,8443: 回包直连; 非法项 (99999/abc) 与重复项丢弃
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, LocalServicePorts: "8080, 8443, 99999, abc, 8080"}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if !strings.Contains(string(raw), `"source_port":[22,80,443,8080,8443]`) {
		t.Fatalf("expected source_port with local ports 8080,8443: %s", raw)
	}
}

func TestListeningTCPPorts(t *testing.T) {
	dir := t.TempDir()
	// 模拟 /proc/net/tcp: 8080 LISTEN、443 ESTABLISHED (不算)、22 LISTEN
	tcp := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		"   0: 00000000:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12345 1 0000000000000000 100 0 0 10 0\n" +
		"   1: 0100007F:01BB 0100007F:1F90 01 00000000:00000000 00:00000000 00000000     0        0 12346 1 0000000000000000 100 0 0 10 0\n" +
		"   2: 00000000:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12347 1 0000000000000000 100 0 0 10 0\n"
	if err := os.WriteFile(filepath.Join(dir, "tcp"), []byte(tcp), 0644); err != nil {
		t.Fatal(err)
	}
	// 模拟 /proc/net/tcp6: 8443 LISTEN
	tcp6 := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		"   0: 00000000000000000000000000000000:20FB 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12348 1 0000000000000000 100 0 0 10 0\n"
	if err := os.WriteFile(filepath.Join(dir, "tcp6"), []byte(tcp6), 0644); err != nil {
		t.Fatal(err)
	}
	old := ProcNetDir
	ProcNetDir = dir
	defer func() { ProcNetDir = old }()

	ports := listeningTCPPorts()
	want := []int{8080, 22, 8443}
	if len(ports) != len(want) {
		t.Fatalf("listening ports = %v, want %v", ports, want)
	}
	for i, p := range want {
		if ports[i] != p {
			t.Fatalf("listening ports = %v, want %v", ports, want)
		}
	}

	// 生成器: 自动枚举的监听端口同样进直连列表 (22 去重, 不用手动填)
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	if !strings.Contains(string(raw), `"source_port":[22,80,443,8080,8443]`) {
		t.Fatalf("expected auto-detected listening ports in source_port: %s", raw)
	}
}

func TestForwardedServicePorts(t *testing.T) {
	dir := t.TempDir()
	fw := "config redirect\n" +
		"\toption target 'DNAT'\n" +
		"\toption src 'wan'\n" +
		"\toption dest 'lan'\n" +
		"\toption src_dport '8443'\n" +
		"\toption dest_ip '10.10.10.5'\n" +
		"\toption dest_port '8080'\n" +
		"config redirect\n" +
		"\toption src 'wan'\n" +
		"\toption dest 'lan'\n" +
		"\toption src_dport '9443'\n" +
		"\toption dest_ip '10.10.10.5'\n" +
		"config redirect\n" +
		"\toption enabled '0'\n" +
		"\toption src_dport '7443'\n" +
		"\toption dest_port '7080'\n" +
		"config redirect\n" +
		"\toption target 'SNAT'\n" +
		"\toption src_dport '6443'\n" +
		"\toption dest_port '6080'\n" +
		"config redirect\n" +
		"\toption src_dport '9000-9002'\n" +
		"\toption dest_port '9000-9002'\n" +
		"config redirect\n" +
		"\toption src_dport '10000-20000'\n" +
		"\toption dest_port '10000-20000'\n" +
		"config rule\n" +
		"\toption dest_port '5443'\n"
	fwPath := filepath.Join(dir, "firewall")
	if err := os.WriteFile(fwPath, []byte(fw), 0644); err != nil {
		t.Fatal(err)
	}
	old := FirewallConfigPath
	FirewallConfigPath = fwPath
	defer func() { FirewallConfigPath = old }()

	ports := forwardedServicePorts()
	want := []int{8080, 9443, 9000, 9001, 9002}
	if len(ports) != len(want) {
		t.Fatalf("forwarded ports = %v, want %v", ports, want)
	}
	for i, p := range want {
		if ports[i] != p {
			t.Fatalf("forwarded ports = %v, want %v", ports, want)
		}
	}

	// 生成器: 端口转发的内部服务端口同样进直连列表 (反代在 NAS 上也能自动过滤)
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	if !strings.Contains(string(raw), `"source_port":[22,80,443,8080,9443,9000,9001,9002]`) {
		t.Fatalf("expected forwarded service ports in source_port: %s", raw)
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

func TestDotInbound(t *testing.T) {
	// 默认关闭: 没有 dns-dot 入站
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), "dns-dot") {
		t.Fatalf("dot inbound must be off by default: %s", raw)
	}

	// 开启: direct 入站仅 TCP + hijack-dns 路由规则, 查询走 sing-box DNS
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, DotPort: 8853}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	for _, want := range []string{`"tag":"dns-dot"`, `"listen_port":8853`, `"network":"tcp"`, `"action":"hijack-dns","inbound":["dns-dot"]`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("expected dot inbound %s: %s", want, raw)
		}
	}

	// 端口冲突时不生成入站: 53 (dnsmasq)、5335 (MosDNS 默认)、与 ADG 端口相同
	for _, port := range []int{53, 5335} {
		m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, DotPort: port}, twoNodes, nil)
		raw, _ = json.Marshal(m)
		if strings.Contains(string(raw), "dns-dot") {
			t.Fatalf("dot inbound must not be created on conflicting port %d: %s", port, raw)
		}
	}
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, DotPort: 5353, AdgPort: 5353}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if strings.Contains(string(raw), "dns-dot") {
		t.Fatalf("dot inbound must not conflict with adg port: %s", raw)
	}

	// MosDNS 模式下同样生效
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeMosDNS, MosDNSPort: 5335, DotPort: 8853}, twoNodes, nil)
	raw, _ = json.Marshal(m)
	if !strings.Contains(string(raw), `"tag":"dns-dot"`) || !strings.Contains(string(raw), `"action":"hijack-dns","inbound":["dns-dot"]`) {
		t.Fatalf("expected dot inbound in mosdns mode: %s", raw)
	}
}

func TestDNSDirectDetour(t *testing.T) {
	// v80: dns-direct 不再挂 detour, direct 出站也不再带 domain_resolver。
	// v76 的 detour + v78 的 domain_resolver 组合在个别环境下让 sing-box DNS
	// 直接 REFUSED (直连 223.5.5.5 能通, 经 sing-box 就 REFUSED, 与广告拦截/
	// Type 65 无关)。223.5.5.5 走直连改由两层保障: 路由规则 geoip-cn -> direct
	// + TUN route_exclude_address 含 223.5.5.5/32 (v79)。
	for _, mode := range []model.DNSMode{model.DNSModeMosDNS, model.DNSModeSmart, model.DNSModeCustom} {
		m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: mode, MosDNSPort: 5335}, twoNodes, nil)
		dns := m["dns"].(map[string]interface{})
		found := false
		for _, s := range dns["servers"].([]interface{}) {
			sv := s.(map[string]interface{})
			if sv["tag"] == dnsDirectTag {
				found = true
				if _, hasDetour := sv["detour"]; hasDetour {
					t.Fatalf("mode %s: dns-direct must not carry detour (v80 removed it), got %v", mode, sv["detour"])
				}
			}
		}
		if !found {
			t.Fatalf("mode %s: dns-direct server missing", mode)
		}
		directFound := false
		for _, o := range m["outbounds"].([]interface{}) {
			ob := o.(map[string]interface{})
			if ob["tag"] == "direct" {
				directFound = true
				if _, hasResolver := ob["domain_resolver"]; hasResolver {
					t.Fatalf("mode %s: direct outbound must not carry domain_resolver (v80 removed it), got %v", mode, ob["domain_resolver"])
				}
			}
		}
		if !directFound {
			t.Fatalf("mode %s: direct outbound missing", mode)
		}
	}
}

func TestTunExcludesBootstrapDNS(t *testing.T) {
	// Bootstrap DNS 上游 (223.5.5.5 等) 必须绕过 TUN: auto_detect_interface 在个别
	// 路由器上取不到正确 WAN 口时, dns-direct 的查询会被路由回 tun0 自环,
	// 表现为 Smart 模式下 DNS 全 REFUSED (直连 nslookup 223.5.5.5 能通,
	// 经 sing-box 就 REFUSED)。route_exclude_address 强制这些上游走物理口直出。
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	for _, want := range []string{`"223.5.5.5/32"`, `"223.6.6.6/32"`, `"1.1.1.1/32"`, `"8.8.8.8/32"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("tun route_exclude_address must contain bootstrap DNS %s: %s", want, raw)
		}
	}
}

func TestDirectBindsDefaultInterface(t *testing.T) {
	// direct 出站明确绑物理 WAN 口: auto_detect_interface 在 TUN auto_route
	// 已改写路由表后可能拿到 tun0, 导致直连流量 (含 dns-direct 查询) 进 TUN
	// 自环、Smart 模式 DNS 全 REFUSED。配置生成时路由表尚未被改写, 此时读到
	// 的默认口 (如 pppoe-wan) 可靠；读不到则不设, 退化为自动探测。
	dir := t.TempDir()
	route := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
		"pppoe-wan\t00000000\t01406E7D\t0003\t0\t0\t0\t00000000\t0\t0\t0\n" +
		"br-lan\t000A0A0A\t00000000\t0001\t0\t0\t0\t00FFFFFF\t0\t0\t0\n"
	if err := os.WriteFile(filepath.Join(dir, "route"), []byte(route), 0644); err != nil {
		t.Fatal(err)
	}
	old := ProcNetDir
	ProcNetDir = dir
	defer func() { ProcNetDir = old }()

	if got := defaultInterface(); got != "pppoe-wan" {
		t.Fatalf("defaultInterface() = %q, want pppoe-wan", got)
	}
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	found := false
	for _, o := range m["outbounds"].([]interface{}) {
		ob := o.(map[string]interface{})
		if ob["tag"] == "direct" {
			found = true
			if ob["bind_interface"] != "pppoe-wan" {
				t.Fatalf("direct outbound bind_interface = %v, want pppoe-wan", ob["bind_interface"])
			}
		}
	}
	if !found {
		t.Fatalf("direct outbound missing")
	}

	// 读不到路由表时不设 bind_interface, 退化为自动探测 (不影响已有行为)。
	ProcNetDir = "/nonexistent"
	if got := defaultInterface(); got != "" {
		t.Fatalf("defaultInterface() with missing route file = %q, want empty", got)
	}
	m = gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}, twoNodes, nil)
	for _, o := range m["outbounds"].([]interface{}) {
		ob := o.(map[string]interface{})
		if ob["tag"] == "direct" {
			if _, has := ob["bind_interface"]; has {
				t.Fatalf("direct outbound must not carry bind_interface when route unreadable, got %v", ob["bind_interface"])
			}
		}
	}
}

func TestDnsmasqHijack(t *testing.T) {
	// MosDNS 在跑且开关关闭: 没有 dns-dnsmasq 入站, dnsmasq 不转发
	m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: model.DNSModeMosDNS, MosDNSPort: 5335}, twoNodes, nil)
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), "dns-dnsmasq") {
		t.Fatalf("dnsmasq hijack must be off by default in MosDNS mode: %s", raw)
	}

	// Smart/自定义模式, 以及选了 MosDNS 但它没在跑: 开关关着也强制转发,
	// 否则 dnsmasq 上游仍指着已关闭的 MosDNS 时全网断解析 ("不开 MosDNS 就上不了网")。
	orig := MosDNSAvailable
	defer func() { MosDNSAvailable = orig }()
	for _, c := range []struct {
		mode model.DNSMode
		up   bool
	}{{model.DNSModeSmart, true}, {model.DNSModeCustom, true}, {model.DNSModeMosDNS, false}} {
		MosDNSAvailable = func(int) bool { return c.up }
		s := model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: c.mode, MosDNSPort: 5335}
		if !DNSForwardEnabled(s) {
			t.Fatalf("mode %s (mosdns up=%v): forwarding must be forced", c.mode, c.up)
		}
		raw, _ := json.Marshal(gen(t, s, twoNodes, nil))
		if !strings.Contains(string(raw), `"action":"hijack-dns","inbound":["dns-dnsmasq"]`) {
			t.Fatalf("mode %s: expected forced dnsmasq forward: %s", c.mode, raw)
		}
		// 本机经 TUN 的 DNS (源为 TUN 地址) 不再劫持, 防自环
		if !strings.Contains(string(raw), `"invert":true,"source_ip_cidr":["172.19.0.1/30","fdfe:dcba:9876::1/126"]`) {
			t.Fatalf("mode %s: tun-source DNS must be excluded from hijack: %s", c.mode, raw)
		}
	}
	MosDNSAvailable = orig

	// 打开开关: 所有 DNS 模式下都有 dns-dnsmasq 入站 (127.0.0.1:5354) + 专属 hijack-dns 规则,
	// dnsmasq 把本地查询发到这里, 由 sing-box DNS 按当前 DNS 模式解析 (DNS 劫持)。
	// MosDNS 模式下 dnsmasq -> AeroWrt -> MosDNS, 与 MosDNS 共存。
	for _, mode := range []model.DNSMode{model.DNSModeMosDNS, model.DNSModeSmart, model.DNSModeCustom} {
		m := gen(t, model.SystemSettings{RoutingMode: "bypass_cn", DNSMode: mode, MosDNSPort: 5335, DNSHijack: true}, twoNodes, nil)
		raw, _ := json.Marshal(m)
		for _, want := range []string{`"tag":"dns-dnsmasq"`, `"listen":"127.0.0.1"`, `"listen_port":5354`, `"action":"hijack-dns","inbound":["dns-dnsmasq"]`} {
			if !strings.Contains(string(raw), want) {
				t.Fatalf("mode %s: expected dnsmasq hijack %s: %s", mode, want, raw)
			}
		}
	}
}
