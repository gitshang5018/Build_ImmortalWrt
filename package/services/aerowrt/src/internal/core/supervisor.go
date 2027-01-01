package core

import (
	"aerowrt/internal/dnsmasq"
	"aerowrt/internal/model"
	"aerowrt/internal/updater"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Supervisor struct {
	mu          sync.RWMutex
	binPath     string
	configPath  string
	generator   *Generator
	logs        []string
	maxLogs     int
	cmd         *exec.Cmd
	cancel      context.CancelFunc
	isRunning   bool
	userStopped bool
	// 看门狗退避: 配置错误或核心反复崩溃时避免每 2 秒重启一次把 CPU 和日志打满
	failCount int
	startedAt time.Time
	// DNS 转发开关 (settings.DNSHijack, 由 ApplyConfigWithGroups 写入):
	// Start() 按它决定启用还是清除 dnsmasq 转发; 直接点“启动服务”时也按它来。
	dnsHijack bool
	// DNAT 绕行告警只报一次 (成功后重置), 避免每次重应用都刷 WARN
	dnatBypassWarned bool
	// 内核级 CN 绕过常开 (仅 bypass_cn 模式生效, ApplyConfigWithGroups 写入)
	cnBypass bool
	// 已加载的 cn-ip.txt 内容哈希, 相同则不重复加载集合
	cnBypassHash   string
	cnBypassWarned bool
	// NSS 硬件加速只检查/开启一次, 避免每次重应用都 reload 防火墙
	hwOffloadChecked bool
	// 入站模式 (settings.InboundMode, ApplyConfigWithGroups 写入): tun / tproxy
	inboundMode  string
	tproxyWarned bool
	// 最近一次 ApplyConfig 的设置/节点: Start 拉起 xray sidecar 时用
	lastSettings model.SystemSettings
	lastNodes    []model.Node
	xraySidecar  *xraySidecar // 单个 xray 进程承载全部 xray 节点
	// tsubasa 节点每节点一个 yamabiko 进程 (socks 模式单出口)
	tsubasaSidecars  map[string]*tsubasaSidecar
	tsubasaRunningFP string
	// 上次成功启动时的配置指纹 (sing-box 配置 + xray sidecar 配置);
	// 订阅定时更新/规则集更新后配置没变就不重启核心, 避免周期性断流
	appliedFingerprint string
	// 正在运行的 xray sidecar 配置指纹: sing-box 重启时 sidecar 配置没变就保留进程
	xrayRunningFP string
}

func NewSupervisor(binPath, configPath string) *Supervisor {
	if binPath == "" || !fileExists(binPath) {
		binPath = findSingboxBinary()
	}
	if configPath == "" {
		configPath = "/etc/aerowrt/config.json"
	}
	s := &Supervisor{
		binPath:     binPath,
		configPath:  configPath,
		generator:   NewGenerator(),
		logs:        make([]string, 0, 200),
		maxLogs:     200,
		isRunning:   false,
		userStopped: false,
	}
	s.AddLog("INFO", fmt.Sprintf("AeroWrt Core Supervisor initialized (sing-box: %s)", binPath))
	return s
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func findSingboxBinary() string {
	candidates := []string{
		"/usr/bin/sing-box",
		"/usr/local/bin/sing-box",
		"/bin/sing-box",
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "/usr/bin/sing-box"
}

func (s *Supervisor) AddLog(level, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addLogLocked(level, msg)
}

func (s *Supervisor) addLogLocked(level, msg string) {
	timestamp := time.Now().Format("15:04:05")
	entry := fmt.Sprintf("[%s] [%s] %s", timestamp, level, msg)
	if len(s.logs) >= s.maxLogs {
		s.logs = s.logs[1:]
	}
	s.logs = append(s.logs, entry)
	log.Printf("[%s] %s", level, msg)
}

func (s *Supervisor) GetLogs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make([]string, len(s.logs))
	copy(res, s.logs)
	return res
}

func (s *Supervisor) ApplyConfig(settings model.SystemSettings, nodes []model.Node) error {
	return s.ApplyConfigWithGroups(settings, nodes, nil)
}

// ApplyConfigWithGroups：在生成配置时考虑用户自定义出站分组（groups 为 nil 时退化为旧行为）
func (s *Supervisor) ApplyConfigWithGroups(settings model.SystemSettings, nodes []model.Node, groups []model.OutboundGroup) error {
	s.mu.Lock()
	s.dnsHijack = DNSForwardEnabled(settings)
	s.cnBypass = settings.KernelCNBypassEnabled() &&
		(settings.RoutingMode == "bypass_cn" || settings.RoutingMode == "")
	s.inboundMode = settings.InboundMode
	s.lastSettings = settings
	s.lastNodes = nodes
	s.mu.Unlock()
	if s.dnsHijack && !settings.DNSHijack {
		s.AddLog("INFO", "DNS mode is not MosDNS: forwarding dnsmasq to AeroWrt (127.0.0.1:5354) automatically")
	}
	configJSON, err := s.generator.GenerateSingboxConfig(settings, nodes, groups)
	if err != nil {
		s.AddLog("ERROR", fmt.Sprintf("Failed to generate Sing-box config: %v", err))
		return err
	}

	dir := filepath.Dir(s.configPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		s.AddLog("ERROR", fmt.Sprintf("Failed to create config dir: %v", err))
		return err
	}

	// 先写临时文件并用 `sing-box check` 校验, 通过后再原子替换。
	// 校验失败时保留旧配置和正在运行的核心, 不会因为一次错误的设置把网络断掉。
	tmpPath := s.configPath + ".new"
	if err := os.WriteFile(tmpPath, []byte(configJSON), 0600); err != nil {
		s.AddLog("ERROR", fmt.Sprintf("Failed to write config file %s: %v", tmpPath, err))
		return err
	}
	if err := s.checkConfig(tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		s.AddLog("ERROR", fmt.Sprintf("Sing-box rejected generated config, keeping previous one: %v", err))
		return err
	}
	if err := os.Rename(tmpPath, s.configPath); err != nil {
		s.AddLog("ERROR", fmt.Sprintf("Failed to replace config file %s: %v", s.configPath, err))
		return err
	}

	if mode := EffectiveDNSMode(settings); settings.DNSMode == model.DNSModeMosDNS && mode != model.DNSModeMosDNS {
		s.AddLog("WARN", fmt.Sprintf("MosDNS (127.0.0.1:%d) is not running, falling back to built-in smart DNS", settings.MosDNSPort))
	}
	s.AddLog("SUCCESS", fmt.Sprintf("Sing-box configuration generated (%d nodes, active: %s)", len(nodes), settings.ActiveNodeID))

	// 如果有可用节点，尝试启动或平滑重载 Sing-box 核心
	if len(nodes) > 0 {
		fp := configJSON + "\n" + xraySidecarFingerprint(settings, nodes) + "\n" + tsubasaSidecarFingerprint(settings, nodes)
		s.mu.Lock()
		unchanged := s.isRunning && s.cmd != nil && fp == s.appliedFingerprint
		hijack := s.dnsHijack
		s.mu.Unlock()
		if unchanged {
			// 订阅定时更新、规则集更新等触发的重应用: 配置一字未变时不重启核心与 sidecar,
			// 旧版每次都整套重启 (TUN 重建、全部连接断开), 表现为“隔一段时间断一下”
			s.AddLog("INFO", "配置未变化, 核心保持运行 (不重启)")
			if hijack {
				_ = dnsmasq.EnsureForward()
			} else {
				_ = dnsmasq.RemoveForward()
			}
			return nil
		}
		if err := s.Start(); err != nil {
			s.AddLog("WARN", fmt.Sprintf("Could not start Sing-box core process: %v", err))
		}
	}
	return nil
}

// Start 启动或重启 Sing-box 核心进程
func (s *Supervisor) Start() error {
	s.mu.Lock()

	// 1. 检查二进制文件是否存在
	if _, err := os.Stat(s.binPath); err != nil {
		s.isRunning = false
		s.addLogLocked("ERROR", fmt.Sprintf("Sing-box binary not found at %s. Please install with: opkg install sing-box", s.binPath))
		s.mu.Unlock()
		return fmt.Errorf("sing-box binary not found: %w", err)
	}

	// 2. 检查配置文件是否存在
	if _, err := os.Stat(s.configPath); err != nil {
		s.isRunning = false
		s.addLogLocked("WARN", fmt.Sprintf("Sing-box config file not found at %s yet.", s.configPath))
		s.mu.Unlock()
		return fmt.Errorf("config not found: %w", err)
	}

	// 3. 停止已在运行的旧实例，释放 9090 端口与 tun0 设备
	s.userStopped = false
	s.stopProcessLocked()
	time.Sleep(100 * time.Millisecond)
	// xray sidecar 先于 sing-box 启动, socks 端口就绪后再拉核心
	s.startXraySidecarsLocked()
	s.startTsubasaSidecarsLocked()

	// 确保 /dev/net/tun 字符设备与 tun 模块就绪
	if _, err := os.Stat("/dev/net/tun"); os.IsNotExist(err) {
		_ = os.MkdirAll("/dev/net", 0755)
		_ = exec.Command("mknod", "/dev/net/tun", "c", "10", "200").Run()
		_ = exec.Command("modprobe", "tun").Run()
	}

	// 4. 创建子进程并启动
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel

	cmd := exec.CommandContext(ctx, s.binPath, "run", "-D", filepath.Dir(s.configPath), "-c", s.configPath)
	// CommandContext 取消时默认 SIGKILL, sing-box 来不及清理 ip rule / nft 规则; 改为 SIGTERM, 3 秒后再强杀
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
	setChildAttrs(cmd)
	// Go runtime 内存约束 (sing-box 也是 Go 程序), 按设备内存分档。
	// 必须覆盖从 aerowrt 继承的 GOMEMLIMIT=48MiB, 那是给控制台进程的, 对转发核心过小会导致频繁 GC 卡顿
	memLimit, gogc := singboxMemProfile()
	cmd.Env = setEnv(os.Environ(), "GOMEMLIMIT="+memLimit, "GOGC="+gogc)

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		s.addLogLocked("ERROR", fmt.Sprintf("Failed to create stdout pipe: %v", err))
		s.mu.Unlock()
		return err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		s.addLogLocked("ERROR", fmt.Sprintf("Failed to create stderr pipe: %v", err))
		s.mu.Unlock()
		return err
	}

	if err := cmd.Start(); err != nil {
		s.isRunning = false
		s.addLogLocked("ERROR", fmt.Sprintf("Failed to start Sing-box: %v", err))
		s.mu.Unlock()
		return err
	}

	s.cmd = cmd
	s.isRunning = true
	s.startedAt = time.Now()
	if data, err := os.ReadFile(s.configPath); err == nil {
		s.appliedFingerprint = string(data) + "\n" + xraySidecarFingerprint(s.lastSettings, s.lastNodes) + "\n" + tsubasaSidecarFingerprint(s.lastSettings, s.lastNodes)
	}
	if cmd.Process != nil {
		s.addLogLocked("SUCCESS", fmt.Sprintf("Sing-box core process started (PID: %d)", cmd.Process.Pid))
	}
	hijack := s.dnsHijack
	s.mu.Unlock()

	// 异步读取标准输出与错误日志流
	go s.streamLogs(stdoutPipe, "CORE")
	go s.streamLogs(stderrPipe, "CORE")

	// 监控进程退出 (单一责任退出回收，防止并发调用 cmd.Wait 发生死锁)
	go func(targetCmd *exec.Cmd) {
		waitErr := targetCmd.Wait()
		s.mu.Lock()
		wasCurrent := (s.cmd == targetCmd)
		if wasCurrent {
			s.isRunning = false
			s.cmd = nil
		}
		userStopped := s.userStopped
		if waitErr != nil {
			s.addLogLocked("WARN", fmt.Sprintf("Sing-box process exited: %v (Run 'sing-box run -c %s' in terminal for detail)", waitErr, s.configPath))
		} else {
			s.addLogLocked("INFO", "Sing-box process exited cleanly.")
		}
		s.mu.Unlock()

		// 核心守护自愈机制 (Watchdog): 若非主动停止或新进程替换, 按指数退避自动重新拉起
		if wasCurrent && !userStopped {
			s.coreDiedUnexpectedly()
		}
	}(cmd)

	// 在锁外部安全应用源进源出策略路由与宽松 rp_filter，确保物理接口 (WAN/LAN) 入站访问流量原路返回，不被 TUN 劫持
	go func() {
		s.applySourceRoutingRules()
		time.Sleep(1 * time.Second)
		s.applySourceRoutingRules()
		time.Sleep(2 * time.Second)
		s.applySourceRoutingRules()
	}()

	// DNS 转发 (可选开关): 打开时让 dnsmasq 把本地查询转发到 AeroWrt DNS 入口;
	// 关着时确保转发配置已清除 (如刚从开切到关)。内容不变时不重启 dnsmasq
	// (看门狗拉起核心时不打断 DNS)。
	if hijack {
		if err := dnsmasq.EnsureForward(); err != nil {
			s.AddLog("WARN", fmt.Sprintf("Failed to enable dnsmasq DNS hijack: %v", err))
		}
	} else if err := dnsmasq.RemoveForward(); err != nil {
		s.AddLog("WARN", fmt.Sprintf("Failed to remove dnsmasq DNS hijack: %v", err))
	}

	return nil
}

// coreDiedUnexpectedly 处理 sing-box 意外退出 (崩溃 / 被 OOM 杀):
//  1. 立即撤掉 TProxy 劫持与 dnsmasq→5354 转发, 让全网在重启间隙退回直连上网,
//     而不是把流量和 DNS 继续送进已死的端口 (旧版要等退避结束才恢复, 最长 5 分钟全网断网);
//  2. 按指数退避重启 (2s, 4s ... 最长 60s), Start 失败也继续重试, 不再一次失败就永久停摆。
func (s *Supervisor) coreDiedUnexpectedly() {
	s.mu.Lock()
	s.cleanSourceRoutingRules()
	hijack := s.dnsHijack
	s.addLogLocked("WARN", "Sing-box 意外退出: 已临时撤销 TProxy/DNS 转发, 全网先走直连直到核心恢复")
	s.mu.Unlock()
	if hijack {
		if err := dnsmasq.RemoveForward(); err != nil {
			s.AddLog("WARN", fmt.Sprintf("撤销 dnsmasq DNS 转发失败: %v", err))
		}
	}
	for {
		s.mu.Lock()
		if time.Since(s.startedAt) > 2*time.Minute {
			s.failCount = 0
		}
		s.failCount++
		delay := 2 * time.Second << uint(min(s.failCount-1, 5))
		if delay > time.Minute {
			delay = time.Minute
		}
		s.addLogLocked("INFO", fmt.Sprintf("Sing-box watchdog: restarting in %s (attempt %d)", delay, s.failCount))
		s.mu.Unlock()
		time.Sleep(delay)
		s.mu.Lock()
		if s.isRunning || s.userStopped || s.cmd != nil {
			s.mu.Unlock()
			return // 已被用户停止或已由别处重启
		}
		s.addLogLocked("INFO", "Sing-box watchdog: auto-restarting core...")
		s.mu.Unlock()
		if err := s.Start(); err == nil {
			return
		} else {
			s.AddLog("WARN", fmt.Sprintf("Sing-box watchdog: 重启失败, 稍后重试: %v", err))
		}
	}
}

func (s *Supervisor) streamLogs(r io.Reader, level string) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		text := scanner.Text()
		if text != "" {
			s.AddLog(level, text)
		}
	}
}

