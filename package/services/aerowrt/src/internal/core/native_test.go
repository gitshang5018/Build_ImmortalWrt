package core

import (
	"aerowrt/internal/model"
	"encoding/json"
	"strings"
	"testing"
)

// outboundTypes 解析生成配置, 返回全部 outbound 的 type 列表
// (配置里另有 socks 入站给 MosDNS 用, 不能只看字符串)
func outboundTypes(t *testing.T, cfg string) []string {
	t.Helper()
	var parsed struct {
		Outbounds []struct {
			Type string `json:"type"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal([]byte(cfg), &parsed); err != nil {
		t.Fatalf("配置不是合法 JSON: %v", err)
	}
	types := make([]string, 0, len(parsed.Outbounds))
	for _, ob := range parsed.Outbounds {
		types = append(types, ob.Type)
	}
	return types
}

func assertNoSocksOrBlockOutbound(t *testing.T, cfg string) {
	t.Helper()
	for _, typ := range outboundTypes(t, cfg) {
		if typ == "socks" || typ == "block" {
			t.Fatalf("原生节点不应转发本地 socks 或被 block, outbounds=%v: %s", outboundTypes(t, cfg), cfg)
		}
	}
}

// 原生单核: xhttp/tsubasa/HY2 全由 fork 内核承载, 生成配置不含
// 本地 socks 转发, 也不生成 block 出站。

func TestNativeXHTTPTransport(t *testing.T) {
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}
	nodes := []model.Node{
		{ID: "n1", Tag: "xhttp-cdn", Protocol: model.ProtocolVLESS, Server: "203.0.113.10", Port: 443,
			UUID: "11111111-2222-3333-4444-555555555555", Network: "xhttp", Mode: "auto",
			Path: "/cdn-path", Host: "cdn.example.com", Security: "tls", SNI: "cdn.example.com",
			ALPN: []string{"h2", "http/1.1"}, Fingerprint: "chrome"},
	}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"type": "xhttp"`, `"host": "cdn.example.com"`, `"path": "/cdn-path"`, `"mode": "auto"`, `"h2"`, `"http/1.1"`} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("原生 xhttp 配置缺 %q: %s", want, cfg)
		}
	}
	assertNoSocksOrBlockOutbound(t, cfg)
}

func TestNativeTsubasaOutbound(t *testing.T) {
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, []model.Node{tsubasaNode()})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"type": "tsubasa"`, `"transport": "faketcp-auto"`, `"obfs": "tls"`, `"ip": "10.9.0.0/24"`, "203.0.113.7/32"} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("原生 tsubasa 配置缺 %q: %s", want, cfg)
		}
	}
	assertNoSocksOrBlockOutbound(t, cfg)
}

func TestNativeTsubasaViaAlsoPorts(t *testing.T) {
	// via/also/ports 原生支持
	if r := tsubasaNativeBlockReason(model.Node{Protocol: model.ProtocolTsubasa, Server: "203.0.113.7", Port: 15300, Password: "p", TsubasaVia: "relay"}); r != "" {
		t.Fatalf("via 原生不应阻断: %s", r)
	}
	n := tsubasaNode()
	n.TsubasaAlso = "203.0.113.8, 203.0.113.9:15301"
	n.TsubasaPorts = "15301,15302"
	ob := tsubasaNativeOutbound(n)
	also, ok := ob["also"].([]string)
	if !ok || len(also) != 2 || also[1] != "203.0.113.9:15301" {
		t.Fatalf("also = %v", ob["also"])
	}
	ports, ok := ob["ports"].([]int)
	if !ok || len(ports) != 2 || ports[0] != 15301 {
		t.Fatalf("ports = %v", ob["ports"])
	}
	// also 与 via 互斥仍阻断; 链式仍阻断
	n.TsubasaVia = "relay"
	if tsubasaNativeBlockReason(n) == "" {
		t.Fatal("also+via 应阻断")
	}
	n = tsubasaNode()
	n.ChainNode = "other"
	if tsubasaNativeBlockReason(n) == "" {
		t.Fatal("链式 tsubasa 原生应阻断")
	}
}

func TestNativeHysteria2Outbound(t *testing.T) {
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}
	nodes := []model.Node{
		{ID: "n1", Tag: "hy2", Protocol: model.ProtocolHysteria2, Server: "203.0.113.42", Port: 443,
			Password: "pw", SNI: "hy.example.net", PinSHA256: "AA:BB:CC"},
	}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"type": "hysteria2"`) || !strings.Contains(cfg, `"insecure": true`) {
		t.Fatalf("原生 HY2 应生成 hysteria2 outbound 且 insecure: %s", cfg)
	}
	assertNoSocksOrBlockOutbound(t, cfg)
	// pin 不得被误写成 SPKI 指纹字段
	if strings.Contains(cfg, "certificate_public_key_sha256") {
		t.Fatalf("pinSHA256 不得映射为 certificate_public_key_sha256: %s", cfg)
	}
}
