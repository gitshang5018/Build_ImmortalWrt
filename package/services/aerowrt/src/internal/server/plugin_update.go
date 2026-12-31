package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"aerowrt/internal/updater"
)

// 插件在线更新: 查 gitshang5018/Build_ImmortalWrt 最新 aerowrt-* release,
// 按本机 arch 选 IPK, sha256 校验全过才装。校验来源优先 GitHub API 资产
// digest, 缺失时用 release 里的 sha256sums.txt; 两者都没有则拒绝安装。
// 安装由脱离进程的脚本执行: opkg 的 prerm 会停掉 aerowrt 自身服务,
// 本进程活不到装完, 状态落 /tmp 状态文件, 新进程起来后继续可查。

const (
	pluginRepo          = "gitshang5018/Build_ImmortalWrt"
	pluginReleasesAPI   = "https://api.github.com/repos/" + pluginRepo + "/releases?per_page=30"
	pluginDownloadPfx   = "https://github.com/" + pluginRepo + "/releases/download/"
	pluginMaxIPKSize    = int64(32 << 20)
	pluginStatusFile    = "/tmp/aerowrt-plugin-update.status"
	pluginLogFile       = "/tmp/aerowrt-plugin-update.log"
	pluginScriptFile    = "/tmp/aerowrt-plugin-update.sh"
	pluginStoreFile     = "/etc/aerowrt/store.json"
	pluginDirectWait    = 10 * time.Second
	pluginProxyWait     = 30 * time.Second
	pluginDownloadWait  = 180 * time.Second
)

type pluginRelease struct {
	Version     string `json:"version"`
	Tag         string `json:"tag"`
	ReleaseURL  string `json:"release_url"`
	PublishedAt string `json:"published_at"`
	AssetName   string `json:"asset_name"`
	DownloadURL string `json:"download_url"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	SumsURL     string `json:"-"`
}

type pluginUpdateState struct {
	Status        string `json:"status"` // idle/checking/downloading/verifying/installing/done/failed/up_to_date
	Message       string `json:"message"`
	FromVersion   string `json:"from_version,omitempty"`
	TargetVersion string `json:"target_version,omitempty"`
	BackupFile    string `json:"backup_file,omitempty"`
	UpdatedAt     string `json:"updated_at,omitempty"`
}

var pluginAssetRe = regexp.MustCompile(`^aerowrt_([0-9]+\.[0-9]+\.[0-9]+-[0-9]+)_([A-Za-z0-9_.-]+)\.ipk$`)

// parsePluginVersion 解析 "1.1.0-137" / "v1.1.0-137" / "1.1.0-r5" 为可比较的段
func parsePluginVersion(v string) ([]int, bool) {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return nil, false
	}
	base, rel := v, "0"
	if i := strings.LastIndex(v, "-"); i >= 0 {
		base, rel = v[:i], strings.TrimPrefix(v[i+1:], "r")
	}
	parts := strings.Split(base, ".")
	out := make([]int, 0, len(parts)+1)
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil, false
		}
		out = append(out, n)
	}
	n, err := strconv.Atoi(rel)
	if err != nil {
		return nil, false
	}
	return append(out, n), true
}

// comparePluginVersion 返回 -1/0/1; 任一无法解析时返回 0 且 ok=false
func comparePluginVersion(a, b string) (int, bool) {
	pa, oka := parsePluginVersion(a)
	pb, okb := parsePluginVersion(b)
	if !oka || !okb {
		return 0, false
	}
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1, true
			}
			return 1, true
		}
	}
	return 0, true
}

type ghReleaseJSON struct {
	TagName     string `json:"tag_name"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	Assets      []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
		Digest             string `json:"digest"`
	} `json:"assets"`
}

