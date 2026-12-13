package core

import (
	"aerowrt/internal/model"
	"errors"
	"net"
	"testing"
)

func TestHy2ResolveDomainToRealIP(t *testing.T) {
	old := hy2LookupIP
	defer func() { hy2LookupIP = old }()
	hy2LookupIP = func(host string) ([]net.IP, error) {
		if host == "hy.example.net" {
			return []net.IP{net.ParseIP("2600:70ff::9"), net.ParseIP("203.0.113.7")}, nil
		}
		return nil, errors.New("nx")
	}
	hy2ResolveCache.Lock()
	hy2ResolveCache.m = map[string]hy2ResolveEntry{}
	hy2ResolveCache.Unlock()

	n := model.Node{Protocol: model.ProtocolHysteria2, Server: "hy.example.net", Port: 443, Password: "p"}
	cfg := hysteriaClientConfig(n, 22001, false)
	if cfg["server"] != "203.0.113.7:443" {
		t.Fatalf("server = %v, want IPv4 literal", cfg["server"])
	}
	if sni := cfg["tls"].(map[string]interface{})["sni"]; sni != "hy.example.net" {
		t.Fatalf("sni = %v, want original domain", sni)
	}
	// 解析失败保留域名
	n.Server = "bad.example.net"
	if cfg := hysteriaClientConfig(n, 22001, false); cfg["server"] != "bad.example.net:443" {
		t.Fatalf("fallback server = %v", cfg["server"])
	}
	if ip := hy2DialIP([]net.IP{net.ParseIP("2600:70ff::9")}); ip != "2600:70ff::9" {
		t.Fatalf("v6 only dial ip = %v", ip)
	}
}