// stopProcessLocked 停止 sing-box 核心 (不动 xray sidecar, 由 startXraySidecarsLocked/Stop 决定)。
func (s *Supervisor) stopProcessLocked() {
	s.cleanSourceRoutingRules()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.cmd != nil && s.cmd.Process != nil {
		// cancel 已发 SIGTERM; 给 sing-box 最多 3 秒清理 TUN 路由, 超时后强杀
		proc := s.cmd.Process
		done := make(chan struct{})
		go func() {
			for i := 0; i < 30; i++ {
				if proc.Signal(syscall.Signal(0)) != nil {
					close(done)
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
			_ = proc.Kill()
			close(done)
		}()
		<-done
		s.cmd = nil
	}
	s.isRunning = false
}

func (s *Supervisor) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.userStopped = true
	s.failCount = 0
	s.stopProcessLocked()
	s.stopXraySidecarsLocked()
	s.stopTsubasaSidecarsLocked()
	s.addLogLocked("INFO", "Sing-box stopped by user.")
	// DNS 劫持随核心停止而解除: dnsmasq 恢复正常上游, 避免继续往已死的 5354 端口
	// 转发导致全网断 DNS。
	if err := dnsmasq.RemoveForward(); err != nil {
		s.addLogLocked("WARN", fmt.Sprintf("Failed to remove dnsmasq DNS hijack: %v", err))
	}
}

func (s *Supervisor) Restart() error {
	s.mu.Lock()
	s.failCount = 0
	s.mu.Unlock()
	return s.Start()
}

// BinPath 返回当前使用的 sing-box 二进制路径
func (s *Supervisor) BinPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.binPath
}

