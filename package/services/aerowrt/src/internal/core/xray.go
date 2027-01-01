package core

import (
	"aerowrt/internal/model"
	"context"
	"encoding/json"
	"errors"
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
// 全部 xray 节点合并进单个 xray 进程 (每节点一个 socks 入站 + 出站,
// routing 按 inboundTag 分发): 一节点一进程时 8 个进程约占 272MB,
// 合并后一个进程约 40MB (2026-12-18 实机)。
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
// 原生模式 (默认) 全部节点由 fork 内核承载, 直接返回 nil; 回退模式下
// xhttp 与 HY2 节点强制走 xray, 无 xray 二进制时返回 nil 并记日志,
// 生成器会对 xhttp 节点生成 block 出站、HY2 回退 sing-box 内置, 不静默失败。
func XraySidecarPorts(settings model.SystemSettings, nodes []model.Node) map[string]int {
	if !settings.SidecarFallback {
		return nil
	}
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

// validateXrayNode 生成时校验: 单个坏节点只 block 自己, 不能拖垮合并进程里
// 的全部节点 (xray 对整份配置一票否决)。原因只写字段名, 不带节点参数值。
func validateXrayNode(n model.Node) error {
	if strings.TrimSpace(n.Server) == "" {
		return errors.New("server 为空")
	}
	if n.Port <= 0 || n.Port > 65535 {
		return errors.New("port 不合法")
	}
	switch n.Protocol {
	case model.ProtocolVLESS, model.ProtocolVMess:
		if strings.TrimSpace(n.UUID) == "" {
			return errors.New("uuid 为空")
		}
	case model.ProtocolTrojan, model.ProtocolHysteria2:
		if n.Password == "" {
			return errors.New("password 为空")
		}
	default:
		return errors.New("协议不支持走 xray")
	}
	if n.Protocol != model.ProtocolHysteria2 {
		switch n.Network {
		case "", "tcp", "raw", "splithttp", "xhttp", "http", "h2", "ws", "grpc", "httpupgrade":
		default:
			return errors.New("network 不支持: " + n.Network)
		}
		if n.Security == "reality" && n.PublicKey == "" {
			return errors.New("reality 缺 publicKey")
		}
	}
	if pin := strings.ReplaceAll(strings.TrimSpace(n.PinSHA256), ":", ""); pin != "" {
		for _, c := range pin {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return errors.New("pinSHA256 不是 hex")
			}
		}
		if len(pin)%2 != 0 {
			return errors.New("pinSHA256 长度不合法")
		}
	}
	return nil
}

// xrayOutbound 生成单节点的 xray 出站 (不含 tag, 调用方填)。
func xrayOutbound(n model.Node) (map[string]interface{}, error) {
	if err := validateXrayNode(n); err != nil {
		return nil, err
	}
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
		return xrayHysteriaOutbound(n, address, sni), nil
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
		// allowInsecure 已被新版 xray 移除 (写了整份配置被拒), 不再生成;
		// insecure 节点靠证书 pin 校验, 无 pin 时按正常证书校验走
		if pin := strings.ReplaceAll(strings.TrimSpace(n.PinSHA256), ":", ""); pin != "" {
			tlsCfg["pinnedPeerCertSha256"] = pin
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
			// headers.Host 已 deprecated, 迁移到独立 host 字段 (旧版 xray 同样支持)
			wsCfg["host"] = host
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

	// flat settings: xray 26.12.22 移除了 VLESS/VMess 的 settings.vnext 与
	// Trojan 的 settings.servers 嵌套格式, address/port/凭据直接放 settings
	// (flat 格式旧版 xray 同样接受)。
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
				"address": address, "port": n.Port,
				"id": n.UUID, "alterId": 0, "security": cipher,
			},
		}
	case model.ProtocolTrojan:
		outbound = map[string]interface{}{
			"protocol": "trojan",
			"settings": map[string]interface{}{
				"address": address, "port": n.Port, "password": n.Password,
			},
		}
	default: // vless
		encryption := n.Encryption
		if encryption == "" {
			encryption = "none"
		}
		settings := map[string]interface{}{
			"address": address, "port": n.Port,
			"id": n.UUID, "encryption": encryption,
		}
		if n.Flow != "" {
			settings["flow"] = n.Flow
		}
		outbound = map[string]interface{}{
			"protocol": "vless",
			"settings": settings,
		}
	}
	outbound["streamSettings"] = stream
	return outbound, nil
}

