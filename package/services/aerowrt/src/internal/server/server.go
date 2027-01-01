package server

import (
	"aerowrt/internal/core"
	"aerowrt/internal/dot"
	"aerowrt/internal/model"
	"aerowrt/internal/parser"
	"aerowrt/internal/pinger"
	"aerowrt/internal/storage"
	"aerowrt/internal/updater"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type Server struct {
	mu            sync.RWMutex
	settings      model.SystemSettings
	nodes         []model.Node
	groups        []model.OutboundGroup
	subscriptions []model.Subscription
	pinger        *pinger.Pinger
	updater       *updater.Updater
	storage       *storage.Storage
	supervisor    *core.Supervisor
	// 控制中心登录会话: token -> 过期时间 (只存内存, 重启后需重新登录)
	sessions   map[string]time.Time
	sessionsMu sync.Mutex

	// 插件在线更新状态 (安装阶段由脱离进程的脚本写状态文件接力)
	pluginMu    sync.Mutex
	pluginState pluginUpdateState

	// 规则集目录 (/etc/aerowrt/rules), 由 main.go 注入; 广告拦截开启时用于即时下载规则集
	rulesDir string

	// DoT 服务 (853 端口 TLS 终止) 与证书文件, 由 main.go 注入路径;
	// 证书缺失时服务无法启动, 状态接口会如实返回
	dotServer   *dot.Server
	dotCertFile string
	dotKeyFile  string
}

func NewServer(settings model.SystemSettings) *Server {
	return &Server{
		settings:      settings,
		nodes:         make([]model.Node, 0),
		groups:        make([]model.OutboundGroup, 0),
		subscriptions: make([]model.Subscription, 0),
		// 6s: HE IPv6 入口节点握手多 RTT, 实机 delay 常见 1-3.6s,
		// 旧 3.5s 把能通的节点也测成失败 (2027-01-01 实机)
		pinger:        pinger.NewPinger(6 * time.Second),
		updater:       updater.NewUpdater(),
		supervisor:    core.NewSupervisor("", ""),
		sessions:      make(map[string]time.Time),
	}
}

func (s *Server) SetStorage(store *storage.Storage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.storage = store
}

func (s *Server) SetSupervisor(sup *core.Supervisor) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.supervisor = sup
}

// SetRulesDir 注入规则集目录, 供广告拦截规则集的即时下载使用
func (s *Server) SetRulesDir(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rulesDir = dir
}

// SetDotCertFiles 注入 DoT 服务的证书与私钥文件路径 (数据目录下 dot-cert.pem/dot-key.pem)。
func (s *Server) SetDotCertFiles(certFile, keyFile string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dotCertFile = certFile
	s.dotKeyFile = keyFile
}

// SyncDotServer 按当前设置同步 DoT 服务状态 (幂等): 开关打开且证书齐全、
// 入口端口已设时启动 (转发到 127.0.0.1:DotPort), 否则停止; 启动失败只记日志,
// 不影响核心配置应用 (证书缺失是常见状态, 等用户上传证书)。
func (s *Server) SyncDotServer() {
	s.mu.Lock()
	enabled := s.settings.DotTLS && !s.settings.AcmeActive() // ACME 真正生效 (域名+CF Token 齐全) 时 853 由 sing-box 终止, Go DoT 服务停用防抢端口; 缺 Token 时手工证书继续服务
	backendPort := s.settings.DotPort
	certFile, keyFile := s.dotCertFile, s.dotKeyFile
	if s.dotServer == nil && certFile != "" && keyFile != "" {
		s.dotServer = dot.New(certFile, keyFile, fmt.Sprintf("127.0.0.1:%d", backendPort))
	}
	dotServer := s.dotServer
	s.mu.Unlock()

	if dotServer == nil {
		return
	}
	if !enabled {
		dotServer.Stop()
		return
	}
	if backendPort <= 0 {
		log.Printf("[DoT] DoT 服务未启动: 未设置 DoT 入口端口")
		dotServer.Stop()
		return
	}
	dotServer.SetBackend(fmt.Sprintf("127.0.0.1:%d", backendPort))
	if err := dotServer.Start(); err != nil {
		log.Printf("[DoT] DoT 服务启动失败 (请检查证书是否已上传): %v", err)
	}
}

// handleDotStatus 返回 DoT 服务状态: 开关、是否在运行、证书与私钥文件是否存在。
func (s *Server) handleDotStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	enabled := s.settings.DotTLS
	certFile, keyFile := s.dotCertFile, s.dotKeyFile
	running := s.dotServer != nil && s.dotServer.IsRunning()
	s.mu.RUnlock()
	_, certErr := os.Stat(certFile)
	_, keyErr := os.Stat(keyFile)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"enabled": enabled,
		"running": running,
		"cert":    certErr == nil,
		"key":     keyErr == nil,
	})
}

