package core

import (
	"aerowrt/internal/model"
	"encoding/json"
	"fmt"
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

// HY2 节点走 hysteria 官方核心 (sidecar):
// 实机 A/B (2026-12-12, 京东云亚瑟 + alice IPv6 HY2 节点): sing-box 内置 HY2
// 最精简配置也只有 1.5-1.7 Mbps, 完整配置 9-15 Mbps; 同节点 hysteria 官方
// 核心 18.6 Mbps, PassWall (hysteria 核心) 21.4 Mbps。sing-box 内置 HY2 在
// 这类线路上性能明显不如官方核心, 故系统装有 hysteria 时 HY2 节点改由
// hysteria 进程承载, sing-box 以 socks 出站转发到其本地端口 (含 UDP)。
// 无 hysteria 核心或开关关闭时回退 sing-box 内置 HY2。

const hy2SidecarBasePort = 22001

func findHysteriaBinary() string {
	for _, p := range []string{"/usr/bin/hysteria", "/usr/local/bin/hysteria", "/bin/hysteria"} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// Hy2SidecarPorts 返回 nodeID -> 本地 socks 端口; 不走 sidecar 时返回 nil。
// 端口按节点 ID 排序后顺序分配, 保证生成配置与启动进程时一致。
func Hy2SidecarPorts(settings model.SystemSettings, nodes []model.Node) map[string]int {
	if !settings.Hy2HysteriaCoreEnabled() || findHysteriaBinary() == "" {
		return nil
	}
	var ids []string
	for _, n := range validNodes(nodes, true) {
		if n.Protocol == model.ProtocolHysteria2 && n.ChainNode == "" {
			ids = append(ids, n.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Strings(ids)
	ports := make(map[string]int, len(ids))
	for i, id := range ids {
		ports[id] = hy2SidecarBasePort + i
	}
	return ports
}

// hysteriaClientConfig 生成 hysteria v2 客户端 JSON 配置。
// lazy=true 时不预先连接, 第一次有流量 (含 urltest 探测) 才建 QUIC 连接。
func hysteriaClientConfig(n model.Node, socksPort int, lazy bool) map[string]interface{} {
	// 节点域名预解析成真实 IP: 系统解析器在 Fake-IP 下会给假 IP (见 hy2resolve.go)
	host := n.Server
	if ip := hy2DialIP(resolveHy2Server(n.Server)); ip != "" {
		host = ip
	}
	server := net.JoinHostPort(host, strconv.Itoa(n.Port))
	if ports := splitList(n.ServerPorts); len(ports) > 0 {
		// hysteria 端口跳跃写在 server 地址里: host:主端口,40000-50000
		// (PassWall 生成格式; 只写跳跃范围会 connect timeout, 2026-12-12 实机)
		rng := strings.ReplaceAll(ports[0], ":", "-")
		server = server + "," + rng
	}
	sni := n.SNI
	if sni == "" {
		sni = n.Server
	}
	tlsCfg := map[string]interface{}{
		"sni":      sni,
		"insecure": true, // HY2 机场多自签证书, 与 sing-box 路径一致强制跳过
	}
	if n.PinSHA256 != "" {
		// 部分机场服务端强制证书 pin: 不带 pinSHA256 时 hysteria 核心
		// connect timeout 连不上, 带上立即通 (2026-12-12 实机)
		tlsCfg["pinSHA256"] = n.PinSHA256
	}
	cfg := map[string]interface{}{
		"server": server,
		"auth":   n.Password,
		"tls":    tlsCfg,
		"socks5": map[string]interface{}{
			"listen": fmt.Sprintf("127.0.0.1:%d", socksPort),
		},
		"lazy": lazy,
		"transport": map[string]interface{}{
			"quic": map[string]interface{}{"maxIdleTimeout": "30s"},
		},
	}
	// 不写 bandwidth/hopInterval: 与 PassWall 生成配置对齐 (2026-12-12 实机:
	// 带 bandwidth+hopInterval 的 sidecar connect timeout, PassWall 配置可连)
	if n.Obfs != "" && n.ObfsPassword != "" {
		cfg["obfs"] = map[string]interface{}{
			"type": n.Obfs,
			n.Obfs: map[string]interface{}{"password": n.ObfsPassword},
		}
	}
	return cfg
}

// hy2ActiveNodeID 返回手动选定的主节点 ID; 自动优选或使用策略组时返回空 (全部 lazy)。
func hy2ActiveNodeID(settings model.SystemSettings) string {
	if settings.StrategyMode == "urltest" || settings.ActiveNodeID == "auto" || settings.ActiveGroup != "" {
		return ""
	}
	return settings.ActiveNodeID
}

type hy2Sidecar struct {
	nodeID string
	port   int
	cmd    *exec.Cmd
}

// startHy2SidecarsLocked 启动全部 HY2 sidecar (调用方持有 s.mu)。
// 单个 sidecar 启动失败只记日志, sing-box 仍会启动 (该节点 socks 连接失败)。
func (s *Supervisor) startHy2SidecarsLocked() {
	s.stopHy2SidecarsLocked()
	ports := Hy2SidecarPorts(s.lastSettings, s.lastNodes)
	if len(ports) == 0 {
		return
	}
	bin := findHysteriaBinary()
	dir := filepath.Join(filepath.Dir(s.configPath), "hysteria")
	if err := os.MkdirAll(dir, 0700); err != nil {
		s.addLogLocked("WARN", fmt.Sprintf("hysteria sidecar: mkdir %s failed: %v", dir, err))
		return
	}
	byID := map[string]model.Node{}
	for _, n := range s.lastNodes {
		byID[n.ID] = n
	}
	activeID := hy2ActiveNodeID(s.lastSettings)
	for id, port := range ports {
		n := byID[id]
		// 只有当前手选的主节点常连; 其余节点 lazy, 用到才连 (原先每个 HY2 节点开机即
		// 建一条 QUIC 长连接, 节点多时 CPU/内存/保活包都被后台连接吃掉)
		active := id == activeID
		data, err := json.Marshal(hysteriaClientConfig(n, port, !active))
		if err != nil {
			continue
		}
		cfgPath := filepath.Join(dir, id+".json")
		if err := os.WriteFile(cfgPath, data, 0600); err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("hysteria sidecar %s: write config failed: %v", n.Tag, err))
			continue
		}
		cmd := exec.Command(bin, "-c", cfgPath)
		setChildAttrs(cmd)
		memLimit, gogc := singboxMemProfile()
		if !active {
			memLimit, gogc = "32MiB", "30" // 备用节点进程只需很小的堆
		}
		cmd.Env = setEnv(os.Environ(), "GOMEMLIMIT="+memLimit, "GOGC="+gogc)
		stdoutPipe, _ := cmd.StdoutPipe()
		stderrPipe, _ := cmd.StderrPipe()
		if err := cmd.Start(); err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("hysteria sidecar %s start failed: %v", n.Tag, err))
			continue
		}
		sc := &hy2Sidecar{nodeID: id, port: port, cmd: cmd}
		s.hy2Sidecars = append(s.hy2Sidecars, sc)
		if stdoutPipe != nil {
			go s.streamLogs(stdoutPipe, "HYSTERIA")
		}
		if stderrPipe != nil {
			go s.streamLogs(stderrPipe, "HYSTERIA")
		}
		go func(c *exec.Cmd) { _ = c.Wait() }(cmd)
		s.addLogLocked("INFO", fmt.Sprintf("HY2 node %s via hysteria core (socks 127.0.0.1:%d)", n.Tag, port))
	}
	// 等 socks 端口就绪, 避免 sing-box 刚启动时连接被拒
	deadline := time.Now().Add(3 * time.Second)
	for _, sc := range s.hy2Sidecars {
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

func (s *Supervisor) stopHy2SidecarsLocked() {
	for _, sc := range s.hy2Sidecars {
		if sc.cmd != nil && sc.cmd.Process != nil {
			_ = sc.cmd.Process.Signal(syscall.SIGTERM)
		}
	}
	s.hy2Sidecars = nil
}