// xraySocksInbound 单节点的本地 socks 入站 (sing-box 经此转发, 含 UDP)。
func xraySocksInbound(tag string, port int) map[string]interface{} {
	return map[string]interface{}{
		"tag":      tag,
		"listen":   "127.0.0.1",
		"port":     port,
		"protocol": "socks",
		"settings": map[string]interface{}{"udp": true},
	}
}

// xrayClientConfig 单节点完整配置 (校验隔离与测试用; 正式运行走合并配置)。
func xrayClientConfig(n model.Node, socksPort int) map[string]interface{} {
	outbound, err := xrayOutbound(n)
	if err != nil {
		outbound = map[string]interface{}{"protocol": "blackhole"}
	}
	outbound["tag"] = "proxy"
	return map[string]interface{}{
		"log":      map[string]interface{}{"loglevel": "warning"},
		"inbounds": []map[string]interface{}{xraySocksInbound("socks-in", socksPort)},
		"outbounds": []map[string]interface{}{
			outbound,
			{"tag": "direct", "protocol": "freedom"},
		},
	}
}

type xraySkippedNode struct {
	node   model.Node
	reason string
}

// xrayMergedConfig 把全部 xray 节点合并为一份配置: 每节点一个 socks 入站
// (端口与 XraySidecarPorts 分配一致, sing-box 侧零改动) + 对应出站,
// routing 按 inboundTag 分发。坏节点 (生成校验失败或 blocked) 保留入站
// 端口但路由到 blackhole, 其余节点照常。无 xray 节点返回 nil。
func xrayMergedConfig(settings model.SystemSettings, nodes []model.Node, blocked map[string]bool) (map[string]interface{}, []int, []xraySkippedNode) {
	ports := XraySidecarPorts(settings, nodes)
	if len(ports) == 0 {
		return nil, nil, nil
	}
	byID := map[string]model.Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	ids := make([]string, 0, len(ports))
	for id := range ports {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ports[ids[i]] < ports[ids[j]] })

	var inbounds, outbounds, rules []map[string]interface{}
	var portList []int
	var skipped []xraySkippedNode
	for _, id := range ids {
		n := byID[id]
		inTag := "in-" + id
		inbounds = append(inbounds, xraySocksInbound(inTag, ports[id]))
		portList = append(portList, ports[id])
		outbound, err := xrayOutbound(n)
		if err != nil || blocked[id] {
			if err != nil {
				skipped = append(skipped, xraySkippedNode{node: n, reason: err.Error()})
			}
			rules = append(rules, map[string]interface{}{
				"type": "field", "inboundTag": []string{inTag}, "outboundTag": "block",
			})
			continue
		}
		outTag := "out-" + id
		outbound["tag"] = outTag
		outbounds = append(outbounds, outbound)
		rules = append(rules, map[string]interface{}{
			"type": "field", "inboundTag": []string{inTag}, "outboundTag": outTag,
		})
	}
	outbounds = append(outbounds,
		map[string]interface{}{"tag": "direct", "protocol": "freedom"},
		map[string]interface{}{"tag": "block", "protocol": "blackhole"},
	)
	cfg := map[string]interface{}{
		"log":       map[string]interface{}{"loglevel": "warning"},
		"inbounds":  inbounds,
		"outbounds": outbounds,
		"routing":   map[string]interface{}{"rules": rules},
	}
	return cfg, portList, skipped
}

// xrayHysteriaOutbound 生成 HY2 节点的 xray 出站。
// 格式 (xray 26.x, 2026-12-16 路由器实测连通): protocol hysteria +
// settings{version:2,address,port} + streamSettings{network:hysteria,
// security:tls, tlsSettings{serverName,pinnedPeerCertSha256},
// hysteriaSettings{version:2,auth}}。
// pin: 部分机场服务端强制证书 pin, pinnedPeerCertSha256 用去掉冒号的 hex
// (pin 本身即替代证书链校验); 无 pin 时不写 allowInsecure (新版 xray 已
// 移除该字段, 写了会报错), 按正常证书校验走, insecure 节点在启动日志提示。
// 带宽: up/down 填了才映射 Brutal (congestion:brutal + up/down "Nmbps");
// 端口跳跃: hysteriaSettings.udphop{port,interval} (旧字段名, 新版仍接受)。
func xrayHysteriaOutbound(n model.Node, address, sni string) map[string]interface{} {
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
	return map[string]interface{}{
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
}

// xraySidecarFingerprint 合并配置的序列化形式, 用于判断是否需要重启。
func xraySidecarFingerprint(settings model.SystemSettings, nodes []model.Node) string {
	cfg, _, _ := xrayMergedConfig(settings, nodes, nil)
	if cfg == nil {
		return ""
	}
	data, _ := json.Marshal(cfg)
	return string(data)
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

// xraySidecar 单个 xray 进程承载全部 xray 节点 (合并配置, 见 xrayMergedConfig)。
type xraySidecar struct {
	ports     []int
	cmd       *exec.Cmd
	cfgPath   string
	stopped   bool
	fails     int
	startedAt time.Time
}

// xrayTestConfig 用 `xray run -test` 校验配置文件, 不真正监听端口。
func xrayTestConfig(bin, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "run", "-test", "-c", path)
	memLimit, gogc := singboxMemProfile()
	cmd.Env = setEnv(os.Environ(), "GOMEMLIMIT="+memLimit, "GOGC="+gogc)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, xrayTestErrorSummary(string(out)))
	}
	return nil
}