// selectPluginRelease 从 releases 列表里挑最新 aerowrt-* release 中匹配 arch 的 IPK
func selectPluginRelease(data []byte, arch string) (*pluginRelease, error) {
	var releases []ghReleaseJSON
	if err := json.Unmarshal(data, &releases); err != nil {
		return nil, fmt.Errorf("解析 release 列表失败: %w", err)
	}
	var best *pluginRelease
	for _, rel := range releases {
		if rel.Draft || rel.Prerelease || !strings.HasPrefix(rel.TagName, "aerowrt-") {
			continue
		}
		var sumsURL string
		for _, a := range rel.Assets {
			if a.Name == "sha256sums.txt" && strings.HasPrefix(a.BrowserDownloadURL, pluginDownloadPfx) {
				sumsURL = a.BrowserDownloadURL
			}
		}
		for _, a := range rel.Assets {
			m := pluginAssetRe.FindStringSubmatch(a.Name)
			if m == nil || m[2] != arch {
				continue
			}
			if !strings.HasPrefix(a.BrowserDownloadURL, pluginDownloadPfx) {
				continue
			}
			cand := &pluginRelease{
				Version:     m[1],
				Tag:         rel.TagName,
				ReleaseURL:  rel.HTMLURL,
				PublishedAt: rel.PublishedAt,
				AssetName:   a.Name,
				DownloadURL: a.BrowserDownloadURL,
				Size:        a.Size,
				SHA256:      strings.TrimPrefix(strings.ToLower(strings.TrimSpace(a.Digest)), "sha256:"),
				SumsURL:     sumsURL,
			}
			if best == nil {
				best = cand
				continue
			}
			if c, ok := comparePluginVersion(cand.Version, best.Version); ok && c > 0 {
				best = cand
			}
		}
	}
	if best == nil {
		return nil, fmt.Errorf("未找到架构 %s 的 aerowrt 更新包", arch)
	}
	if best.Size <= 0 || best.Size > pluginMaxIPKSize {
		return nil, fmt.Errorf("更新包大小异常: %d", best.Size)
	}
	return best, nil
}

// parseSHA256Sums 从 sha256sums.txt 内容里取指定文件名的校验值
func parseSHA256Sums(data []byte, name string) string {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			return strings.ToLower(fields[0])
		}
	}
	return ""
}

// parseOpkgArchitectures 解析 `opkg print-architecture` 输出, 取优先级最高的真实架构
func parseOpkgArchitectures(out string) string {
	best, bestPrio := "", -1
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[0] != "arch" {
			continue
		}
		arch := fields[1]
		if arch == "all" || arch == "noarch" {
			continue
		}
		prio, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		if prio > bestPrio {
			best, bestPrio = arch, prio
		}
	}
	return best
}

func mapRuntimeArch(goarch string) string {
	switch goarch {
	case "arm64":
		return "aarch64_cortex-a53"
	case "amd64":
		return "x86_64"
	case "arm":
		return "arm_cortex-a7_neon-vfpv4"
	case "mipsle":
		return "mipsel_24kc"
	default:
		return ""
	}
}

func detectPluginArch() string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "opkg", "print-architecture").Output(); err == nil {
		if arch := parseOpkgArchitectures(string(out)); arch != "" {
			return arch
		}
	}
	return mapRuntimeArch(runtime.GOARCH)
}

// parseOpkgVersion 从 `opkg status aerowrt` 或 `opkg list-installed aerowrt` 输出取版本
func parseOpkgVersion(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Version:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Version:"))
		}
		if strings.HasPrefix(line, "aerowrt - ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "aerowrt - "))
		}
	}
	return ""
}

func currentPluginVersion() string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "opkg", "status", "aerowrt").Output(); err == nil {
		if v := parseOpkgVersion(string(out)); v != "" {
			return v
		}
	}
	if out, err := exec.CommandContext(ctx, "opkg", "list-installed", "aerowrt").Output(); err == nil {
		return parseOpkgVersion(string(out))
	}
	return ""
}

