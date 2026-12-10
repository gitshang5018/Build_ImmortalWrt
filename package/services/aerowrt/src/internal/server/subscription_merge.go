package server

import (
	"fmt"
	"strings"
	"time"

	"aerowrt/internal/model"
)

// nodeKey 用于识别"同一个节点": 订阅刷新时据此沿用旧 ID, 保住活跃节点/分组/链式代理的引用。
func nodeKey(n model.Node) string {
	return strings.ToLower(fmt.Sprintf("%s|%s|%d|%s", n.Protocol, n.Server, n.Port, strings.TrimSpace(n.Tag)))
}

// nodeConnKey 不含名称, 用于文本导入时去重
func nodeConnKey(n model.Node) string {
	return strings.ToLower(fmt.Sprintf("%s|%s|%d|%s%s", n.Protocol, n.Server, n.Port, n.UUID, n.Password))
}

// replaceSubscriptionNodesLocked 用新解析的节点替换某订阅的旧节点 (调用方持有写锁)。
// 同 key 的节点沿用旧 ID 与链式代理设置; 旧版本导入、未标记 sub_id 但与新节点相同的重复节点一并清理。
// 返回新增、保留、移除的数量。
func (s *Server) replaceSubscriptionNodesLocked(subID string, parsed []model.Node) (added, kept, removed int) {
	oldByKey := map[string]model.Node{}
	newKeys := map[string]bool{}
	for _, p := range parsed {
		newKeys[nodeKey(p)] = true
	}
	for _, n := range s.nodes {
		if n.SubID == subID || (n.SubID == "" && newKeys[nodeKey(n)]) {
			if _, dup := oldByKey[nodeKey(n)]; !dup {
				oldByKey[nodeKey(n)] = n
			}
		}
	}

	base := time.Now().UnixNano() / 1e6
	fresh := make([]model.Node, 0, len(parsed))
	seen := map[string]bool{}
	for i, p := range parsed {
		p.Tag = strings.TrimSpace(p.Tag)
		if p.Tag == "" {
			p.Tag = fmt.Sprintf("%s:%d", p.Server, p.Port)
		}
		k := nodeKey(p)
		if seen[k] {
			continue
		}
		seen[k] = true
		p.SubID = subID
		if old, ok := oldByKey[k]; ok {
			p.ID = old.ID
			p.ChainNode = old.ChainNode
			p.DelayMs = old.DelayMs
			kept++
		} else {
			p.ID = fmt.Sprintf("node-%d-%d", base, i+1)
			added++
		}
		fresh = append(fresh, p)
	}

	// 先保留与该订阅无关的节点 (顺序不变), 再把订阅节点放回第一个旧订阅节点的位置
	keep := make([]model.Node, 0, len(s.nodes)+len(fresh))
	inserted := false
	removedIDs := map[string]bool{}
	for _, n := range s.nodes {
		if n.SubID == subID || (n.SubID == "" && newKeys[nodeKey(n)]) {
			if !inserted {
				keep = append(keep, fresh...)
				inserted = true
			}
			removedIDs[n.ID] = true
			continue
		}
		keep = append(keep, n)
	}
	if !inserted {
		keep = append(keep, fresh...)
	}
	for _, f := range fresh {
		delete(removedIDs, f.ID)
	}
	removed = len(removedIDs)
	s.nodes = keep
	s.cleanupNodeRefsLocked(removedIDs)
	return
}

// removeNodesLocked 删除满足条件的节点并清理引用, 返回删除数量。
func (s *Server) removeNodesLocked(match func(model.Node) bool) int {
	removedIDs := map[string]bool{}
	keep := make([]model.Node, 0, len(s.nodes))
	for _, n := range s.nodes {
		if match(n) {
			removedIDs[n.ID] = true
			continue
		}
		keep = append(keep, n)
	}
	s.nodes = keep
	s.cleanupNodeRefsLocked(removedIDs)
	return len(removedIDs)
}

// cleanupNodeRefsLocked 清除指向已删除节点的活跃节点、链式代理与分组成员。
func (s *Server) cleanupNodeRefsLocked(removed map[string]bool) {
	if len(removed) == 0 {
		return
	}
	for i := range s.nodes {
		if removed[s.nodes[i].ChainNode] {
			s.nodes[i].ChainNode = ""
		}
	}
	if removed[s.settings.ActiveNodeID] || s.settings.ActiveNodeID == "" {
		s.settings.ActiveNodeID = ""
		if len(s.nodes) > 0 {
			s.settings.ActiveNodeID = s.nodes[0].ID
		}
	}
	for gi := range s.groups {
		g := &s.groups[gi]
		ns := g.Nodes[:0:0]
		for _, id := range g.Nodes {
			if !removed[id] {
				ns = append(ns, id)
			}
		}
		g.Nodes = ns
		if removed[g.Selected] {
			g.Selected = ""
		}
	}
}
