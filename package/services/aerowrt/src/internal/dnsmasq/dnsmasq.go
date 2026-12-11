// Package dnsmasq 把本地 DNS 查询强制重定向到 AeroWrt (DNS 劫持)。
//
// 背景: 局域网设备默认把路由器 (dnsmasq, 10.10.10.1:53) 当 DNS, 而 TUN 的
// hijack-dns 只劫持“转发”流量 (发往外网 DNS 的查询), 发往路由器自身的查询
// 是 INPUT 流量, 不进 TUN, 所以 dnsmasq 的上游决定了本地 DNS 实际走哪。
// 若 dnsmasq 上游是运营商 DNS, AeroWrt 的 DNS 模式 (MosDNS/smart/custom)、
// 广告拦截、DNS 加固对局域网全部不生效; 切到 Smart DNS 也“不生效”。
//
// 做法 (可选开关 settings.DNSHijack, 默认关): AeroWrt 在 sing-box 里生成一个
// DNS 入口 (direct 入站, 127.0.0.1:5354), 路由规则把它劫持进 sing-box DNS
// (按当前 DNS 模式解析); 同时往 dnsmasq 的 confdir (/tmp/dnsmasq.d/aerowrt.conf)
// 写 server=127.0.0.1#5354 + no-resolv, 并重启 dnsmasq, 于是 dnsmasq 只把查询
// 发给 AeroWrt, 所有本地 DNS 强制走 AeroWrt。MosDNS 模式下
// dnsmasq -> AeroWrt -> MosDNS, 与 MosDNS 共存。
// 开关关闭或核心停止时删掉该文件并重启 dnsmasq, 恢复正常 DNS, 避免转发到
// 已死的 5354 端口导致全网断 DNS。文件内容不变时不重启 dnsmasq, 避免无故断一下 DNS。
package dnsmasq

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

// ForwardTag 为 dnsmasq 转发目标入站的 tag (sing-box 配置里引用)。
const ForwardTag = "dns-dnsmasq"

// ForwardPort 为 dnsmasq 转发目标端口 (AeroWrt sing-box DNS 入口, 仅监听 127.0.0.1)。
// 5354: 不与 53 (dnsmasq)、5335 (MosDNS)、5353 (mDNS/ADG 建议端口)、8853 (DoT) 冲突。
const ForwardPort = 5354

// ConfPath 为 dnsmasq 转发配置文件的兜底路径 (可在测试中覆盖)。
var ConfPath = "/tmp/dnsmasq.d/aerowrt.conf"

// ConfGlob 匹配 dnsmasq 实例的 confdir。注意: 新版 OpenWrt/ImmortalWrt 的 dnsmasq
// 每个实例有自己的 confdir (/tmp/dnsmasq.<cfgid>.d, 如 /tmp/dnsmasq.cfg01411c.d),
// 并不读 /tmp/dnsmasq.d。只写 /tmp/dnsmasq.d 时转发配置根本不生效。
// 所以写进所有已存在的实例 confdir, 都没有时才退回 ConfPath。
var ConfGlob = "/tmp/dnsmasq*.d"

const confName = "aerowrt.conf"

// confPaths 返回要写入/清理的全部转发配置文件路径。
func confPaths() []string {
	var out []string
	seen := map[string]bool{}
	if ConfGlob != "" {
		dirs, _ := filepath.Glob(ConfGlob)
		for _, d := range dirs {
			if st, err := os.Stat(d); err == nil && st.IsDir() {
				p := filepath.Join(d, confName)
				if !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
		}
	}
	if !seen[ConfPath] {
		out = append(out, ConfPath)
	}
	return out
}

// restartFunc 重启 dnsmasq (可在测试中覆盖为 no-op)。
var restartFunc = func() error {
	return exec.Command("/etc/init.d/dnsmasq", "restart").Run()
}

// confContent 返回要写入的转发配置。
func confContent() string {
	return "# AeroWrt DNS hijack: force all local DNS queries through AeroWrt (sing-box DNS).\n" +
		"# Managed by AeroWrt; do not edit. Removed automatically when AeroWrt stops.\n" +
		fmt.Sprintf("server=127.0.0.1#%d\n", ForwardPort) +
		"no-resolv\n" +
		// dnsmasq 原有的 server= (如指向已关闭的 MosDNS 127.0.0.1#5335) 仍会保留在列表里;
		// all-servers 让每个查询同时发给所有上游、取最先回来的, 死掉的旧上游不会拖住解析。
		"all-servers\n"
}

// EnsureForward 写入 dnsmasq 转发配置; 内容已正确时不做任何事 (不重启 dnsmasq)。
func EnsureForward() error {
	want := confContent()
	changed := false
	for _, p := range confPaths() {
		if cur, err := os.ReadFile(p); err == nil && string(cur) == want {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			return fmt.Errorf("create dnsmasq confdir: %w", err)
		}
		if err := os.WriteFile(p, []byte(want), 0644); err != nil {
			return fmt.Errorf("write dnsmasq forward conf: %w", err)
		}
		changed = true
	}
	if !changed {
		return nil
	}
	if err := restartFunc(); err != nil {
		return fmt.Errorf("restart dnsmasq: %w", err)
	}
	log.Printf("[INFO] dnsmasq DNS hijack enabled: forwarding to 127.0.0.1:%d", ForwardPort)
	return nil
}

// RemoveForward 删除所有转发配置并重启 dnsmasq; 文件都不存在时什么都不做。
func RemoveForward() error {
	removed := false
	for _, p := range confPaths() {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			continue
		}
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("remove dnsmasq forward conf: %w", err)
		}
		removed = true
	}
	if !removed {
		return nil
	}
	if err := restartFunc(); err != nil {
		return fmt.Errorf("restart dnsmasq: %w", err)
	}
	log.Printf("[INFO] dnsmasq DNS hijack disabled: forwarding removed")
	return nil
}
