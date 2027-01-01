package updater

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureAdBlockRuleSet(t *testing.T) {
	body := append([]byte("SRS"), make([]byte, 2048)...)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	defer ts.Close()

	old := adBlockRuleSetSources
	adBlockRuleSetSources = []string{ts.URL + "/geosite-category-ads-all.srs"}
	defer func() { adBlockRuleSetSources = old }()

	u := NewUpdater()
	dir := t.TempDir()
	changed, err := u.EnsureAdBlockRuleSet(dir, "")
	if err != nil || !changed {
		t.Fatalf("expected download, changed=%v err=%v", changed, err)
	}
	if _, err := os.Stat(filepath.Join(dir, AdBlockRuleSetName)); err != nil {
		t.Fatalf("expected ads rule-set file: %v", err)
	}
	// 第二次: 未过期, 不重复下载
	changed, err = u.EnsureAdBlockRuleSet(dir, "")
	if err != nil || changed {
		t.Fatalf("expected no re-download, changed=%v err=%v", changed, err)
	}
}

func TestCustomAdBlockTag(t *testing.T) {
	a := CustomAdBlockTag("https://example.com/a.srs")
	b := CustomAdBlockTag("https://example.com/b.srs")
	if a == b {
		t.Fatalf("different URLs must give different tags: %s", a)
	}
	if CustomAdBlockTag("  https://example.com/a.srs ") != a {
		t.Fatalf("tag must ignore surrounding whitespace")
	}
	if CustomAdBlockFileName("https://example.com/a.srs") != a+".srs" {
		t.Fatalf("file name must be tag + .srs")
	}
}

func TestEnsureCustomAdBlockRuleSets(t *testing.T) {
	body := append([]byte("SRS"), make([]byte, 2048)...)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad.srs" {
			w.Write([]byte("not a rule set, too short"))
			return
		}
		w.Write(body)
	}))
	defer ts.Close()

	u := NewUpdater()
	dir := t.TempDir()
	urls := []string{
		ts.URL + "/one.srs",
		ts.URL + "/two.srs",
		"  " + ts.URL + "/one.srs  ", // 重复 + 空白: 只下载一次
		"ftp://example.com/x.srs",    // 非 http(s): 跳过
		ts.URL + "/bad.srs",          // 内容非法: 失败但不影响其他
		"not a url",
	}
	changed, err := u.EnsureCustomAdBlockRuleSets(dir, urls, "")
	if err == nil {
		t.Fatalf("expected an error for the bad source, got nil")
	}
	if !changed {
		t.Fatalf("expected downloads, changed=false")
	}
	for _, raw := range []string{ts.URL + "/one.srs", ts.URL + "/two.srs"} {
		if _, err := os.Stat(filepath.Join(dir, CustomAdBlockFileName(raw))); err != nil {
			t.Fatalf("expected custom rule-set file for %s: %v", raw, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, CustomAdBlockFileName(ts.URL+"/bad.srs"))); err == nil {
		t.Fatalf("bad source must not leave a file behind")
	}
	// 第二次: 未过期, 不重复下载; 坏来源仍报错 (但不影响已下载的)
	changed, err = u.EnsureCustomAdBlockRuleSets(dir, urls, "")
	if changed {
		t.Fatalf("expected no re-download, changed=true")
	}
	if err == nil {
		t.Fatalf("expected the bad source to keep failing")
	}
}

func TestParseAdBlockTextList(t *testing.T) {
	data := []byte(`#Title: test
#Total lines: 10

full:a.example.com
full:A.EXAMPLE.COM
domain:b.example.com
keyword:-ad.c.com
plain.example.com
||e.example.com^
*.f.example.com
! comment
[Adblock Plus 2.0]
not a domain
full:
domain:bad_host!
`)
	full, suffix, keyword := ParseAdBlockTextList(data)
	if len(full) != 1 || full[0] != "a.example.com" {
		t.Fatalf("expected full=[a.example.com], got %v", full)
	}
	wantSuffix := []string{"b.example.com", "plain.example.com", "e.example.com", "f.example.com"}
	if len(suffix) != len(wantSuffix) {
		t.Fatalf("expected suffix=%v, got %v", wantSuffix, suffix)
	}
	for i := range wantSuffix {
		if suffix[i] != wantSuffix[i] {
			t.Fatalf("expected suffix=%v, got %v", wantSuffix, suffix)
		}
	}
	if len(keyword) != 1 || keyword[0] != "-ad.c.com" {
		t.Fatalf("expected keyword=[-ad.c.com], got %v", keyword)
	}
	if f, s, k := ParseAdBlockTextList([]byte("# only comments\n\n")); len(f)+len(s)+len(k) != 0 {
		t.Fatalf("comment-only list must parse to empty")
	}
	if !IsAdBlockTextSource("https://example.com/list.txt") || !IsAdBlockTextSource("https://example.com/list.txt?v=2") {
		t.Fatalf("expected .txt URLs to be text sources")
	}
	if IsAdBlockTextSource("https://example.com/list.srs") || IsAdBlockTextSource("https://example.com/list") {
		t.Fatalf("expected non-.txt URLs to be SRS sources")
	}
}

