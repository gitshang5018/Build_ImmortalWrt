package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// 端口转发 / 入站连接回包绕行 (DNAT bypass)。
//
// 问题: 外网访客经入站连接访问内网服务 (如 NAS 上的反代 -> 路由器 LuCI) 时,
// 入站 SYN 因 pref 40 的 iif-wan 规则走 main 表直达内网, 但回包 (源端口=转发服务
// 端口, 源 IP=内网设备 IP, 与任何接口 IP 都不匹配) 不命中 pref 40/50, 落入 TUN。
// sing-box 是代理不是路由器: 它没见过这条连接的 SYN, 无法转发"半路"包 (SYN-ACK
// 或数据), 只能当成新连接向外网访客发 SYN, 必然失败。所以 sing-box 层的
// source_port 规则对这类流量无效, 必须在内核层绕过 TUN。
//
// 匹配条件用 `ct direction reply` 而不用 `ct status dnat`: 回包的本质是"入站发起
// 的连接的回程方向", IPv4 端口转发 (DNAT) 和 IPv6 防火墙放行 (无 NAT, 只有 allow
// 规则) 的回包都满足它; 而内网设备主动外出的连接, 其出方向包是 original 方向,
// 不会被标记, 仍走代理。IPv6 入站没有 DNAT, 所以只认 dnat 状态的上一版漏掉了它。
//
// 做法: nft 在 mangle_prerouting 给回程方向的包打标记 fwmark 0x100,
// ip rule (pref 30, 高于 pref 40/50 且高于 sing-box 的 TUN 规则) 让带标记的包
// 走 main 表。停用 AeroWrt 时 TUN 消失、ip rule 被清理, 转发恢复正常, 与用户
// "停掉可以打开" 的现象一致。
//
// 持久化: 除立即生效的运行时 nft 规则外, 还写一份 fw4 include 文件
// (/usr/share/nftables.d/chain-pre/mangle_prerouting/20-aerowrt-dnat-bypass.nft),
// 防火墙 reload 时自动重新加载; 不主动触发 reload, 避免打断现有连接。

const (
	dnatBypassMark    = "0x100"
	dnatBypassPref    = "30"
	dnatBypassComment = "aerowrt-dnat-bypass"
	dnatBypassChain   = "mangle_prerouting"
	// dnatBypassNftInclude 为 fw4 include 文件路径: chain-pre 表示插在该链的开头。
	dnatBypassNftInclude = "/usr/share/nftables.d/chain-pre/mangle_prerouting/20-aerowrt-dnat-bypass.nft"
)

// dnatBypassNftRuleText 返回 nft 标记规则的文本形式 (fw4 include 文件的内容)。
func dnatBypassNftRuleText() string {
	return fmt.Sprintf("ct direction reply meta mark set %s comment \"%s\"", dnatBypassMark, dnatBypassComment)
}

// dnatBypassNftRuleArgs 返回添加运行时 nft 标记规则的命令参数 (不含 "nft" 本身)。
// 用 insert (链首) 而不用 add, 避免链内后来的规则覆盖标记。
func dnatBypassNftRuleArgs() []string {
	return []string{"insert", "rule", "inet", "fw4", dnatBypassChain,
		"ct", "direction", "reply", "meta", "mark", "set", dnatBypassMark,
		"comment", dnatBypassComment}
}

// nftChainHasDnatBypassRule 判断 `nft list chain ...` 的输出里是否已有我们的标记规则。
func nftChainHasDnatBypassRule(output string) bool {
	return strings.Contains(output, dnatBypassComment)
}

// nftDnatBypassRuleHandle 从 `nft list chain ... --handle` 的输出里提取我们规则的 handle,
// 找不到返回 ""。
func nftDnatBypassRuleHandle(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, dnatBypassComment) {
			continue
		}
		if i := strings.Index(line, "handle"); i >= 0 {
			if fields := strings.Fields(line[i+len("handle"):]); len(fields) > 0 {
				return fields[0]
			}
		}
	}
	return ""
}

// nftOldDnatBypassRuleHandle 提取 60 版旧规则 (ct status dnat, 只覆盖 IPv4 端口转发)
// 的 handle, 用于迁移删除; 找不到返回 ""。
func nftOldDnatBypassRuleHandle(output string) string {
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, dnatBypassComment) || !strings.Contains(line, "ct status dnat") {
			continue
		}
		if i := strings.Index(line, "handle"); i >= 0 {
			if fields := strings.Fields(line[i+len("handle"):]); len(fields) > 0 {
				return fields[0]
			}
		}
	}
	return ""
}
func ipRuleHasFwmark(output string) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "fwmark "+dnatBypassMark) && strings.Contains(line, "lookup main") {
			return true
		}
	}
	return false
}

// EnsureDnatBypass 对外暴露的幂等入口, 供后台维护循环定期重新确保 (防火墙 reload 后补回)。
func (s *Supervisor) EnsureDnatBypass() {
	s.ensureDnatBypass()
}

