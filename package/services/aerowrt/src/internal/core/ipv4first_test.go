package core

import (
	"aerowrt/internal/model"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func ipv4FirstTestSetup(t *testing.T) string {
	dir := t.TempDir()
	src := os.Getenv("AEROWRT_TEST_SRS_DIR")
	for _, n := range []string{"geosite-cn.srs", "geoip-cn.srs"} {
		data := []byte("x")
		if src != "" {
			data, _ = os.ReadFile(filepath.Join(src, n))
		}
		_ = os.WriteFile(filepath.Join(dir, n), data, 0644)
	}
	old := RuleSetDirs
	RuleSetDirs = []string{dir}
	t.Cleanup(func() { RuleSetDirs = old })
	return dir
}

func TestIPv4FirstDNSRule(t *testing.T) {
	ipv4FirstTestSetup(t)
	nodes := []model.Node{{ID: "n1", Tag: "n1", Protocol: model.ProtocolTrojan, Server: "1.2.3.4", Port: 443, Password: "x"}}
	for _, fake := range []bool{false, true} {
		settings := model.SystemSettings{ActiveNodeID: "n1", RoutingMode: "bypass_cn", FakeIP: fake}
		cfg, err := NewGenerator().GenerateSingboxConfig(settings, nodes)
		if err != nil {
			t.Fatal(err)
		}
		has := strings.Contains(cfg, `"rcode":"NOERROR"`) || strings.Contains(cfg, `"rcode": "NOERROR"`)
		if fake && !has {
			t.Fatalf("Fake-IP 开启时应默认 IPv4 优先 (AAAA 空应答)")
		}
		if !fake && has {
			t.Fatalf("无 Fake-IP 时不能盲目回空 AAAA, 否则纯 IPv6 站点打不开")
		}
		if fake {
			var m map[string]interface{}
			_ = json.Unmarshal([]byte(cfg), &m)
			rules := m["dns"].(map[string]interface{})["rules"].([]interface{})
			pi, fi := -1, -1
			for i, r := range rules {
				rm := r.(map[string]interface{})
				if rm["action"] == "predefined" && rm["type"] == "logical" {
					pi = i
				}
				if rm["server"] == dnsFakeIPTag {
					fi = i
				}
			}
			if pi < 0 || fi < 0 || pi > fi {
				t.Fatalf("AAAA 空应答规则必须排在 fakeip 之前: predefined=%d fakeip=%d", pi, fi)
			}
		}
		if sb := os.Getenv("AEROWRT_TEST_SINGBOX"); sb != "" {
			p := filepath.Join(t.TempDir(), "c.json")
			_ = os.WriteFile(p, []byte(cfg), 0600)
			if out, err := exec.Command(sb, "check", "-c", p).CombinedOutput(); err != nil {
				t.Fatalf("sing-box check fakeip=%v: %v\n%s", fake, err, out)
			}
		}
		settings.ProxyIPv6 = true
		cfg, _ = NewGenerator().GenerateSingboxConfig(settings, nodes)
		if strings.Contains(cfg, `"predefined"`) && strings.Contains(cfg, `"rcode":"NOERROR"`) {
			t.Fatalf("关闭 IPv4 优先后不应有 AAAA 空应答规则")
		}
	}
}
