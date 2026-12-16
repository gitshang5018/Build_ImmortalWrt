package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// 内核级 CN 绕过 (Kernel CN Bypass)。
//
// 问题: TUN auto_route 把局域网全部流量劫进 tun0, bypass_cn 的分流判断在
// sing-box 内部做, 于是国内直连流量也要走 TUN -> sing-box -> direct, 全程 CPU
// 软件转发, NSS/ECM 硬件加速完全用不上, 跑满带宽时 CPU 占用很高。
//
// 做法: nft 在 fw4 mangle_prerouting 给目的 IP 在中国 IP 集 (rules/cn-ip.txt,
// Loyalsoldier geoip cn 文本, v4+v6) 内的转发包打标记 fwmark 0x100 (与 DNAT
// 回包绕行共用标记与 pref 30 ip rule), 这类包走 main 表直出 WAN, 根本不进 TUN,
// 并可被 NSS/ECM 硬件加速。代理流量不受影响: FakeIP 段 198.18.0.0/15 不在 CN
// 集内, 节点连接是路由器本机 OUTPUT 也不经过 prerouting。
//
// 排除项:
//   - 目的端口 53 不标记: DNS 必须继续进 TUN 被 hijack-dns 接管, 否则本地 DNS
//     会绕过 AeroWrt 分流 (国内 DNS 服务器恰好都在 CN 集内)。
//   - iif tun0 不标记: 已进 TUN 的包不重复处理。
//
// 持久化: 集合定义写 /etc/nftables.d/21-aerowrt-cn-sets.nft (fw4 在 table 内
// chain 之前 include 该目录), 标记规则写 chain-pre include, 防火墙 reload 后
// 自动恢复; 运行时再用 nft -f 立即加载。cn-ip.txt 更新后按内容哈希重载集合。
//
// 硬件加速: 检测到 ECM (NSS) 时把 firewall flow_offloading + flow_offloading_hw
// 打开并 reload 一次。CN 直连流走 main 表后才有机会被 ECM 加速; 进 TUN 的代理
// 流目的地是 tun0 (非 NSS 设备), 不会被 ECM 误加速绕过代理。

const (
	cnBypassComment  = "aerowrt-cn-bypass"
	cnSet4           = "aerowrt_cn4"
	cnSet6           = "aerowrt_cn6"
	cnSetsInclude    = "/etc/nftables.d/21-aerowrt-cn-sets.nft"
	cnRuleInclude    = "/usr/share/nftables.d/chain-pre/mangle_prerouting/21-aerowrt-cn-bypass.nft"
	cnBypassMarkPref = dnatBypassPref // 与 DNAT 回包绕行共用 fwmark 0x100 / pref 30
)

// parseCNList 解析 cn-ip.txt (每行一个 CIDR, v4/v6 混合), 返回分开的 v4/v6 列表。
// 无效行跳过; 裸 IP 按 /32 /128 处理。
func parseCNList(data string) (v4, v6 []string) {
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if ip, ipnet, err := net.ParseCIDR(line); err == nil {
			_ = ip
			if ipnet.IP.To4() != nil {
				v4 = append(v4, ipnet.String())
			} else {
				v6 = append(v6, ipnet.String())
			}
			continue
		}
		if ip := net.ParseIP(line); ip != nil {
			if ip.To4() != nil {
				v4 = append(v4, ip.String()+"/32")
			} else {
				v6 = append(v6, ip.String()+"/128")
			}
		}
	}
	return v4, v6
}

// cnSetsNftText 生成集合定义 nft 文本 (fw4 include 与运行时加载共用)。
// 元素分批写入, 避免单条命令过长。
func cnSetsNftText(v4, v6 []string) string {
	var b strings.Builder
	writeSet := func(name, typ string, elems []string) {
		// 元素内联在集合定义里: fw4 include 时本文件位于 table inet fw4 { } 内部,
		// add element 命令在 table 块内不合法, 内联 elements 两种上下文都合法
		fmt.Fprintf(&b, "set %s {\n\ttype %s\n\tflags interval\n\tauto-merge\n", name, typ)
		if len(elems) > 0 {
			fmt.Fprintf(&b, "\telements = { %s }\n", strings.Join(elems, ", "))
		}
		b.WriteString("}\n")
	}
	writeSet(cnSet4, "ipv4_addr", v4)
	writeSet(cnSet6, "ipv6_addr", v6)
	return b.String()
}

