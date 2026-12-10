package server

import (
	"testing"

	"aerowrt/internal/model"
)

func TestReplaceSubscriptionNodesKeepsIDs(t *testing.T) {
	s := &Server{}
	s.nodes = []model.Node{
		{ID: "m1", Tag: "manual", Protocol: "vless", Server: "m.com", Port: 1},
		{ID: "a", Tag: "HK", Protocol: "vless", Server: "hk.com", Port: 443, SubID: "sub1", ChainNode: "m1"},
		{ID: "b", Tag: "JP", Protocol: "vless", Server: "jp.com", Port: 443, SubID: "sub1"},
		{ID: "legacy", Tag: "HK", Protocol: "vless", Server: "hk.com", Port: 443}, // 旧版重复导入
	}
	s.settings.ActiveNodeID = "b"
	s.groups = []model.OutboundGroup{{ID: "g", Nodes: []string{"a", "b", "legacy"}, Selected: "b"}}

	added, kept, removed := s.replaceSubscriptionNodesLocked("sub1", []model.Node{
		{Tag: "HK", Protocol: "vless", Server: "hk.com", Port: 443, UUID: "new"},
		{Tag: "SG", Protocol: "vless", Server: "sg.com", Port: 443},
	})
	if added != 1 || kept != 1 || removed != 2 {
		t.Fatalf("added=%d kept=%d removed=%d", added, kept, removed)
	}
	if len(s.nodes) != 3 || s.nodes[0].ID != "m1" || s.nodes[1].ID != "a" || s.nodes[1].UUID != "new" || s.nodes[1].ChainNode != "m1" {
		t.Fatalf("nodes=%+v", s.nodes)
	}
	if s.settings.ActiveNodeID != "m1" {
		t.Fatalf("active=%s", s.settings.ActiveNodeID)
	}
	if g := s.groups[0]; len(g.Nodes) != 1 || g.Nodes[0] != "a" || g.Selected != "" {
		t.Fatalf("group=%+v", g)
	}
}
