package core

import (
	"aerowrt/internal/model"
	"errors"
	"net"
	"strings"
	"testing"
)

func stubXrayBinary(t *testing.T, path string) {
	t.Helper()
	old := findXrayBinary
	findXrayBinary = func() string { return path }
	t.Cleanup(func() { findXrayBinary = old })
	// 节点服务器用 IP 字面量时不触发 DNS; 域名节点 stub 解析避免真实查询
	oldLookup := hy2LookupIP
	hy2LookupIP = func(host string) ([]net.IP, error) { return nil, errors.New("no resolve in test") }
	t.Cleanup(func() { hy2LookupIP = oldLookup })
}

func outboundOf(t *testing.T, cfg map[string]interface{}) map[string]interface{} {
	t.Helper()
	obs := cfg["outbounds"].([]map[string]interface{})
	return obs[0]
}

func TestXrayConfigXHTTPWithTLS(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	n := model.Node{
		ID: "n1", Tag: "xhttp-cdn", Protocol: model.ProtocolVLESS,
		Server: "203.0.113.10", Port: 443, UUID: "11111111-2222-3333-4444-555555555555",
		Network: "xhttp", Mode: "auto", Path: "/cdn-path", Host: "cdn.example.com",
		Security: "tls", SNI: "cdn.example.com", ALPN: []string{"h2", "http/1.1"},
		Fingerprint: "chrome", Encryption: "none",
	}
	cfg := xrayClientConfig(n, 22101)
	in := cfg["inbounds"].([]map[string]interface{})[0]
	if in["port"] != 22101 || in["protocol"] != "socks" {
		t.Fatalf("inbound = %v", in)
	}
	ob := outboundOf(t, cfg)
	if ob["protocol"] != "vless" {
		t.Fatalf("protocol = %v", ob["protocol"])
	}
	stream := ob["streamSettings"].(map[string]interface{})
	if stream["network"] != "xhttp" || stream["security"] != "tls" {
		t.Fatalf("stream = %v", stream)
	}
	xh := stream["xhttpSettings"].(map[string]interface{})
	if xh["mode"] != "auto" || xh["path"] != "/cdn-path" || xh["host"] != "cdn.example.com" {
		t.Fatalf("xhttpSettings 参数必须原样透传: %v", xh)
	}
	tlsCfg := stream["tlsSettings"].(map[string]interface{})
	alpn := tlsCfg["alpn"].([]string)
	if len(alpn) != 2 || alpn[0] != "h2" || alpn[1] != "http/1.1" {
		t.Fatalf("ALPN 必须原样透传 h2,http/1.1: %v", alpn)
	}
	if tlsCfg["serverName"] != "cdn.example.com" {
		t.Fatalf("serverName = %v", tlsCfg["serverName"])
	}
	// flat settings (xray 26.12.22 移除 settings.vnext)
	settings := ob["settings"].(map[string]interface{})
	if _, ok := settings["vnext"]; ok {
		t.Fatalf("不应再生成 settings.vnext: %v", settings)
	}
	if settings["address"] != "203.0.113.10" || settings["port"] != 443 ||
		settings["id"] != "11111111-2222-3333-4444-555555555555" || settings["encryption"] != "none" {
		t.Fatalf("vless flat settings = %v", settings)
	}
	if _, ok := settings["flow"]; ok {
		t.Fatalf("flow 为空不应生成 flow 字段: %v", settings)
	}
}