// cnBypassRuleTexts 返回 mangle_prerouting 标记规则文本 (chain-pre include 内容)。
func cnBypassRuleTexts() []string {
	return []string{
		fmt.Sprintf("iifname != \"tun0\" meta nfproto ipv4 ip daddr @%s meta l4proto { tcp, udp } th dport != 53 meta mark set %s comment \"%s\"", cnSet4, dnatBypassMark, cnBypassComment),
		fmt.Sprintf("iifname != \"tun0\" meta nfproto ipv4 ip daddr @%s meta l4proto icmp meta mark set %s comment \"%s\"", cnSet4, dnatBypassMark, cnBypassComment),
		fmt.Sprintf("iifname != \"tun0\" meta nfproto ipv6 ip6 daddr @%s meta l4proto { tcp, udp } th dport != 53 meta mark set %s comment \"%s\"", cnSet6, dnatBypassMark, cnBypassComment),
		fmt.Sprintf("iifname != \"tun0\" meta nfproto ipv6 ip6 daddr @%s meta l4proto ipv6-icmp meta mark set %s comment \"%s\"", cnSet6, dnatBypassMark, cnBypassComment),
	}
}

// EnsureCNBypass 对外幂等入口, 供后台维护循环定期补回 (防火墙 reload / 规则集更新后)。
func (s *Supervisor) EnsureCNBypass() {
	s.ensureCNBypass()
}

