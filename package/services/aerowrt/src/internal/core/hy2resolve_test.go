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
	ob := outboundOf(t, xrayClientConfig(n, 22101))
	settings := ob["settings"].(map[string]interface{})
	if settings["address"] != "203.0.113.7" {
		t.Fatalf("address = %v, want IPv4 literal", settings["address"])
	}
	stream := ob["streamSettings"].(map[string]interface{})
	if sni := stream["tlsSettings"].(map[string]interface{})["serverName"]; sni != "hy.example.net" {
		t.Fatalf("serverName = %v, want original domain", sni)
	}
	// 解析失败保留域名
	n.Server = "bad.example.net"
	ob = outboundOf(t, xrayClientConfig(n, 22101))
	if addr := ob["settings"].(map[string]interface{})["address"]; addr != "bad.example.net" {
		t.Fatalf("fallback address = %v", addr)
	}
	if ip := hy2DialIP([]net.IP{net.ParseIP("2600:70ff::9")}); ip != "2600:70ff::9" {
		t.Fatalf("v6 only dial ip = %v", ip)
	}
}