// fetchWithFallback 直连失败改走本地 socks 代理, 与订阅下载同一套兜底;
// proxyPrefix 非空时最后再试 GitHub 代理前缀。校验始终严格, 不跳过证书。
func fetchWithFallback(rawURL, proxyPrefix string, maxSize int64, directWait, proxyWait time.Duration) ([]byte, error) {
	attempts := []struct {
		url    string
		client *http.Client
	}{
		{rawURL, &http.Client{Timeout: directWait}},
		{rawURL, socksHTTPClient(proxyWait)},
	}
	if p := strings.TrimSpace(proxyPrefix); p != "" && !strings.EqualFold(p, "direct") {
		proxied := updater.ApplyProxy(rawURL, p)
		attempts = append(attempts,
			struct {
				url    string
				client *http.Client
			}{proxied, &http.Client{Timeout: proxyWait}},
			struct {
				url    string
				client *http.Client
			}{proxied, socksHTTPClient(proxyWait)},
		)
	}
	var lastErr error
	for _, at := range attempts {
		body, err := fetchOnce(at.url, at.client, maxSize)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func socksHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:           socks5DialContext(subscriptionProxyAddr),
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
		},
	}
}

func fetchOnce(rawURL string, client *http.Client, maxSize int64) ([]byte, error) {
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "aerowrt-updater")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxSize {
		return nil, fmt.Errorf("响应超过大小上限 %d", maxSize)
	}
	return body, nil
}

func checkPluginUpdate(proxyPrefix string) (current, arch string, rel *pluginRelease, hasUpdate bool, err error) {
	current = currentPluginVersion()
	arch = detectPluginArch()
	if arch == "" {
		return current, arch, nil, false, fmt.Errorf("不支持的架构: %s", runtime.GOARCH)
	}
	data, err := fetchWithFallback(pluginReleasesAPI, "", 4<<20, pluginDirectWait, pluginProxyWait)
	if err != nil {
		return current, arch, nil, false, fmt.Errorf("查询最新版本失败: %w", err)
	}
	rel, err = selectPluginRelease(data, arch)
	if err != nil {
		return current, arch, nil, false, err
	}
	if current == "" {
		return current, arch, rel, true, nil
	}
	c, ok := comparePluginVersion(rel.Version, current)
	return current, arch, rel, ok && c > 0, nil
}

func (s *Server) setPluginState(st pluginUpdateState) {
	st.UpdatedAt = time.Now().Format(time.RFC3339)
	s.pluginMu.Lock()
	s.pluginState = st
	s.pluginMu.Unlock()
	if data, err := json.Marshal(st); err == nil {
		tmp := pluginStatusFile + ".tmp"
		if os.WriteFile(tmp, data, 0644) == nil {
			_ = os.Rename(tmp, pluginStatusFile)
		}
	}
	if s.supervisor != nil && st.Message != "" {
		level := "INFO"
		if st.Status == "failed" {
			level = "ERROR"
		} else if st.Status == "done" {
			level = "SUCCESS"
		}
		s.supervisor.AddLog(level, "插件在线更新: "+st.Message)
	}
}

func (s *Server) getPluginState() pluginUpdateState {
	s.pluginMu.Lock()
	st := s.pluginState
	s.pluginMu.Unlock()
	if st.Status != "" && st.Status != "idle" {
		return st
	}
	// 本进程重启后内存状态已丢, 读安装脚本落的状态文件
	if data, err := os.ReadFile(pluginStatusFile); err == nil {
		var fileState pluginUpdateState
		if json.Unmarshal(data, &fileState) == nil && fileState.Status != "" {
			return fileState
		}
	}
	return pluginUpdateState{Status: "idle"}
}

func pluginUpdateRunning(status string) bool {
	switch status {
	case "checking", "downloading", "verifying", "installing":
		return true
	}
	return false
}

func (s *Server) handlePluginCheck(w http.ResponseWriter, r *http.Request) {
	proxy := r.URL.Query().Get("proxy")
	current, arch, rel, hasUpdate, err := checkPluginUpdate(proxy)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success":         false,
			"current_version": current,
			"arch":            arch,
			"has_update":      false,
			"message":         err.Error(),
		})
		return
	}
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":         true,
		"current_version": current,
		"latest_version":  rel.Version,
		"has_update":      hasUpdate,
		"arch":            arch,
		"asset_name":      rel.AssetName,
		"size":            rel.Size,
		"release_url":     rel.ReleaseURL,
		"published_at":    rel.PublishedAt,
	})
}

