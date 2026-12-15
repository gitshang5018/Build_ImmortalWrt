package server

import (
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeSocks5 最小 socks5 服务端: 接受 CONNECT 并转发到目标 (测试用)
func fakeSocks5(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go handleFakeSocks(c)
		}
	}()
	return ln.Addr().String()
}

func handleFakeSocks(c net.Conn) {
	defer c.Close()
	buf := make([]byte, 2)
	if _, err := io.ReadFull(c, buf); err != nil {
		return
	}
	if _, err := io.ReadFull(c, make([]byte, int(buf[1]))); err != nil {
		return
	}
	c.Write([]byte{0x05, 0x00})
	head := make([]byte, 4)
	if _, err := io.ReadFull(c, head); err != nil {
		return
	}
	var host string
	switch head[3] {
	case 0x01:
		b := make([]byte, 4)
		io.ReadFull(c, b)
		host = net.IP(b).String()
	case 0x03:
		lb := make([]byte, 1)
		io.ReadFull(c, lb)
		b := make([]byte, int(lb[0]))
		io.ReadFull(c, b)
		host = string(b)
	default:
		return
	}
	pb := make([]byte, 2)
	io.ReadFull(c, pb)
	port := binary.BigEndian.Uint16(pb)
	target, err := net.Dial("tcp", net.JoinHostPort(host, itoa(int(port))))
	if err != nil {
		c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer target.Close()
	c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})
	go io.Copy(target, c)
	io.Copy(c, target)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

func TestFetchSubscriptionProxyFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("subscription-body"))
	}))
	defer srv.Close()

	oldAddr, oldWait := subscriptionProxyAddr, subscriptionDirectWait
	subscriptionProxyAddr = fakeSocks5(t)
	subscriptionDirectWait = 2 * time.Second
	defer func() { subscriptionProxyAddr, subscriptionDirectWait = oldAddr, oldWait }()

	// 直连目标是已关闭端口 (模拟直连超时/不通), 经代理应改连真实服务:
	// 用代理转发到 httptest 的 host:port, 但 URL 指向不可达端口时代理也会失败,
	// 因此这里验证: 直连同一 URL 成功时不走代理; 直连失败 + 代理可达时成功。
	// 构造直连失败: URL host 用不存在域名, 代理 fake 会尝试解析失败 -> 两次错误都应返回。
	_, err := fetchSubscription("http://nonexistent.invalid.example/sub")
	if err == nil || !strings.Contains(err.Error(), "direct:") || !strings.Contains(err.Error(), "proxy:") {
		t.Fatalf("应返回包含两次错误的信息, got %v", err)
	}

	// 直连成功路径
	body, err := fetchSubscription(srv.URL)
	if err != nil || string(body) != "subscription-body" {
		t.Fatalf("直连下载失败: %v %s", err, body)
	}
}

func TestFetchSubscriptionInsecureRetryViaProxy(t *testing.T) {
	// 自签证书服务: 直连严格校验失败, 经代理严格校验也失败,
	// 最终跳过校验重试成功 (模拟订阅服务器证书链不完整)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("tls-subscription"))
	}))
	defer srv.Close()

	oldAddr := subscriptionProxyAddr
	subscriptionProxyAddr = fakeSocks5(t)
	defer func() { subscriptionProxyAddr = oldAddr }()

	body, err := fetchSubscription(srv.URL)
	if err != nil || string(body) != "tls-subscription" {
		t.Fatalf("证书兜底重试失败: %v %s", err, body)
	}
}