// Version 运行 `sing-box version` 并解析本机内核的实际版本号, 如 v1.14.8;
// 二进制不存在或解析失败返回 ""。之前这里是写死的 v1.9.3, 界面永远显示旧版。
func (s *Supervisor) Version() string {
	s.mu.RLock()
	binPath := s.binPath
	s.mu.RUnlock()
	if _, err := os.Stat(binPath); err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, binPath, "version").CombinedOutput()
	if err != nil {
		return ""
	}
	return updater.ParseSingboxVersion(string(out))
}

// checkConfig 用 `sing-box check` 校验配置; 二进制不存在时跳过 (由 Start 报错)
func (s *Supervisor) checkConfig(path string) error {
	if _, err := os.Stat(s.binPath); err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, s.binPath, "check", "-c", path).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return fmt.Errorf("%v: %s", err, msg)
	}
	return nil
}

// singboxMemProfile 按 MemTotal 分档给 sing-box 设置 GOMEMLIMIT/GOGC
// SingboxMemLimit 返回当前设备上 sing-box/hysteria 使用的 GOMEMLIMIT (供状态接口显示)。
func SingboxMemLimit() string {
	limit, _ := singboxMemProfile()
	return limit
}

func singboxMemProfile() (string, string) {
	totalKB := 0
	if data, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "MemTotal:") {
				fmt.Sscanf(strings.TrimPrefix(line, "MemTotal:"), "%d", &totalKB)
				break
			}
		}
	}
	switch {
	case totalKB > 0 && totalKB < 300*1024:
		return "48MiB", "30"
	case totalKB > 0 && totalKB < 700*1024:
		return "96MiB", "40"
	default:
		return "160MiB", "50"
	}
}

