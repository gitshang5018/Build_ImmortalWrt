package core

import (
	"aerowrt/internal/model"
	"errors"
	"net"
	"testing"
)

func stubNodeLookup(t *testing.T, fn func(host string) ([]net.IP, error)) {
	t.Helper()
	old := nodeLookupIP
	nodeLookupIP = fn
	t.Cleanup(func() { nodeLookupIP = old })
	nodeResolveCache.Lock()
	nodeResolveCache.m = map[string]nodeResolveEntry{}
	nodeResolveCache.Unlock()
}

func TestResolveNodeServerDomain(t *testing.T) {
	stubNodeLookup(t, func(host string) ([]net.IP, error) {
		if host == "node.example.net" {
			return []net.IP{net.ParseIP("2600:70ff::9"), net.ParseIP("203.0.113.7")}, nil
		}
		return nil, errors.New("nx")
	})
	ips := resolveNodeServer("node.example.net")
	if len(ips) != 2 {
		t.Fatalf("ips = %v", ips)
	}
	// IP 字面量原样返回, 不查 DNS
	if ips := resolveNodeServer("203.0.113.8"); len(ips) != 1 || ips[0].String() != "203.0.113.8" {
		t.Fatalf("literal ips = %v", ips)
	}
	// 解析失败返回 nil, 不编造地址
	if ips := resolveNodeServer("bad.example.net"); ips != nil {
		t.Fatalf("失败应返回 nil: %v", ips)
	}
}

func TestTsubasaServerDirectCIDRs(t *testing.T) {
	stubNodeLookup(t, func(host string) ([]net.IP, error) {
		if host == "node.example.net" {
			return []net.IP{net.ParseIP("203.0.113.7"), net.ParseIP("2600:70ff::9")}, nil
		}
		return nil, errors.New("nx")
	})
	nodes := []model.Node{
		{ID: "n1", Protocol: model.ProtocolTsubasa, Server: "node.example.net", Port: 15300, Password: "p"},
		{ID: "n2", Protocol: model.ProtocolTsubasa, Server: "203.0.113.7", Port: 15300, Password: "p"},
		{ID: "n3", Protocol: model.ProtocolVLESS, Server: "203.0.113.99", Port: 443},
	}
	cidrs := tsubasaServerDirectCIDRs(nodes)
	want := map[string]bool{"203.0.113.7/32": true, "2600:70ff::9/128": true}
	if len(cidrs) != len(want) {
		t.Fatalf("cidrs = %v", cidrs)
	}
	for _, c := range cidrs {
		if !want[c] {
			t.Fatalf("多余 CIDR %q in %v", c, cidrs)
		}
	}
}