func TestXrayConfigRealityVision(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	n := model.Node{
		ID: "n1", Protocol: model.ProtocolVLESS, Server: "198.51.100.20", Port: 443,
		UUID: "11111111-2222-3333-4444-555555555555", Flow: "xtls-rprx-vision",
		Security: "reality", SNI: "www.example.com", PublicKey: "pubkey", ShortID: "abcd",
		SpiderX: "/", Fingerprint: "chrome",
	}
	ob := outboundOf(t, xrayClientConfig(n, 22101))
	stream := ob["streamSettings"].(map[string]interface{})
	if stream["network"] != "tcp" || stream["security"] != "reality" {
		t.Fatalf("stream = %v", stream)
	}
	reality := stream["realitySettings"].(map[string]interface{})
	if reality["publicKey"] != "pubkey" || reality["shortId"] != "abcd" || reality["spiderX"] != "/" {
		t.Fatalf("realitySettings = %v", reality)
	}
	settings := ob["settings"].(map[string]interface{})
	if _, ok := settings["vnext"]; ok {
		t.Fatalf("不应再生成 settings.vnext: %v", settings)
	}
	if settings["flow"] != "xtls-rprx-vision" || settings["encryption"] != "none" ||
		settings["address"] != "198.51.100.20" || settings["port"] != 443 {
		t.Fatalf("vless flat settings = %v", settings)
	}
}

func TestXrayConfigWS(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	n := model.Node{
		ID: "n1", Protocol: model.ProtocolVMess, Server: "192.0.2.30", Port: 443,
		UUID: "11111111-2222-3333-4444-555555555555", Cipher: "aes-128-gcm",
		Network: "ws", Path: "/ws", Host: "ws.example.com", Security: "tls", SNI: "ws.example.com",
	}
	ob := outboundOf(t, xrayClientConfig(n, 22102))
	if ob["protocol"] != "vmess" {
		t.Fatalf("protocol = %v", ob["protocol"])
	}
	stream := ob["streamSettings"].(map[string]interface{})
	ws := stream["wsSettings"].(map[string]interface{})
	if ws["path"] != "/ws" || ws["host"] != "ws.example.com" {
		t.Fatalf("wsSettings 应使用独立 host 字段: %v", ws)
	}
	if _, ok := ws["headers"]; ok {
		t.Fatalf("wsSettings 不应再生成 headers.Host: %v", ws)
	}
	// vmess flat settings
	settings := ob["settings"].(map[string]interface{})
	if _, ok := settings["vnext"]; ok {
		t.Fatalf("不应再生成 settings.vnext: %v", settings)
	}
	if settings["address"] != "192.0.2.30" || settings["port"] != 443 ||
		settings["id"] != "11111111-2222-3333-4444-555555555555" ||
		settings["alterId"] != 0 || settings["security"] != "aes-128-gcm" {
		t.Fatalf("vmess flat settings = %v", settings)
	}
}

func TestXrayConfigTrojanFlatAndNoAllowInsecure(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	n := model.Node{
		ID: "n1", Protocol: model.ProtocolTrojan, Server: "192.0.2.31", Port: 443,
		Password: "pw", Network: "ws", Path: "/ws", Host: "tj.example.com",
		Security: "tls", SNI: "tj.example.com", Insecure: true,
	}
	ob := outboundOf(t, xrayClientConfig(n, 22103))
	settings := ob["settings"].(map[string]interface{})
	if _, ok := settings["servers"]; ok {
		t.Fatalf("不应再生成 settings.servers: %v", settings)
	}
	if settings["address"] != "192.0.2.31" || settings["port"] != 443 || settings["password"] != "pw" {
		t.Fatalf("trojan flat settings = %v", settings)
	}
	tlsCfg := ob["streamSettings"].(map[string]interface{})["tlsSettings"].(map[string]interface{})
	if _, ok := tlsCfg["allowInsecure"]; ok {
		t.Fatalf("新版 xray 已移除 allowInsecure, 不应生成: %v", tlsCfg)
	}
}

