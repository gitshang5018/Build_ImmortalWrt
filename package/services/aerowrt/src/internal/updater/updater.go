package updater

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type ReleaseInfo struct {
	Version     string `json:"version"`
	DownloadURL string `json:"download_url"`
	AssetName   string `json:"asset_name"`
	Arch        string `json:"arch"`
}

type Updater struct {
	client  *http.Client
	BaseURL string // 可覆盖默认的 GitHub Releases API 地址
}

func NewUpdater() *Updater {
	return &Updater{
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

// ApplyProxy formats the download URL with the specified GitHub proxy prefix
func ApplyProxy(rawUrl string, proxy string) string {
	proxy = strings.TrimSpace(proxy)
	if proxy == "" || strings.EqualFold(proxy, "direct") {
		return rawUrl
	}
	if !strings.HasSuffix(proxy, "/") {
		proxy += "/"
	}
	return proxy + rawUrl
}

// DetectSystemArch maps Go runtime.GOARCH to typical GitHub release asset arch names
func DetectSystemArch() (string, string) {
	osName := runtime.GOOS
	if osName != "linux" {
		osName = "linux" // 默认目标是 OpenWrt Linux
	}

	arch := runtime.GOARCH
	switch arch {
	case "amd64":
		return osName, "amd64"
	case "arm64":
		return osName, "arm64"
	case "arm":
		return osName, "armv7"
	case "mipsle":
		return osName, "mipsle"
	default:
		return osName, arch
	}
}

// FetchReleaseFromURL queries a release API and picks the asset matching target OS and arch
func (u *Updater) FetchReleaseFromURL(apiURL, targetOS, targetArch, proxy string) (*ReleaseInfo, error) {
	req, err := http.NewRequest("GET", apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "aerowrt-updater")

	resp, err := u.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request release failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release API returned HTTP %d", resp.StatusCode)
	}

	var ghRelease struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&ghRelease); err != nil {
		return nil, fmt.Errorf("decode release json failed: %w", err)
	}

	// 匹配最适合当前系统的 asset (如 sing-box-*-linux-amd64.tar.gz)
	// OpenWrt 用 musl libc: 优先选 -musl 包; plain 包自 1.14.9 起是 glibc 链接,
	// 在 musl 系统上 exec 会报 "no such file or directory", 只能作备选;
	// -glibc 包明确跑不起来, 排最后
	var matchedURL, matchedName string
	bestScore := 99
	for _, asset := range ghRelease.Assets {
		lower := strings.ToLower(asset.Name)
		if !strings.Contains(lower, targetOS) || !strings.Contains(lower, targetArch) {
			continue
		}
		score := 2
		if strings.Contains(lower, "-musl") {
			score = 0
		} else if strings.HasSuffix(lower, "-"+targetArch+".tar.gz") {
			score = 1
		}
		if score < bestScore {
			bestScore = score
			matchedURL = asset.BrowserDownloadURL
			matchedName = asset.Name
		}
	}

	if matchedURL == "" && len(ghRelease.Assets) > 0 {
		matchedURL = ghRelease.Assets[0].BrowserDownloadURL
		matchedName = ghRelease.Assets[0].Name
	}

	if matchedURL == "" {
		return nil, fmt.Errorf("no suitable asset found for %s-%s", targetOS, targetArch)
	}

	return &ReleaseInfo{
		Version:     ghRelease.TagName,
		DownloadURL: ApplyProxy(matchedURL, proxy),
		AssetName:   matchedName,
		Arch:        fmt.Sprintf("%s-%s", targetOS, targetArch),
	}, nil
}

// CheckLatestRelease gets latest release for sing-box or xray-core
func (u *Updater) CheckLatestRelease(coreType, proxy string) (*ReleaseInfo, error) {
	apiURL := u.BaseURL
	if apiURL == "" {
		repo := "SagerNet/sing-box"
		if strings.ToLower(coreType) == "xray" || strings.ToLower(coreType) == "xray-core" {
			repo = "XTLS/Xray-core"
		}
		apiURL = fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	}
	osName, arch := DetectSystemArch()
	return u.FetchReleaseFromURL(apiURL, osName, arch, proxy)
}

var singboxVersionRe = regexp.MustCompile(`(?i)sing-box version\s+v?([0-9]+\.[0-9]+\.[0-9]+)`)

// ParseSingboxVersion 从 `sing-box version` 输出里提取版本号, 如 v1.14.8;
// 输出首行形如 "sing-box version 1.14.8 (go1.25.5, linux/amd64, ...)", 解析失败返回 ""
func ParseSingboxVersion(output string) string {
	if m := singboxVersionRe.FindStringSubmatch(output); len(m) == 2 {
		return "v" + m[1]
	}
	return ""
}

// NormalizeVersion 统一版本号写法, 方便比较 ("1.14.8" 与 "v1.14.8" 视为相同)
func NormalizeVersion(v string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(v)), "v")
}

// DownloadReleaseBinary 下载 release 的 tar.gz, 解出其中的 sing-box 二进制到 workDir,
// 并用 `sing-box version` 校验版本与 release.Version 一致, 返回解出的二进制路径。
// 下载用 180s 超时: 默认 client 的 15s 不够在路由器上下 10MB+ 的包。
func (u *Updater) DownloadReleaseBinary(release *ReleaseInfo, workDir string) (string, error) {
	if release == nil || release.DownloadURL == "" {
		return "", fmt.Errorf("no release download URL")
	}
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return "", fmt.Errorf("create work dir: %w", err)
	}
	tarPath := filepath.Join(workDir, "sing-box-upgrade.tar.gz")
	client := &http.Client{Timeout: 180 * time.Second}
	req, err := http.NewRequest("GET", release.DownloadURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "aerowrt-updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download release failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	f, err := os.Create(tarPath)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, io.LimitReader(resp.Body, 64<<20)); err != nil {
		f.Close()
		return "", fmt.Errorf("download write failed: %w", err)
	}
	f.Close()

	binPath, err := extractSingboxBinary(tarPath, workDir)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, binPath, "version").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("downloaded binary failed version check: %w: %s", err, strings.TrimSpace(string(out)))
	}
	if got := ParseSingboxVersion(string(out)); NormalizeVersion(got) != NormalizeVersion(release.Version) {
		return "", fmt.Errorf("downloaded binary version %q != release %q", got, release.Version)
	}
	return binPath, nil
}

// extractSingboxBinary 从 tar.gz 里解出名为 sing-box 的文件 (release 包里路径形如
// sing-box-1.14.8-linux-amd64/sing-box), 写到 destDir/sing-box 并加可执行权限
func extractSingboxBinary(tarPath, destDir string) (string, error) {
	f, err := os.Open(tarPath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("not a valid tar.gz: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		if hdr.Typeflag != tar.TypeReg || filepath.Base(hdr.Name) != "sing-box" {
			continue
		}
		outPath := filepath.Join(destDir, "sing-box")
		out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(out, tr); err != nil {
			out.Close()
			return "", err
		}
		out.Close()
		return outPath, nil
	}
	return "", fmt.Errorf("sing-box binary not found in archive")
}