// handleDotCert 上传 DoT 服务证书与私钥 (PEM 文本): 先校验证书与私钥能配对,
// 再原子写入数据目录 (证书 0644, 私钥 0600)。证书更新后 DoT 服务自动重载, 不用重启。
func (s *Server) handleDotCert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Cert string `json:"cert"`
		Key  string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	certPEM := strings.TrimSpace(req.Cert)
	keyPEM := strings.TrimSpace(req.Key)
	if certPEM == "" || keyPEM == "" {
		http.Error(w, "请同时填写证书与私钥 (PEM)", http.StatusBadRequest)
		return
	}
	if _, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM)); err != nil {
		http.Error(w, "证书与私钥不匹配或格式错误: "+err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.RLock()
	certFile, keyFile := s.dotCertFile, s.dotKeyFile
	s.mu.RUnlock()
	if certFile == "" || keyFile == "" {
		http.Error(w, "DoT 证书路径未配置", http.StatusInternalServerError)
		return
	}
	if err := writeFileAtomic(certFile, []byte(certPEM), 0644); err != nil {
		http.Error(w, "写入证书失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := writeFileAtomic(keyFile, []byte(keyPEM), 0600); err != nil {
		http.Error(w, "写入私钥失败: "+err.Error(), http.StatusInternalServerError)
		return
	}
	log.Printf("[DoT] 证书已上传: %s", certFile)
	s.SyncDotServer()
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
}

// writeFileAtomic 原子写文件: 写临时文件后重命名, 避免写一半被读到。
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Server) LoadFromStorage() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.storage == nil {
		return nil
	}
	data, err := s.storage.Load()
	if err != nil {
		return err
	}
	s.nodes = data.Nodes
	for i := range s.nodes {
		s.nodes[i].Tag = strings.TrimSpace(s.nodes[i].Tag)
		if s.nodes[i].Tag == "" {
			s.nodes[i].Tag = fmt.Sprintf("node-%d", i+1)
		}
		// 已存 HY2 节点迁移: 之前导入时 Insecure 默认 false, 自签证书节点全不通;
		// 按 Discli 2026-12-10 的说法 HY2 必需开跳过证书验证, 启动时统一补上
		if s.nodes[i].Protocol == model.ProtocolHysteria2 {
			s.nodes[i].Insecure = true
		}
	}
	s.subscriptions = data.Subscriptions
	if data.Settings.ActiveNodeID != "" {
		s.settings.ActiveNodeID = data.Settings.ActiveNodeID
	}
	if data.Settings.ActiveGroup != "" {
		s.settings.ActiveGroup = data.Settings.ActiveGroup
	}
	if data.Settings.RoutingMode != "" {
		s.settings.RoutingMode = data.Settings.RoutingMode
	}
	if data.Settings.MosDNSPort > 0 {
		s.settings.MosDNSPort = data.Settings.MosDNSPort
	}
	if data.Settings.TestURL != "" {
		// 存量 http 测速地址迁移为 https (核心对 http 改测 gstatic)
		s.settings.TestURL = pinger.NormalizeTestURL(data.Settings.TestURL)
		if s.pinger != nil {
			s.pinger.TestURL = s.settings.TestURL
		}
	}
	if data.Settings.StrategyMode != "" {
		s.settings.StrategyMode = data.Settings.StrategyMode
	}
	if data.Settings.UrlTestIntervalMins > 0 {
		s.settings.UrlTestIntervalMins = data.Settings.UrlTestIntervalMins
	}
	switch data.Settings.DNSMode {
	case model.DNSModeMosDNS, model.DNSModeSmart, model.DNSModeCustom:
		s.settings.DNSMode = data.Settings.DNSMode
	}
	s.settings.CustomDnsServers = data.Settings.CustomDnsServers
	s.settings.AutoUpdateSubHours = data.Settings.AutoUpdateSubHours
	s.settings.DirectDomains = data.Settings.DirectDomains
	s.settings.ProxyDomains = data.Settings.ProxyDomains
	s.settings.DirectIPs = data.Settings.DirectIPs
	s.settings.ProxyIPs = data.Settings.ProxyIPs
	s.settings.DeviceDirectIPs = data.Settings.DeviceDirectIPs
	s.settings.DeviceProxyIPs = data.Settings.DeviceProxyIPs
	s.settings.HostsEntries = data.Settings.HostsEntries
	s.settings.RemoteRuleSets = data.Settings.RemoteRuleSets
	s.settings.BtDirect = data.Settings.BtDirect
	s.settings.QuicReject = data.Settings.QuicReject
	s.settings.ProxyIPv6 = data.Settings.ProxyIPv6
	s.settings.TsEnabled = data.Settings.TsEnabled
	s.settings.TsAuthKey = data.Settings.TsAuthKey
	s.settings.TsHostname = data.Settings.TsHostname
	s.settings.TsControlURL = data.Settings.TsControlURL
	s.settings.TsAdvertiseRoutes = data.Settings.TsAdvertiseRoutes
	s.settings.TsAdvertiseExitNode = data.Settings.TsAdvertiseExitNode
	s.settings.TsAcceptRoutes = data.Settings.TsAcceptRoutes
	s.settings.TsExitNode = data.Settings.TsExitNode
	s.settings.AcmeEnabled = data.Settings.AcmeEnabled
	s.settings.AcmeDomain = data.Settings.AcmeDomain
	s.settings.AcmeEmail = data.Settings.AcmeEmail
	s.settings.AcmeDnsToken = data.Settings.AcmeDnsToken
	s.settings.ConsolePasswordHash = data.Settings.ConsolePasswordHash
	// 可选 DNS 功能开关: 布尔值直接覆盖, 默认 false 即保持旧行为
	s.settings.DnsOptimisticCache = data.Settings.DnsOptimisticCache
	s.settings.FakeIP = data.Settings.FakeIP
	s.settings.AdBlock = data.Settings.AdBlock
	s.settings.AdBlockSources = data.Settings.AdBlockSources
	s.settings.AdBlockCustomDomains = data.Settings.AdBlockCustomDomains
	s.settings.BlockType65 = data.Settings.BlockType65
	s.settings.BlockDoH = data.Settings.BlockDoH
	s.settings.BlockDoT = data.Settings.BlockDoT
	s.settings.DNSHijack = data.Settings.DNSHijack
	// 内核级 CN 绕过写死常开: 存量 store 的旧值忽略并迁移为 true
	cnBypassOn := true
	s.settings.KernelCNBypass = &cnBypassOn
	s.settings.SidecarFallback = data.Settings.SidecarFallback
	// 原生单核模式下 xray 不启用: 清掉存量 xray_core 残留, 界面与实际一致
	s.settings.XrayCore = data.Settings.XrayCore && data.Settings.SidecarFallback
	if data.Settings.InboundMode == "tproxy" || data.Settings.InboundMode == "tun" {
		s.settings.InboundMode = data.Settings.InboundMode
	}
	s.settings.TunStack = data.Settings.TunStack
	s.settings.TunMTU = data.Settings.TunMTU
	s.settings.DotPort = data.Settings.DotPort
	s.settings.DotTLS = data.Settings.DotTLS
	// ADG 上游端口: 直接覆盖, 0 为关闭
	s.settings.AdgPort = data.Settings.AdgPort
	s.settings.LocalServicePorts = data.Settings.LocalServicePorts

	// 自定义出站分组（可为空）
	s.groups = append([]model.OutboundGroup{}, data.Groups...)
	return nil
}

func (s *Server) saveToStorageLocked() {
	if s.storage == nil {
		return
	}
	if err := s.storage.Save(&storage.StoreData{
		Settings:      s.settings,
		Nodes:         s.nodes,
		Subscriptions: s.subscriptions,
		Groups:        s.groups,
	}); err != nil {
		log.Printf("[ERROR] save store refused/failed: %v (config on disk unchanged)", err)
	}
}

func (s *Server) AddNode(node model.Node) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nodes = append(s.nodes, node)
	s.saveToStorageLocked()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/nodes", s.handleNodes)
	mux.HandleFunc("/api/nodes/ping", s.handlePing)
	mux.HandleFunc("/api/nodes/switch", s.handleSwitch)
	mux.HandleFunc("/api/nodes/import", s.handleImport)
	mux.HandleFunc("/api/nodes/chain", s.handleNodeChain)
	mux.HandleFunc("/api/nodes/add", s.handleNodeAdd)
	mux.HandleFunc("/api/nodes/edit", s.handleNodeEdit)
	mux.HandleFunc("/api/nodes/delete", s.handleDeleteNode)
	mux.HandleFunc("/api/subscriptions", s.handleSubscriptions)
	mux.HandleFunc("/api/subscriptions/delete", s.handleDeleteSubscription)
	mux.HandleFunc("/api/groups", s.handleGroups)
	mux.HandleFunc("/api/groups/delete", s.handleDeleteGroup)
	mux.HandleFunc("/api/logs", s.handleLogs)
	mux.HandleFunc("/api/connections", s.handleConnections)
	mux.HandleFunc("/api/plugin/check", s.handlePluginCheck)
	mux.HandleFunc("/api/plugin/update", s.handlePluginUpdate)
	mux.HandleFunc("/api/plugin/update/status", s.handlePluginUpdateStatus)
	mux.HandleFunc("/api/core/check", s.handleCoreCheck)
	mux.HandleFunc("/api/core/upgrade", s.handleCoreUpgrade)
	mux.HandleFunc("/api/core/restart", s.handleCoreRestart)
	mux.HandleFunc("/api/auth/status", s.handleAuthStatus)
	mux.HandleFunc("/api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("/api/auth/logout", s.handleAuthLogout)
	mux.HandleFunc("/api/auth/password", s.handleAuthPassword)
	mux.HandleFunc("/api/dot/status", s.handleDotStatus)
	mux.HandleFunc("/api/dot/cert", s.handleDotCert)
	return s.requireAuth(mux)
}

// ========== 控制中心登录密码 ==========
// 密码只存加盐 SHA-256 (saltHex:sha256Hex), 明文只在登录/改密码请求里出现, 绝不落盘也不回显。
// 未设置密码时保持旧行为: 控制中心直接放行, 不强制登录。

const sessionCookieName = "aerowrt_session"
const sessionTTL = 7 * 24 * time.Hour

func hashConsolePassword(password, saltHex string) string {
	salt, _ := hex.DecodeString(saltHex)
	sum := sha256.Sum256(append(append([]byte{}, salt...), []byte(password)...))
	return saltHex + ":" + hex.EncodeToString(sum[:])
}

func verifyConsolePassword(password, stored string) bool {
	parts := strings.SplitN(stored, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}
	expect := hashConsolePassword(password, parts[0])
	return subtle.ConstantTimeCompare([]byte(expect), []byte(stored)) == 1
}

// PasswordSet 控制中心是否已设置登录密码
func (s *Server) PasswordSet() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return strings.TrimSpace(s.settings.ConsolePasswordHash) != ""
}

// IsAuthenticated 当前请求是否持有有效的登录会话
func (s *Server) IsAuthenticated(r *http.Request) bool {
	if !s.PasswordSet() {
		return true
	}
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	s.sessionsMu.Lock()
	defer s.sessionsMu.Unlock()
	exp, ok := s.sessions[c.Value]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(s.sessions, c.Value)
		return false
	}
	return true
}

func (s *Server) newSession(w http.ResponseWriter) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return
	}
	value := hex.EncodeToString(token)
	s.sessionsMu.Lock()
	s.sessions[value] = time.Now().Add(sessionTTL)
	s.sessionsMu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