func TestXrayTestErrorSummary(t *testing.T) {
	out := "Xray 26.12.22 (Xray, Penetrates Everything.) Custom\n" +
		"A unified platform for anti-censorship.\n" +
		"Failed to start: main: failed to load config files: [xray.json] > infra/conf: The feature VLESS outbound \"settings.vnext\" has been removed and migrated to flat \"settings\".\n"
	msg := xrayTestErrorSummary(out)
	if !strings.Contains(msg, "settings.vnext") || strings.Contains(msg, "unified platform") {
		t.Fatalf("摘要应只留关键错误行: %q", msg)
	}
	if got := xrayTestErrorSummary("banner\nlast line\n"); got != "last line" {
		t.Fatalf("无关键行应取最后一行: %q", got)
	}
	// 脱敏: 节点参数值不进日志
	n := model.Node{UUID: "uuid-secret", Password: "pw-secret", Server: "203.0.113.99"}
	redacted := redactNodeSecrets("bad uuid-secret pw-secret 203.0.113.99", n)
	if strings.Contains(redacted, "secret") || strings.Contains(redacted, "203.0.113.99") {
		t.Fatalf("脱敏失败: %q", redacted)
	}
}

func TestXraySidecarPortsLogic(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	nodes := []model.Node{
		{ID: "b-xhttp", Protocol: model.ProtocolVLESS, Server: "203.0.113.1", Port: 443, Network: "xhttp"},
		{ID: "a-vless", Protocol: model.ProtocolVLESS, Server: "203.0.113.2", Port: 443},
		{ID: "c-chain", Protocol: model.ProtocolVLESS, Server: "203.0.113.3", Port: 443, Network: "xhttp", ChainNode: "a-vless"},
		{ID: "d-hy2", Protocol: model.ProtocolHysteria2, Server: "203.0.113.4", Port: 443},
	}
	// 开关关: xhttp 与 HY2 强制走 xray, 链式排除
	ports := XraySidecarPorts(model.SystemSettings{SidecarFallback: true}, nodes)
	if len(ports) != 2 || ports["b-xhttp"] != 22101 || ports["d-hy2"] != 22102 {
		t.Fatalf("switch off ports = %v", ports)
	}
	// 开关开: 普通 VLESS 也走, 按 ID 排序分配 22101+
	ports = XraySidecarPorts(model.SystemSettings{SidecarFallback: true, XrayCore: true}, nodes)
	if len(ports) != 3 || ports["a-vless"] != 22101 || ports["b-xhttp"] != 22102 || ports["d-hy2"] != 22103 {
		t.Fatalf("switch on ports = %v", ports)
	}
	// 带 obfs 的 HY2 回退 sing-box 内置, 不进 sidecar
	obfsNodes := []model.Node{{ID: "e-obfs", Protocol: model.ProtocolHysteria2, Server: "203.0.113.5", Port: 443, Obfs: "salamander", ObfsPassword: "x"}}
	if ports := XraySidecarPorts(model.SystemSettings{SidecarFallback: true}, obfsNodes); ports != nil {
		t.Fatalf("obfs hy2 ports = %v, want nil (fallback sing-box)", ports)
	}
	// 无 xray 二进制: 返回 nil (生成器对 xhttp 生成 block)
	stubXrayBinary(t, "")
	if ports := XraySidecarPorts(model.SystemSettings{SidecarFallback: true, XrayCore: true}, nodes); ports != nil {
		t.Fatalf("no binary ports = %v", ports)
	}
}

func TestGeneratorXHTTPBlockedWithoutXray(t *testing.T) {
	stubXrayBinary(t, "")
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, SidecarFallback: true}
	nodes := []model.Node{
		{ID: "n1", Tag: "xhttp-node", Protocol: model.ProtocolVLESS, Server: "203.0.113.10", Port: 443,
			UUID: "11111111-2222-3333-4444-555555555555", Network: "xhttp", Mode: "auto", Security: "tls"},
	}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"type": "block"`) {
		t.Fatalf("xhttp 无 xray 时应生成 block 出站: %s", cfg)
	}
}

func TestGeneratorXHTTPViaXraySocks(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, SidecarFallback: true}
	nodes := []model.Node{
		{ID: "n1", Tag: "xhttp-node", Protocol: model.ProtocolVLESS, Server: "203.0.113.10", Port: 443,
			UUID: "11111111-2222-3333-4444-555555555555", Network: "xhttp", Mode: "auto", Security: "tls"},
	}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"server_port": 22101`) {
		t.Fatalf("xhttp 应经 socks 22101 转发到 xray sidecar: %s", cfg)
	}
}

