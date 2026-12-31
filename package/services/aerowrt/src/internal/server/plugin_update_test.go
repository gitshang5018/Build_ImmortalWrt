package server

import (
	"strings"
	"testing"
)

func TestComparePluginVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.1.0-138", "1.1.0-137", 1},
		{"1.1.0-137", "1.1.0-137", 0},
		{"1.1.0-r5", "1.1.0-137", -1},
		{"v1.2.0-1", "1.1.9-999", 1},
		{"1.1.0-9", "1.1.0-10", -1},
	}
	for _, c := range cases {
		got, ok := comparePluginVersion(c.a, c.b)
		if !ok || got != c.want {
			t.Errorf("comparePluginVersion(%q,%q)=%d,%v want %d", c.a, c.b, got, ok, c.want)
		}
	}
	if _, ok := comparePluginVersion("abc", "1.1.0-1"); ok {
		t.Error("invalid version should not parse")
	}
}

const sampleReleases = `[
 {"tag_name":"26.12.29_jdcloud","html_url":"https://github.com/x","assets":[
   {"name":"immortalwrt-sysupgrade.bin","browser_download_url":"https://github.com/gitshang5018/Build_ImmortalWrt/releases/download/26.12.29_jdcloud/immortalwrt-sysupgrade.bin","size":1000,"digest":"sha256:aaaa"}]},
 {"tag_name":"aerowrt-20261231_182859","html_url":"https://github.com/gitshang5018/Build_ImmortalWrt/releases/tag/aerowrt-20261231_182859","published_at":"2026-12-31T10:29:00Z","assets":[
   {"name":"aerowrt_1.1.0-137_aarch64_cortex-a53.ipk","browser_download_url":"https://github.com/gitshang5018/Build_ImmortalWrt/releases/download/aerowrt-20261231_182859/aerowrt_1.1.0-137_aarch64_cortex-a53.ipk","size":3200077,"digest":"sha256:A5B786"},
   {"name":"aerowrt_1.1.0-137_x86_64.ipk","browser_download_url":"https://github.com/gitshang5018/Build_ImmortalWrt/releases/download/aerowrt-20261231_182859/aerowrt_1.1.0-137_x86_64.ipk","size":3300000,"digest":"sha256:bbbb"},
   {"name":"sha256sums.txt","browser_download_url":"https://github.com/gitshang5018/Build_ImmortalWrt/releases/download/aerowrt-20261231_182859/sha256sums.txt","size":400}]},
 {"tag_name":"aerowrt-20261231_123541","assets":[
   {"name":"aerowrt_1.1.0-136_aarch64_cortex-a53.ipk","browser_download_url":"https://github.com/gitshang5018/Build_ImmortalWrt/releases/download/aerowrt-20261231_123541/aerowrt_1.1.0-136_aarch64_cortex-a53.ipk","size":3183440,"digest":"sha256:cccc"}]},
 {"tag_name":"aerowrt-20270101_000000","draft":true,"assets":[
   {"name":"aerowrt_1.1.0-999_aarch64_cortex-a53.ipk","browser_download_url":"https://github.com/gitshang5018/Build_ImmortalWrt/releases/download/aerowrt-20270101_000000/aerowrt_1.1.0-999_aarch64_cortex-a53.ipk","size":3200000,"digest":"sha256:dddd"}]},
 {"tag_name":"aerowrt-20270102_000000","assets":[
   {"name":"aerowrt_1.1.0-1000_aarch64_cortex-a53.ipk","browser_download_url":"https://evil.example.com/aerowrt_1.1.0-1000_aarch64_cortex-a53.ipk","size":3200000,"digest":"sha256:eeee"}]}
]`

func TestSelectPluginRelease(t *testing.T) {
	rel, err := selectPluginRelease([]byte(sampleReleases), "aarch64_cortex-a53")
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "1.1.0-137" || rel.SHA256 != "a5b786" || rel.SumsURL == "" {
		t.Errorf("unexpected release: %+v", rel)
	}
	rel, err = selectPluginRelease([]byte(sampleReleases), "x86_64")
	if err != nil || rel.Version != "1.1.0-137" {
		t.Errorf("x86_64 select: %+v %v", rel, err)
	}
	if _, err := selectPluginRelease([]byte(sampleReleases), "mipsel_24kc"); err == nil {
		t.Error("unsupported arch should error")
	}
}

func TestParseSHA256Sums(t *testing.T) {
	data := []byte("abc123  aerowrt_1.1.0-138_aarch64_cortex-a53.ipk\nDEF456 *aerowrt_1.1.0-138_x86_64.ipk\n")
	if got := parseSHA256Sums(data, "aerowrt_1.1.0-138_aarch64_cortex-a53.ipk"); got != "abc123" {
		t.Errorf("got %q", got)
	}
	if got := parseSHA256Sums(data, "aerowrt_1.1.0-138_x86_64.ipk"); got != "def456" {
		t.Errorf("got %q", got)
	}
	if got := parseSHA256Sums(data, "nope.ipk"); got != "" {
		t.Errorf("got %q want empty", got)
	}
}

func TestParseOpkgArchitectures(t *testing.T) {
	out := "arch all 1\narch noarch 1\narch aarch64_cortex-a53 10\narch aarch64_cortex-a53_neon-vfpv4 5\n"
	if got := parseOpkgArchitectures(out); got != "aarch64_cortex-a53" {
		t.Errorf("got %q", got)
	}
	if got := mapRuntimeArch("arm64"); got != "aarch64_cortex-a53" {
		t.Errorf("got %q", got)
	}
	if got := mapRuntimeArch("riscv64"); got != "" {
		t.Errorf("got %q want empty", got)
	}
}

func TestParseOpkgVersion(t *testing.T) {
	if got := parseOpkgVersion("Package: aerowrt\nVersion: 1.1.0-137\nArchitecture: aarch64_cortex-a53\n"); got != "1.1.0-137" {
		t.Errorf("got %q", got)
	}
	if got := parseOpkgVersion("aerowrt - 1.1.0-r5\n"); got != "1.1.0-r5" {
		t.Errorf("got %q", got)
	}
}

func TestPluginInstallScript(t *testing.T) {
	script := pluginInstallScript("/tmp/aerowrt_1.1.0-138_aarch64_cortex-a53.ipk", "1.1.0-138", "/etc/aerowrt/store.json.bak-update-20261231190000", 12)
	for _, want := range []string{
		"opkg install --force-reinstall",
		"TARGET='1.1.0-138'",
		"NODES_BEFORE=12",
		"write_status done",
		"write_status failed",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("script missing %q", want)
		}
	}
}