func TestEnsureCustomAdBlockTextSource(t *testing.T) {
	body := "#Title: AWAvenue-like\nfull:a.example.com\ndomain:b.example.com\nkeyword:-ad.c.com\nplain.example.com\n"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/empty.txt" {
			w.Write([]byte("# nothing here\n"))
			return
		}
		w.Write([]byte(body))
	}))
	defer ts.Close()

	u := NewUpdater()
	dir := t.TempDir()
	changed, err := u.EnsureCustomAdBlockRuleSets(dir, []string{ts.URL + "/list.txt"}, "")
	if err != nil || !changed {
		t.Fatalf("expected text download, changed=%v err=%v", changed, err)
	}
	got, err := os.ReadFile(filepath.Join(dir, CustomAdBlockTag(ts.URL+"/list.txt")+".txt"))
	if err != nil {
		t.Fatalf("expected normalized text file: %v", err)
	}
	want := "full:a.example.com\ndomain:b.example.com\ndomain:plain.example.com\nkeyword:-ad.c.com\n"
	if string(got) != want {
		t.Fatalf("expected normalized file %q, got %q", want, string(got))
	}
	// 第二次: 未过期, 不重复下载
	changed, err = u.EnsureCustomAdBlockRuleSets(dir, []string{ts.URL + "/list.txt"}, "")
	if err != nil || changed {
		t.Fatalf("expected no re-download, changed=%v err=%v", changed, err)
	}
	// 解析出 0 条的文本来源视为无效, 不写文件
	_, err = u.EnsureCustomAdBlockRuleSets(dir, []string{ts.URL + "/empty.txt"}, "")
	if err == nil {
		t.Fatalf("expected an error for the empty text list")
	}
	if _, err := os.Stat(filepath.Join(dir, CustomAdBlockTag(ts.URL+"/empty.txt")+".txt")); err == nil {
		t.Fatalf("empty text list must not leave a file behind")
	}
}

func TestApplyProxy(t *testing.T) {
	rawUrl := "https://github.com/SagerNet/sing-box/releases/download/v1.9.3/sing-box-1.9.3-linux-amd64.tar.gz"

	// 1. 直连
	direct := ApplyProxy(rawUrl, "")
	if direct != rawUrl {
		t.Errorf("expected direct URL, got %s", direct)
	}

	// 2. 带 ghproxy 代理
	proxy := "https://ghproxy.net/"
	proxied := ApplyProxy(rawUrl, proxy)
	expected := "https://ghproxy.net/https://github.com/SagerNet/sing-box/releases/download/v1.9.3/sing-box-1.9.3-linux-amd64.tar.gz"
	if proxied != expected {
		t.Errorf("expected %s, got %s", expected, proxied)
	}

	// 3. 代理末尾无斜杠
	proxyNoSlash := "https://ghproxy.net"
	proxied2 := ApplyProxy(rawUrl, proxyNoSlash)
	if proxied2 != expected {
		t.Errorf("expected %s, got %s", expected, proxied2)
	}
}

func TestFetchReleasePrefersPlainTarball(t *testing.T) {
	// OpenWrt 是 musl: 优先选 -musl 包; plain 包自 1.14.9 起是 glibc 链接,
	// 在 musl 系统上 exec 会报 "no such file or directory", 只能作备选;
	// -glibc 包明确跑不起来, 排最后
	mockRelease := map[string]interface{}{
		"tag_name": "v1.14.8",
		"assets": []map[string]interface{}{
			{"name": "sing-box-1.14.8-linux-amd64-glibc.tar.gz", "browser_download_url": "https://example.com/glibc.tar.gz"},
			{"name": "sing-box-1.14.8-linux-amd64-musl.tar.gz", "browser_download_url": "https://example.com/musl.tar.gz"},
			{"name": "sing-box-1.14.8-linux-amd64.tar.gz", "browser_download_url": "https://example.com/plain.tar.gz"},
		},
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(mockRelease)
	}))
	defer ts.Close()

	u := NewUpdater()
	info, err := u.FetchReleaseFromURL(ts.URL, "linux", "amd64", "")
	if err != nil {
		t.Fatalf("FetchReleaseFromURL error: %v", err)
	}
	if info.AssetName != "sing-box-1.14.8-linux-amd64-musl.tar.gz" {
		t.Errorf("expected musl tarball, got %s (%s)", info.AssetName, info.DownloadURL)
	}
}

func TestCheckRelease(t *testing.T) {
	mockRelease := map[string]interface{}{
		"tag_name": "v1.9.3",
		"assets": []map[string]interface{}{
			{
				"name":                 "sing-box-1.9.3-linux-amd64.tar.gz",
				"browser_download_url": "https://github.com/SagerNet/sing-box/releases/download/v1.9.3/sing-box-1.9.3-linux-amd64.tar.gz",
			},
		},
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(mockRelease)
	}))
	defer ts.Close()

	u := NewUpdater()
	info, err := u.FetchReleaseFromURL(ts.URL, "linux", "amd64", "https://ghproxy.net/")
	if err != nil {
		t.Fatalf("FetchReleaseFromURL error: %v", err)
	}

	if info.Version != "v1.9.3" {
		t.Errorf("expected v1.9.3, got %s", info.Version)
	}
	if info.DownloadURL != "https://ghproxy.net/https://github.com/SagerNet/sing-box/releases/download/v1.9.3/sing-box-1.9.3-linux-amd64.tar.gz" {
		t.Errorf("unexpected proxied download url: %s", info.DownloadURL)
	}
}

func TestParseSingboxVersionForkSuffix(t *testing.T) {
	got := ParseSingboxVersion("sing-box version 1.14.13-aero-1\n\nEnvironment: go1.27.5 linux/arm64")
	if got != "v1.14.13-aero-1" {
		t.Fatalf("got %q", got)
	}
	if NormalizeVersion(got) != NormalizeVersion("v1.14.13-aero-1") {
		t.Fatal("normalize mismatch")
	}
	if NormalizeVersion(got) == NormalizeVersion("v1.14.13") {
		t.Fatal("fork suffix must not equal upstream version")
	}
}
