package updater

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 规则集镜像: jsDelivr 在国内可直连, 放在 GitHub raw 之前
var ruleSetSources = map[string][]string{
	"geoip-cn.srs": {
		"https://testingcf.jsdelivr.net/gh/SagerNet/sing-geoip@rule-set/geoip-cn.srs",
		"https://fastly.jsdelivr.net/gh/SagerNet/sing-geoip@rule-set/geoip-cn.srs",
		"https://raw.githubusercontent.com/SagerNet/sing-geoip/rule-set/geoip-cn.srs",
	},
	"geosite-cn.srs": {
		"https://testingcf.jsdelivr.net/gh/SagerNet/sing-geosite@rule-set/geosite-cn.srs",
		"https://fastly.jsdelivr.net/gh/SagerNet/sing-geosite@rule-set/geosite-cn.srs",
		"https://raw.githubusercontent.com/SagerNet/sing-geosite/rule-set/geosite-cn.srs",
	},
	// 供 MosDNS 分流使用的纯文本列表 (domain_set / ip_set 格式)
	"direct-list.txt": {
		"https://testingcf.jsdelivr.net/gh/Loyalsoldier/v2ray-rules-dat@release/direct-list.txt",
		"https://fastly.jsdelivr.net/gh/Loyalsoldier/v2ray-rules-dat@release/direct-list.txt",
		"https://raw.githubusercontent.com/Loyalsoldier/v2ray-rules-dat/release/direct-list.txt",
	},
	"cn-ip.txt": {
		"https://testingcf.jsdelivr.net/gh/Loyalsoldier/geoip@release/text/cn.txt",
		"https://fastly.jsdelivr.net/gh/Loyalsoldier/geoip@release/text/cn.txt",
		"https://raw.githubusercontent.com/Loyalsoldier/geoip/release/text/cn.txt",
	},
}

// 广告拦截规则集 (仅开启广告拦截时下载, 与 geoip/geosite-cn 分开, 避免所有安装都多下一份);
// 源站为 SagerNet sing-geosite 的 rule-set 分支, 与 geosite-cn 同源。
// 2026-12-11 实测 testingcf 镜像返回 200。
const AdBlockRuleSetName = "geosite-category-ads-all.srs"

var adBlockRuleSetSources = []string{
	"https://testingcf.jsdelivr.net/gh/SagerNet/sing-geosite@rule-set/geosite-category-ads-all.srs",
	"https://fastly.jsdelivr.net/gh/SagerNet/sing-geosite@rule-set/geosite-category-ads-all.srs",
	"https://raw.githubusercontent.com/SagerNet/sing-geosite/rule-set/geosite-category-ads-all.srs",
}

// EnsureAdBlockRuleSet 确保 dir 下存在广告拦截规则集, 返回是否有文件被新增或更新。
// 已存在且未过期 (7 天) 时直接返回 false; 校验与原子替换逻辑与 downloadRuleSet 共用。
func (u *Updater) EnsureAdBlockRuleSet(dir, proxy string) (bool, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return false, err
	}
	dst := filepath.Join(dir, AdBlockRuleSetName)
	if st, err := os.Stat(dst); err == nil && st.Size() > 0 && time.Since(st.ModTime()) < RuleSetMaxAge {
		return false, nil
	}
	var lastErr error
	for _, raw := range adBlockRuleSetSources {
		if err := u.downloadRuleSet(ApplyProxy(raw, proxy), dst); err != nil {
			lastErr = fmt.Errorf("%s: %w", AdBlockRuleSetName, err)
			continue
		}
		return true, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%s: all mirrors failed", AdBlockRuleSetName)
	}
	return false, lastErr
}

// CustomAdBlockTag 由自定义规则来源 URL 派生规则集 tag (与文件名同名去后缀):
// adblock-custom-<sha256(url) 前 8 位 hex>。生成器用同一函数找文件, 两边永不脱节;
// 同一个 URL 永远对应同一个文件, 换 URL 不会残留旧文件 (旧文件无来源后不再被注册,
// 但仍留在 rules 目录, 下次同 URL 回来时直接复用)。
func CustomAdBlockTag(rawURL string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawURL)))
	return "adblock-custom-" + hex.EncodeToString(sum[:])[:8]
}

