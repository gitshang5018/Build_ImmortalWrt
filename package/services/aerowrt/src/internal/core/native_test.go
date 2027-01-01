package core

import (
	"aerowrt/internal/model"
	"strings"
	"testing"
)

// 原生模式 (默认, SidecarFallback=false): xhttp/tsubasa/HY2 全由 fork
// 内核承载, 不分配 sidecar 端口, 生成配置不含 sidecar socks 转发。

func TestNativeXHTTPTransport(t *testing.T) {
	stubXrayBinary(t, "") // 无 xray 也应原生可用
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
	if strings.Contains(cfg, `"server_port": 22101`) || strings.Contains(cfg, `"type": "block"`) {
		t.Fatalf("原生 xhttp 不应走 sidecar 或被 block: %s", cfg)
	}
	if ports := XraySidecarPorts(settings, nodes); ports != nil {
		t.Fatalf("原生模式不应分配 xray sidecar 端口: %v", ports)
	}
}

func TestNativeTsubasaOutbound(t *testing.T) {
	stubYamabikoBinary(t, "") // 无 yamabiko 也应原生可用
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
	if strings.Contains(cfg, `"server_port": 22301`) {
		t.Fatalf("原生 tsubasa 不应走 sidecar socks: %s", cfg)
	}
	if ports := TsubasaSidecarPorts(settings, []model.Node{tsubasaNode()}); ports != nil {
		t.Fatalf("原生模式不应分配 yamabiko sidecar 端口: %v", ports)
	}
}

func TestNativeTsubasaViaAlsoPorts(t *testing.T) {
	// via/also/ports 在 sidecar 模式被阻断, 原生模式支持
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
	stubXrayBinary(t, "/usr/bin/xray") // 装了 xray 也不应走 sidecar
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, XrayCore: true}
	nodes := []model.Node{
		{ID: "n1", Tag: "hy2", Protocol: model.ProtocolHysteria2, Server: "203.0.113.42", Port: 443,
			Password: "p", Insecure: true, PinSHA256: "AA:BB:CC:DD"},
	}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"type": "hysteria2"`) || !strings.Contains(cfg, `"insecure": true`) {
		t.Fatalf("原生 HY2 应生成 hysteria2 outbound 且 insecure: %s", cfg)
	}
	if strings.Contains(cfg, `"server_port": 22101`) {
		t.Fatalf("原生 HY2 不应走 xray sidecar: %s", cfg)
	}
	// pin 不得被误写成 SPKI 指纹字段
	if strings.Contains(cfg, "certificate_public_key_sha256") {
		t.Fatalf("pinSHA256 不得映射为 certificate_public_key_sha256: %s", cfg)
	}
}