func setEnv(env []string, kvs ...string) []string {
	out := make([]string, 0, len(env)+len(kvs))
	for _, e := range env {
		keep := true
		for _, kv := range kvs {
			if strings.HasPrefix(e, kv[:strings.Index(kv, "=")+1]) {
				keep = false
				break
			}
		}
		if keep {
			out = append(out, e)
		}
	}
	return append(out, kvs...)
}

// SwitchViaClash 尝试通过 Sing-box 的 Clash API 动态切换当前代理节点 (1毫秒无感切换)
func (s *Supervisor) SwitchViaClash(nodeTag string) bool {
	cleanTag := strings.TrimSpace(nodeTag)
	if !s.IsRunning() || cleanTag == "" {
		return false
	}

	url := "http://127.0.0.1:9090/proxies/proxy"
	payload, _ := json.Marshal(map[string]string{"name": cleanTag})
	req, err := http.NewRequest(http.MethodPut, url, bytes.NewBuffer(payload))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 1 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		s.AddLog("WARN", fmt.Sprintf("Clash API switch connection error: %v", err))
		return false
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNoContent {
		s.AddLog("SUCCESS", fmt.Sprintf("Switched active proxy outbound to [%s] via Clash API", cleanTag))
		return true
	}
	body, _ := io.ReadAll(resp.Body)
	s.AddLog("WARN", fmt.Sprintf("Clash API switch to [%s] failed (%d): %s", cleanTag, resp.StatusCode, strings.TrimSpace(string(body))))
	return false
}