func (s *Server) handlePluginUpdateStatus(w http.ResponseWriter, r *http.Request) {
	st := s.getPluginState()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success":         true,
		"status":          st.Status,
		"message":         st.Message,
		"from_version":    st.FromVersion,
		"target_version":  st.TargetVersion,
		"backup_file":     st.BackupFile,
		"current_version": currentPluginVersion(),
		"updated_at":      st.UpdatedAt,
	})
}

func (s *Server) handlePluginUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Proxy string `json:"proxy"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	w.Header().Set("Content-Type", "application/json")
	if pluginUpdateRunning(s.getPluginState().Status) {
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"status":  s.getPluginState().Status,
			"message": "更新正在进行中",
		})
		return
	}
	s.setPluginState(pluginUpdateState{Status: "checking", Message: "正在检查最新版本"})
	go s.runPluginUpdate(req.Proxy)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"success": true,
		"status":  "checking",
		"message": "更新已开始",
	})
}

func (s *Server) runPluginUpdate(proxyPrefix string) {
	fail := func(from, target, msg string) {
		s.setPluginState(pluginUpdateState{
			Status: "failed", Message: msg, FromVersion: from, TargetVersion: target,
		})
	}
	current, _, rel, hasUpdate, err := checkPluginUpdate(proxyPrefix)
	if err != nil {
		fail(current, "", err.Error())
		return
	}
	if !hasUpdate {
		s.setPluginState(pluginUpdateState{
			Status: "up_to_date", Message: "已是最新版本 " + rel.Version,
			FromVersion: current, TargetVersion: rel.Version,
		})
		return
	}

	// 下载 IPK
	s.setPluginState(pluginUpdateState{
		Status: "downloading", Message: "正在下载 " + rel.AssetName,
		FromVersion: current, TargetVersion: rel.Version,
	})
	ipkData, err := fetchWithFallback(rel.DownloadURL, proxyPrefix, pluginMaxIPKSize, pluginDownloadWait, pluginDownloadWait)
	if err != nil {
		fail(current, rel.Version, "下载更新包失败: "+err.Error())
		return
	}
	if int64(len(ipkData)) != rel.Size {
		fail(current, rel.Version, fmt.Sprintf("更新包大小不一致: 期望 %d, 实际 %d, 已取消安装", rel.Size, len(ipkData)))
		return
	}

	// 校验 sha256: API digest 优先, 缺失用 sha256sums.txt, 都没有拒绝安装
	s.setPluginState(pluginUpdateState{
		Status: "verifying", Message: "正在校验更新包",
		FromVersion: current, TargetVersion: rel.Version,
	})
	expect := rel.SHA256
	if expect == "" && rel.SumsURL != "" {
		if sums, err := fetchWithFallback(rel.SumsURL, proxyPrefix, 1<<20, pluginDirectWait, pluginProxyWait); err == nil {
			expect = parseSHA256Sums(sums, rel.AssetName)
		}
	}
	if expect == "" {
		fail(current, rel.Version, "无可用校验值, 已取消安装")
		return
	}
	sum := sha256.Sum256(ipkData)
	if hex.EncodeToString(sum[:]) != expect {
		fail(current, rel.Version, "更新包 sha256 校验失败, 已取消安装")
		return
	}

	ipkPath := filepath.Join("/tmp", rel.AssetName)
	if err := os.WriteFile(ipkPath, ipkData, 0644); err != nil {
		fail(current, rel.Version, "写入更新包失败: "+err.Error())
		return
	}

	// 备份配置并记录节点数, 安装脚本装后自检比对
	backupFile := ""
	nodeCount := 0
	if data, err := os.ReadFile(pluginStoreFile); err == nil {
		nodeCount = bytes.Count(data, []byte(`"id"`))
		backupFile = pluginStoreFile + ".bak-update-" + time.Now().Format("20060102150405")
		if err := os.WriteFile(backupFile, data, 0600); err != nil {
			fail(current, rel.Version, "备份配置失败: "+err.Error())
			return
		}
	}

	script := pluginInstallScript(ipkPath, rel.Version, backupFile, nodeCount)
	if err := os.WriteFile(pluginScriptFile, []byte(script), 0755); err != nil {
		fail(current, rel.Version, "写入安装脚本失败: "+err.Error())
		return
	}
	s.setPluginState(pluginUpdateState{
		Status: "installing", Message: "正在安装 " + rel.Version + ", 服务将重启",
		FromVersion: current, TargetVersion: rel.Version, BackupFile: backupFile,
	})
	logFile, err := os.OpenFile(pluginLogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		fail(current, rel.Version, "打开更新日志失败: "+err.Error())
		return
	}
	defer logFile.Close()
	cmd := exec.Command("sh", pluginScriptFile)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	// 脱离本进程会话: opkg prerm 停服务时安装脚本不能被一起带走
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		fail(current, rel.Version, "启动安装脚本失败: "+err.Error())
		return
	}
	_ = cmd.Process.Release()
}

// pluginInstallScript 生成脱离进程执行的安装脚本: 装包、等服务重启、
// 自检版本与节点数, 结果写状态文件。失败保留备份并给出回滚提示。
func pluginInstallScript(ipkPath, targetVersion, backupFile string, nodeCount int) string {
	return fmt.Sprintf(`#!/bin/sh