func (s *Server) clearSession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		s.sessionsMu.Lock()
		delete(s.sessions, c.Value)
		s.sessionsMu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// requireAuth 保护所有 /api/* (登录/状态接口除外): 未设密码直接放行, 已设密码必须带有效会话
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/api/auth/login" || p == "/api/auth/logout" || p == "/api/auth/status" || p == "/api/auth/password" {
			next.ServeHTTP(w, r)
			return
		}
		if !strings.HasPrefix(p, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		if s.IsAuthenticated(r) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"error":   "unauthorized",
			"message": "请先登录控制中心",
		})
	})
}

// AuthGate 包住静态页面 (main.go 里包住 AssetHandler)。
// 注意: 这里不能把未登录请求重定向到 /login.html: React 登录页在 /#/login,
// 而 hash 不会发给服务端, 未登录时每次请求 / 都会被重定向到 /login.html,
// login.html 又跳回 /#/login, 造成登录页无限刷新 (v1.1.0-54/55/57 的 bug)。
// 静态文件本身不敏感 (旧版 app.js 也是未登录可加载), 真正的鉴权由 /api/* 的
// requireAuth 负责 (未登录回 401 JSON), 前端收到 401 后自己跳 #/login。
// 因此 AuthGate 直接放行, 仅保留包装以便日后收紧。
func (s *Server) AuthGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"password_set":  s.PasswordSet(),
		"authenticated": s.IsAuthenticated(r),
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if !s.PasswordSet() {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true, "message": "未设置登录密码, 无需登录", "password_set": false,
		})
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Password == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": "请输入密码"})
		return
	}
	s.mu.RLock()
	stored := s.settings.ConsolePasswordHash
	s.mu.RUnlock()
	if !verifyConsolePassword(req.Password, stored) {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": "密码错误"})
		return
	}
	s.newSession(w)
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "登录成功"})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.clearSession(w, r)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "已退出登录"})
}

func (s *Server) handleAuthPassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fail := func(msg string) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "message": msg})
	}
	if len(req.NewPassword) < 4 {
		fail("新密码至少 4 位")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(s.settings.ConsolePasswordHash) != "" {
		// 已设密码: 必须已登录且旧密码正确才能改
		if !verifyConsolePassword(req.CurrentPassword, s.settings.ConsolePasswordHash) {
			fail("当前密码错误")
			return
		}
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		fail("生成随机盐失败: " + err.Error())
		return
	}
	s.settings.ConsolePasswordHash = hashConsolePassword(req.NewPassword, hex.EncodeToString(salt))
	// 改密码后所有旧会话失效, 必须重新登录
	s.sessionsMu.Lock()
	s.sessions = make(map[string]time.Time)
	s.sessionsMu.Unlock()
	s.saveToStorageLocked()
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "message": "登录密码已保存, 请重新登录"})
}

// currentCoreVersion 返回本机 sing-box 的实际版本 (跑 `sing-box version` 解析),
// 未安装或测不出时返回 ""。之前这里写死 v1.9.3, 界面永远显示旧版。
func (s *Server) currentCoreVersion() string {
	if s.supervisor == nil {
		return ""
	}
	return s.supervisor.Version()
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	coreVersion := s.currentCoreVersion()
	if coreVersion == "" {
		coreVersion = "未安装"
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":                "running",
		"core":                  "sing-box",
		"core_version":          coreVersion,
		"active_node":           s.settings.ActiveNodeID,
		"routing_mode":          s.settings.RoutingMode,
		"strategy_mode":         s.settings.StrategyMode,
		"mosdns_port":           s.settings.MosDNSPort,
		"dns_mode":              string(s.settings.DNSMode),
		"inbound_mode":          s.settings.InboundMode,
		"tun_stack":             s.settings.TunStack,
		"mem_limit":             core.SingboxMemLimit(),
		"adg_port":              s.settings.AdgPort,
		"dot_port":              s.settings.DotPort,
		"dot_tls":               s.settings.DotTLS,
		"test_url":              s.settings.TestURL,
		"urltest_interval_mins": s.settings.UrlTestIntervalMins,
		"auto_update_sub_hours": s.settings.AutoUpdateSubHours,
		"total_nodes":           len(s.nodes),
		"total_subs":            len(s.subscriptions),
		"core_running":          s.supervisor != nil && s.supervisor.IsRunning(),
	})
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.nodes)
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ID      string `json:"id"`
		TestURL string `json:"test_url"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	s.mu.RLock()
	var targetNodes []model.Node
	if req.ID != "" {
		for _, n := range s.nodes {
			if n.ID == req.ID {
				targetNodes = append(targetNodes, n)
				break
			}
		}
	} else {
		targetNodes = make([]model.Node, len(s.nodes))
		copy(targetNodes, s.nodes)
	}
	s.mu.RUnlock()

	// 若检测到 Sing-box 内核未运行，自动启动内核，确保可以使用 Clash API 进行真实代理 URL-Test 测速
	if s.supervisor != nil && !s.supervisor.IsRunning() && len(targetNodes) > 0 {
		s.supervisor.AddLog("INFO", "Sing-box core not running, auto-starting for URL-Test proxy ping...")
		s.mu.RLock()
		_ = s.supervisor.ApplyConfigWithGroups(s.settings, s.nodes, s.groups)
		s.mu.RUnlock()
		// 等待 Sing-box 内核及 Clash API (9090) 就绪, 最多 6 秒
		for i := 0; i < 30; i++ {
			if c, err := net.DialTimeout("tcp", "127.0.0.1:9090", 200*time.Millisecond); err == nil {
				c.Close()
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
	}

	results := make(map[string]int64)
	var urlTestCount int
	var tcpCount int

	// 测速必须使用生成配置里的真实出站标签 (去空格/去重/剔除坏节点后), 否则 Clash API 找不到节点
	s.mu.RLock()
	tags := core.NodeTags(s.nodes)
	s.mu.RUnlock()

	var mu sync.Mutex
	var wg sync.WaitGroup
	// 并发 4: 并发 8 时实机多节点 delay 互相挤超时 (2027-01-01)
	sem := make(chan struct{}, 4)
	for _, n := range targetNodes {
		if t, ok := tags[n.ID]; ok {
			n.Tag = t
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(n model.Node) {
			defer wg.Done()
			defer func() { <-sem }()
			var delay int64
			var mode string
			if req.TestURL != "" && req.ID != "" {
				delay, mode = s.pinger.PingNodeWithURL(n, req.TestURL)
			} else {
				delay, mode = s.pinger.PingNodeWithDetail(n)
			}
			mu.Lock()
			results[n.ID] = delay
			if mode == "URL-Test" {
				urlTestCount++
			} else {
				tcpCount++
			}
			mu.Unlock()
		}(n)
	}
	wg.Wait()

	s.mu.Lock()
	for i := range s.nodes {
		if delay, ok := results[s.nodes[i].ID]; ok {
			s.nodes[i].DelayMs = delay
		}
	}
	s.saveToStorageLocked()
	s.mu.Unlock()

	if s.supervisor != nil {
		if urlTestCount > 0 {
			s.supervisor.AddLog("SUCCESS", fmt.Sprintf("Ping completed for %d nodes (URL-Test via Sing-box: %d, TCP fallback: %d)", len(targetNodes), urlTestCount, tcpCount))
		} else {
			s.supervisor.AddLog("WARN", fmt.Sprintf("Ping completed for %d nodes via direct TCP (Sing-box Clash API on 127.0.0.1:9090 not ready)", len(targetNodes)))
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func (s *Server) handleSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		NodeID string `json:"node_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	s.settings.ActiveNodeID = req.NodeID
	s.saveToStorageLocked()
	// 切换必须用生成配置里的真实出站标签 (去重后的), 否则 Clash API 找不到重名节点;
	// handlePing 里已经是这么做的, handleSwitch 之前用的是原始 Tag
	tags := core.NodeTags(s.nodes)
	targetTag := tags[req.NodeID]
	if targetTag == "" {
		for _, n := range s.nodes {
			if n.ID == req.NodeID {
				targetTag = strings.TrimSpace(n.Tag)
				break
			}
		}
	}
	if targetTag == "" && req.NodeID != "" {
		targetTag = req.NodeID
	}
	settingsCopy := s.settings
	nodesCopy := make([]model.Node, len(s.nodes))
	copy(nodesCopy, s.nodes)
	groupsCopy := append([]model.OutboundGroup{}, s.groups...)
	s.mu.Unlock()

	switchedViaClash := false
	if s.supervisor != nil && targetTag != "" {
		switchedViaClash = s.supervisor.SwitchViaClash(targetTag)
	}

	if !switchedViaClash && s.supervisor != nil {
		if err := s.supervisor.ApplyConfigWithGroups(settingsCopy, nodesCopy, groupsCopy); err != nil {
			// 之前这里忽略错误还回 success:true, 前端以为切过去了, 实际核心还跑着旧配置
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"error":   err.Error(),
			})
			return
		}
	}

	if s.supervisor != nil {
		if switchedViaClash {
			s.supervisor.AddLog("SUCCESS", fmt.Sprintf("Switched active node to [%s] instantly via Clash API (1ms)", targetTag))
		} else {
			s.supervisor.AddLog("SUCCESS", fmt.Sprintf("Switched active node to %s (config applied)", req.NodeID))
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":     true,
		"active_node": req.NodeID,
		"via_clash":   switchedViaClash,
	})
}