// ensureCNBypass 建立内核级 CN 绕过 (常开, 仅 bypass_cn 模式); 非 bypass_cn 时清除。幂等, 可反复调用。
func (s *Supervisor) ensureCNBypass() {
	if runtime.GOOS != "linux" {
		return
	}
	s.mu.RLock()
	enabled := s.cnBypass
	s.mu.RUnlock()
	if !enabled {
		s.cleanCNBypass()
		return
	}

	cnPath := filepath.Join(filepath.Dir(s.configPath), "rules", "cn-ip.txt")
	data, err := os.ReadFile(cnPath)
	if err != nil || len(data) == 0 {
		s.warnCNBypassOnce("cn-ip.txt 不存在, 内核级 CN 绕过暂未生效 (规则集下载后自动补上)")
		return
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:8])

	// 集合已按当前 cn-ip.txt 加载且标记规则在位时直接跳过 (维护循环会反复调用)
	s.mu.RLock()
	loaded := s.cnBypassHash == hash
	s.mu.RUnlock()
	if loaded && s.cnBypassRulesPresent() {
		return
	}

	v4, v6 := parseCNList(string(data))
	if len(v4) == 0 {
		s.warnCNBypassOnce("cn-ip.txt 解析不到 IPv4 段, 内核级 CN 绕过未生效")
		return
	}

	// 1. 写 fw4 include: 集合定义 (/etc/nftables.d, table 内 chain 前) +
	//    标记规则 (chain-pre), 防火墙 reload 后自动恢复
	setsText := cnSetsNftText(v4, v6)
	if err := writeFileIfChanged(cnSetsInclude, setsText); err != nil {
		s.warnCNBypassOnce(fmt.Sprintf("写入 CN 集合 include 失败: %v", err))
		return
	}
	if err := writeFileIfChanged(cnRuleInclude, strings.Join(cnBypassRuleTexts(), "\n")+"\n"); err != nil {
		s.warnCNBypassOnce(fmt.Sprintf("写入 CN 绕过规则 include 失败: %v", err))
		return
	}

	// 2. 运行时立即加载: 先删旧集合 (规则引用中删不掉, 先删规则再删集合),
	//    再 nft -f 加载新集合, 最后补标记规则
	s.deleteCNBypassRules()
	_ = exec.Command("nft", "delete", "set", "inet", "fw4", cnSet4).Run()
	_ = exec.Command("nft", "delete", "set", "inet", "fw4", cnSet6).Run()
	tmp, err := os.CreateTemp("", "aerowrt-cn-*.nft")
	if err != nil {
		s.warnCNBypassOnce(fmt.Sprintf("创建临时 nft 文件失败: %v", err))
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	// 运行时加载需要 table 上下文: 集合定义包在 table inet fw4 { } 里
	// (include 文件里是裸定义, fw4 include 时已在 table 内)
	runtimeText := "table inet fw4 {\n" + setsText + "}\n"
	if _, err := tmp.WriteString(runtimeText); err != nil {
		tmp.Close()
		s.warnCNBypassOnce(fmt.Sprintf("写入临时 nft 文件失败: %v", err))
		return
	}
	tmp.Close()
	if out, err := exec.Command("nft", "-f", tmpName).CombinedOutput(); err != nil {
		s.warnCNBypassOnce(fmt.Sprintf("加载 CN 集合失败: %v %s", err, strings.TrimSpace(string(out))))
		return
	}
	for _, rule := range cnBypassRuleTexts() {
		args := append([]string{"insert", "rule", "inet", "fw4", dnatBypassChain}, strings.Fields(rule)...)
		// comment 的引号在 Fields 拆分后会留在参数里, nft 接受带引号的字符串参数时
		// 会把引号当内容; 去掉引号让 comment 值为纯文本
		for i, a := range args {
			args[i] = strings.Trim(a, "\"")
		}
		// iifname != "tun0" 拆分后 != 与 tun0 分开, nft 语法接受
		if out, err := exec.Command("nft", args...).CombinedOutput(); err != nil {
			s.warnCNBypassOnce(fmt.Sprintf("添加 CN 绕过标记规则失败: %v %s", err, strings.TrimSpace(string(out))))
			return
		}
	}

	s.mu.Lock()
	s.cnBypassHash = hash
	s.cnBypassWarned = false
	s.mu.Unlock()
	s.AddLog("SUCCESS", fmt.Sprintf("内核级 CN 绕过已启用 (中国 IP %d 段 v4 + %d 段 v6 不进 TUN, 走 main 表直出)", len(v4), len(v6)))

	// 3. NSS/ECM 硬件加速: CN 直连流走 main 表后开 flow offloading 才有意义
	s.ensureHardwareOffload()
}

// cnBypassRulesPresent 检查运行时标记规则是否在位。
func (s *Supervisor) cnBypassRulesPresent() bool {
	out, err := exec.Command("nft", "list", "chain", "inet", "fw4", dnatBypassChain).CombinedOutput()
	return err == nil && strings.Contains(string(out), cnBypassComment)
}

// deleteCNBypassRules 删除运行时全部 CN 绕过标记规则 (按 handle 逐条删)。
func (s *Supervisor) deleteCNBypassRules() {
	for {
		out, err := exec.Command("nft", "list", "chain", "inet", "fw4", dnatBypassChain, "--handle").CombinedOutput()
		if err != nil {
			return
		}
		handle := ""
		for _, line := range strings.Split(string(out), "\n") {
			if !strings.Contains(line, cnBypassComment) {
				continue
			}
			if i := strings.Index(line, "handle"); i >= 0 {
				if fields := strings.Fields(line[i+len("handle"):]); len(fields) > 0 {
					handle = fields[0]
				}
			}
			break
		}
		if handle == "" {
			return
		}
		if err := exec.Command("nft", "delete", "rule", "inet", "fw4", dnatBypassChain, "handle", handle).Run(); err != nil {
			return
		}
	}
}