// CustomAdBlockFileName 由自定义规则来源 URL 派生本地文件名。
func CustomAdBlockFileName(rawURL string) string {
	return CustomAdBlockTag(rawURL) + ".srs"
}

// cleanAdBlockSources 清洗自定义规则来源: 去空白、去重 (按 URL, 顺带按 tag 防哈希碰撞),
// 只保留 http/https 地址; 非法项静默丢弃, 绝不因用户填错让下载或配置生成失败。
func cleanAdBlockSources(urls []string) []string {
	seenURL := map[string]bool{}
	seenTag := map[string]bool{}
	var out []string
	for _, raw := range urls {
		u := strings.TrimSpace(raw)
		if u == "" || seenURL[u] {
			continue
		}
		parsed, err := url.Parse(u)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			continue
		}
		tag := CustomAdBlockTag(u)
		if seenTag[tag] {
			continue
		}
		seenURL[u] = true
		seenTag[tag] = true
		out = append(out, u)
	}
	return out
}

// EnsureCustomAdBlockRuleSets 确保 dir 下存在全部自定义广告规则来源的 .srs 文件,
// 返回是否有文件被新增或更新。每个来源单独下载、单独校验 (SRS 魔数, 与 downloadRuleSet 共用),
// 某个来源失败只记入 lastErr, 其余继续; 已存在且未过期 (7 天) 时不重复下载。
// 全部来源都失败时返回 lastErr; 下载失败不阻塞配置应用, 后台维护循环会继续重试。
func (u *Updater) EnsureCustomAdBlockRuleSets(dir string, urls []string, proxy string) (bool, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return false, err
	}
	changed := false
	var lastErr error
	for _, raw := range cleanAdBlockSources(urls) {
		dst := filepath.Join(dir, CustomAdBlockFileName(raw))
		if st, err := os.Stat(dst); err == nil && st.Size() > 0 && time.Since(st.ModTime()) < RuleSetMaxAge {
			continue
		}
		if err := u.downloadRuleSet(ApplyProxy(raw, proxy), dst); err != nil {
			lastErr = fmt.Errorf("%s: %w", CustomAdBlockTag(raw), err)
			continue
		}
		changed = true
	}
	return changed, lastErr
}

// RuleSetMaxAge 超过该时长的规则集会尝试刷新 (刷新失败继续用旧文件)
var RuleSetMaxAge = 7 * 24 * time.Hour

// EnsureRuleSets 确保 dir 下存在 geoip-cn.srs / geosite-cn.srs, 返回是否有文件被新增或更新。
// 先写临时文件并校验 SRS 魔数, 再原子替换, 避免半截文件让 sing-box 启动失败。
func (u *Updater) EnsureRuleSets(dir, proxy string) (bool, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return false, err
	}
	changed := false
	var lastErr error
	for name, urls := range ruleSetSources {
		dst := filepath.Join(dir, name)
		if st, err := os.Stat(dst); err == nil && st.Size() > 0 && time.Since(st.ModTime()) < RuleSetMaxAge {
			continue
		}
		ok := false
		for _, raw := range urls {
			if err := u.downloadRuleSet(ApplyProxy(raw, proxy), dst); err != nil {
				lastErr = fmt.Errorf("%s: %w", name, err)
				continue
			}
			ok = true
			changed = true
			break
		}
		if !ok && lastErr == nil {
			lastErr = fmt.Errorf("%s: all mirrors failed", name)
		}
	}
	return changed, lastErr
}

func (u *Updater) downloadRuleSet(url, dst string) error {
	client := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "aerowrt-updater")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	isSRS := strings.HasSuffix(dst, ".srs")
	if len(data) < 1024 || (isSRS && !bytes.HasPrefix(data, []byte("SRS"))) || (!isSRS && !bytes.Contains(data, []byte("\n"))) {
		return fmt.Errorf("invalid rule-set file (%d bytes)", len(data))
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