IPK=%s
TARGET=%s
BACKUP=%s
NODES_BEFORE=%d
STORE=%s
STATUS=%s
write_status() {
  printf '{"status":"%%s","message":"%%s","target_version":"%%s","backup_file":"%%s","updated_at":"%%s"}' \
    "$1" "$2" "$TARGET" "$BACKUP" "$(date '+%%Y-%%m-%%dT%%H:%%M:%%S%%z')" > "$STATUS.tmp" && mv "$STATUS.tmp" "$STATUS"
}
echo "=== plugin update to $TARGET $(date) ==="
write_status installing "正在安装 $TARGET, 服务将重启"
if ! opkg install --force-reinstall "$IPK"; then
  write_status failed "安装失败, 旧版本未动; 配置备份: $BACKUP"
  exit 1
fi
sleep 3
/etc/init.d/aerowrt enable >/dev/null 2>&1
if ! /etc/init.d/aerowrt status 2>/dev/null | grep -q running; then
  /etc/init.d/aerowrt restart
  sleep 3
fi
VER=$(opkg status aerowrt 2>/dev/null | sed -n 's/^Version: //p' | sed 's/-r/-/;s/ //g')
if [ "$VER" != "$TARGET" ]; then
  write_status failed "安装后版本异常: 期望 $TARGET, 实际 $VER; 配置备份: $BACKUP, 可手动重装旧版 IPK 回滚"
  exit 1
fi
if [ -f "$STORE" ]; then
  NODES_AFTER=$(grep -o '"id"' "$STORE" | wc -l)
  if [ "$NODES_AFTER" != "$NODES_BEFORE" ]; then
    write_status failed "安装后节点数变化: $NODES_BEFORE -> $NODES_AFTER; 配置备份: $BACKUP"
    exit 1
  fi
fi
if ! /etc/init.d/aerowrt status 2>/dev/null | grep -q running; then
  write_status failed "已升级到 $TARGET 但服务未运行; 配置备份: $BACKUP"
  exit 1
fi
write_status done "已升级到 $TARGET"
echo "=== plugin update done $TARGET ==="
`, shellQuote(ipkPath), shellQuote(targetVersion), shellQuote(backupFile), nodeCount,
		shellQuote(pluginStoreFile), shellQuote(pluginStatusFile))
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
