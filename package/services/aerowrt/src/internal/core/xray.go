package core

import (
	"aerowrt/internal/model"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// VLESS/VMess/Trojan/HY2 节点走 xray 核心 (sidecar):
// sing-box 不支持 xhttp 传输, xhttp 节点必须由 xray 承载; HY2 节点强制走
// xray (26.x 原生 hysteria outbound, 2026-12-16 路由器实测 9-12 Mbps,
// 取代原 hysteria 官方核心 sidecar, 只留 sing-box + xray 两核);
// 其他 VLESS 等节点在设置开关开启时也可走 xray (Reality/Vision 原生主场)。
// sing-box 以 socks 出站转发到 xray 本地端口 (含 UDP)。
// 节点参数 (mode/path/host/ALPN/flow 等) 原样透传: 实机验证 ALPN h2,http/1.1 +
// mode auto 是某 CDN xhttp 节点唯一能通的组合, 改动任一参数即断。

const xraySidecarBasePort = 22101

// findXrayBinary 可在测试中替换。
var findXrayBinary = func() string {
	for _, p := range []string{"/usr/bin/xray", "/usr/local/bin/xray", "/bin/xray"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

func xrayEligible(settings model.SystemSettings, n model.Node) bool {
	if n.ChainNode != "" {
		return false // 链式节点走 sing-box detour, 不进 sidecar
	}
	if n.Protocol == model.ProtocolHysteria2 {
		// HY2 强制走 xray; 带 obfs (salamander) 的节点 xray 配置格式
		// (finalmask) 未实机验证, 回退 sing-box 内置并在启动时打日志,
		// 不静默生成可能连不上的配置
		return n.Obfs == ""
	}
	switch n.Protocol {
	case model.ProtocolVLESS, model.ProtocolVMess, model.ProtocolTrojan:
	default:
		return false
	}
	return n.IsXHTTP() || settings.XrayCore
}

// XraySidecarPorts 返回 nodeID -> 本地 socks 端口; 不走 sidecar 时返回 nil。
// xhttp 与 HY2 节点强制走 xray (与开关无关); 无 xray 二进制时返回 nil 并记日志,
// 生成器会对 xhttp 节点生成 block 出站、HY2 回退 sing-box 内置, 不静默失败。
func XraySidecarPorts(settings model.SystemSettings, nodes []model.Node) map[string]int {
	var ids []string
	hasForced := false
	for _, n := range validNodes(nodes, false) {
		if xrayEligible(settings, n) {
			ids = append(ids, n.ID)
			if n.IsXHTTP() || n.Protocol == model.ProtocolHysteria2 {
				hasForced = true
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if findXrayBinary() == "" {
		if hasForced {
			log.Printf("[WARN] 存在 xhttp/HY2 节点但系统未安装 xray 核心 (/usr/bin/xray), xhttp 节点不可用、HY2 回退 sing-box 内置; 请安装 xray-core")
		}
		return nil
	}
	sort.Strings(ids)
	ports := make(map[string]int, len(ids))
	for i, id := range ids {
		ports[id] = xraySidecarBasePort + i
	}
	return ports
}

// xrayClientConfig 生成 xray 客户端 JSON 配置: socks 入站 + 单节点出站。
func xrayClientConfig(n model.Node, socksPort int) map[string]interface{} {
	// 预解析真实 IP 避免 Fake-IP 与 TUN 自环 (见 hy2resolve.go),
	// SNI/Host 头保持原域名, 其余参数原样透传。
	address := n.Server
	if ip := hy2DialIP(resolveHy2Server(n.Server)); ip != "" {
		address = ip
	}
	sni := n.SNI
	if sni == "" {
		sni = n.Server
	}
	host := n.Host
	if host == "" {
		host = sni
	}

	if n.Protocol == model.ProtocolHysteria2 {
		return xrayHysteriaConfig(n, address, sni, socksPort)
	}

	network := n.Network
	switch network {
	case "", "tcp", "raw":
		network = "tcp"
	case "splithttp":
		network = "xhttp"
	case "http", "h2":
		network = "xhttp" // xray 已移除 h2 传输, http 传输由 xhttp 承接
	}
	stream := map[string]interface{}{"network": network}

	security := n.Security
	if security == "reality" || n.PublicKey != "" {
		security = "reality"
	} else if security == "tls" || n.Protocol == model.ProtocolTrojan {
		security = "tls"
	} else {
		security = "none"
	}
	stream["security"] = security
	switch security {
	case "tls":
		tlsCfg := map[string]interface{}{"serverName": sni}
		if n.Insecure {
			tlsCfg["allowInsecure"] = true
		}
		if len(n.ALPN) > 0 {
			tlsCfg["alpn"] = n.ALPN // 原样透传, 不增删不排序
		}
		if n.Fingerprint != "" {
			tlsCfg["fingerprint"] = n.Fingerprint
		}
		stream["tlsSettings"] = tlsCfg
	case "reality":
		fp := n.Fingerprint
		if fp == "" {
			fp = "chrome"
		}
		realityCfg := map[string]interface{}{
			"serverName":  sni,
			"fingerprint": fp,
			"publicKey":   n.PublicKey,
			"shortId":     n.ShortID,
		}
		if n.SpiderX != "" {
			realityCfg["spiderX"] = n.SpiderX
		}
		if len(n.ALPN) > 0 {
			realityCfg["alpn"] = n.ALPN
		}
		stream["realitySettings"] = realityCfg
	}

	switch network {
	case "ws":
		path := n.Path
		if path == "" {
			path = "/"
		}
		wsCfg := map[string]interface{}{"path": path}
		if host != "" {
			wsCfg["headers"] = map[string]string{"Host": host}
		}
		stream["wsSettings"] = wsCfg
	case "grpc":
		grpcCfg := map[string]interface{}{"serviceName": n.Path}
		if host != "" {
			grpcCfg["authority"] = host
		}
		stream["grpcSettings"] = grpcCfg
	case "xhttp":
		xhttpCfg := map[string]interface{}{}
		if n.Path != "" {
			xhttpCfg["path"] = n.Path
		}
		if host != "" {
			xhttpCfg["host"] = host
		}
		if n.Mode != "" {
			xhttpCfg["mode"] = n.Mode // 原样透传 (auto/stream-one/...), 不填时 xray 默认 auto
		}
		stream["xhttpSettings"] = xhttpCfg
	case "httpupgrade":
		stream["httpupgradeSettings"] = map[string]interface{}{"path": n.Path, "host": host}
	}

	var outbound map[string]interface{}
	switch n.Protocol {
	case model.ProtocolVMess:
		cipher := n.Cipher
		if cipher == "" {
			cipher = "auto"
		}
		outbound = map[string]interface{}{
			"protocol": "vmess",
			"settings": map[string]interface{}{
				"vnext": []map[string]interface{}{{
					"address": address,
					"port":    n.Port,
					"users": []map[string]interface{}{{
						"id": n.UUID, "alterId": 0, "security": cipher,
					}},
				}},
			},
		}
	case model.ProtocolTrojan:
		outbound = map[string]interface{}{
			"protocol": "trojan",
			"settings": map[string]interface{}{
				"servers": []map[string]interface{}{{
					"address": address, "port": n.Port, "password": n.Password,
				}},
			},
		}
	default: // vless
		encryption := n.Encryption
		if encryption == "" {
			encryption = "none"
		}
		user := map[string]interface{}{"id": n.UUID, "encryption": encryption}
		if n.Flow != "" {
			user["flow"] = n.Flow
		}
		outbound = map[string]interface{}{
			"protocol": "vless",
			"settings": map[string]interface{}{
				"vnext": []map[string]interface{}{{
					"address": address,
					"port":    n.Port,
					"users":   []map[string]interface{}{user},
				}},
			},
		}
	}
	outbound["tag"] = "proxy"
	outbound["streamSettings"] = stream

	return map[string]interface{}{
		"log": map[string]interface{}{"loglevel": "warning"},
		"inbounds": []map[string]interface{}{{
			"tag":      "socks-in",
			"listen":   "127.0.0.1",
			"port":     socksPort,
			"protocol": "socks",
			"settings": map[string]interface{}{"udp": true},
		}},
		"outbounds": []map[string]interface{}{
			outbound,
			{"tag": "direct", "protocol": "freedom"},
		},
	}
}

// xrayHysteriaConfig 生成 HY2 节点的 xray 客户端配置。
// 格式 (xray 26.x, 2026-12-16 路由器实测连通): protocol hysteria +
// settings{version:2,address,port} + streamSettings{network:hysteria,
// security:tls, tlsSettings{serverName,pinnedPeerCertSha256},
// hysteriaSettings{version:2,auth}}。
// pin: 部分机场服务端强制证书 pin, pinnedPeerCertSha256 用去掉冒号的 hex
// (pin 本身即替代证书链校验); 无 pin 时不写 allowInsecure (新版 xray 已
// 移除该字段, 写了会报错), 按正常证书校验走, insecure 节点在启动日志提示。
// 带宽: up/down 填了才映射 Brutal (congestion:brutal + up/down "Nmbps");
// 端口跳跃: hysteriaSettings.udphop{port,interval} (旧字段名, 新版仍接受)。
func xrayHysteriaConfig(n model.Node, address, sni string, socksPort int) map[string]interface{} {
	tlsCfg := map[string]interface{}{"serverName": sni}
	if pin := strings.ReplaceAll(strings.TrimSpace(n.PinSHA256), ":", ""); pin != "" {
		tlsCfg["pinnedPeerCertSha256"] = pin
	}
	if len(n.ALPN) > 0 {
		tlsCfg["alpn"] = n.ALPN
	}
	hyCfg := map[string]interface{}{"version": 2, "auth": n.Password}
	if n.UpMbps > 0 || n.DownMbps > 0 {
		hyCfg["congestion"] = "brutal"
		if n.UpMbps > 0 {
			hyCfg["up"] = fmt.Sprintf("%dmbps", n.UpMbps)
		}
		if n.DownMbps > 0 {
			hyCfg["down"] = fmt.Sprintf("%dmbps", n.DownMbps)
		}
	}
	if ports := splitList(n.ServerPorts); len(ports) > 0 {
		hop := map[string]interface{}{"port": strings.ReplaceAll(ports[0], ":", "-")}
		if n.HopInterval != "" {
			secs := strings.TrimSuffix(strings.TrimSpace(n.HopInterval), "s")
			if v, err := strconv.Atoi(secs); err == nil && v > 0 {
				hop["interval"] = v
			}
		}
		hyCfg["udphop"] = hop
	}
	outbound := map[string]interface{}{
		"tag":      "proxy",
		"protocol": "hysteria",
		"settings": map[string]interface{}{
			"version": 2, "address": address, "port": n.Port,
		},
		"streamSettings": map[string]interface{}{
			"network":          "hysteria",
			"security":         "tls",
			"tlsSettings":      tlsCfg,
			"hysteriaSettings": hyCfg,
		},
	}
	return map[string]interface{}{
		"log": map[string]interface{}{"loglevel": "warning"},
		"inbounds": []map[string]interface{}{{
			"tag":      "socks-in",
			"listen":   "127.0.0.1",
			"port":     socksPort,
			"protocol": "socks",
			"settings": map[string]interface{}{"udp": true},
		}},
		"outbounds": []map[string]interface{}{
			outbound,
			{"tag": "direct", "protocol": "freedom"},
		},
	}
}

// xraySidecarFingerprint 汇总全部 xray sidecar 的端口与配置, 用于判断是否需要重启。
func xraySidecarFingerprint(settings model.SystemSettings, nodes []model.Node) string {
	ports := XraySidecarPorts(settings, nodes)
	if len(ports) == 0 {
		return ""
	}
	ids := make([]string, 0, len(ports))
	for id := range ports {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var b strings.Builder
	for _, id := range ids {
		for _, n := range nodes {
			if n.ID != id {
				continue
			}
			data, _ := json.Marshal(xrayClientConfig(n, ports[id]))
			b.WriteString(id)
			b.Write(data)
			b.WriteByte('\n')
			break
		}
	}
	return b.String()
}

// xraySidecarDirectCIDRs 返回走 xray sidecar 的节点服务器 IP, 供路由首条直连
// (本机进程流量不能进 TUN 套娃/自环)。
func xraySidecarDirectCIDRs(settings model.SystemSettings, nodes []model.Node) []string {
	ports := XraySidecarPorts(settings, nodes)
	if len(ports) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, n := range nodes {
		if _, ok := ports[n.ID]; !ok {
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

type xraySidecar struct {
	nodeID    string
	port      int
	cmd       *exec.Cmd
	node      model.Node
	cfgPath   string
	stopped   bool
	fails     int
	startedAt time.Time
}

// startXraySidecarsLocked 启动全部 xray sidecar (调用方持有 s.mu)。
// 配置未变时保留现有进程; 单个启动失败只记日志, sing-box 仍会启动。
func (s *Supervisor) startXraySidecarsLocked() {
	fp := xraySidecarFingerprint(s.lastSettings, s.lastNodes)
	if fp != "" && fp == s.xrayRunningFP && len(s.xraySidecars) > 0 {
		return
	}
	s.stopXraySidecarsLocked()
	// HY2 特殊情况明确提示, 不静默失败
	for _, n := range s.lastNodes {
		if n.Protocol != model.ProtocolHysteria2 || n.ChainNode != "" {
			continue
		}
		if n.Obfs != "" {
			s.addLogLocked("WARN", fmt.Sprintf("HY2 节点 %s 带 obfs (%s), xray 格式未实机验证, 回退 sing-box 内置 HY2", n.Tag, n.Obfs))
		} else if n.Insecure && n.PinSHA256 == "" {
			s.addLogLocked("WARN", fmt.Sprintf("HY2 节点 %s 为 insecure 且无证书 pin: 新版 xray 已移除 allowInsecure, 将按正常证书校验连接, 自签证书节点可能连不上 (建议补 pinSHA256)", n.Tag))
		}
	}
	ports := XraySidecarPorts(s.lastSettings, s.lastNodes)
	if len(ports) == 0 {
		// xhttp/HY2 节点存在但无 xray 核心时给出明确状态, 不静默
		for _, n := range s.lastNodes {
			if n.ChainNode != "" {
				continue
			}
			if n.IsXHTTP() {
				s.addLogLocked("WARN", fmt.Sprintf("xhttp 节点 %s 需要 xray 核心, 但系统未安装 xray (/usr/bin/xray), 该节点不可用", n.Tag))
			} else if n.Protocol == model.ProtocolHysteria2 && n.Obfs == "" {
				s.addLogLocked("WARN", fmt.Sprintf("HY2 节点 %s 未装 xray 核心, 回退 sing-box 内置 HY2 (速度可能较慢)", n.Tag))
			}
		}
		return
	}
	s.xrayRunningFP = fp
	bin := findXrayBinary()
	dir := filepath.Join(filepath.Dir(s.configPath), "xray")
	if err := os.MkdirAll(dir, 0700); err != nil {
		s.addLogLocked("WARN", fmt.Sprintf("xray sidecar: mkdir %s failed: %v", dir, err))
		return
	}
	byID := map[string]model.Node{}
	for _, n := range s.lastNodes {
		byID[n.ID] = n
	}
	for id, port := range ports {
		n := byID[id]
		data, err := json.Marshal(xrayClientConfig(n, port))
		if err != nil {
			continue
		}
		cfgPath := filepath.Join(dir, id+".json")
		if err := os.WriteFile(cfgPath, data, 0600); err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("xray sidecar %s: write config failed: %v", n.Tag, err))
			continue
		}
		sc := &xraySidecar{nodeID: id, port: port, node: n, cfgPath: cfgPath}
		if err := s.launchXraySidecarLocked(sc, bin); err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("xray sidecar %s start failed: %v", n.Tag, err))
			continue
		}
		s.xraySidecars = append(s.xraySidecars, sc)
		s.addLogLocked("INFO", fmt.Sprintf("node %s via xray core (socks 127.0.0.1:%d)", n.Tag, port))
	}
	deadline := time.Now().Add(3 * time.Second)
	for _, sc := range s.xraySidecars {
		for time.Now().Before(deadline) {
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", sc.port), 200*time.Millisecond)
			if err == nil {
				_ = conn.Close()
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

func (s *Supervisor) launchXraySidecarLocked(sc *xraySidecar, bin string) error {
	cmd := exec.Command(bin, "run", "-c", sc.cfgPath)
	setChildAttrs(cmd)
	memLimit, gogc := singboxMemProfile()
	cmd.Env = setEnv(os.Environ(), "GOMEMLIMIT="+memLimit, "GOGC="+gogc)
	stdoutPipe, _ := cmd.StdoutPipe()
	stderrPipe, _ := cmd.StderrPipe()
	if err := cmd.Start(); err != nil {
		return err
	}
	sc.cmd = cmd
	sc.startedAt = time.Now()
	if stdoutPipe != nil {
		go s.streamLogs(stdoutPipe, "XRAY")
	}
	if stderrPipe != nil {
		go s.streamLogs(stderrPipe, "XRAY")
	}
	go s.watchXraySidecar(sc, cmd, bin)
	return nil
}

// watchXraySidecar 在 sidecar 意外退出时按指数退避重启。
func (s *Supervisor) watchXraySidecar(sc *xraySidecar, cmd *exec.Cmd, bin string) {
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
		s.addLogLocked("WARN", fmt.Sprintf("xray sidecar %s 退出 (%v), %s 后重启 (第 %d 次)", sc.node.Tag, err, delay, sc.fails))
		s.mu.Unlock()
		time.Sleep(delay)

		s.mu.Lock()
		if sc.stopped || sc.cmd != cmd {
			s.mu.Unlock()
			return
		}
		if lErr := s.launchXraySidecarLocked(sc, bin); lErr == nil {
			s.addLogLocked("INFO", fmt.Sprintf("xray sidecar %s 已重启 (socks 127.0.0.1:%d)", sc.node.Tag, sc.port))
			s.mu.Unlock()
			return
		} else {
			err = lErr
		}
		s.mu.Unlock()
	}
}

func (s *Supervisor) stopXraySidecarsLocked() {
	for _, sc := range s.xraySidecars {
		sc.stopped = true
		s.xrayRunningFP = ""
		if sc.cmd != nil && sc.cmd.Process != nil {
			_ = sc.cmd.Process.Signal(syscall.SIGTERM)
		}
	}
	s.xraySidecars = nil
}
