package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"aerowrt/internal/core"
	"aerowrt/internal/model"
	"aerowrt/internal/server"
	"aerowrt/internal/storage"
	"aerowrt/web"
)

func main() {
	httpPort := flag.Int("port", 9099, "HTTP port for WebUI and API")
	mosdnsPort := flag.Int("mosdns", 5335, "Local MosDNS port to forward DNS queries")
	storePath := flag.String("store", "/etc/aerowrt/store.json", "Path to JSON persistent storage")
	configPath := flag.String("config", "/etc/aerowrt/config.json", "Path to generated Sing-box config")
	binPath := flag.String("singbox", "/usr/bin/sing-box", "Path to Sing-box executable")
	flag.Parse()

	settings := model.SystemSettings{
		ActiveNodeID: "node-hk",
		HttpPort:     *httpPort,
		MosDNSPort:   *mosdnsPort,
		RoutingMode:  "bypass_cn",
		// 默认接入本机 MosDNS 分流; MosDNS 未运行时自动回退到内置分流, 不会断解析
		DNSMode: model.DNSModeMosDNS,
	}

	apiServer := server.NewServer(settings)
	store := storage.NewStorage(*storePath)
	supervisor := core.NewSupervisor(*binPath, *configPath)

	apiServer.SetStorage(store)
	apiServer.SetSupervisor(supervisor)

	if err := apiServer.LoadFromStorage(); err != nil {
		log.Printf("[ERROR] Failed to load store: %v -- NOT resetting config; original file kept, saves refused until store is fixed and service restarted", err)
	}

	// 启动时如果已有保存的节点，自动拉起 Sing-box 核心进程与透明代理
	initialNodes := apiServer.GetNodes()
	if len(initialNodes) > 0 {
		if err := supervisor.ApplyConfigWithGroups(apiServer.GetSettings(), initialNodes, apiServer.GetGroups()); err != nil {
			log.Printf("[WARN] Failed to start Sing-box core: %v", err)
		}
	}

	// DoT 服务证书路径 (数据目录下 dot-cert.pem/dot-key.pem, 从 Lucky 复制);
	// 开关打开且证书齐全时随进程启动, 证书续期后替换文件即可 (自动重载)
	dataDir := filepath.Dir(*storePath)
	apiServer.SetDotCertFiles(filepath.Join(dataDir, "dot-cert.pem"), filepath.Join(dataDir, "dot-key.pem"))
	apiServer.SyncDotServer()

	// 后台维护国内分流规则集 (geoip-cn / geosite-cn, 合计约 100KB): 缺失时立即下载, 之后每天检查一次 (7 天过期);
	// 广告拦截开启时, 同步维护 geosite-category-ads-all.srs
	ruleDir := filepath.Join(filepath.Dir(*storePath), "rules")
	apiServer.SetRulesDir(ruleDir)
	stopRulesCh := make(chan struct{})
	go func() {
		for {
			// 防火墙 reload 会清空运行时 nft 规则, 这里定期补回 (include 文件是第二层保障)
			supervisor.EnsureDnatBypass()
			supervisor.EnsureCNBypass()
			supervisor.EnsureTProxy()
			changed, err := apiServer.Updater().EnsureRuleSets(ruleDir, "")
			if apiServer.GetSettings().AdBlock {
				adsChanged, adsErr := apiServer.Updater().EnsureAdBlockRuleSet(ruleDir, "")
				if adsChanged {
					changed = true
				}
				if adsErr != nil && err == nil {
					err = adsErr
				}
				customChanged, customErr := apiServer.Updater().EnsureCustomAdBlockRuleSets(ruleDir, apiServer.GetSettings().AdBlockSources, "")
				if customChanged {
					changed = true
				}
				if customErr != nil && err == nil {
					err = customErr
				}
			}
			if urls := core.RemoteRuleSetURLs(apiServer.GetSettings().RemoteRuleSets); len(urls) > 0 {
				remoteChanged, remoteErr := apiServer.Updater().EnsureCustomAdBlockRuleSets(ruleDir, urls, "")
				if remoteChanged {
					changed = true
				}
				if remoteErr != nil && err == nil {
					err = remoteErr
				}
			}
			if err != nil {
				supervisor.AddLog("WARN", fmt.Sprintf("Rule-set update incomplete: %v", err))
			}
			if changed {
				supervisor.AddLog("SUCCESS", "Rule-sets updated, reloading core")
				_ = apiServer.Reapply()
				restartMosDNSIfUsingRules(ruleDir)
			}
			wait := 24 * time.Hour
			if err != nil {
				wait = 10 * time.Minute
			}
			select {
			case <-stopRulesCh:
				return
			case <-time.After(wait):
			}
		}
	}()

	mux := http.NewServeMux()

	// 挂载 API 端点
	mux.Handle("/api/", apiServer.Handler())

	// 挂载嵌入式 WebUI 静态文件系统; 未登录时先跳登录页 (未设密码时直接放行)
	mux.Handle("/", apiServer.AuthGate(web.AssetHandler()))

	addr := fmt.Sprintf(":%d", settings.HttpPort)
	log.Printf("=====================================================")
	log.Printf("  AeroWrt OpenWrt Modern Suite running on port %d", settings.HttpPort)
	log.Printf("  WebUI Dashboard: http://127.0.0.1%s", addr)
	log.Printf("  MosDNS Linkage:  127.0.0.1:%d", settings.MosDNSPort)
	log.Printf("=====================================================")

	stopWorkerCh := make(chan struct{})
	apiServer.StartAutoUpdateWorker(stopWorkerCh)

	srv := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	// 监听系统信号平滑退出，确保退出时清理 Sing-box 子核心并释放 tun0 设备
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		log.Printf("[INFO] Received signal %v, gracefully shutting down AeroWrt...", sig)
		close(stopWorkerCh)
		close(stopRulesCh)
		supervisor.Stop()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		os.Exit(0)
	}()

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
}

// restartMosDNSIfUsingRules: MosDNS 的 domain_set/ip_set 只在启动时读文件,
// 规则更新后若 MosDNS 配置引用了 AeroWrt 的规则目录, 重启 MosDNS 使其生效。
func restartMosDNSIfUsingRules(ruleDir string) {
	const initScript = "/etc/init.d/mosdns"
	if _, err := os.Stat(initScript); err != nil {
		return
	}
	entries, err := os.ReadDir("/etc/mosdns")
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join("/etc/mosdns", e.Name()))
		if err == nil && strings.Contains(string(data), ruleDir) {
			_ = exec.Command(initScript, "restart").Run()
			return
		}
	}
}