func TestXrayConfigHysteria2PinHopBandwidth(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	n := model.Node{
		ID: "n1", Tag: "hy2", Protocol: model.ProtocolHysteria2,
		Server: "203.0.113.40", Port: 30001, Password: "auth-pass",
		SNI: "addons.example.com", Insecure: true,
		PinSHA256: "AA:BB:CC:DD", ServerPorts: "40000-50000", HopInterval: "30s",
		UpMbps: 100, DownMbps: 100,
	}
	ob := outboundOf(t, xrayClientConfig(n, 22101))
	if ob["protocol"] != "hysteria" {
		t.Fatalf("protocol = %v", ob["protocol"])
	}
	settings := ob["settings"].(map[string]interface{})
	if settings["version"] != 2 || settings["address"] != "203.0.113.40" || settings["port"] != 30001 {
		t.Fatalf("settings = %v", settings)
	}
	stream := ob["streamSettings"].(map[string]interface{})
	if stream["network"] != "hysteria" || stream["security"] != "tls" {
		t.Fatalf("stream = %v", stream)
	}
	tlsCfg := stream["tlsSettings"].(map[string]interface{})
	if tlsCfg["serverName"] != "addons.example.com" || tlsCfg["pinnedPeerCertSha256"] != "AABBCCDD" {
		t.Fatalf("tlsSettings pin 必须去冒号: %v", tlsCfg)
	}
	if _, ok := tlsCfg["allowInsecure"]; ok {
		t.Fatalf("新版 xray 已移除 allowInsecure, 不应生成: %v", tlsCfg)
	}
	hy := stream["hysteriaSettings"].(map[string]interface{})
	if hy["version"] != 2 || hy["auth"] != "auth-pass" || hy["congestion"] != "brutal" || hy["up"] != "100mbps" || hy["down"] != "100mbps" {
		t.Fatalf("hysteriaSettings = %v", hy)
	}
	hop := hy["udphop"].(map[string]interface{})
	if hop["port"] != "40000-50000" || hop["interval"] != 30 {
		t.Fatalf("udphop = %v", hop)
	}
}

func TestXrayConfigHysteria2InsecureNoPin(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	n := model.Node{
		ID: "n1", Protocol: model.ProtocolHysteria2,
		Server: "203.0.113.41", Port: 443, Password: "p", Insecure: true,
	}
	ob := outboundOf(t, xrayClientConfig(n, 22101))
	stream := ob["streamSettings"].(map[string]interface{})
	tlsCfg := stream["tlsSettings"].(map[string]interface{})
	if _, ok := tlsCfg["allowInsecure"]; ok {
		t.Fatalf("insecure 无 pin 也不应生成 allowInsecure: %v", tlsCfg)
	}
	if _, ok := tlsCfg["pinnedPeerCertSha256"]; ok {
		t.Fatalf("无 pin 不应生成 pinnedPeerCertSha256: %v", tlsCfg)
	}
	hy := stream["hysteriaSettings"].(map[string]interface{})
	if _, ok := hy["congestion"]; ok {
		t.Fatalf("未填带宽不应启用 brutal: %v", hy)
	}
	if _, ok := hy["udphop"]; ok {
		t.Fatalf("未填跳跃不应生成 udphop: %v", hy)
	}
}

