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
		tag := CustomAdBlockTag(raw)
		if IsAdBlockTextSource(raw) {
			// 文本来源: 下载后解析为域名列表, 规范化写回 <tag>.txt (MosDNS v5 格式);
			// 解析出 0 条有效域名视为无效来源, 不写文件。
			dst := filepath.Join(dir, tag+".txt")
			if st, err := os.Stat(dst); err == nil && st.Size() > 0 && time.Since(st.ModTime()) < RuleSetMaxAge {
				continue
			}
			data, err := fetchURLBytes(ApplyProxy(raw, proxy))
			if err != nil {
				lastErr = fmt.Errorf("%s: %w", tag, err)
				continue
			}
			full, suffix, keyword := ParseAdBlockTextList(data)
			if len(full)+len(suffix)+len(keyword) == 0 {
				lastErr = fmt.Errorf("%s: no valid domains in text list", tag)
				continue
			}
			if len(full)+len(suffix)+len(keyword) > MaxAdBlockTextEntries {
				lastErr = fmt.Errorf("%s: text list too large (>%d entries)", tag, MaxAdBlockTextEntries)
				continue
			}
			if err := atomicWriteFile(dst, normalizeAdBlockTextList(full, suffix, keyword)); err != nil {
				lastErr = fmt.Errorf("%s: %w", tag, err)
				continue
			}
			changed = true
			continue
		}
		dst := filepath.Join(dir, CustomAdBlockFileName(raw))
		if st, err := os.Stat(dst); err == nil && st.Size() > 0 && time.Since(st.ModTime()) < RuleSetMaxAge {
			continue
		}
		if err := u.downloadRuleSet(ApplyProxy(raw, proxy), dst); err != nil {
			lastErr = fmt.Errorf("%s: %w", tag, err)
			continue
		}
		changed = true
	}
	return changed, lastErr
}

// IsAdBlockTextSource 判断自定义规则来源是否为文本域名列表 (.txt 后缀):
// 支持 MosDNS v5 格式 (full:/domain:/keyword:) 与纯域名列表; 其余后缀一律按 .srs 二进制处理。
func IsAdBlockTextSource(rawURL string) bool {
	u := strings.ToLower(strings.TrimSpace(rawURL))
	if i := strings.Index(u, "?"); i >= 0 {
		u = u[:i]
	}
	if i := strings.Index(u, "#"); i >= 0 {
		u = u[:i]
	}
	return strings.HasSuffix(u, ".txt")
}

// MaxAdBlockTextEntries 单个文本来源最多解析的条目数: 防止超大列表把生成的配置撑爆
// (路由器内存有限); AWAvenue 这类千条级别的列表远低于上限。
const MaxAdBlockTextEntries = 100000

// validAdBlockDomain 校验域名: 仅允许字母数字、点、连字符、下划线, 至少含一个点,
// 首尾不能是点或连字符。返回小写形式 (DNS 不区分大小写)。
func validAdBlockDomain(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "*.")
	if s == "" || len(s) > 253 || strings.ContainsAny(s, " \t/:*") {
		return "", false
	}
	if !strings.Contains(s, ".") || strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") ||
		strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") {
		return "", false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_') {
			return "", false
		}
	}
	return s, true
}

// ParseAdBlockTextList 解析文本广告规则列表, 返回 (精确域名 full, 后缀域名 domain, 关键字 keyword)。
// 接受的行格式:
//   full:example.com     精确匹配 (MosDNS v5)
//   domain:example.com   后缀匹配, 含子域名 (MosDNS v5)
//   keyword:ad           子串匹配 (MosDNS v5)
//   example.com          裸域名, 按后缀匹配
//   ||example.com^        AdBlock 风格, 按后缀匹配
//   *.example.com         按后缀匹配
// 注释 (# / ! / [Adblock Plus] 头) 与空行、非法行跳过; 各列表内去重保序。
// 三个列表都为空时返回空 (调用方视为无效来源)。
func ParseAdBlockTextList(data []byte) (full, suffix, keyword []string) {
	seenFull := map[string]bool{}
	seenSuffix := map[string]bool{}
	seenKeyword := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") || strings.HasPrefix(line, "[") {
			continue
		}
		kind, val := "", line
		switch {
		case strings.HasPrefix(line, "full:"):
			kind, val = "full", strings.TrimSpace(line[len("full:"):])
		case strings.HasPrefix(line, "domain:"):
			kind, val = "suffix", strings.TrimSpace(line[len("domain:"):])
		case strings.HasPrefix(line, "keyword:"):
			kind, val = "keyword", strings.TrimSpace(line[len("keyword:"):])
		case strings.HasPrefix(line, "||"):
			kind, val = "suffix", strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "||"), "^"))
			if i := strings.Index(val, "$"); i >= 0 {
				val = val[:i]
			}
		case strings.HasPrefix(line, "*."):
			kind, val = "suffix", line
		default:
			kind, val = "suffix", line
		}
		if kind == "keyword" {
			val = strings.ToLower(strings.TrimSpace(val))
			if val == "" || strings.ContainsAny(val, " \t/") || len(val) > 253 {
				continue
			}
			if !seenKeyword[val] {
				seenKeyword[val] = true
				keyword = append(keyword, val)
			}
			continue
		}
		d, ok := validAdBlockDomain(val)
		if !ok {
			continue
		}
		if kind == "full" {
			if !seenFull[d] {
				seenFull[d] = true
				full = append(full, d)
			}
		} else {
			if !seenSuffix[d] {
				seenSuffix[d] = true
				suffix = append(suffix, d)
			}
		}
	}
	return full, suffix, keyword
}

// normalizeAdBlockTextList 把解析结果写回 MosDNS v5 格式 (full:/domain:/keyword: 各一行),
// 供生成器用同一解析函数读回; 注释与非法行已被剔除。
func normalizeAdBlockTextList(full, suffix, keyword []string) []byte {
	var b strings.Builder
	for _, d := range full {
		b.WriteString("full:" + d + "\n")
	}
	for _, d := range suffix {
		b.WriteString("domain:" + d + "\n")
	}
	for _, k := range keyword {
		b.WriteString("keyword:" + k + "\n")
	}
	return []byte(b.String())
}

// fetchURLBytes 取回 URL 内容 (60 秒超时, 最多 16MB, 非 200 报错)。
func fetchURLBytes(rawURL string) ([]byte, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "aerowrt-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 16<<20))
}

// atomicWriteFile 先写临时文件再原子替换, 避免半截文件让 sing-box 启动失败。
func atomicWriteFile(dst string, data []byte) error {
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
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
	data, err := fetchURLBytes(url)
	if err != nil {
		return err
	}
	isSRS := strings.HasSuffix(dst, ".srs")
	if len(data) < 1024 || (isSRS && !bytes.HasPrefix(data, []byte("SRS"))) || (!isSRS && !bytes.Contains(data, []byte("\n"))) {
		return fmt.Errorf("invalid rule-set file (%d bytes)", len(data))
	}
	return atomicWriteFile(dst, data)
}