func (s *Server) handleCoreRestart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	s.mu.RLock()
	nodes := make([]model.Node, len(s.nodes))
	copy(nodes, s.nodes)
	settings := s.settings
	s.mu.RUnlock()

	var err error
	if s.supervisor != nil {
		err = s.supervisor.ApplyConfigWithGroups(settings, nodes, s.groups)
	}

	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"error":   err.Error(),
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"message": "Sing-box 核心已成功重启/启动",
		"running": s.supervisor != nil && s.supervisor.IsRunning(),
	})
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		URL     string `json:"url"`
		Content string `json:"content"`
		Name    string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	rawContent := req.Content
	if req.URL != "" && rawContent == "" {
		bodyBytes, err := fetchSubscription(req.URL)
		if err != nil {
			http.Error(w, "Download failed: "+err.Error(), http.StatusBadGateway)
			return
		}
		rawContent = string(bodyBytes)
	}

	if rawContent == "" {
		http.Error(w, "No subscription content or URL provided", http.StatusBadRequest)
		return
	}

	parsedNodes, err := parser.ParseSubscriptionContent(rawContent)
	if err != nil || len(parsedNodes) == 0 {
		http.Error(w, "No valid proxy nodes found in content", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	nowStr := time.Now().Format("2006-01-02 15:04:05")
	added, kept, removed := 0, 0, 0
	if req.URL != "" {
		// 同一订阅地址再次导入 = 更新订阅: 替换该订阅的节点而不是重复追加
		subIdx := -1
		for i, sub := range s.subscriptions {
			if sub.URL == req.URL {
				subIdx = i
				break
			}
		}
		if subIdx < 0 {
			subName := req.Name
			if subName == "" {
				subName = fmt.Sprintf("订阅源 %d", len(s.subscriptions)+1)
			}
			s.subscriptions = append(s.subscriptions, model.Subscription{
				ID:   fmt.Sprintf("sub-%d", time.Now().UnixNano()/1e6),
				Name: subName,
				URL:  req.URL,
			})
			subIdx = len(s.subscriptions) - 1
		} else if req.Name != "" {
			s.subscriptions[subIdx].Name = req.Name
		}
		added, kept, removed = s.replaceSubscriptionNodesLocked(s.subscriptions[subIdx].ID, parsedNodes)
		s.subscriptions[subIdx].UpdatedAt = nowStr
		s.subscriptions[subIdx].NodeCount = added + kept
	} else {
		// 文本导入: 与已有节点 (同协议/地址/端口/凭据) 重复的跳过
		existing := map[string]bool{}
		for _, n := range s.nodes {
			existing[nodeConnKey(n)] = true
		}
		base := time.Now().UnixNano() / 1e6
		for i := range parsedNodes {
			if existing[nodeConnKey(parsedNodes[i])] {
				continue
			}
			existing[nodeConnKey(parsedNodes[i])] = true
			parsedNodes[i].ID = fmt.Sprintf("node-%d-%d", base, i+1)
			parsedNodes[i].Tag = strings.TrimSpace(parsedNodes[i].Tag)
			if parsedNodes[i].Tag == "" {
				parsedNodes[i].Tag = fmt.Sprintf("%s:%d", parsedNodes[i].Server, parsedNodes[i].Port)
			}
			s.nodes = append(s.nodes, parsedNodes[i])
			added++
		}
	}

	if s.settings.ActiveNodeID == "" && len(s.nodes) > 0 {
		s.settings.ActiveNodeID = s.nodes[0].ID
	}
	s.saveToStorageLocked()
	s.mu.Unlock()

	if s.supervisor != nil {
		s.mu.RLock()
		_ = s.supervisor.ApplyConfigWithGroups(s.settings, s.nodes, s.groups)
		s.supervisor.AddLog("SUCCESS", fmt.Sprintf("Imported nodes: %d new, %d updated, %d removed", added, kept, removed))
		s.mu.RUnlock()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"imported": added,
		"updated":  kept,
		"removed":  removed,
		"total":    len(s.nodes),
	})
}

func (s *Server) handleDeleteNode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID  string   `json:"id"`
		IDs []string `json:"ids"` // 批量删除
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.ID == "" {
		req.ID = r.URL.Query().Get("id")
	}

	ids := map[string]bool{}
	for _, id := range append(req.IDs, req.ID) {
		if id != "" {
			ids[id] = true
		}
	}
	s.mu.Lock()
	s.removeNodesLocked(func(n model.Node) bool { return ids[n.ID] })
	s.saveToStorageLocked()
	s.mu.Unlock()

	if s.supervisor != nil {
		s.mu.RLock()
		_ = s.supervisor.ApplyConfigWithGroups(s.settings, s.nodes, s.groups)
		s.supervisor.AddLog("INFO", fmt.Sprintf("%d node(s) removed", len(ids)))
		s.mu.RUnlock()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
}

func (s *Server) handleSubscriptions(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.subscriptions)
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	logs := []string{}
	if s.supervisor != nil {
		logs = s.supervisor.GetLogs()
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"logs": logs})
}

func (s *Server) handleCoreCheck(w http.ResponseWriter, r *http.Request) {
	coreType := r.URL.Query().Get("core")
	if coreType == "" {
		coreType = "sing-box"
	}
	proxy := r.URL.Query().Get("proxy")

	current := s.currentCoreVersion()
	release, err := s.updater.CheckLatestRelease(coreType, proxy)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"current_version": current,
			"latest_version":  "",
			"has_update":      false,
			"download_url":    updater.ApplyProxy("https://github.com/"+updater.CoreRepo+"/releases/latest", proxy),
			"proxy_used":      proxy,
			"note":            "检测最新版本失败: " + err.Error(),
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"current_version": current,
		"latest_version":  release.Version,
		"has_update":      current == "" || updater.NormalizeVersion(current) != updater.NormalizeVersion(release.Version),
		"download_url":    release.DownloadURL,
		"asset_name":      release.AssetName,
		"proxy_used":      proxy,
	})
}