func TestGeneratorHysteria2ViaXraySocks(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, SidecarFallback: true}
	nodes := []model.Node{
		{ID: "n1", Tag: "hy2-node", Protocol: model.ProtocolHysteria2, Server: "203.0.113.42", Port: 443, Password: "p"},
	}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"server_port": 22101`) {
		t.Fatalf("HY2 应经 socks 22101 转发到 xray sidecar: %s", cfg)
	}
}

func TestXrayMergedConfigMultiNode(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	nodes := []model.Node{
		{ID: "b-xhttp", Tag: "xhttp", Protocol: model.ProtocolVLESS, Server: "203.0.113.10", Port: 443,
			UUID: "11111111-2222-3333-4444-555555555555", Network: "xhttp", Mode: "auto", Path: "/p",
			Host: "cdn.example.com", Security: "tls", SNI: "cdn.example.com", ALPN: []string{"h2", "http/1.1"}},
		{ID: "a-hy2", Tag: "hy2", Protocol: model.ProtocolHysteria2, Server: "203.0.113.11", Port: 30001,
			Password: "auth", SNI: "sni.example.com", PinSHA256: "AA:BB", ServerPorts: "40000-50000", HopInterval: "30s"},
		{ID: "c-trojan", Tag: "trojan", Protocol: model.ProtocolTrojan, Server: "203.0.113.12", Port: 443,
			Password: "pw", Network: "ws", Path: "/ws", Host: "ws.example.com", Security: "tls", SNI: "ws.example.com"},
	}
	cfg, portList, skipped := xrayMergedConfig(model.SystemSettings{SidecarFallback: true, XrayCore: true}, nodes, nil)
	if cfg == nil || len(skipped) != 0 {
		t.Fatalf("cfg=%v skipped=%v", cfg, skipped)
	}
	// 端口分配与 XraySidecarPorts 一致: 按 ID 排序 22101+
	if len(portList) != 3 || portList[0] != 22101 || portList[2] != 22103 {
		t.Fatalf("portList = %v", portList)
	}
	inbounds := cfg["inbounds"].([]map[string]interface{})
	outbounds := cfg["outbounds"].([]map[string]interface{})
	rules := cfg["routing"].(map[string]interface{})["rules"].([]map[string]interface{})
	if len(inbounds) != 3 || len(rules) != 3 {
		t.Fatalf("inbounds=%d rules=%d", len(inbounds), len(rules))
	}
	// 每条 rule: inboundTag -> 对应 outboundTag, 且出站真实存在
	outTags := map[string]map[string]interface{}{}
	for _, ob := range outbounds {
		outTags[ob["tag"].(string)] = ob
	}
	for i, rule := range rules {
		inTag := inbounds[i]["tag"].(string)
		if rule["inboundTag"].([]string)[0] != inTag {
			t.Fatalf("rule %d inboundTag = %v, want %s", i, rule["inboundTag"], inTag)
		}
		if _, ok := outTags[rule["outboundTag"].(string)]; !ok {
			t.Fatalf("rule %d outboundTag %v 无对应出站", i, rule["outboundTag"])
		}
	}
	// HY2 + xhttp 混合: 协议与参数原样
	hy := outTags["out-a-hy2"]
	if hy["protocol"] != "hysteria" {
		t.Fatalf("hy2 protocol = %v", hy["protocol"])
	}
	hyTLS := hy["streamSettings"].(map[string]interface{})["tlsSettings"].(map[string]interface{})
	if hyTLS["pinnedPeerCertSha256"] != "AABB" {
		t.Fatalf("hy2 pin = %v", hyTLS)
	}
	xh := outTags["out-b-xhttp"]
	xhSettings := xh["streamSettings"].(map[string]interface{})["xhttpSettings"].(map[string]interface{})
	if xhSettings["mode"] != "auto" || xhSettings["path"] != "/p" {
		t.Fatalf("xhttp 参数必须原样: %v", xhSettings)
	}
	alpn := xh["streamSettings"].(map[string]interface{})["tlsSettings"].(map[string]interface{})["alpn"].([]string)
	if len(alpn) != 2 || alpn[0] != "h2" || alpn[1] != "http/1.1" {
		t.Fatalf("ALPN 必须原样: %v", alpn)
	}
	tj := outTags["out-c-trojan"]["settings"].(map[string]interface{})
	if _, ok := tj["servers"]; ok || tj["address"] != "203.0.113.12" || tj["password"] != "pw" {
		t.Fatalf("trojan 应为 flat settings: %v", tj)
	}
	if outTags["direct"]["protocol"] != "freedom" || outTags["block"]["protocol"] != "blackhole" {
		t.Fatalf("direct/block 出站缺失: %v", outTags)
	}
}

func TestXrayMergedConfigBadNodeBlocked(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	nodes := []model.Node{
		{ID: "a-good", Tag: "good", Protocol: model.ProtocolVLESS, Server: "203.0.113.10", Port: 443,
			UUID: "11111111-2222-3333-4444-555555555555", Network: "xhttp", Mode: "auto", Security: "tls"},
		{ID: "b-bad", Tag: "bad", Protocol: model.ProtocolVLESS, Server: "203.0.113.11", Port: 443,
			Network: "xhttp", Mode: "auto", Security: "tls"}, // 缺 UUID
		{ID: "c-badpin", Tag: "badpin", Protocol: model.ProtocolHysteria2, Server: "203.0.113.12", Port: 443,
			Password: "p", PinSHA256: "ZZ:ZZ"},
	}
	cfg, portList, skipped := xrayMergedConfig(model.SystemSettings{SidecarFallback: true}, nodes, nil)
	if cfg == nil || len(portList) != 3 {
		t.Fatalf("cfg nil 或端口不对: %v", portList)
	}
	if len(skipped) != 2 {
		t.Fatalf("skipped = %v, want 2", skipped)
	}
	rules := cfg["routing"].(map[string]interface{})["rules"].([]map[string]interface{})
	byIn := map[string]string{}
	for _, r := range rules {
		byIn[r["inboundTag"].([]string)[0]] = r["outboundTag"].(string)
	}
	if byIn["in-a-good"] != "out-a-good" {
		t.Fatalf("好节点应照常路由: %v", byIn)
	}
	if byIn["in-b-bad"] != "block" || byIn["in-c-badpin"] != "block" {
		t.Fatalf("坏节点应保留端口并 block: %v", byIn)
	}
	// blocked 集合 (xray -test 隔离结果) 同样只 block 指定节点
	cfg, _, skipped = xrayMergedConfig(model.SystemSettings{SidecarFallback: true}, nodes[:1], map[string]bool{"a-good": true})
	if len(skipped) != 0 {
		t.Fatalf("blocked 不应进 skipped: %v", skipped)
	}
	rules = cfg["routing"].(map[string]interface{})["rules"].([]map[string]interface{})
	if rules[0]["outboundTag"] != "block" {
		t.Fatalf("blocked 节点应路由 block: %v", rules)
	}
}

func TestXrayMergedConfigNoNodes(t *testing.T) {
	stubXrayBinary(t, "/usr/bin/xray")
	// 无 xray 节点: nil 配置, supervisor 不起进程
	cfg, portList, _ := xrayMergedConfig(model.SystemSettings{SidecarFallback: true}, []model.Node{
		{ID: "ss1", Protocol: model.ProtocolSS, Server: "203.0.113.10", Port: 8388, Password: "p"},
	}, nil)
	if cfg != nil || portList != nil {
		t.Fatalf("无 xray 节点应返回 nil: cfg=%v ports=%v", cfg, portList)
	}
	if fp := xraySidecarFingerprint(model.SystemSettings{}, nil); fp != "" {
		t.Fatalf("无节点指纹应为空: %q", fp)
	}
	// 指纹: 同配置稳定, 节点变化则不同
	nodes := []model.Node{{ID: "a", Protocol: model.ProtocolHysteria2, Server: "203.0.113.10", Port: 443, Password: "p"}}
	fb := model.SystemSettings{SidecarFallback: true}
	fp1 := xraySidecarFingerprint(fb, nodes)
	fp2 := xraySidecarFingerprint(fb, nodes)
	nodes[0].Port = 8443
	fp3 := xraySidecarFingerprint(fb, nodes)
	// 原生模式指纹为空 (不起 sidecar)
	if fp := xraySidecarFingerprint(model.SystemSettings{}, nodes); fp != "" {
		t.Fatalf("原生模式指纹应为空: %q", fp)
	}
	if fp1 == "" || fp1 != fp2 || fp1 == fp3 {
		t.Fatalf("指纹不稳定或未随配置变化")
	}
}