// cleanCNBypass 清除内核级 CN 绕过 (运行时规则/集合 + fw4 include 文件)。
// 路由模式不是 bypass_cn 时调用; 核心停止时不清除 (标记走 main 表
// 在无 TUN 时与正常路由一致, 无害, 且免去每次重启重载 5400 段集合)。
func (s *Supervisor) cleanCNBypass() {
	s.mu.RLock()
	wasLoaded := s.cnBypassHash != ""
	s.mu.RUnlock()
	_, setsErr := os.Stat(cnSetsInclude)
	_, ruleErr := os.Stat(cnRuleInclude)
	if !wasLoaded && setsErr != nil && ruleErr != nil {
		return
	}
	s.deleteCNBypassRules()
	_ = exec.Command("nft", "delete", "set", "inet", "fw4", cnSet4).Run()
	_ = exec.Command("nft", "delete", "set", "inet", "fw4", cnSet6).Run()
	_ = os.Remove(cnSetsInclude)
	_ = os.Remove(cnRuleInclude)
	s.mu.Lock()
	s.cnBypassHash = ""
	s.mu.Unlock()
	s.AddLog("INFO", "内核级 CN 绕过已关闭 (国内流量恢复经 TUN 分流)")
}

// ensureHardwareOffload 在 NSS/ECM 设备上确保 fw4 flow offload 关闭 (只做一次)。
// ECM 是 NSS 机型唯一的转发加速通道: nss-dp 不支持 nft 硬件 flowtable, fw4 会退回软件
// flowtable, 在入口截走已建立连接, 与 ECM 抢连接 (加速不上 / CPU 升高 / conntrack 不同步),
// 也会让已建立连接绕过 mangle prerouting 的 TProxy/CN 标记。旧版这里反而强行打开 (2026-12-13 改)。
// MT7621 等 HNAT 机型的 flow_offloading_hw 由固件 991_custom_settings 负责, 这里不碰。
func (s *Supervisor) ensureHardwareOffload() {
	s.mu.Lock()
	if s.hwOffloadChecked {
		s.mu.Unlock()
		return
	}
	s.hwOffloadChecked = true
	s.mu.Unlock()

	if _, err := os.Stat("/sys/kernel/debug/ecm"); err != nil {
		return // 非 NSS/ECM 设备
	}
	get := func(key string) string {
		out, err := exec.Command("uci", "-q", "get", "firewall.@defaults[0]."+key).CombinedOutput()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	if get("flow_offloading") != "1" && get("flow_offloading_hw") != "1" {
		s.AddLog("INFO", "NSS/ECM 转发加速由 ECM 负责, fw4 flow offload 已关闭")
		return
	}
	_ = exec.Command("uci", "set", "firewall.@defaults[0].flow_offloading=0").Run()
	_ = exec.Command("uci", "set", "firewall.@defaults[0].flow_offloading_hw=0").Run()
	if err := exec.Command("uci", "commit", "firewall").Run(); err != nil {
		s.AddLog("WARN", fmt.Sprintf("关闭 fw4 flow offload 失败 (uci commit): %v", err))
		return
	}
	if out, err := exec.Command("/etc/init.d/firewall", "reload").CombinedOutput(); err != nil {
		s.AddLog("WARN", fmt.Sprintf("防火墙 reload 失败, flow offload 关闭可能未生效: %v %s", err, strings.TrimSpace(string(out))))
		return
	}
	s.AddLog("SUCCESS", "已关闭 fw4 flow offload, 转发加速交给 NSS/ECM (防火墙已 reload)")
	// reload 后运行时规则由 include 恢复; 若 include 未生效, 清哈希让下次维护重载
	if !s.cnBypassRulesPresent() {
		s.mu.Lock()
		s.cnBypassHash = ""
		s.mu.Unlock()
		s.ensureCNBypass()
	}
}

func writeFileIfChanged(path, content string) error {
	if data, err := os.ReadFile(path); err == nil && string(data) == content {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0644)
}

func (s *Supervisor) warnCNBypassOnce(msg string) {
	s.mu.Lock()
	if s.cnBypassWarned {
		s.mu.Unlock()
		return
	}
	s.cnBypassWarned = true
	s.mu.Unlock()
	s.AddLog("WARN", "CN bypass: "+msg)
}