// xrayTestErrorSummary 从 `xray run -test` 输出里摘关键错误行 (跳过版本
// banner 等噪音), 截断到 300 字符, 让隔离日志一眼能看出被拒原因
// (如 settings.vnext 已移除)。无关键行时取最后一行非空输出。
func xrayTestErrorSummary(out string) string {
	var key []string
	last := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		last = line
		lower := strings.ToLower(line)
		for _, kw := range []string{"the feature", "failed", "error", "removed", "invalid", "deprecated"} {
			if strings.Contains(lower, kw) {
				key = append(key, line)
				break
			}
		}
	}
	msg := strings.Join(key, " | ")
	if msg == "" {
		msg = last
	}
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return msg
}

// redactNodeSecrets 把错误文本里可能出现的节点参数值替换掉, 日志只留原因。
func redactNodeSecrets(msg string, n model.Node) string {
	for _, v := range []string{n.UUID, n.Password, n.PublicKey, n.PinSHA256, n.Server} {
		if v != "" {
			msg = strings.ReplaceAll(msg, v, "***")
		}
	}
	return msg
}

// cleanXrayConfigDir 清理旧版 per-node 配置文件, 只留合并配置 xray.json。
func cleanXrayConfigDir(dir string, keepMerged bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if keepMerged && e.Name() == "xray.json" {
			continue
		}
		_ = os.Remove(filepath.Join(dir, e.Name()))
	}
}