// copyFile 跨文件系统复制文件 (路由器上 /tmp 是 tmpfs, /usr/bin 在闪存 overlay 上,
// os.Rename 跨盘会报 EXDEV, 所以升级换二进制必须用复制 + 同目录原子替换)
func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func (s *Server) handleCoreUpgrade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Core  string `json:"core"`
		Proxy string `json:"proxy"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Core == "" {
		req.Core = "sing-box"
	}

	w.Header().Set("Content-Type", "application/json")
	fail := func(msg string) {
		if s.supervisor != nil {
			s.supervisor.AddLog("ERROR", msg)
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"message": msg,
			"status":  "failed",
		})
	}
	if s.supervisor == nil {
		fail("内核管理器未初始化")
		return
	}

	// 1. 查最新版; 已是最新就直接返回, 不用下载
	oldVersion := s.currentCoreVersion()
	release, err := s.updater.CheckLatestRelease(req.Core, req.Proxy)
	if err != nil {
		fail("检测最新版本失败: " + err.Error())
		return
	}
	if oldVersion != "" && updater.NormalizeVersion(oldVersion) == updater.NormalizeVersion(release.Version) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success":         true,
			"message":         "已是最新版本 " + release.Version,
			"status":          "up_to_date",
			"current_version": release.Version,
			"latest_version":  release.Version,
		})
		return
	}

	// 2. 下载并校验新二进制 (版本不对直接失败, 不动现有的)
	s.supervisor.AddLog("INFO", fmt.Sprintf("开始升级内核 %s -> %s (下载: %s)", oldVersion, release.Version, release.AssetName))
	workDir := "/tmp/aerowrt-upgrade"
	newBin, err := s.updater.DownloadReleaseBinary(release, workDir)
	if err != nil {
		fail("下载/校验新内核失败: " + err.Error())
		return
	}
	defer os.RemoveAll(workDir)

	// 3. 停核心, 备份旧二进制, 同目录复制替换 (跨盘不能 Rename)
	binPath := s.supervisor.BinPath()
	bakPath := binPath + ".bak"
	wasRunning := s.supervisor.IsRunning()
	s.supervisor.Stop()
	if _, err := os.Stat(binPath); err == nil {
		if err := copyFile(binPath, bakPath, 0755); err != nil {
			if wasRunning {
				_ = s.supervisor.Start()
			}
			fail("备份旧内核失败: " + err.Error())
			return
		}
	}
	tmpPath := binPath + ".new"
	if err := copyFile(newBin, tmpPath, 0755); err != nil {
		if wasRunning {
			_ = s.supervisor.Start()
		}
		fail("写入新内核失败: " + err.Error())
		return
	}
	if err := os.Rename(tmpPath, binPath); err != nil {
		_ = os.Remove(tmpPath)
		if wasRunning {
			_ = s.supervisor.Start()
		}
		fail("替换内核失败: " + err.Error())
		return
	}
	_ = os.Chmod(binPath, 0755)

	// 4. 校验换上去的版本; 不对就回滚旧二进制并重启
	newVersion := s.supervisor.Version()
	if newVersion == "" || updater.NormalizeVersion(newVersion) != updater.NormalizeVersion(release.Version) {
		_ = os.Remove(binPath)
		if _, err := os.Stat(bakPath); err == nil {
			_ = copyFile(bakPath, binPath, 0755)
		}
		if wasRunning {
			_ = s.supervisor.Start()
		}
		fail(fmt.Sprintf("新内核版本校验失败 (期望 %s, 实际 %s), 已回滚旧内核", release.Version, newVersion))
		return
	}
	_ = os.Remove(bakPath)

	// 5. 之前在跑就拉起来
	if wasRunning {
		if err := s.supervisor.Start(); err != nil {
			fail(fmt.Sprintf("内核已升级到 %s, 但核心启动失败: %v", newVersion, err))
			return
		}
	}
	s.supervisor.AddLog("SUCCESS", fmt.Sprintf("内核已升级 %s -> %s", oldVersion, newVersion))
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":         true,
		"message":         fmt.Sprintf("内核已升级到 %s", newVersion),
		"status":          "upgraded",
		"old_version":     oldVersion,
		"current_version": newVersion,
		"latest_version":  release.Version,
	})
}

func (s *Server) GetNodes() []model.Node {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make([]model.Node, len(s.nodes))
	copy(res, s.nodes)
	return res
}

func (s *Server) GetSettings() model.SystemSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodGet {
		s.mu.RLock()
		defer s.mu.RUnlock()
		// 密码哈希绝不回显给前端: 只告诉前端是否已设密码
		safe := s.settings
		safe.ConsolePasswordHash = ""
		safe.TsAuthKey = "" // auth key 不回显
		safe.AcmeDnsToken = ""
		out := map[string]interface{}{}
		b, _ := json.Marshal(safe)
		_ = json.Unmarshal(b, &out)
		out["console_password_set"] = strings.TrimSpace(s.settings.ConsolePasswordHash) != ""
		out["ts_auth_key_set"] = strings.TrimSpace(s.settings.TsAuthKey) != ""
		out["acme_dns_token_set"] = strings.TrimSpace(s.settings.AcmeDnsToken) != ""
		json.NewEncoder(w).Encode(out)
		return
	}

	if r.Method != http.MethodPost && r.Method != http.MethodPut {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req model.SystemSettings
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	// ADG 上游端口不能用 53: OpenWrt 的 dnsmasq 已占用 53, 抢了会让全网 DNS 起不来
	if req.AdgPort == 53 {
		http.Error(w, "AdGuard 上游端口不能用 53 (已被 dnsmasq 占用), 请用 5353", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	if req.RoutingMode != "" {
		s.settings.RoutingMode = req.RoutingMode
	}
	if req.MosDNSPort > 0 {
		s.settings.MosDNSPort = req.MosDNSPort
	}
	if req.TestURL != "" {
		trimmed := strings.TrimSpace(req.TestURL)
		// 仅接受 http/https URL；其他无用字符（如终端高亮码、@url: 前缀、反引号包裹）一律拒绝
		if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") {
			s.settings.TestURL = pinger.NormalizeTestURL(trimmed)
			if s.pinger != nil {
				s.pinger.TestURL = s.settings.TestURL
			}
		}
	}
	if req.StrategyMode != "" {
		s.settings.StrategyMode = req.StrategyMode
	}
	if req.UrlTestIntervalMins > 0 {
		s.settings.UrlTestIntervalMins = req.UrlTestIntervalMins
	}
	// DNSMode：仅接受三种合法值，避免误写导致 generator 行为未定义
	switch req.DNSMode {
	case model.DNSModeMosDNS, model.DNSModeSmart, model.DNSModeCustom:
		s.settings.DNSMode = req.DNSMode
	}
	s.settings.AutoUpdateSubHours = req.AutoUpdateSubHours
	s.settings.CustomDnsServers = req.CustomDnsServers
	s.settings.DirectDomains = req.DirectDomains
	s.settings.ProxyDomains = req.ProxyDomains
	s.settings.DirectIPs = req.DirectIPs
	s.settings.ProxyIPs = req.ProxyIPs
	s.settings.DeviceDirectIPs = req.DeviceDirectIPs
	s.settings.DeviceProxyIPs = req.DeviceProxyIPs
	s.settings.HostsEntries = req.HostsEntries
	s.settings.RemoteRuleSets = req.RemoteRuleSets
	s.settings.BtDirect = req.BtDirect
	s.settings.QuicReject = req.QuicReject
	s.settings.ProxyIPv6 = req.ProxyIPv6
	s.settings.TsEnabled = req.TsEnabled
	if req.TsAuthKey != "" {
		s.settings.TsAuthKey = req.TsAuthKey // 空=不修改 (前端不回显已存 key)
	}
	s.settings.TsHostname = req.TsHostname
	s.settings.TsControlURL = req.TsControlURL
	s.settings.TsAdvertiseRoutes = req.TsAdvertiseRoutes
	s.settings.TsAdvertiseExitNode = req.TsAdvertiseExitNode
	s.settings.TsAcceptRoutes = req.TsAcceptRoutes
	s.settings.TsExitNode = req.TsExitNode
	s.settings.AcmeEnabled = req.AcmeEnabled
	s.settings.AcmeDomain = req.AcmeDomain
	s.settings.AcmeEmail = req.AcmeEmail
	if req.AcmeDnsToken != "" {
		s.settings.AcmeDnsToken = req.AcmeDnsToken
	}
	// 可选 DNS 功能开关: 布尔值直接覆盖 (关闭即恢复旧行为)
	s.settings.DnsOptimisticCache = req.DnsOptimisticCache
	s.settings.FakeIP = req.FakeIP
	s.settings.AdBlock = req.AdBlock
	s.settings.AdBlockSources = req.AdBlockSources
	s.settings.AdBlockCustomDomains = req.AdBlockCustomDomains
	s.settings.BlockType65 = req.BlockType65
	s.settings.BlockDoH = req.BlockDoH
	s.settings.BlockDoT = req.BlockDoT
	s.settings.DNSHijack = req.DNSHijack
	// 内核级 CN 绕过写死常开: 请求里的旧字段忽略, 恒存 true
	cnBypassOn := true
	s.settings.KernelCNBypass = &cnBypassOn
	s.settings.SidecarFallback = req.SidecarFallback
	// 原生单核模式下 xray 不启用: 回退关时一并清 xray_core, 不留残留状态
	s.settings.XrayCore = req.XrayCore && req.SidecarFallback
	if req.InboundMode == "tproxy" || req.InboundMode == "tun" {
		s.settings.InboundMode = req.InboundMode
	}
	s.settings.TunStack = req.TunStack
	s.settings.TunMTU = req.TunMTU
	// ADG 上游端口: 0 为关闭; 负数当 0 处理
	if req.AdgPort < 0 {
		req.AdgPort = 0
	}
	s.settings.AdgPort = req.AdgPort
	// DoT 入口端口: 0 为关闭; 负数当 0 处理; 不能与 dnsmasq(53)、MosDNS 监听端口、ADG 上游端口冲突
	if req.DotPort < 0 {
		req.DotPort = 0
	}
	mosPort := s.settings.MosDNSPort
	if mosPort <= 0 {
		mosPort = 5335
	}
	if req.DotPort == 53 || req.DotPort == mosPort || (req.DotPort > 0 && req.DotPort == s.settings.AdgPort) {
		s.mu.Unlock()
		http.Error(w, "DoT 入口端口不能用 53 / MosDNS 监听端口 / ADG 上游端口, 请换一个 (如 8853)", http.StatusBadRequest)
		return
	}
	s.settings.DotPort = req.DotPort
	s.settings.DotTLS = req.DotTLS
	// DoT 服务打开但入口端口没填时, 自动用 8853 (DoT 服务转发到 127.0.0.1:DotPort,
	// 入口端口为 0 会导致服务起不来); 8853 与现有端口冲突时不自动设, 请用户手动填
	if s.settings.DotTLS && s.settings.DotPort == 0 {
		if 8853 != mosPort && 8853 != s.settings.AdgPort {
			s.settings.DotPort = 8853
			log.Printf("[DoT] DoT 服务已开启, 入口端口自动设为 8853")
		} else {
			log.Printf("[DoT] DoT 服务已开启, 但 8853 与现有端口冲突, 请手动设置 DoT 入口端口")
		}
	}
	// 本机服务端口: 字符串直接覆盖, 空表示没有自定义端口
	s.settings.LocalServicePorts = req.LocalServicePorts

	s.saveToStorageLocked()

	settingsCopy := s.settings
	nodesCopy := make([]model.Node, len(s.nodes))
	copy(nodesCopy, s.nodes)
	s.mu.Unlock()

	if s.supervisor != nil {
		go func() {
			// 广告拦截刚打开且规则集文件还没下好时, 先下载再应用配置, 否则这次重载里拦截规则是缺失的;
			// 下载失败也不阻塞配置应用, 后台维护循环会继续重试。
			if settingsCopy.AdBlock && s.rulesDir != "" {
				if changed, err := s.updater.EnsureAdBlockRuleSet(s.rulesDir, ""); err != nil {
					s.supervisor.AddLog("WARN", fmt.Sprintf("Ad-block rule-set download failed, retrying later: %v", err))
				} else if changed {
					s.supervisor.AddLog("SUCCESS", "Ad-block rule-set downloaded")
				}
				if changed, err := s.updater.EnsureCustomAdBlockRuleSets(s.rulesDir, settingsCopy.AdBlockSources, ""); err != nil {
					s.supervisor.AddLog("WARN", fmt.Sprintf("Custom ad-block sources failed, retrying later: %v", err))
				} else if changed {
					s.supervisor.AddLog("SUCCESS", "Custom ad-block rule-sets downloaded")
				}
			}
			if len(settingsCopy.RemoteRuleSets) > 0 && s.rulesDir != "" {
				if changed, err := s.updater.EnsureCustomAdBlockRuleSets(s.rulesDir, core.RemoteRuleSetURLs(settingsCopy.RemoteRuleSets), ""); err != nil {
					s.supervisor.AddLog("WARN", fmt.Sprintf("Remote rule-sets failed, retrying later: %v", err))
				} else if changed {
					s.supervisor.AddLog("SUCCESS", "Remote rule-sets downloaded")
				}
			}
			if err := s.supervisor.ApplyConfigWithGroups(settingsCopy, nodesCopy, s.groups); err != nil {
				s.supervisor.AddLog("ERROR", fmt.Sprintf("Failed to apply new settings: %v", err))
			} else {
				s.supervisor.AddLog("SUCCESS", fmt.Sprintf("Settings updated & config reloaded (Mode: %s, Strategy: %s)", settingsCopy.RoutingMode, settingsCopy.StrategyMode))
			}
			// 配置应用后同步 DoT 服务状态 (开关/入口端口变化时启动或停止)
			s.SyncDotServer()
		}()
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":  true,
		"settings": settingsCopy,
	})
}

func (s *Server) handleNodeChain(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		NodeID      string `json:"node_id"`
		ChainNodeID string `json:"chain_node_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	if req.NodeID == "" {
		http.Error(w, "node_id is required", http.StatusBadRequest)
		return
	}

	if req.ChainNodeID == req.NodeID {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"error":   "不能将自身设置为前置跳板代理",
		})
		return
	}

	s.mu.Lock()
	var targetIdx = -1
	chainMap := make(map[string]string)
	for i, n := range s.nodes {
		if n.ID == req.NodeID {
			targetIdx = i
		}
		chainMap[n.ID] = n.ChainNode
	}

	if targetIdx == -1 {
		s.mu.Unlock()
		http.Error(w, "Target node not found", http.StatusNotFound)
		return
	}

	// 如果指定了前置跳板节点，检查循环依赖
	if req.ChainNodeID != "" {
		foundParent := false
		for _, n := range s.nodes {
			if n.ID == req.ChainNodeID {
				foundParent = true
				break
			}
		}
		if !foundParent {
			s.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"error":   "指定的跳板节点不存在",
			})
			return
		}

		// 环路检测
		curr := req.ChainNodeID
		chainMap[req.NodeID] = req.ChainNodeID
		visited := make(map[string]bool)
		for curr != "" {
			if curr == req.NodeID || visited[curr] {
				s.mu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]interface{}{
					"success": false,
					"error":   "检测到循环代理链依赖！无法将该节点设为前置跳板。",
				})
				return
			}
			visited[curr] = true
			curr = chainMap[curr]
		}
	}

	s.nodes[targetIdx].ChainNode = req.ChainNodeID
	s.saveToStorageLocked()

	settingsCopy := s.settings
	nodesCopy := make([]model.Node, len(s.nodes))
	copy(nodesCopy, s.nodes)
	targetNode := s.nodes[targetIdx]
	s.mu.Unlock()

	if s.supervisor != nil {
		go func() {
			_ = s.supervisor.ApplyConfigWithGroups(settingsCopy, nodesCopy, s.groups)
			action := "cleared"
			if req.ChainNodeID != "" {
				action = fmt.Sprintf("set to %s", req.ChainNodeID)
			}
			s.supervisor.AddLog("SUCCESS", fmt.Sprintf("Node [%s] chain detour %s", targetNode.Tag, action))
		}()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"node":    targetNode,
	})
}

