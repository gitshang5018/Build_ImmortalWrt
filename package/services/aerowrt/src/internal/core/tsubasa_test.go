package core

import (
	"aerowrt/internal/model"
	"errors"
	"net"
	"strings"
	"testing"
)

func stubYamabikoBinary(t *testing.T, path string) {
	t.Helper()
	old := findYamabikoBinary
	findYamabikoBinary = func() string { return path }
	t.Cleanup(func() { findYamabikoBinary = old })
	oldLookup := hy2LookupIP
	hy2LookupIP = func(host string) ([]net.IP, error) { return nil, errors.New("no resolve in test") }
	t.Cleanup(func() { hy2LookupIP = oldLookup })
}

func tsubasaNode() model.Node {
	return model.Node{
		ID: "n1", Tag: "HK1", Protocol: model.ProtocolTsubasa,
		Server: "203.0.113.7", Port: 15300, Password: "secret123",
		TsubasaTransport: "faketcp-auto", TsubasaObfs: "tls", TsubasaIP: "10.9.0.0/24",
	}
}

func TestTsubasaSidecarPorts(t *testing.T) {
	stubYamabikoBinary(t, "/usr/bin/yamabiko")
	n2 := tsubasaNode()
	n2.ID = "n2"
	n2.Tag = "HK2"
	ports := TsubasaSidecarPorts(model.SystemSettings{SidecarFallback: true}, []model.Node{n2, tsubasaNode()})
	if ports["n1"] != 22301 || ports["n2"] != 22302 {
		t.Fatalf("ports = %v", ports)
	}
	// 无二进制返回 nil
	stubYamabikoBinary(t, "")
	if ports := TsubasaSidecarPorts(model.SystemSettings{SidecarFallback: true}, []model.Node{tsubasaNode()}); ports != nil {
		t.Fatalf("无 yamabiko 时 ports 应为 nil: %v", ports)
	}
}

func TestTsubasaBlockReason(t *testing.T) {
	if r := tsubasaBlockReason(tsubasaNode()); r != "" {
		t.Fatalf("正常节点不应阻断: %s", r)
	}
	n := tsubasaNode()
	n.ChainNode = "other"
	if tsubasaBlockReason(n) == "" {
		t.Fatal("链式节点应阻断")
	}
	n = tsubasaNode()
	n.TsubasaVia = "relaypw"
	if tsubasaBlockReason(n) == "" {
		t.Fatal("via 节点应阻断")
	}
	n = tsubasaNode()
	n.TsubasaAlso = "203.0.113.8"
	if tsubasaBlockReason(n) == "" {
		t.Fatal("also 节点应阻断")
	}
	n = tsubasaNode()
	n.TsubasaPorts = "15301,15302"
	if tsubasaBlockReason(n) == "" {
		t.Fatal("ports 节点应阻断")
	}
	n = tsubasaNode()
	n.Password = ""
	if tsubasaBlockReason(n) == "" {
		t.Fatal("无密码应阻断")
	}
}

func TestYamabikoConfigNoPassword(t *testing.T) {
	cfg, err := yamabikoConfig(tsubasaNode(), 22301, "/etc/aerowrt/tsubasa/n1.sock")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(cfg, "secret123") {
		t.Fatalf("配置不得含密码明文:\n%s", cfg)
	}
	for _, want := range []string{
		`mode = "proxy"`,
		`socks-listen = "127.0.0.1:22301"`,
		`server = "203.0.113.7:15300"`,
		`transport = "faketcp-auto"`,
		"[fec]\nenabled = true",
		"[obfs]\nenabled = true",
	} {
		if !strings.Contains(cfg, want) {
			t.Fatalf("配置缺 %q:\n%s", want, cfg)
		}
	}
	// look 节点: 写 look/look-name 且 obfs 关闭
	n := tsubasaNode()
	n.TsubasaObfs = ""
	n.TsubasaLook = "quic"
	n.SNI = "www.example.com"
	cfg, err = yamabikoConfig(n, 22301, "/tmp/x.sock")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `look = "quic"`) || !strings.Contains(cfg, `look-name = "www.example.com"`) || !strings.Contains(cfg, "[obfs]\nenabled = false") {
		t.Fatalf("look 配置不对:\n%s", cfg)
	}
}

func TestTsubasaTunAddr(t *testing.T) {
	// 主机地址原样用
	n := tsubasaNode()
	n.TsubasaIP = "10.9.0.5/24"
	addr, err := tsubasaTunAddr(n)
	if err != nil || addr != "10.9.0.5/24" {
		t.Fatalf("addr = %s err = %v", addr, err)
	}
	// 网段确定性挑地址: 同节点不变, 不落在 .0/.1 与低号段
	n.TsubasaIP = "10.9.0.0/24"
	a1, err := tsubasaTunAddr(n)
	if err != nil {
		t.Fatal(err)
	}
	a2, _ := tsubasaTunAddr(n)
	if a1 != a2 {
		t.Fatalf("确定性地址不一致: %s vs %s", a1, a2)
	}
	ip := net.ParseIP(strings.Split(a1, "/")[0]).To4()
	if ip == nil || ip[3] < 64 {
		t.Fatalf("网段挑址应避开低号段: %s", a1)
	}
	// 无 ip 默认网段
	n.TsubasaIP = ""
	if addr, err := tsubasaTunAddr(n); err != nil || !strings.HasPrefix(addr, "10.9.0.") {
		t.Fatalf("默认 addr = %s err = %v", addr, err)
	}
	// 不合法 ip 报错
	n.TsubasaIP = "bogus"
	if _, err := tsubasaTunAddr(n); err == nil {
		t.Fatal("不合法 ip 应报错")
	}
}

func TestGeneratorTsubasaViaSocks(t *testing.T) {
	stubYamabikoBinary(t, "/usr/bin/yamabiko")
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, SidecarFallback: true}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, []model.Node{tsubasaNode()})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"server_port": 22301`) {
		t.Fatalf("tsubasa 应经 socks 22301 转发到 yamabiko sidecar: %s", cfg)
	}
	// 节点服务器 IP 进首条直连, 防 TUN 自环
	if !strings.Contains(cfg, "203.0.113.7/32") {
		t.Fatalf("tsubasa 服务器 IP 应进直连 CIDR: %s", cfg)
	}
}

func TestGeneratorTsubasaBlockedWithoutYamabiko(t *testing.T) {
	stubYamabikoBinary(t, "")
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, SidecarFallback: true}
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, []model.Node{tsubasaNode()})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"type": "block"`) {
		t.Fatalf("无 yamabiko 时 tsubasa 应生成 block 出站: %s", cfg)
	}
}

func TestGeneratorTsubasaBlockedChainAndVia(t *testing.T) {
	stubYamabikoBinary(t, "/usr/bin/yamabiko")
	settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", DNSMode: model.DNSModeSmart, SidecarFallback: true}
	n := tsubasaNode()
	n.TsubasaVia = "relaypw"
	cfg, err := NewGenerator().GenerateSingboxConfig(settings, []model.Node{n})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, `"type": "block"`) || strings.Contains(cfg, `"server_port": 22301`) {
		t.Fatalf("via 节点应 block 且不占 sidecar 端口: %s", cfg)
	}
}
