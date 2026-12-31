package core

import (
	"strings"
	"testing"
	"aerowrt/internal/model"
)

func TestGenerateSingboxConfigWithMosDNS(t *testing.T) {
	settings := model.SystemSettings{
		ActiveNodeID: "n-exit",
		RoutingMode:  "bypass_cn",
		DNSMode:      model.DNSModeMosDNS,
		MosDNSPort:   5335,
	}

	nodes := []model.Node{
		{ID: "n-transit", Tag: "前置中转", Protocol: model.ProtocolSS, Server: "transit.com", Port: 8388, Password: "pw"},
		{ID: "n-exit", Tag: "落地出口", Protocol: model.ProtocolVLESS, Server: "exit.com", Port: 443, UUID: "uuid", ChainNode: "n-transit"},
	}

	gen := NewGenerator()
	configJSON, err := gen.GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatalf("GenerateSingboxConfig error: %v", err)
	}

	// 验证包含 MosDNS 端口与类型定义 (Sing-box 1.12+ 格式)
	if !strings.Contains(configJSON, `"server": "127.0.0.1"`) || !strings.Contains(configJSON, `"server_port": 5335`) {
		t.Errorf("expected MosDNS 127.0.0.1:5335 in DNS servers: %s", configJSON)
	}

	// 验证包含 hijack-dns 规则动作
	if !strings.Contains(configJSON, `"action": "hijack-dns"`) {
		t.Errorf("expected hijack-dns action in rules: %s", configJSON)
	}

	// 验证链式代理 detour 设置
	if !strings.Contains(configJSON, `"detour": "前置中转"`) {
		t.Errorf("expected detour for chain proxy in outbound: %s", configJSON)
	}

	// 验证 TUN 网卡地址为数组形式
	if !strings.Contains(configJSON, `"address": [`) || !strings.Contains(configJSON, "172.19.0.1/30") {
		t.Errorf("expected TUN address array in config: %s", configJSON)
	}
}

func TestGenerateSingboxTrojanAndReality(t *testing.T) {
	settings := model.SystemSettings{ActiveNodeID: "n-reality"}
	nodes := []model.Node{
		{
			ID:       "n-trojan",
			Tag:      "Trojan-Node",
			Protocol: model.ProtocolTrojan,
			Server:   "tr.example.com",
			Port:     443,
			Password: "pass",
		},
		{
			ID:        "n-reality",
			Tag:       "Trojan-Node", // 故意同名测试去重
			Protocol:  model.ProtocolVLESS,
			Server:    "vl.example.com",
			Port:      443,
			UUID:      "v-uuid",
			Security:  "reality",
			PublicKey: "Z84J2IelR9ch3k8VtlVhhs5ycBUlXA7wHBWcBrjqnAw",
			ShortID:   "a1b2",
		},
	}

	gen := NewGenerator()
	configJSON, err := gen.GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatalf("GenerateSingboxConfig error: %v", err)
	}

	// Trojan 必须包含 tls
	if !strings.Contains(configJSON, `"server_name": "tr.example.com"`) {
		t.Errorf("expected trojan to have tls with server_name: %s", configJSON)
	}

	// Reality 必须包含 reality 结构
	if !strings.Contains(configJSON, `"public_key": "Z84J2IelR9ch3k8VtlVhhs5ycBUlXA7wHBWcBrjqnAw"`) || !strings.Contains(configJSON, `"short_id": "a1b2"`) {
		t.Errorf("expected reality block in vless outbound: %s", configJSON)
	}

	// 验证重名标签被去重为 Trojan-Node-2
	if !strings.Contains(configJSON, "Trojan-Node-2") {
		t.Errorf("expected duplicate tag to be deduplicated to Trojan-Node-2: %s", configJSON)
	}
}

