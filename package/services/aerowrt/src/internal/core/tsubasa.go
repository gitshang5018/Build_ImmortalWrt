package core

import (
	"aerowrt/internal/model"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash/fnv"
	"log"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// tsubasa 节点默认由 fork 内核原生 outbound 承载 (type=tsubasa,
// with_tsubasa 标签); 回退模式 (settings.SidecarFallback) 才走
// yamabiko sidecar (AFK-in-RL 官方客户端): yamabiko 的 socks-listen 模式
// 提供 SOCKS5+HTTP-CONNECT 入站 (TCP 走 streams、UDP 经隧道), sing-box
// 以 socks 出站转发, 与 xray sidecar 同构。socks 模式不支持 nodes 链接
// 列表, 每节点一个 yamabiko 进程 + legacy 配置 (server/transport/obfs/
// look/tun-addr), 密码经 TSUBASA_PASSWORD 环境变量传入, 不写配置文件。
// yamabiko 二进制不随插件分发 (PolyForm 非商用许可证, 不塞进公开 IPK):
// 约定路径放好官方 release 的 linux-arm64 二进制即可, 缺失时节点阻断
// 并明确提示。via/also/ports 在 socks 模式无对应表达, 这类节点阻断
// 并打日志, 不静默丢参数。

const tsubasaSidecarBasePort = 22301

// findYamabikoBinary 可在测试中替换。
var findYamabikoBinary = func() string {
	for _, p := range []string{"/usr/bin/yamabiko", "/usr/local/bin/yamabiko", "/etc/aerowrt/yamabiko"} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// tsubasaBlockReason 返回节点不能走 yamabiko socks sidecar 的原因, 空串表示可走。
// 原因只写字段名/类别, 不带节点参数值。
func tsubasaBlockReason(n model.Node) string {
	if n.ChainNode != "" {
		return "链式节点不支持 tsubasa sidecar (detour 到本地 socks 会绕错路)"
	}
	if strings.TrimSpace(n.Server) == "" {
		return "server 为空"
	}
	if n.Port <= 0 || n.Port > 65535 {
		return "port 不合法"
	}
	if n.Password == "" {
		return "password 为空"
	}
	switch n.TsubasaTransport {
	case "", "udp", "faketcp", "faketcp-auto":
	default:
		return "transport 不支持: " + n.TsubasaTransport
	}
	switch n.TsubasaObfs {
	case "", "none", "tls":
	default:
		return "obfs 不支持: " + n.TsubasaObfs
	}
	switch n.TsubasaLook {
	case "", "quic", "tls":
	default:
		return "look 不支持: " + n.TsubasaLook
	}
	if n.TsubasaLook != "" && n.TsubasaObfs != "" && n.TsubasaObfs != "none" {
		return "look 与 obfs 互斥"
	}
	if n.TsubasaLook == "quic" && n.TsubasaTransport == "faketcp" {
		return "look=quic 只配 udp/faketcp-auto"
	}
	if n.TsubasaLook == "tls" && n.TsubasaTransport != "faketcp" {
		return "look=tls 只配 faketcp"
	}
	if n.TsubasaVia != "" {
		return "带 via 中继链, yamabiko socks 模式不支持"
	}
	if n.TsubasaAlso != "" {
		return "带 also 多地址, yamabiko socks 模式不支持"
	}
	if n.TsubasaPorts != "" {
		return "带 ports 多端口, yamabiko socks 模式不支持"
	}
	if _, err := tsubasaTunAddr(n); err != nil {
		return "ip 不合法"
	}
	return ""
}

// tsubasaNativeBlockReason 返回节点不能走 fork 内核原生 outbound 的原因,
// 空串表示可走。原生支持 via/also/ports/hello (sidecar socks 模式不支持),
// 链式 detour 不支持 (wire 直拨, 防回环靠 dialer 标记)。
func tsubasaNativeBlockReason(n model.Node) string {
	if n.ChainNode != "" {
		return "链式节点不支持 tsubasa 原生 outbound (detour 不支持)"
	}
	if strings.TrimSpace(n.Server) == "" {
		return "server 为空"
	}
	if n.Port <= 0 || n.Port > 65535 {
		return "port 不合法"
	}
	if n.Password == "" {
		return "password 为空"
	}
	switch n.TsubasaTransport {
	case "", "udp", "faketcp", "faketcp-auto":
	default:
		return "transport 不支持: " + n.TsubasaTransport
	}
	switch n.TsubasaObfs {
	case "", "none", "tls":
	default:
		return "obfs 不支持: " + n.TsubasaObfs
	}
	switch n.TsubasaLook {
	case "", "quic", "tls":
	default:
		return "look 不支持: " + n.TsubasaLook
	}
	if n.TsubasaLook != "" && n.TsubasaObfs != "" && n.TsubasaObfs != "none" {
		return "look 与 obfs 互斥"
	}
	if n.TsubasaLook == "quic" && n.TsubasaTransport == "faketcp" {
		return "look=quic 只配 udp/faketcp-auto"
	}
	if n.TsubasaLook == "tls" && n.TsubasaTransport != "faketcp" && n.TsubasaTransport != "faketcp-auto" {
		return "look=tls 只配 faketcp/faketcp-auto"
	}
	if (n.TsubasaAlso != "" || n.TsubasaPorts != "") && n.TsubasaVia != "" {
		return "also/ports 与 via 互斥"
	}
	if n.TsubasaPorts != "" {
		for _, p := range splitList(n.TsubasaPorts) {
			v, err := strconv.Atoi(p)
			if err != nil || v <= 0 || v > 65535 {
				return "ports 不合法"
			}
		}
	}
	return ""
}

// tsubasaNativeOutbound 生成 fork 内核原生 tsubasa outbound。
// 字段与 tsubasa:// 分享链接对齐; ip 原样透传 (网段由内核处理)。
func tsubasaNativeOutbound(n model.Node) map[string]interface{} {
	ob := map[string]interface{}{
		"tag":         n.Tag,
		"type":        "tsubasa",
		"server":      n.Server,
		"server_port": n.Port,
		"password":    n.Password,
	}
	if n.TsubasaTransport != "" {
		ob["transport"] = n.TsubasaTransport
	}
	if n.TsubasaObfs != "" {
		ob["obfs"] = n.TsubasaObfs
	}
	if n.TsubasaLook != "" {
		ob["look"] = n.TsubasaLook
		if n.SNI != "" {
			ob["sni"] = n.SNI
		}
	}
	if n.TsubasaHello != "" {
		ob["hello"] = n.TsubasaHello
	}
	if n.TsubasaIP != "" {
		ob["ip"] = n.TsubasaIP
	}
	if also := splitList(n.TsubasaAlso); len(also) > 0 {
		ob["also"] = also
	}
	if ports := splitList(n.TsubasaPorts); len(ports) > 0 {
		list := make([]int, 0, len(ports))
		for _, p := range ports {
			v, _ := strconv.Atoi(p)
			list = append(list, v)
		}
		ob["ports"] = list
	}
	if n.TsubasaVia != "" {
		ob["via"] = n.TsubasaVia
	}
	return ob
}

// TsubasaSidecarPorts 返回 nodeID -> 本地 socks 端口; 原生模式 (默认)、
// 无可走节点或 yamabiko 二进制缺失时返回 nil (缺失时记日志, 生成器 block 节点)。
func TsubasaSidecarPorts(settings model.SystemSettings, nodes []model.Node) map[string]int {
	if !settings.SidecarFallback {
		return nil
	}
	var ids []string
	for _, n := range validNodes(nodes, false) {
		if n.Protocol == model.ProtocolTsubasa && tsubasaBlockReason(n) == "" {
			ids = append(ids, n.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if findYamabikoBinary() == "" {
		log.Printf("[WARN] 存在 tsubasa 节点但系统未安装 yamabiko 客户端 (/usr/bin/yamabiko), tsubasa 节点不可用; 请从官方 release 下载 linux-arm64 包并放置二进制")
		return nil
	}
	sort.Strings(ids)
	ports := make(map[string]int, len(ids))
	for i, id := range ids {
		ports[id] = tsubasaSidecarBasePort + i
	}
	return ports
}

// tsubasaTunAddr 决定客户端在隧道内的地址:
// 链接 ip= 是主机地址就用它; 是网段 (多客户端共用) 就按节点 ID 哈希
// 在网段内确定性挑一个 (官方 init 从 64 起随机挑以避开手工低号段,
// 这里避开 .0/.1 与低号段, 且同一节点每次启动地址不变, 不与手机等
// 其它客户端撞址的概率也低); 无 ip= 按 10.9.0.0/24 同法挑。
func tsubasaTunAddr(n model.Node) (string, error) {
	raw := ""
	for _, part := range strings.Split(n.TsubasaIP, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			// 允许裸 IP (无前缀), 按 /24 处理
			if addr, aerr := netip.ParseAddr(part); aerr == nil && addr.Is4() {
				return addr.String() + "/24", nil
			}
			return "", fmt.Errorf("bad ip segment")
		}
		if p.Addr().Is4() {
			raw = part
			break
		}
	}
	if raw == "" {
		if strings.TrimSpace(n.TsubasaIP) != "" {
			// 只有 IPv6 段: socks 模式 tun-addr 需 IPv4, 退回默认网段
			raw = "10.9.0.0/24"
		} else {
			raw = "10.9.0.0/24"
		}
	}
	p, err := netip.ParsePrefix(raw)
	if err != nil {
		return "", err
	}
	addr := p.Addr()
	bits := p.Bits()
	if addr != p.Masked().Addr() || bits >= 31 {
		// 主机地址 (或 /31 /32), 原样用
		return addr.String() + "/" + strconv.Itoa(bits), nil
	}
	// 网段: 确定性挑主机地址
	size := uint64(1) << uint(32-bits)
	h := fnv.New64a()
	_, _ = h.Write([]byte(n.ID + "|" + n.Server + "|" + strconv.Itoa(n.Port)))
	var offset uint64
	if size > 128 {
		offset = 64 + h.Sum64()%(size-66) // 避开网络地址、服务端 .1 与手工低号段
	} else if size > 2 {
		offset = 1 + h.Sum64()%(size-2)
	} else {
		offset = 1
	}
	base := addr.As4()
	v := uint32(base[0])<<24 | uint32(base[1])<<16 | uint32(base[2])<<8 | uint32(base[3])
	v += uint32(offset)
	picked := netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
	return picked.String() + "/" + strconv.Itoa(bits), nil
}

// yamabikoConfig 生成单节点的 legacy socks 模式配置 (不含密码)。
func yamabikoConfig(n model.Node, socksPort int, ctlSock string) (string, error) {
	tunAddr, err := tsubasaTunAddr(n)
	if err != nil {
		return "", err
	}
	transport := n.TsubasaTransport
	if transport == "" {
		transport = "udp"
	}
	server := net.JoinHostPort(n.Server, strconv.Itoa(n.Port))
	var b strings.Builder
	b.WriteString("mode = \"proxy\"\n")
	fmt.Fprintf(&b, "socks-listen = %s\n", strconv.Quote(fmt.Sprintf("127.0.0.1:%d", socksPort)))
	fmt.Fprintf(&b, "server = %s\n", strconv.Quote(server))
	fmt.Fprintf(&b, "transport = %s\n", strconv.Quote(transport))
	fmt.Fprintf(&b, "tun-addr = %s\n", strconv.Quote(tunAddr))
	fmt.Fprintf(&b, "control = %s\n", strconv.Quote("unix:"+ctlSock))
	if n.TsubasaLook != "" {
		fmt.Fprintf(&b, "look = %s\n", strconv.Quote(n.TsubasaLook))
		if n.SNI != "" {
			fmt.Fprintf(&b, "look-name = %s\n", strconv.Quote(n.SNI))
		}
	}
	b.WriteString("[fec]\nenabled = true\n")
	obfs := n.TsubasaLook == "" && n.TsubasaObfs != "" && n.TsubasaObfs != "none"
	fmt.Fprintf(&b, "[obfs]\nenabled = %v\n", obfs)
	return b.String(), nil
}

// tsubasaSidecarFingerprint 全部 tsubasa 节点配置的指纹 (密码只进哈希),
// 用于判断是否需要重启 sidecar 进程。
func tsubasaSidecarFingerprint(settings model.SystemSettings, nodes []model.Node) string {
	ports := TsubasaSidecarPorts(settings, nodes)
	if len(ports) == 0 {
		return ""
	}
	byID := map[string]model.Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	ids := make([]string, 0, len(ports))
	for id := range ports {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var b strings.Builder
	for _, id := range ids {
		n := byID[id]
		cfg, _ := yamabikoConfig(n, ports[id], "")
		sum := sha256.Sum256([]byte(n.Password))
		b.WriteString(cfg)
		b.WriteString(hex.EncodeToString(sum[:]))
		b.WriteString("\n")
	}
	return b.String()
}

// tsubasaDirectCIDRs 返回全部 tsubasa 节点服务器 IP, 供路由首条直连:
// 回退模式 yamabiko 本机进程流量不能进 TUN 套娃/自环; 原生模式 wire
// 流量靠 dialer 标记防回环, 直连清单作兜底 (also 地址由内核拨号标记覆盖)。
func tsubasaDirectCIDRs(nodes []model.Node) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range nodes {
		if n.Protocol != model.ProtocolTsubasa {
			continue
		}
		for _, ip := range resolveHy2Server(n.Server) {
			cidr := ip.String() + "/32"
			if ip.To4() == nil {
				cidr = ip.String() + "/128"
			}
			if !seen[cidr] {
				seen[cidr] = true
				out = append(out, cidr)
			}
		}
	}
	sort.Strings(out)
	return out
}

// tsubasaSidecar 单个 yamabiko 进程承载一个 tsubasa 节点
// (socks 模式单出口, 官方不支持 nodes 列表)。
type tsubasaSidecar struct {
	nodeID    string
	tag       string
	port      int
	cmd       *exec.Cmd
	cfgPath   string
	password  string
	stopped   bool
	fails     int
	startedAt time.Time
}

func tsubasaConfigName(id string) string {
	var b strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	name := b.String()
	if name == "" {
		name = "node"
	}
	return name
}

// startTsubasaSidecarsLocked 启动全部 tsubasa 节点的 yamabiko 进程
// (调用方持有 s.mu)。配置未变时保留现有进程; 无可用节点时不起进程,
// 被阻断/缺二进制的节点逐个打 WARN, 不静默失败。
func (s *Supervisor) startTsubasaSidecarsLocked() {
	fp := tsubasaSidecarFingerprint(s.lastSettings, s.lastNodes)
	if fp != "" && fp == s.tsubasaRunningFP && len(s.tsubasaSidecars) > 0 {
		return
	}
	s.stopTsubasaSidecarsLocked()

	hasTsubasa := false
	for _, n := range s.lastNodes {
		if n.Protocol != model.ProtocolTsubasa {
			continue
		}
		hasTsubasa = true
		reason := tsubasaNativeBlockReason(n)
		if s.lastSettings.SidecarFallback {
			reason = tsubasaBlockReason(n)
		}
		if reason != "" {
			s.addLogLocked("WARN", fmt.Sprintf("tsubasa 节点 %s 已阻断: %s", n.Tag, reason))
		}
	}
	dir := filepath.Join(filepath.Dir(s.configPath), "tsubasa")
	ports := TsubasaSidecarPorts(s.lastSettings, s.lastNodes)
	if len(ports) == 0 {
		if s.lastSettings.SidecarFallback && hasTsubasa && findYamabikoBinary() == "" {
			s.addLogLocked("WARN", "tsubasa 节点需要 yamabiko 客户端, 但系统未安装 (/usr/bin/yamabiko): 从 https://github.com/AFK-in-RL/yamabiko/releases 下载 linux-arm64 包, 把 yamabiko 放到 /usr/bin/yamabiko 并 chmod +x, tsubasa 节点暂不可用")
		}
		if entries, err := os.ReadDir(dir); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					_ = os.Remove(filepath.Join(dir, e.Name()))
				}
			}
		}
		return
	}
	bin := findYamabikoBinary()
	if err := os.MkdirAll(dir, 0700); err != nil {
		s.addLogLocked("WARN", fmt.Sprintf("tsubasa sidecar: mkdir %s failed: %v", dir, err))
		return
	}
	byID := map[string]model.Node{}
	for _, n := range s.lastNodes {
		byID[n.ID] = n
	}
	s.tsubasaSidecars = map[string]*tsubasaSidecar{}
	var portList []int
	for id, port := range ports {
		n := byID[id]
		name := tsubasaConfigName(id)
		cfgPath := filepath.Join(dir, name+".toml")
		ctlSock := filepath.Join(dir, name+".sock")
		cfg, err := yamabikoConfig(n, port, ctlSock)
		if err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("tsubasa 节点 %s 配置生成失败 (%v), 已 block 该节点", n.Tag, err))
			continue
		}
		if err := os.WriteFile(cfgPath, []byte(cfg), 0600); err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("tsubasa sidecar: write config failed: %v", err))
			continue
		}
		_ = os.Remove(ctlSock)
		sc := &tsubasaSidecar{nodeID: id, tag: n.Tag, port: port, cfgPath: cfgPath, password: n.Password}
		if err := s.launchTsubasaSidecarLocked(sc, bin); err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("tsubasa 节点 %s yamabiko 启动失败: %v", n.Tag, err))
			continue
		}
		s.tsubasaSidecars[id] = sc
		portList = append(portList, port)
		s.addLogLocked("INFO", fmt.Sprintf("node %s via yamabiko tsubasa client (socks 127.0.0.1:%d)", n.Tag, port))
	}
	if len(s.tsubasaSidecars) == 0 {
		s.tsubasaSidecars = nil
		return
	}
	s.tsubasaRunningFP = fp
	sort.Ints(portList)
	deadline := time.Now().Add(3 * time.Second)
	for _, port := range portList {
		for time.Now().Before(deadline) {
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func (s *Supervisor) launchTsubasaSidecarLocked(sc *tsubasaSidecar, bin string) error {
	cmd := exec.Command(bin, "-config", sc.cfgPath)
	setChildAttrs(cmd)
	// 密码只走环境变量, 不进配置文件与进程参数
	cmd.Env = setEnv(os.Environ(), "TSUBASA_PASSWORD="+sc.password)
	stdoutPipe, _ := cmd.StdoutPipe()
	stderrPipe, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		return err
	}
	sc.cmd = cmd
	sc.startedAt = time.Now()
	if stdoutPipe != nil {
		go s.streamLogs(stdoutPipe, "TSUBASA")
	}
	if stderrPipe != nil {
		go s.streamLogs(stderrPipe, "TSUBASA")
	}
	go s.watchTsubasaSidecar(sc, cmd, bin)
	return nil
}

// watchTsubasaSidecar 在 yamabiko 进程意外退出时按指数退避重启。
func (s *Supervisor) watchTsubasaSidecar(sc *tsubasaSidecar, cmd *exec.Cmd, bin string) {
	err := cmd.Wait()
	for {
		s.mu.Lock()
		if sc.stopped || sc.cmd != cmd {
			s.mu.Unlock()
			return
		}
		if time.Since(sc.startedAt) > 2*time.Minute {
			sc.fails = 0
		}
		sc.fails++
		delay := time.Second << uint(min(sc.fails-1, 5))
		if delay > 30*time.Second {
			delay = 30 * time.Second
		}
		s.addLogLocked("WARN", fmt.Sprintf("tsubasa 节点 %s yamabiko 进程退出 (%v), %s 后重启 (第 %d 次)", sc.tag, err, delay, sc.fails))
		s.mu.Unlock()
		time.Sleep(delay)

		s.mu.Lock()
		if sc.stopped || sc.cmd != cmd {
			s.mu.Unlock()
			return
		}
		if lErr := s.launchTsubasaSidecarLocked(sc, bin); lErr == nil {
			s.addLogLocked("INFO", fmt.Sprintf("tsubasa 节点 %s yamabiko 进程已重启", sc.tag))
			s.mu.Unlock()
			return
		} else {
			err = lErr
		}
		s.mu.Unlock()
	}
}

func (s *Supervisor) stopTsubasaSidecarsLocked() {
	for _, sc := range s.tsubasaSidecars {
		sc.stopped = true
		if sc.cmd != nil && sc.cmd.Process != nil {
			_ = sc.cmd.Process.Signal(syscall.SIGTERM)
		}
	}
	s.tsubasaSidecars = nil
	s.tsubasaRunningFP = ""
}