func (s *Server) handleNodeAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var node model.Node
	if err := json.NewDecoder(r.Body).Decode(&node); err != nil {
		http.Error(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}

	if node.Server == "" || node.Port <= 0 || node.Protocol == "" {
		http.Error(w, "Server, Port, and Protocol are required", http.StatusBadRequest)
		return
	}

	node.SubID = ""
	normalizeEditedNode(&node)
	node.Tag = strings.TrimSpace(node.Tag)
	if node.Tag == "" {
		node.Tag = fmt.Sprintf("%s-%s:%d", node.Protocol, node.Server, node.Port)
	}
	if node.ID == "" {
		node.ID = fmt.Sprintf("node-manual-%d", time.Now().UnixNano()/1e6)
	}

	s.mu.Lock()
	s.nodes = append(s.nodes, node)
	if s.settings.ActiveNodeID == "" {
		s.settings.ActiveNodeID = node.ID
	}
	s.saveToStorageLocked()

	settingsCopy := s.settings
	nodesCopy := make([]model.Node, len(s.nodes))
	copy(nodesCopy, s.nodes)
	s.mu.Unlock()

	if s.supervisor != nil {
		go func() {
			_ = s.supervisor.ApplyConfigWithGroups(settingsCopy, nodesCopy, s.groups)
			s.supervisor.AddLog("SUCCESS", fmt.Sprintf("Manual node [%s] added", node.Tag))
		}()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"node":    node,
	})
}