func TestGenerateSingboxCustomRulesAndStrategy(t *testing.T) {
	settings := model.SystemSettings{
		ActiveNodeID:        "n1",
		RoutingMode:         "bypass_cn",
		StrategyMode:        "urltest",
		TestURL:             "https://www.gstatic.com/generate_204",
		UrlTestIntervalMins: 5,
		DirectDomains:       []string{"direct.lan", "local.domain"},
		ProxyDomains:        []string{"openai.com", "github.com"},
		DirectIPs:           []string{"192.168.100.0/24"},
		ProxyIPs:            []string{"1.0.0.1/32"},
	}
	nodes := []model.Node{
		{ID: "n1", Tag: "Node-1", Protocol: model.ProtocolSS, Server: "s1.com", Port: 8388, Password: "p1"},
		{ID: "n2", Tag: "Node-2", Protocol: model.ProtocolSS, Server: "s2.com", Port: 8388, Password: "p2"},
	}

	gen := NewGenerator()
	configJSON, err := gen.GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatalf("GenerateSingboxConfig error: %v", err)
	}

	// 1. 验证 urltest 分组存在
	if !strings.Contains(configJSON, `"type": "urltest"`) || !strings.Contains(configJSON, `"tag": "auto-best"`) {
		t.Errorf("expected auto-best urltest outbound in config: %s", configJSON)
	}
	if !strings.Contains(configJSON, `"url": "https://www.gstatic.com/generate_204"`) {
		t.Errorf("expected test url in urltest outbound: %s", configJSON)
	}
	if !strings.Contains(configJSON, `"interval": "5m"`) {
		t.Errorf("expected 5m interval in urltest outbound: %s", configJSON)
	}

	// 2. 验证 proxy selector 的 default 设为 auto-best
	if !strings.Contains(configJSON, `"default": "auto-best"`) {
		t.Errorf("expected proxy selector default to be auto-best in urltest mode: %s", configJSON)
	}

	// 3. 验证自定义直连域名与 IP
	if !strings.Contains(configJSON, "direct.lan") || !strings.Contains(configJSON, "192.168.100.0/24") {
		t.Errorf("expected direct domains and ips in route rules: %s", configJSON)
	}

	// 4. 验证自定义代理域名与 IP
	if !strings.Contains(configJSON, "openai.com") || !strings.Contains(configJSON, "1.0.0.1/32") {
		t.Errorf("expected proxy domains and ips in route rules: %s", configJSON)
	}

	// 5. 验证 direct 模式
	settingsDirect := settings
	settingsDirect.RoutingMode = "direct"
	directConfig, err := gen.GenerateSingboxConfig(settingsDirect, nodes)
	if err != nil {
		t.Fatalf("GenerateSingboxConfig direct error: %v", err)
	}
	if !strings.Contains(directConfig, `"final": "direct"`) {
		t.Errorf("expected final to be direct in direct routing mode: %s", directConfig)
	}
}



func TestGenerateTUICAndAnyTLS(t *testing.T) {
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}
	nodes := []model.Node{
		{ID: "n1", Tag: "TUIC-HK", Protocol: model.ProtocolTUIC, Server: "hk.example.com", Port: 443, UUID: "11111111-2222-3333-4444-555555555555", Password: "secret", Congestion: "bbr", UDPRelayMode: "quic", SNI: "hk.example.com"},
		{ID: "n2", Tag: "AnyTLS-JP", Protocol: model.ProtocolAnyTLS, Server: "jp.example.com", Port: 8443, Password: "secret2", SNI: "jp.example.com", Fingerprint: "chrome"},
	}
	configJSON, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil { t.Fatal(err) }
	for _, want := range []string{`"type": "tuic"`, `"congestion_control": "bbr"`, `"udp_relay_mode": "quic"`, `"type": "anytls"`} {
		if !strings.Contains(configJSON, want) { t.Errorf("missing %s", want) }
	}
}

func TestDeviceRoutingHostsAndHy2Hopping(t *testing.T) {
	settings := model.SystemSettings{
		ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart,
		DeviceDirectIPs: []string{"10.10.10.102"},
		DeviceProxyIPs:  []string{"10.10.10.150"},
		HostsEntries:    []string{"nas.lan=10.10.10.102"},
	}
	nodes := []model.Node{{ID: "n1", Tag: "HY2", Protocol: model.ProtocolHysteria2, Server: "hk.example.com", Port: 443, Password: "pw", ServerPorts: "20000:30000", HopInterval: "30s"}}
	configJSON, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil { t.Fatal(err) }
	for _, want := range []string{`"source_ip_cidr"`, `10.10.10.102/32`, `10.10.10.150/32`, `"type": "hosts"`, `nas.lan`, `"server_ports"`, `20000:30000`, `"hop_interval": "30s"`} {
		if !strings.Contains(configJSON, want) { t.Errorf("missing %s", want) }
	}
}

