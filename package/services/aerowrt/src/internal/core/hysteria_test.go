package core

import (
	"aerowrt/internal/model"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestHy2SidecarWatchdogRestartsAsLazy(t *testing.T) {
	if _, err := os.Stat("/bin/false"); err != nil {
		t.Skip("no /bin/false")
	}
	dir := t.TempDir()
	s := NewSupervisor("/nonexistent", filepath.Join(dir, "config.json"))
	sc := &hy2Sidecar{nodeID: "n1", port: 18999, node: model.Node{ID: "n1", Tag: "hy2-test", Protocol: model.ProtocolHysteria2, Server: "1.2.3.4", Port: 443}, cfgPath: filepath.Join(dir, "n1.json")}
	s.mu.Lock()
	if err := s.launchHy2SidecarLocked(sc, "/bin/false"); err != nil {
		s.mu.Unlock()
		t.Fatal(err)
	}
	s.hy2Sidecars = append(s.hy2Sidecars, sc)
	s.mu.Unlock()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		lazy, fails := sc.lazy, sc.fails
		s.mu.Unlock()
		if lazy && fails >= 1 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.mu.Lock()
	lazy, fails := sc.lazy, sc.fails
	s.stopHy2SidecarsLocked()
	s.mu.Unlock()
	if !lazy || fails < 1 {
		t.Fatalf("sidecar 退出后应被重启并切为 lazy: lazy=%v fails=%d", lazy, fails)
	}
	data, err := os.ReadFile(sc.cfgPath)
	if err != nil || !strings.Contains(string(data), `"lazy":true`) {
		t.Fatalf("重启前应把配置改写为 lazy: %s (%v)", data, err)
	}
}

func TestHy2SidecarsKeptWhenConfigUnchanged(t *testing.T) {
	if _, err := os.Stat("/bin/sleep"); err != nil {
		t.Skip("no /bin/sleep")
	}
	dir := t.TempDir()
	s := NewSupervisor("/nonexistent", filepath.Join(dir, "config.json"))
	s.lastSettings = model.SystemSettings{ActiveNodeID: "n1"}
	s.lastNodes = []model.Node{{ID: "n1", Tag: "hy2", Protocol: model.ProtocolHysteria2, Server: "1.2.3.4", Port: 443}}
	fp := hy2SidecarFingerprint(s.lastSettings, s.lastNodes)
	if fp == "" {
		t.Skip("node not routed via sidecar in this build")
	}
	keep := &hy2Sidecar{nodeID: "n1"}
	s.mu.Lock()
	s.hy2Sidecars = []*hy2Sidecar{keep}
	s.hy2RunningFP = fp
	s.startHy2SidecarsLocked()
	got := s.hy2Sidecars
	s.mu.Unlock()
	if len(got) != 1 || got[0] != keep || keep.stopped {
		t.Fatalf("配置未变时 sing-box 重启不应重建 sidecar")
	}
}
