package pinger

import (
	"aerowrt/internal/model"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Pinger struct {
	Timeout   time.Duration
	ClashAddr string // 例如 "127.0.0.1:9090"
	TestURL   string // 测速目标，如 "https://cp.cloudflare.com/generate_204"
}

// DefaultTestURL 测速默认目标。必须用 https: sing-box Clash API 的 delay
// 接口会把 http:// 的 url 参数静默清空、改测 https://www.gstatic.com/
// generate_204 (experimental/clashapi getProxyDelay), gstatic 经各节点
// 服务端路由 (谷歌走 US 链等) 又慢又常失败, 表现为测速全失败而实际
// 流量正常 (2027-01-01 路由器实机: http cp 5/18 通, https cp 13/18 通)。
const DefaultTestURL = "https://cp.cloudflare.com/generate_204"

// NormalizeTestURL 把测速 URL 归一化为核心真正会测的地址:
// http:// 一律升 https:// (核心对 http 参数不测原址、改测 gstatic,
// 升 https 至少测的是用户填的那个主机); 非 http(s) 回落默认。
func NormalizeTestURL(raw string) string {
	u := strings.TrimSpace(raw)
	if strings.HasPrefix(u, "http://") {
		return "https://" + strings.TrimPrefix(u, "http://")
	}
	if strings.HasPrefix(u, "https://") {
		return u
	}
	return DefaultTestURL
}

func NewPinger(timeout time.Duration) *Pinger {
	return &Pinger{
		Timeout:   timeout,
		ClashAddr: "127.0.0.1:9090",
		TestURL:   DefaultTestURL,
	}
}

// PingNode 测速逻辑：
// 1. 优先通过 Sing-box 内核的 Clash API 进行真实代理握手与端到端访问 (URL-Test)；
// 2. 如果内核 API 完全未启动，回退到 TCP 握手直连测试。
func (p *Pinger) PingNode(node model.Node) int64 {
	delay, _ := p.PingNodeWithDetail(node)
	return delay
}

// PingNodeWithURL 允许临时覆盖 TestURL 用于本次测速（不修改 Pinger 全局 TestURL）
func (p *Pinger) PingNodeWithURL(node model.Node, overrideURL string) (int64, string) {
	if overrideURL == "" {
		return p.PingNodeWithDetail(node)
	}
	tag := strings.TrimSpace(node.Tag)
	if tag == "" {
		tag = node.ID
	}
	if p.ClashAddr != "" && tag != "" {
		delay, err := p.pingViaClashRetry(tag, NormalizeTestURL(overrideURL))
		if err == nil {
			return delay, "URL-Test"
		}
	}
	return p.tcpPing(node), "TCP"
}

// pingViaClashRetry 测速失败重试一次: 单次 delay 拨号经节点服务端
// 路由 (如 HK1 默认 WARP US 出口) 抖动大, 实机同一节点顺序测能通、
// 并发测超时; 重试一次把抖动失败与真故障分开。真故障节点多等一轮。
func (p *Pinger) pingViaClashRetry(tag, testURL string) (int64, error) {
	delay, err := p.pingViaClashWithURL(tag, testURL)
	if err == nil && delay > 0 {
		return delay, nil
	}
	if err != nil {
		return delay, err // Clash API 本身不可达, 重试无意义
	}
	return p.pingViaClashWithURL(tag, testURL)
}

func (p *Pinger) PingNodeWithDetail(node model.Node) (int64, string) {
	tag := strings.TrimSpace(node.Tag)
	if tag == "" {
		tag = node.ID
	}

	// 1. 如果配置了 Clash API 地址，优先通过 Sing-box Clash API 进行真实代理握手与端到端访问 (URL-Test)
	if p.ClashAddr != "" && tag != "" {
		delay, err := p.pingViaClashWithErr(tag)
		if err == nil {
			// Clash API 正常响应（无论是具体延迟还是测速超时 -1），这就是真实的 URL-Test
			return delay, "URL-Test"
		}
	}

	// 2. 仅在 Sing-box Clash API 完全不可达时（如内核未启动），回退到 TCP 端口连通性握手测试
	return p.tcpPing(node), "TCP"
}

func (p *Pinger) pingViaClashWithErr(tag string) (int64, error) {
	// 健壮性：非 http(s) 回落默认, http 升 https (见 NormalizeTestURL)
	return p.pingViaClashRetry(tag, NormalizeTestURL(p.TestURL))
}

// pingViaClashWithURL 通过 Sing-box Clash API 用指定 URL 测速节点 tag
func (p *Pinger) pingViaClashWithURL(tag string, testURL string) (int64, error) {
	reqURL := fmt.Sprintf("http://%s/proxies/%s/delay?timeout=%d&url=%s",
		p.ClashAddr,
		url.PathEscape(tag),
		p.Timeout.Milliseconds(),
		url.QueryEscape(testURL),
	)

	client := http.Client{Timeout: p.Timeout + 500*time.Millisecond}
	resp, err := client.Get(reqURL)
	if err != nil {
		return -1, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		var data struct {
			Delay int64 `json:"delay"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&data); err == nil && data.Delay > 0 {
			return data.Delay, nil
		}
	} else if resp.StatusCode == http.StatusGatewayTimeout || resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode == http.StatusServiceUnavailable {
		// 内核已找到该节点但真实请求超时/失败: 这是确定结果, 不再退回 TCP 掩盖问题
		return -1, nil
	}

	return -1, fmt.Errorf("clash api status %d", resp.StatusCode)
}

func (p *Pinger) tcpPing(node model.Node) int64 {
	// Hysteria2/TUIC/tsubasa 基于 UDP, TCP 握手测不出真实延迟, 只能靠内核 URL-Test
	if node.Protocol == model.ProtocolHysteria2 || node.Protocol == model.ProtocolTsubasa {
		return -1
	}
	target := fmt.Sprintf("%s:%d", node.Server, node.Port)
	start := time.Now()
	conn, err := net.DialTimeout("tcp", target, p.Timeout)
	if err != nil {
		return -1
	}
	conn.Close()
	return time.Since(start).Milliseconds()
}

func (p *Pinger) PingBatch(nodes []model.Node) map[string]int64 {
	results := make(map[string]int64)
	var mu sync.Mutex
	var wg sync.WaitGroup

	sem := make(chan struct{}, 20) // 最大并发度 20

	for _, n := range nodes {
		wg.Add(1)
		go func(node model.Node) {
			defer wg.Done()
			sem <- struct{}{}
			delay := p.PingNode(node)
			<-sem

			mu.Lock()
			results[node.ID] = delay
			mu.Unlock()
		}(n)
	}

	wg.Wait()
	return results
}
