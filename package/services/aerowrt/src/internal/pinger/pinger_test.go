package pinger

import (
	"net"
	"testing"
	"time"
	"aerowrt/internal/model"
)

func TestPingerBatch(t *testing.T) {
	// 启动一个本地测试监听端口
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen error: %v", err)
	}
	defer listener.Close()

	port := listener.Addr().(*net.TCPAddr).Port

	nodes := []model.Node{
		{ID: "n1", Server: "127.0.0.1", Port: port},
		{ID: "n2", Server: "127.0.0.1", Port: 1}, // 不可达
	}

	p := NewPinger(500 * time.Millisecond)
	results := p.PingBatch(nodes)

	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}
	if results["n1"] < 0 {
		t.Errorf("expected non-negative latency for n1, got %d", results["n1"])
	}
	if results["n2"] != -1 {
		t.Errorf("expected -1 (timeout/unreachable) for n2, got %d", results["n2"])
	}
}

func TestNormalizeTestURL(t *testing.T) {
	// 核心 delay 接口对 http:// 参数改测 gstatic, 必须升 https
	cases := map[string]string{
		"http://cp.cloudflare.com/generate_204":  "https://cp.cloudflare.com/generate_204",
		"https://cp.cloudflare.com/generate_204": "https://cp.cloudflare.com/generate_204",
		" http://example.com/204 ":               "https://example.com/204",
		"":                                       DefaultTestURL,
		"ftp://example.com":                      DefaultTestURL,
	}
	for in, want := range cases {
		if got := NormalizeTestURL(in); got != want {
			t.Errorf("NormalizeTestURL(%q) = %q, want %q", in, got, want)
		}
	}
	if NewPinger(time.Second).TestURL != DefaultTestURL {
		t.Errorf("default TestURL should be https cp.cloudflare.com")
	}
}