func (s *Supervisor) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isRunning
}

func (s *Supervisor) SetRunning(r bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isRunning = r
}

func (s *Supervisor) applySourceRoutingRules() {
	if runtime.GOOS != "linux" {
		return
	}

	// 端口转发回包绕行 (DNAT bypass): 回包不命中下面的 pref 40/50, 必须先立标记规则
	s.ensureDnatBypass()

	// 内核级 CN 绕过: 中国 IP 流量打标记走 main 表, 不进 TUN (可被 NSS 硬件加速)
	s.ensureCNBypass()

	// TProxy 入站劫持 (仅 tproxy 模式; tun 模式时清除残留)
	s.ensureTProxy()

	// 1. 设置系统所有接口为宽松反向路径校验 (Loose rp_filter = 2)
	// 彻底防止 Linux 内核在 Sing-box TUN 建立 table 2022 默认路由后，
	// 因 Strict rp_filter=1 将来自物理 WAN 口（如外网反代 VPS）的合法入站请求当成火星包 (martian) 静默丢弃
	_ = exec.Command("sysctl", "-w", "net.ipv4.conf.all.rp_filter=2").Run()
	_ = exec.Command("sysctl", "-w", "net.ipv4.conf.default.rp_filter=2").Run()
	if files, err := filepath.Glob("/proc/sys/net/ipv4/conf/*/rp_filter"); err == nil {
		for _, f := range files {
			_ = os.WriteFile(f, []byte("2\n"), 0644)
		}
	}

	// 2. 识别所有 WAN / 物理网卡并注入 iif 与 oif 路由策略 (pref 40)
	// 确保从外部反向代理（VPS 反代/内网穿透）或 WAN 入站的所有流量及其回包，强制走 table main 物理网卡直出，彻底免疫 TUN 劫持
	wanIfaces := []string{"pppoe-wan", "wan", "wan6"}
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			name := strings.ToLower(iface.Name)
			if (strings.Contains(name, "wan") || strings.HasPrefix(name, "ppp")) && !strings.HasPrefix(name, "tun") {
				found := false
				for _, w := range wanIfaces {
					if w == iface.Name {
						found = true
						break
					}
				}
				if !found {
					wanIfaces = append(wanIfaces, iface.Name)
				}
			}
		}
	}

	for _, dev := range wanIfaces {
		_ = exec.Command("ip", "rule", "del", "iif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "rule", "add", "iif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "rule", "del", "oif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "rule", "add", "oif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "-6", "rule", "del", "iif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "-6", "rule", "add", "iif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "-6", "rule", "del", "oif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "-6", "rule", "add", "oif", dev, "table", "main", "pref", "40").Run()
	}

	// 3. 注入源进源出策略路由 (ip rule from <IFACE_IP> table main pref 50)
	// 确保从 WAN 或 LAN 接口入站的访问流量，回程时强制走 table main 物理网关原路返回，不被 TUN 劫持进入节点代理
	ifaces, err := net.Interfaces()
	if err != nil {
		return
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || strings.HasPrefix(iface.Name, "tun") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
				continue
			}
			ipStr := ip.String()
			isV4 := (ip.To4() != nil)
			if isV4 {
				_ = exec.Command("ip", "rule", "del", "from", ipStr, "table", "main", "pref", "50").Run()
				_ = exec.Command("ip", "rule", "del", "from", ipStr, "table", "main", "pref", "100").Run()
				if err := exec.Command("ip", "rule", "add", "from", ipStr, "table", "main", "pref", "50").Run(); err == nil {
					s.AddLog("INFO", fmt.Sprintf("Applied return routing rule for IPv4 %s (table main, pref 50)", ipStr))
				}
			} else {
				_ = exec.Command("ip", "-6", "rule", "del", "from", ipStr, "table", "main", "pref", "50").Run()
				_ = exec.Command("ip", "-6", "rule", "del", "from", ipStr, "table", "main", "pref", "100").Run()
				if err := exec.Command("ip", "-6", "rule", "add", "from", ipStr, "table", "main", "pref", "50").Run(); err == nil {
					s.AddLog("INFO", fmt.Sprintf("Applied return routing rule for IPv6 %s (table main, pref 50)", ipStr))
				}
			}
		}
	}
}