func (s *Server) handleNodeEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var probe struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		http.Error(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if probe.ID == "" {
		http.Error(w, "node id is required", http.StatusBadRequest)
		return
	}
	node := model.Node{ID: probe.ID}

	s.mu.Lock()
	idx := -1
	for i, n := range s.nodes {
		if n.ID == node.ID {
			idx = i
			break
		}
	}
	if idx == -1 {
		s.mu.Unlock()
		http.Error(w, "Node not found", http.StatusNotFound)
		return
	}

	// 在原节点基础上合并: 请求里没带的字段 (订阅来源、混淆参数等) 保持原值
	node = s.nodes[idx]
	if err := json.Unmarshal(body, &node); err != nil {
		s.mu.Unlock()
		http.Error(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	node.ID = s.nodes[idx].ID
	node.SubID = s.nodes[idx].SubID
	node.Server = strings.TrimSpace(node.Server)
	if node.Server == "" || node.Port <= 0 || node.Port > 65535 {
		s.mu.Unlock()
		http.Error(w, "Server and a valid Port are required", http.StatusBadRequest)
		return
	}
	normalizeEditedNode(&node)
	node.DelayMs = s.nodes[idx].DelayMs
	if node.Tag == "" {
		node.Tag = s.nodes[idx].Tag
	}
	s.nodes[idx] = node
	s.saveToStorageLocked()

	settingsCopy := s.settings
	nodesCopy := make([]model.Node, len(s.nodes))
	copy(nodesCopy, s.nodes)
	s.mu.Unlock()

	if s.supervisor != nil {
		go func() {
			_ = s.supervisor.ApplyConfigWithGroups(settingsCopy, nodesCopy, s.groups)
			s.supervisor.AddLog("SUCCESS", fmt.Sprintf("Node [%s] updated", node.Tag))
		}()
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"node":    node,
	})
}

// handleGroups：GET 返回当前出站分组列表；POST 创建或覆盖一个分组
func (s *Server) handleGroups(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodGet {
		s.mu.RLock()
		defer s.mu.RUnlock()
		json.NewEncoder(w).Encode(s.groups)
		return
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		var req model.OutboundGroup
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON: "+err.Error(), http.StatusBadRequest)
			return
		}
		req.Tag = strings.TrimSpace(req.Tag)
		if req.Tag == "" {
			http.Error(w, "tag is required", http.StatusBadRequest)
			return
		}
		if req.Type == "" {
			req.Type = model.GroupTypeUrlTest
		}
		if req.Interval <= 0 {
			req.Interval = 300
		}
		if req.Tolerance <= 0 {
			req.Tolerance = 50
		}
		if req.ID == "" {
			req.ID = fmt.Sprintf("group-%d", time.Now().Unix())
		}
		s.mu.Lock()
		replaced := false
		for i, g := range s.groups {
			if g.ID == req.ID || g.Tag == req.Tag {
				s.groups[i] = req
				replaced = true
				break
			}
		}
		if !replaced {
			s.groups = append(s.groups, req)
		}
		s.saveToStorageLocked()
		settingsCopy := s.settings
		nodesCopy := make([]model.Node, len(s.nodes))
		copy(nodesCopy, s.nodes)
		s.mu.Unlock()
		if s.supervisor != nil {
			go func() {
				_ = s.supervisor.ApplyConfigWithGroups(settingsCopy, nodesCopy, s.groups)
				s.supervisor.AddLog("SUCCESS", "Outbound group ["+req.Tag+"] saved")
			}()
		}
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true, "group": req})
		return
	}
	http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
}

// handleDeleteGroup：POST {"id": "..."} 或 {"tag": "..."} 删除一个分组
func (s *Server) handleDeleteGroup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID  string `json:"id"`
		Tag string `json:"tag"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.ID == "" {
		req.ID = r.URL.Query().Get("id")
	}
	if req.ID == "" && req.Tag == "" {
		http.Error(w, "id or tag is required", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	newGroups := make([]model.OutboundGroup, 0, len(s.groups))
	found := false
	var removedTag string
	for _, g := range s.groups {
		if g.ID == req.ID || (req.Tag != "" && g.Tag == req.Tag) {
			found = true
			removedTag = g.Tag
			continue
		}
		newGroups = append(newGroups, g)
	}
	s.groups = newGroups
	s.saveToStorageLocked()
	settingsCopy := s.settings
	nodesCopy := make([]model.Node, len(s.nodes))
	copy(nodesCopy, s.nodes)
	s.mu.Unlock()

	if s.supervisor != nil && found {
		go func() {
			_ = s.supervisor.ApplyConfigWithGroups(settingsCopy, nodesCopy, s.groups)
			s.supervisor.AddLog("INFO", "Outbound group ["+removedTag+"] removed")
		}()
	}

	w.Header().Set("Content-Type", "application/json")
	if !found {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": "group not found"})
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID              string `json:"id"`
		URL             string `json:"url"`
		AlsoDeleteNodes bool   `json:"also_delete_nodes"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.ID == "" {
		req.ID = r.URL.Query().Get("id")
	}
	if req.ID == "" && req.URL == "" {
		http.Error(w, "id or url is required", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	var removedSub *model.Subscription
	newSubs := make([]model.Subscription, 0, len(s.subscriptions))
	for _, sub := range s.subscriptions {
		if sub.ID == req.ID || (req.URL != "" && sub.URL == req.URL) {
			cp := sub
			removedSub = &cp
			continue
		}
		newSubs = append(newSubs, sub)
	}
	s.subscriptions = newSubs

	// 可选：级联删除该订阅源导入的所有节点（节点 tag 没有保存订阅来源信息，仅通过 URL 关联不可靠）
	// 保守策略：默认仅删除订阅记录不级联节点，前端通过 also_delete_nodes=true 显式触发
	deletedNodeCount := 0
	if removedSub != nil && req.AlsoDeleteNodes {
		subID := removedSub.ID
		deletedNodeCount = s.removeNodesLocked(func(n model.Node) bool { return n.SubID == subID })
	} else if removedSub != nil {
		// 节点保留, 转为手动节点
		for i := range s.nodes {
			if s.nodes[i].SubID == removedSub.ID {
				s.nodes[i].SubID = ""
			}
		}
	}
	settingsCopy, nodesCopy, groupsCopy := s.settings, append([]model.Node(nil), s.nodes...), append([]model.OutboundGroup(nil), s.groups...)
	s.saveToStorageLocked()
	s.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if removedSub == nil {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"error":   "subscription not found",
		})
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":       true,
		"removed_id":    removedSub.ID,
		"removed_url":   removedSub.URL,
		"deleted_nodes": deletedNodeCount,
	})
	if deletedNodeCount > 0 && s.supervisor != nil {
		go func() { _ = s.supervisor.ApplyConfigWithGroups(settingsCopy, nodesCopy, groupsCopy) }()
	}
}

func (s *Server) StartAutoUpdateWorker(stopCh <-chan struct{}) {
	ticker := time.NewTicker(30 * time.Minute)
	go func() {
		for {
			select {
			case <-stopCh:
				ticker.Stop()
				return
			case <-ticker.C:
				s.autoUpdateSubscriptions()
			}
		}
	}()
}

