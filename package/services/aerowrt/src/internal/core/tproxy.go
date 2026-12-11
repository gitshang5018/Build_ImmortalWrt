package core

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// TProxy 入站模式 (可选, 默认 TUN)。
//
// TUN 模式下每个包进 tun0 设备再被 sing-box 从用户态读出, UDP 还要过 gVisor
// 用户态协议栈 (mixed stack), 拷贝与上下文切换多。TProxy 由 nft 在 prerouting
// 把转发包直接转交 sing-box 的 tproxy 监听 socket, TCP/UDP 都走内核协议栈,
// 原始目的地址天然保留, CPU 占用更低 (UDP 改善最明显)。代理加密开销不变,
// NSS/ECM 依然加速不了代理流 (本地交付, 不走转发路径); 与内核级 CN 绕过互补:
// CN 直连走 NSS, 代理流靠 TProxy 减负。
//
// 链路: 自有链 aerowrt_tproxy (table inet fw4, hook prerouting, priority
// mangle+10, 排在 fw4 mangle_prerouting 的 CN/DNAT 标记之后):
//   - meta mark 0x100 return: CN 绕过与入站回包已打标记走 main 表, 不劫持
//   - ct direction reply return: 入站连接回包不劫持 (双保险)
//   - fib daddr type local return: 发往路由器本机的包不劫持 (LuCI/SSH/dnsmasq)
//   - 私有/保留目的地址 return: 局域网互访不劫持
//   - 其余 TCP/UDP (含 53, 供 hijack-dns 接管外部 DNS) tproxy 到 sing-box
//     监听端口并打标记 0x200; ip rule fwmark 0x200 -> table 100 (local default
//     dev lo) 完成本地交付。
//
// 持久化: 链定义写 /etc/nftables.d/22-aerowrt-tproxy.nft (fw4 在 table 内
// include), 防火墙 reload 后自动恢复。核心停止/切回 TUN 时必须清除链与
// include, 否则流量被转交到已死的监听端口导致断网 (cleanTProxy)。

const (
	tproxyPort    = 12345
	tproxyMark    = "0x200"
	tproxyTable   = "100"
	tproxyPref    = "20"
	tproxyChain   = "aerowrt_tproxy"
	tproxyInclude = "/etc/nftables.d/22-aerowrt-tproxy.nft"
)

// TProxyPort sing-box tproxy inbound 监听端口 (generator 与 nft 规则共用)。
const TProxyPort = tproxyPort

// tproxyChainText 返回链定义 nft 文本 (fw4 include 与运行时加载共用, 裸 chain)。
func tproxyChainText() string {
	return fmt.Sprintf(`chain %s {
	type filter hook prerouting priority mangle + 10; policy accept;
	meta mark %s return
	ct direction reply return
	fib daddr type local return
	ip daddr 255.255.255.255 return
	udp dport { 67, 68 } return
	ip daddr { 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 127.0.0.0/8, 100.64.0.0/10, 169.254.0.0/16, 224.0.0.0/4 } return
	ip6 daddr { ::1/128, fc00::/7, fe80::/10, ff00::/8 } return
	meta nfproto ipv4 meta l4proto { tcp, udp } tproxy ip to :%d meta mark set %s accept
	meta nfproto ipv6 meta l4proto { tcp, udp } tproxy ip6 to :%d meta mark set %s accept
}
`, tproxyChain, dnatBypassMark, tproxyPort, tproxyMark, tproxyPort, tproxyMark)
}

// EnsureTProxy 对外幂等入口, 供后台维护循环定期补回 (防火墙 reload 后)。
func (s *Supervisor) EnsureTProxy() {
	s.ensureTProxy()
}