func TestProtocolRoutingAndRemoteRuleSetParse(t *testing.T) {
	settings := model.SystemSettings{
		ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart,
		BtDirect: true, QuicReject: true,
	}
	nodes := []model.Node{{ID: "n1", Tag: "N", Protocol: model.ProtocolTrojan, Server: "hk.example.com", Port: 443, Password: "pw"}}
	configJSON, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil { t.Fatal(err) }
	for _, want := range []string{`"bittorrent"`, `"quic"`} {
		if !strings.Contains(configJSON, want) { t.Errorf("missing %s", want) }
	}
	sets := ParseRemoteRuleSets([]string{
		"https://example.com/a.srs|direct",
		"https://example.com/b.srs",
		"not-a-url|proxy",
		"https://example.com/a.srs|proxy",
	})
	if len(sets) != 2 || sets[0].Outbound != "direct" || sets[1].Outbound != "proxy" {
		t.Fatalf("parse wrong: %+v", sets)
	}
}

func TestTailscaleEndpoint(t *testing.T) {
	settings := model.SystemSettings{
		ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart,
		TsEnabled: true, TsAuthKey: "tskey-auth-test", TsHostname: "router",
		TsAdvertiseRoutes: []string{"10.10.10.0/24"}, TsAdvertiseExitNode: true,
	}
	nodes := []model.Node{{ID: "n1", Tag: "N", Protocol: model.ProtocolTrojan, Server: "hk.example.com", Port: 443, Password: "pw"}}
	configJSON, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil { t.Fatal(err) }
	for _, want := range []string{`"type": "tailscale"`, `"advertise_routes"`, `10.10.10.0/24`, `100.64.0.0/10`, `"outbound": "ts-ep"`} {
		if !strings.Contains(configJSON, want) { t.Errorf("missing %s", want) }
	}
	settings.TsEnabled = false
	configJSON, _ = NewGenerator().GenerateSingboxConfig(settings, nodes)
	if strings.Contains(configJSON, `"endpoints"`) { t.Errorf("endpoints should be omitted when disabled") }
}

func TestWireGuardAndAcme(t *testing.T) {
	settings := model.SystemSettings{
		ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart,
		AcmeEnabled: true, AcmeDomain: "dns.example.com", AcmeEmail: "a@example.com",
	}
	nodes := []model.Node{{ID: "n1", Tag: "WG-HK", Protocol: model.ProtocolWireGuard, Server: "hk.example.com", Port: 51820, PrivateKey: "priv", PeerPublicKey: "pub", LocalAddress: "172.16.0.2/32", Reserved: []int{12, 34, 56}}}
	configJSON, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil { t.Fatal(err) }
	for _, want := range []string{`"type": "wireguard"`, `"private_key": "priv"`, `"WG-HK"`, `"reserved": [`} {
		if !strings.Contains(configJSON, want) { t.Errorf("missing %s", want) }
	}
	// No Cloudflare token: ACME must not take over 853 (HTTP-01/TLS-ALPN-01
	// cannot reach the DoT inbound), so no provider/inbound is generated.
	for _, unwanted := range []string{`"certificate_providers"`, `"tag": "dot-acme"`} {
		if strings.Contains(configJSON, unwanted) { t.Errorf("ACME without DNS token should be inactive, found %s", unwanted) }
	}
	settings.AcmeDnsToken = "cf-test-token"
	configJSON, err = NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil { t.Fatal(err) }
	for _, want := range []string{`"certificate_providers"`, `"certificate_provider": "acme"`, `"tag": "dot-acme"`, `"dns01_challenge"`, `"provider": "cloudflare"`} {
		if !strings.Contains(configJSON, want) { t.Errorf("missing %s", want) }
	}
}

func TestHy2PortRangeColon(t *testing.T) {
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}
	nodes := []model.Node{{ID: "n1", Tag: "HY2", Protocol: model.ProtocolHysteria2, Server: "hk.example.com", Port: 443, Password: "pw", ServerPorts: "40000-50000"}}
	configJSON, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil { t.Fatal(err) }
	if !strings.Contains(configJSON, "40000:50000") { t.Errorf("port range not converted to colon form") }
}

func TestGenerateSocksOutbound(t *testing.T) {
	settings := model.SystemSettings{ActiveNodeID: "n-socks", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}
	nodes := []model.Node{
		{ID: "n-socks", Tag: "HK-SOCKS", Protocol: model.ProtocolSocks, Server: "hk.example.com", Port: 1080, Username: "alice", Password: "secret"},
		{ID: "n-socks2", Tag: "JP-SOCKS", Protocol: model.ProtocolSocks, Server: "jp.example.com", Port: 2080, DisableUDP: true},
	}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatalf("GenerateSingboxConfig error: %v", err)
	}
	for _, want := range []string{`"type": "socks"`, `"version": "5"`, `"username": "alice"`, `"password": "secret"`, `"network": "tcp"`} {
		if !strings.Contains(cfg, want) {
			t.Errorf("expected %s in socks outbound: %s", want, cfg)
		}
	}
}