// ensureDnatBypass 幂等地建立端口转发回包绕行 (ip rule + nft 运行时规则 + fw4 include 文件)。
// 防火墙 reload 会清空运行时 nft 规则, include 文件保证下次 reload 时自动恢复;
// 每次应用配置/启动时都重新确保, 补上 reload 后的空窗。
func (s *Supervisor) ensureDnatBypass() {
	if runtime.GOOS != "linux" {
		return
	}
	changed := false

	// 1. ip rule: 带标记的包走 main 表 (v4+v6), pref 30 高于 pref 40/50 与 sing-box 的 TUN 规则
	for _, v6 := range []bool{false, true} {
		showArgs := []string{"rule", "show"}
		addArgs := []string{"rule", "add", "fwmark", dnatBypassMark, "table", "main", "pref", dnatBypassPref}
		if v6 {
			showArgs = append([]string{"-6"}, showArgs...)
			addArgs = append([]string{"-6"}, addArgs...)
		}
		out, err := exec.Command("ip", showArgs...).CombinedOutput()
		if err == nil && ipRuleHasFwmark(string(out)) {
			continue
		}
		if err := exec.Command("ip", addArgs...).Run(); err == nil {
			changed = true
		}
	}

	// 2. nft 运行时规则: 在 fw4 mangle_prerouting 给入站连接的回包打标记 (含 IPv6)
	if s.ensureDnatBypassNft() {
		changed = true
	}

	// 3. fw4 include 文件: 防火墙 reload 后自动恢复标记规则
	if s.ensureDnatBypassInclude() {
		changed = true
	}

	if changed {
		s.mu.Lock()
		s.dnatBypassWarned = false
		s.mu.Unlock()
		s.AddLog("INFO", "入站连接回包绕行已启用 (回包打标记 fwmark 0x100, pref 30 走 main 表, 不进 TUN, 含 IPv6)")
	}
}

// ensureDnatBypassNft 确保运行时 nft 标记规则存在; 返回是否新加了一条。
func (s *Supervisor) ensureDnatBypassNft() bool {
	out, err := exec.Command("nft", "list", "chain", "inet", "fw4", dnatBypassChain, "--handle").CombinedOutput()
	if err != nil {
		// 链不存在时尝试按 fw4 标准定义创建 (type filter hook prerouting priority mangle),
		// 失败 (如非 fw4 系统) 则只告警一次, 不阻塞启动。
		if cerr := exec.Command("nft", "add", "chain", "inet", "fw4", dnatBypassChain,
			"{", "type", "filter", "hook", "prerouting", "priority", "mangle", ";",
			"policy", "accept", ";", "}").Run(); cerr != nil {
			s.warnDnatBypassOnce("nft mangle_prerouting 不可用, 端口转发回包可能仍进 TUN")
			return false
		}
		out = nil
	}
	// 迁移: 60 版旧规则 (ct status dnat) 只覆盖 IPv4 端口转发, 删掉后按新规则重加;
	// 删完重新列一次, 避免新规则已存在时重复添加。
	if handle := nftOldDnatBypassRuleHandle(string(out)); handle != "" {
		_ = exec.Command("nft", "delete", "rule", "inet", "fw4", dnatBypassChain, "handle", handle).Run()
		out, _ = exec.Command("nft", "list", "chain", "inet", "fw4", dnatBypassChain, "--handle").CombinedOutput()
	}
	if nftChainHasDnatBypassRule(string(out)) {
		return false
	}
	if err := exec.Command("nft", dnatBypassNftRuleArgs()...).Run(); err != nil {
		s.warnDnatBypassOnce(fmt.Sprintf("添加 nft 标记规则失败: %v", err))
		return false
	}
	return true
}

// ensureDnatBypassInclude 确保 fw4 include 文件存在且内容正确; 返回是否写入/更新了文件。
func (s *Supervisor) ensureDnatBypassInclude() bool {
	content := dnatBypassNftRuleText() + "\n"
	if data, err := os.ReadFile(dnatBypassNftInclude); err == nil && string(data) == content {
		return false
	}
	if err := os.MkdirAll(filepath.Dir(dnatBypassNftInclude), 0755); err != nil {
		s.warnDnatBypassOnce(fmt.Sprintf("创建 nft include 目录失败: %v", err))
		return false
	}
	if err := os.WriteFile(dnatBypassNftInclude, []byte(content), 0644); err != nil {
		s.warnDnatBypassOnce(fmt.Sprintf("写入 nft include 文件失败: %v", err))
		return false
	}
	return true
}

// warnDnatBypassOnce 只告警一次 (成功后重置), 避免每次重应用都刷一条 WARN。
func (s *Supervisor) warnDnatBypassOnce(msg string) {
	s.mu.Lock()
	if s.dnatBypassWarned {
		s.mu.Unlock()
		return
	}
	s.dnatBypassWarned = true
	s.mu.Unlock()
	s.AddLog("WARN", "DNAT bypass: "+msg)
}

// cleanDnatBypass 移除端口转发回包绕行 (ip rule + nft 运行时规则 + fw4 include 文件)。
// 调用时须已持有 s.mu (与 cleanSourceRoutingRules 的调用约定一致), 因此内部不使用 s.AddLog。
func (s *Supervisor) cleanDnatBypass() {
	if runtime.GOOS != "linux" {
		return
	}
	s.dnatBypassWarned = false
	for _, v6 := range []bool{false, true} {
		args := []string{"rule", "del", "fwmark", dnatBypassMark, "table", "main", "pref", dnatBypassPref}
		if v6 {
			args = append([]string{"-6"}, args...)
		}
		_ = exec.Command("ip", args...).Run()
	}
	out, err := exec.Command("nft", "list", "chain", "inet", "fw4", dnatBypassChain, "--handle").CombinedOutput()
	if err == nil {
		if handle := nftDnatBypassRuleHandle(string(out)); handle != "" {
			_ = exec.Command("nft", "delete", "rule", "inet", "fw4", dnatBypassChain, "handle", handle).Run()
		}
	}
	_ = os.Remove(dnatBypassNftInclude)
}