// startXraySidecarsLocked 启动单个 xray 进程 (调用方持有 s.mu)。
// 配置未变时保留现有进程; 无 xray 节点时不起进程; 单节点配置错误只
// block 该节点, 其余节点照常 (生成校验 + xray -test 逐节点隔离)。
func (s *Supervisor) startXraySidecarsLocked() {
	fp := xraySidecarFingerprint(s.lastSettings, s.lastNodes)
	if fp != "" && fp == s.xrayRunningFP && s.xraySidecar != nil {
		return
	}
	s.stopXraySidecarsLocked()
	// HY2/insecure 特殊情况明确提示, 不静默失败 (仅回退模式走 xray 时)
	for _, n := range s.lastNodes {
		if !s.lastSettings.SidecarFallback {
			break
		}
		if n.ChainNode != "" {
			continue
		}
		if n.Protocol != model.ProtocolHysteria2 {
			if n.Insecure && n.PinSHA256 == "" && xrayEligible(s.lastSettings, n) {
				s.addLogLocked("WARN", fmt.Sprintf("xray 节点 %s 为 insecure 且无证书 pin: 新版 xray 已移除 allowInsecure, 将按正常证书校验连接, 自签证书节点可能连不上 (建议补 pinSHA256)", n.Tag))
			}
			continue
		}
		if n.Obfs != "" {
			s.addLogLocked("WARN", fmt.Sprintf("HY2 节点 %s 带 obfs (%s), xray 格式未实机验证, 回退 sing-box 内置 HY2", n.Tag, n.Obfs))
		} else if n.Insecure && n.PinSHA256 == "" {
			s.addLogLocked("WARN", fmt.Sprintf("HY2 节点 %s 为 insecure 且无证书 pin: 新版 xray 已移除 allowInsecure, 将按正常证书校验连接, 自签证书节点可能连不上 (建议补 pinSHA256)", n.Tag))
		}
	}
	dir := filepath.Join(filepath.Dir(s.configPath), "xray")
	ports := XraySidecarPorts(s.lastSettings, s.lastNodes)
	if len(ports) == 0 {
		cleanXrayConfigDir(dir, false)
		if !s.lastSettings.SidecarFallback {
			return // 原生模式: xhttp/HY2 由 fork 内核承载, 无需 xray
		}
		// 回退模式 xhttp/HY2 节点存在但无 xray 核心时给出明确状态, 不静默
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
	bin := findXrayBinary()
	if err := os.MkdirAll(dir, 0700); err != nil {
		s.addLogLocked("WARN", fmt.Sprintf("xray sidecar: mkdir %s failed: %v", dir, err))
		return
	}
	cleanXrayConfigDir(dir, true)
	byID := map[string]model.Node{}
	for _, n := range s.lastNodes {
		byID[n.ID] = n
	}

	cfg, portList, skipped := xrayMergedConfig(s.lastSettings, s.lastNodes, nil)
	for _, sk := range skipped {
		s.addLogLocked("WARN", fmt.Sprintf("xray 节点 %s 配置不合法 (%s), 已 block 该节点, 其余节点不受影响", sk.node.Tag, sk.reason))
	}
	cfgPath := filepath.Join(dir, "xray.json")
	writeCfg := func(c map[string]interface{}) bool {
		data, err := json.Marshal(c)
		if err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("xray sidecar: marshal config failed: %v", err))
			return false
		}
		if err := os.WriteFile(cfgPath, data, 0600); err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("xray sidecar: write config failed: %v", err))
			return false
		}
		return true
	}
	if !writeCfg(cfg) {
		return
	}
	// 合并配置整体校验: xray 对整份配置一票否决, 失败时逐节点隔离坏节点
	if err := xrayTestConfig(bin, cfgPath); err != nil {
		s.addLogLocked("WARN", fmt.Sprintf("xray 合并配置校验失败, 逐节点隔离坏节点: %v", err))
		blocked := map[string]bool{}
		for id, port := range ports {
			n := byID[id]
			if _, verr := xrayOutbound(n); verr != nil {
				continue // 已在生成校验中 block
			}
			data, merr := json.Marshal(xrayClientConfig(n, port))
			if merr != nil {
				blocked[id] = true
				continue
			}
			tmpPath := filepath.Join(dir, ".isolate.json")
			if os.WriteFile(tmpPath, data, 0600) != nil {
				continue
			}
			terr := xrayTestConfig(bin, tmpPath)
			_ = os.Remove(tmpPath)
			if terr != nil {
				blocked[id] = true
				s.addLogLocked("WARN", fmt.Sprintf("xray 节点 %s 配置被 xray 拒绝 (%s), 已 block 该节点, 其余节点不受影响", n.Tag, redactNodeSecrets(terr.Error(), n)))
			}
		}
		cfg, portList, _ = xrayMergedConfig(s.lastSettings, s.lastNodes, blocked)
		if !writeCfg(cfg) {
			return
		}
		if err := xrayTestConfig(bin, cfgPath); err != nil {
			s.addLogLocked("WARN", fmt.Sprintf("xray 合并配置隔离后仍校验失败, xray 节点暂不可用 (sing-box 照常启动): %v", err))
			return
		}
	}

	sc := &xraySidecar{ports: portList, cfgPath: cfgPath}
	if err := s.launchXraySidecarLocked(sc, bin); err != nil {
		s.addLogLocked("WARN", fmt.Sprintf("xray sidecar start failed: %v", err))
		return
	}
	s.xraySidecar = sc
	s.xrayRunningFP = fp
	for id, port := range ports {
		s.addLogLocked("INFO", fmt.Sprintf("node %s via xray core (socks 127.0.0.1:%d)", byID[id].Tag, port))
	}
	s.addLogLocked("INFO", fmt.Sprintf("xray 单进程承载 %d 个节点 (socks 127.0.0.1:%d-%d)", len(portList), portList[0], portList[len(portList)-1]))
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

// watchXraySidecar 在 xray 进程意外退出时按指数退避重启。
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
		s.addLogLocked("WARN", fmt.Sprintf("xray 进程退出 (%v), %s 后重启 (第 %d 次)", err, delay, sc.fails))
		s.mu.Unlock()
		time.Sleep(delay)

		s.mu.Lock()
		if sc.stopped || sc.cmd != cmd {
			s.mu.Unlock()
			return
		}
		if lErr := s.launchXraySidecarLocked(sc, bin); lErr == nil {
			s.addLogLocked("INFO", "xray 进程已重启")
			s.mu.Unlock()
			return
		} else {
			err = lErr
		}
		s.mu.Unlock()
	}
}

func (s *Supervisor) stopXraySidecarsLocked() {
	if s.xraySidecar != nil {
		s.xraySidecar.stopped = true
		if s.xraySidecar.cmd != nil && s.xraySidecar.cmd.Process != nil {
			_ = s.xraySidecar.cmd.Process.Signal(syscall.SIGTERM)
		}
		s.xraySidecar = nil
	}
	s.xrayRunningFP = ""
}