func (s *Server) autoUpdateSubscriptions() {
	s.mu.RLock()
	hours := s.settings.AutoUpdateSubHours
	subs := make([]model.Subscription, len(s.subscriptions))
	copy(subs, s.subscriptions)
	s.mu.RUnlock()

	if hours <= 0 || len(subs) == 0 {
		return
	}

	cutoff := time.Now().Add(-time.Duration(hours) * time.Hour)
	for _, sub := range subs {
		if sub.URL == "" {
			continue
		}
		updatedAt, err := time.Parse("2006-01-02 15:04:05", sub.UpdatedAt)
		if err == nil && updatedAt.After(cutoff) {
			continue
		}

		bodyBytes, err := fetchSubscription(sub.URL)
		if err != nil {
			log.Printf("[WARN] Cron: Subscription [%s] auto-update download failed: %v", sub.Name, err)
			continue
		}

		parsedNodes, err := parser.ParseSubscriptionContent(string(bodyBytes))
		if err != nil || len(parsedNodes) == 0 {
			continue
		}

		s.mu.Lock()
		nowStr := time.Now().Format("2006-01-02 15:04:05")
		added, kept, _ := s.replaceSubscriptionNodesLocked(sub.ID, parsedNodes)
		for si := range s.subscriptions {
			if s.subscriptions[si].ID == sub.ID {
				s.subscriptions[si].UpdatedAt = nowStr
				s.subscriptions[si].NodeCount = added + kept
				break
			}
		}
		s.saveToStorageLocked()
		settingsCopy, nodesCopy, groupsCopy := s.settings, append([]model.Node(nil), s.nodes...), append([]model.OutboundGroup(nil), s.groups...)
		s.mu.Unlock()
		if s.supervisor != nil {
			_ = s.supervisor.ApplyConfigWithGroups(settingsCopy, nodesCopy, groupsCopy)
		}

		if s.supervisor != nil {
			s.supervisor.AddLog("INFO", fmt.Sprintf("Cron: Subscription [%s] auto-updated (%d nodes)", sub.Name, len(parsedNodes)))
		}
	}
}

// GetGroups 返回自定义出站分组的副本
func (s *Server) GetGroups() []model.OutboundGroup {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]model.OutboundGroup{}, s.groups...)
}

// Reapply 用当前节点/分组/设置重新生成配置并重载核心 (规则集更新后调用)
func (s *Server) Reapply() error {
	s.mu.RLock()
	settings := s.settings
	nodes := append([]model.Node{}, s.nodes...)
	groups := append([]model.OutboundGroup{}, s.groups...)
	sup := s.supervisor
	s.mu.RUnlock()
	if sup == nil || len(nodes) == 0 {
		return nil
	}
	return sup.ApplyConfigWithGroups(settings, nodes, groups)
}

// Updater 暴露内部 updater 供后台任务使用
func (s *Server) Updater() *updater.Updater {
	return s.updater
}

// normalizeEditedNode 统一前端表单的取值: "tcp"/"none" 等占位值转为生成器使用的空值
func normalizeEditedNode(n *model.Node) {
	n.Tag = strings.TrimSpace(n.Tag)
	if n.Network == "tcp" || n.Network == "raw" {
		n.Network = ""
	}
	if n.Network == "splithttp" {
		n.Network = "xhttp"
	}
	if n.Security == "none" {
		n.Security = ""
	}
	if n.Protocol == model.ProtocolHysteria2 {
		n.Network = ""
		n.Security = "tls"
		// HY2 必需开跳过证书验证才通 (自签证书), 手动添加/编辑时也强制开, 避免漏勾就 x509 失败
		n.Insecure = true
	}
	if n.Security != "reality" {
		n.PublicKey, n.ShortID, n.SpiderX = "", "", ""
	}
	if n.Protocol != model.ProtocolHysteria2 {
		n.Obfs, n.ObfsPassword = "", ""
		n.ServerPorts, n.HopInterval, n.UpMbps, n.DownMbps = "", "", 0, 0
	}
	if n.Protocol == model.ProtocolSocks {
		n.Network, n.Security, n.SNI, n.Host, n.Path, n.Fingerprint = "", "", "", "", "", ""
		n.ALPN = nil
		n.Insecure = false
	} else {
		n.Username = ""
		n.DisableUDP = false
	}
	if n.Protocol == model.ProtocolTUIC || n.Protocol == model.ProtocolAnyTLS {
		n.Network = ""
		n.Security = "tls"
	}
	if n.Protocol != model.ProtocolTUIC {
		n.Congestion, n.UDPRelayMode, n.ZeroRTT = "", "", false
	}
	if n.Protocol == model.ProtocolWireGuard {
		n.Network, n.Security = "", ""
	} else {
		n.PrivateKey, n.PeerPublicKey, n.PreSharedKey, n.LocalAddress, n.MTU = "", "", "", "", 0
		n.Reserved = nil
	}
	if n.Protocol == model.ProtocolTsubasa {
		n.Network, n.Security, n.Host, n.Path, n.Fingerprint = "", "", "", "", ""
		n.ALPN = nil
		n.Insecure = false
		n.TsubasaTransport = strings.ToLower(strings.TrimSpace(n.TsubasaTransport))
		n.TsubasaObfs = strings.ToLower(strings.TrimSpace(n.TsubasaObfs))
		n.TsubasaLook = strings.ToLower(strings.TrimSpace(n.TsubasaLook))
		if n.TsubasaLook == "" {
			n.SNI = ""
		}
	} else {
		n.TsubasaTransport, n.TsubasaObfs, n.TsubasaLook, n.TsubasaHello = "", "", "", ""
		n.TsubasaIP, n.TsubasaAlso, n.TsubasaPorts, n.TsubasaVia = "", "", "", ""
	}
	alpn := n.ALPN[:0:0]
	for _, a := range n.ALPN {
		if a = strings.TrimSpace(a); a != "" {
			alpn = append(alpn, a)
		}
	}
	n.ALPN = alpn
}

// ========== 连接/流量统计 (Clash API 转发) ==========
// sing-box Clash API 只绑 127.0.0.1:9090, 控制台经这里转发, 不直接暴露。
// GET: 连接列表 (按流量降序, 最多 100 条) + 累计上下行; DELETE ?id= 关闭单条, 无 id 关闭全部。

type clashConnection struct {
	ID       string   `json:"id"`
	Upload   int64    `json:"upload"`
	Download int64    `json:"download"`
	Start    string   `json:"start"`
	Chains   []string `json:"chains"`
	Rule     string   `json:"rule"`
	Metadata struct {
		Network         string `json:"network"`
		Type            string `json:"type"`
		SourceIP        string `json:"sourceIP"`
		SourcePort      string `json:"sourcePort"`
		DestinationIP   string `json:"destinationIP"`
		DestinationPort string `json:"destinationPort"`
		Host            string `json:"host"`
	} `json:"metadata"`
}

func (s *Server) handleConnections(w http.ResponseWriter, r *http.Request) {
	client := &http.Client{Timeout: 3 * time.Second}
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodDelete {
		url := "http://127.0.0.1:9090/connections"
		if id := r.URL.Query().Get("id"); id != "" {
			url += "/" + id
		}
		req, _ := http.NewRequest(http.MethodDelete, url, nil)
		resp, err := client.Do(req)
		if err != nil {
			json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error()})
			return
		}
		resp.Body.Close()
		json.NewEncoder(w).Encode(map[string]interface{}{"success": true})
		return
	}
	resp, err := client.Get("http://127.0.0.1:9090/connections")
	if err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": "内核未运行或 Clash API 未就绪", "connections": []interface{}{}})
		return
	}
	defer resp.Body.Close()
	var raw struct {
		DownloadTotal int64             `json:"downloadTotal"`
		UploadTotal   int64             `json:"uploadTotal"`
		Connections   []clashConnection `json:"connections"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{"success": false, "error": err.Error(), "connections": []interface{}{}})
		return
	}
	sort.Slice(raw.Connections, func(i, j int) bool {
		return raw.Connections[i].Download+raw.Connections[i].Upload > raw.Connections[j].Download+raw.Connections[j].Upload
	})
	total := len(raw.Connections)
	if total > 100 {
		raw.Connections = raw.Connections[:100]
	}
	if raw.Connections == nil {
		raw.Connections = []clashConnection{}
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true, "download_total": raw.DownloadTotal, "upload_total": raw.UploadTotal,
		"total": total, "connections": raw.Connections,
	})
}
