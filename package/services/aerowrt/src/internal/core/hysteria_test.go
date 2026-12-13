package core

import (
	"aerowrt/internal/model"
	"strings"
	"testing"
)

func TestHysteriaClientConfig(t *testing.T) {
	n := model.Node{
		Protocol:     model.ProtocolHysteria2,
		Server:       "2600:70ff::1",
		Port:         30001,
		Password:     "secret",
		SNI:          "addons.mozilla.org",
		UpMbps:       100,
		DownMbps:     100,
		ServerPorts:  "40000-50000",
		HopInterval:  "30",
		Obfs:         "salamander",
		ObfsPassword: "obfspw",
	}
	cfg := hysteriaClientConfig(n, 22001, false)
	if cfg["server"] != "[2600:70ff::1]:30001,40000-50000" {
		t.Fatalf("server = %v", cfg["server"])
	}
	if cfg["auth"] != "secret" {
		t.Fatalf("auth missing")
	}
	socks := cfg["socks5"].(map[string]interface{})
	if socks["listen"] != "127.0.0.1:22001" {
		t.Fatalf("socks listen = %v", socks)
	}
	obfs := cfg["obfs"].(map[string]interface{})
	if obfs["type"] != "salamander" {
		t.Fatalf("obfs = %v", obfs)
	}
	if !strings.Contains(cfg["tls"].(map[string]interface{})["sni"].(string), "mozilla") {
		t.Fatalf("sni missing")
	}
}

func TestHy2LazyAndActive(t *testing.T) {
	n := model.Node{Protocol: model.ProtocolHysteria2, Server: "1.2.3.4", Port: 443, Password: "p"}
	if hysteriaClientConfig(n, 22001, true)["lazy"] != true {
		t.Fatal("lazy not set")
	}
	if id := hy2ActiveNodeID(model.SystemSettings{ActiveNodeID: "n1"}); id != "n1" {
		t.Fatalf("active = %q", id)
	}
	if id := hy2ActiveNodeID(model.SystemSettings{ActiveNodeID: "n1", StrategyMode: "urltest"}); id != "" {
		t.Fatalf("urltest active = %q", id)
	}
}