func (s *Supervisor) cleanSourceRoutingRules() {
	if runtime.GOOS != "linux" {
		return
	}

	s.cleanDnatBypass()
	// TProxy 劫持随核心停止而清除, 否则流量被转交到已死的监听端口导致断网;
	// 重新启动后 applySourceRoutingRules 会按模式补回
	s.cleanTProxy()

	wanIfaces := []string{"pppoe-wan", "wan", "wan6"}
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			name := strings.ToLower(iface.Name)
			if (strings.Contains(name, "wan") || strings.HasPrefix(name, "ppp")) && !strings.HasPrefix(name, "tun") {
				found := false
				for _, w := range wanIfaces {
					if w == iface.Name {
						found = true
						break
					}
				}
				if !found {
					wanIfaces = append(wanIfaces, iface.Name)
				}
			}
		}
	}
	for _, dev := range wanIfaces {
		_ = exec.Command("ip", "rule", "del", "iif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "rule", "del", "oif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "-6", "rule", "del", "iif", dev, "table", "main", "pref", "40").Run()
		_ = exec.Command("ip", "-6", "rule", "del", "oif", dev, "table", "main", "pref", "40").Run()
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 || strings.HasPrefix(iface.Name, "tun") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
				continue
			}
			ipStr := ip.String()
			if ip.To4() != nil {
				_ = exec.Command("ip", "rule", "del", "from", ipStr, "table", "main", "pref", "50").Run()
				_ = exec.Command("ip", "rule", "del", "from", ipStr, "table", "main", "pref", "100").Run()
			} else {
				_ = exec.Command("ip", "-6", "rule", "del", "from", ipStr, "table", "main", "pref", "50").Run()
				_ = exec.Command("ip", "-6", "rule", "del", "from", ipStr, "table", "main", "pref", "100").Run()
			}
		}
	}
}
