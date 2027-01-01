package core

import (
	"aerowrt/internal/model"
	"strings"
	"testing"
)

func tsubasaNode() model.Node {
	return model.Node{
		ID: "n1", Tag: "HK1", Protocol: model.ProtocolTsubasa,
		Server: "203.0.113.7", Port: 15300, Password: "secret123",
		TsubasaTransport: "faketcp-auto", TsubasaObfs: "tls", TsubasaIP: "10.9.0.0/24",
	}
}

func TestTsubasaNativeBlockReason(t *testing.T) {
	if r := tsubasaNativeBlockReason(tsubasaNode()); r != "" {
		t.Fatalf("正常节点不应阻断: %s", r)
	}
	n := tsubasaNode()
	n.ChainNode = "other"
	if tsubasaNativeBlockReason(n) == "" {
		t.Fatal("链式节点应阻断")
	}
	n = tsubasaNode()
	n.Password = ""
	if tsubasaNativeBlockReason(n) == "" {
		t.Fatal("无密码应阻断")
	}
	n = tsubasaNode()
	n.TsubasaTransport = "bogus"
	if tsubasaNativeBlockReason(n) == "" {
		t.Fatal("不支持的 transport 应阻断")
	}
	n = tsubasaNode()
	n.TsubasaLook = "quic" // 与 obfs=tls 互斥
	if tsubasaNativeBlockReason(n) == "" {
		t.Fatal("look 与 obfs 互斥应阻断")
	}
	n = tsubasaNode()
	n.TsubasaPorts = "bogus"
	if tsubasaNativeBlockReason(n) == "" {
		t.Fatal("不合法 ports 应阻断")
	}
	// via/also/ports 单独出现不阻断
	n = tsubasaNode()
	n.TsubasaVia = "relaypw"
	if r := tsubasaNativeBlockReason(n); r != "" {
		t.Fatalf("via 节点不应阻断: %s", r)
	}
	n = tsubasaNode()
	n.TsubasaAlso = "203.0.113.8"
	n.TsubasaPorts = "15301,15302"
	if r := tsubasaNativeBlockReason(n); r != "" {
		t.Fatalf("also/ports 节点不应阻断: %s", r)
	}
}

func TestGeneratorTsubasaNative(t *testing.T) {
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, []model.Node{tsubasaNode()})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"type": "tsubasa"`) {
		t.Fatalf("tsubasa 应生成原生 outbound: %s", cfg)
	}
	// 节点服务器 IP 进首条直连, 防 TUN 自环
	if !strings.Contains(cfg, "203.0.113.7/32") {
		t.Fatalf("tsubasa 服务器 IP 应进直连 CIDR: %s", cfg)
	}
}

func TestGeneratorTsubasaBlockedChain(t *testing.T) {
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart}
	n := tsubasaNode()
	n.ChainNode = "other"
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, []model.Node{n})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"type": "block"`) {
		t.Fatalf("链式 tsubasa 节点应 block: %s", cfg)
	}
}