// ensureTProxy 按入站模式建立或清除 TProxy 劫持。幂等, 可反复调用。
func (s *Supervisor) ensureTProxy() {
	if runtime.GOOS != "linux" {
		return
	}
	s.mu.RLock()
	mode := s.inboundMode
	s.mu.RUnlock()
	if mode != "tproxy" {
		s.cleanTProxy()
		return
	}

	// 1. ip rule + local 路由表 (v4+v6): 带 0x200 标记的包本地交付给 sing-box
	for _, v6 := range []bool{false, true} {
		prefix := []string{}
		if v6 {
			prefix = []string{"-6"}
		}
		ruleShow := append(append([]string{}, prefix...), "rule", "show")
		out, err := exec.Command("ip", ruleShow...).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "fwmark "+tproxyMark) {
			ruleAdd := append(append([]string{}, prefix...), "rule", "add", "fwmark", tproxyMark, "table", tproxyTable, "pref", tproxyPref)
			_ = exec.Command("ip", ruleAdd...).Run()
		}
		routeAdd := append(append([]string{}, prefix...), "route", "add", "local", "default", "dev", "lo", "table", tproxyTable)
		_ = exec.Command("ip", routeAdd...).Run() // 已存在时报错, 忽略
	}

	// 2. fw4 include: 防火墙 reload 后自动恢复链定义
	if err := writeFileIfChanged(tproxyInclude, tproxyChainText()); err != nil {
		s.warnTProxyOnce(fmt.Sprintf("写入 TProxy include 失败: %v", err))
		return
	}

	// 3. 运行时链: 已存在则跳过 (维护循环反复调用不重复加载)
	if err := exec.Command("nft", "list", "chain", "inet", "fw4", tproxyChain).Run(); err == nil {
		return
	}
	tmp, err := os.CreateTemp("", "aerowrt-tproxy-*.nft")
	if err != nil {
		s.warnTProxyOnce(fmt.Sprintf("创建临时 nft 文件失败: %v", err))
		return
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString("table inet fw4 {\n" + tproxyChainText() + "}\n"); err != nil {
		tmp.Close()
		s.warnTProxyOnce(fmt.Sprintf("写入临时 nft 文件失败: %v", err))
		return
	}
	tmp.Close()
	if out, err := exec.Command("nft", "-f", tmpName).CombinedOutput(); err != nil {
		s.warnTProxyOnce(fmt.Sprintf("加载 TProxy 链失败: %v %s", err, strings.TrimSpace(string(out))))
		return
	}
	s.mu.Lock()
	s.tproxyWarned = false
	s.mu.Unlock()
	s.AddLog("SUCCESS", fmt.Sprintf("TProxy 入站已启用 (nft 劫持转发流量到 sing-box :%d, CN 直连仍走内核绕过)", tproxyPort))
}

// cleanTProxy 清除 TProxy 劫持 (运行时链 + include + ip rule/路由)。
// 核心停止、切回 TUN 模式时调用; 调用时可能持有 s.mu, 内部不使用 AddLog/加锁。
func (s *Supervisor) cleanTProxy() {
	if runtime.GOOS != "linux" {
		return
	}
	_ = exec.Command("nft", "delete", "chain", "inet", "fw4", tproxyChain).Run()
	_ = os.Remove(tproxyInclude)
	for _, v6 := range []bool{false, true} {
		prefix := []string{}
		if v6 {
			prefix = []string{"-6"}
		}
		ruleDel := append(append([]string{}, prefix...), "rule", "del", "fwmark", tproxyMark, "table", tproxyTable, "pref", tproxyPref)
		_ = exec.Command("ip", ruleDel...).Run()
		routeDel := append(append([]string{}, prefix...), "route", "del", "local", "default", "dev", "lo", "table", tproxyTable)
		_ = exec.Command("ip", routeDel...).Run()
	}
}

func (s *Supervisor) warnTProxyOnce(msg string) {
	s.mu.Lock()
	if s.tproxyWarned {
		s.mu.Unlock()
		return
	}
	s.tproxyWarned = true
	s.mu.Unlock()
	s.AddLog("WARN", "TProxy: "+msg)
}
