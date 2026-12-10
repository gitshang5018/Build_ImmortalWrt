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
	// release 里 -glibc 包排在前面时也不能选它: OpenWrt 是 musl, glibc 包跑不起来,
	// 必须选静态链接的 plain 包 sing-box-1.14.8-linux-amd64.tar.gz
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
	if info.AssetName != "sing-box-1.14.8-linux-amd64.tar.gz" {
		t.Errorf("expected plain tarball, got %s (%s)", info.AssetName, info.DownloadURL)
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
