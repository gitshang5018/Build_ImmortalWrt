package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// 订阅下载: 先直连, 失败改走本地 socks5 代理 (sing-box mixed 入站 2080)。
// 实测部分订阅域名直连超时 (被墙/线路不通), 经代理可达; 订阅服务器证书链
// 不完整时经代理再以跳过校验重试一次。直连路径始终严格校验。
var (
	subscriptionProxyAddr   = "127.0.0.1:2080"
	subscriptionDirectWait  = 8 * time.Second
	subscriptionProxyWait   = 30 * time.Second
	subscriptionMaxBodySize = int64(10 << 20)
)

func fetchSubscription(rawURL string) ([]byte, error) {
	body, directErr := fetchSubscriptionOnce(rawURL, &http.Client{Timeout: subscriptionDirectWait})
	if directErr == nil {
		return body, nil
	}

	proxyClient := &http.Client{
		Timeout: subscriptionProxyWait,
		Transport: &http.Transport{
			DialContext:           socks5DialContext(subscriptionProxyAddr),
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
		},
	}
	body, proxyErr := fetchSubscriptionOnce(rawURL, proxyClient)
	if proxyErr == nil {
		log.Printf("[WARN] 订阅直连下载失败, 已改走本地代理 %s 成功: %v", subscriptionProxyAddr, directErr)
		return body, nil
	}

	if isCertError(proxyErr) {
		insecureClient := &http.Client{
			Timeout: subscriptionProxyWait,
			Transport: &http.Transport{
				DialContext:           socks5DialContext(subscriptionProxyAddr),
				TLSHandshakeTimeout:   15 * time.Second,
				ResponseHeaderTimeout: 20 * time.Second,
				TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // 订阅服务器证书链不完整时的兜底, 仅经代理路径
			},
		}
		body, insecureErr := fetchSubscriptionOnce(rawURL, insecureClient)
		if insecureErr == nil {
			log.Printf("[WARN] 订阅服务器证书校验失败, 已跳过校验经本地代理下载成功: %v", proxyErr)
			return body, nil
		}
		return nil, fmt.Errorf("direct: %v; proxy: %v; proxy insecure: %v", directErr, proxyErr, insecureErr)
	}
	return nil, fmt.Errorf("direct: %v; proxy: %v", directErr, proxyErr)
}

func fetchSubscriptionOnce(rawURL string, client *http.Client) ([]byte, error) {
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "v2rayN/6.23 clash-meta aerowrt")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, subscriptionMaxBodySize))
}

func isCertError(err error) bool {
	if err == nil {
		return false
	}
	var certErr *tls.CertificateVerificationError
	if errors.As(err, &certErr) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "x509:") || strings.Contains(msg, "certificate")
}

// socks5DialContext 最小 socks5 CONNECT 客户端 (无认证, 域名远程解析),
// 避免为一个兜底路径引入 golang.org/x/net 依赖。
func socks5DialContext(proxyAddr string) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", proxyAddr)
		if err != nil {
			return nil, fmt.Errorf("连接本地代理 %s 失败: %w", proxyAddr, err)
		}
		if deadline, ok := ctx.Deadline(); ok {
			_ = conn.SetDeadline(deadline)
		}
		if err := socks5Handshake(conn, addr); err != nil {
			conn.Close()
			return nil, err
		}
		_ = conn.SetDeadline(time.Time{})
		return conn, nil
	}
}

func socks5Handshake(conn net.Conn, addr string) error {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return err
	}
	// 握手: VER=5, 1 种方法, NO AUTH
	if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		return err
	}
	buf := make([]byte, 2)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return err
	}
	if buf[0] != 0x05 || buf[1] != 0x00 {
		return fmt.Errorf("socks5 握手失败: %v", buf)
	}
	// CONNECT 请求
	req := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			req = append(req, 0x01)
			req = append(req, ip4...)
		} else {
			req = append(req, 0x04)
			req = append(req, ip.To16()...)
		}
	} else {
		if len(host) > 255 {
			return fmt.Errorf("域名过长: %s", host)
		}
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	req = append(req, byte(port>>8), byte(port))
	if _, err := conn.Write(req); err != nil {
		return err
	}
	// 响应: VER REP RSV ATYP BND.ADDR BND.PORT
	head := make([]byte, 4)
	if _, err := io.ReadFull(conn, head); err != nil {
		return err
	}
	if head[0] != 0x05 {
		return fmt.Errorf("socks5 响应版本异常: %d", head[0])
	}
	if head[1] != 0x00 {
		return fmt.Errorf("socks5 CONNECT 失败, REP=%d", head[1])
	}
	var addrLen int
	switch head[3] {
	case 0x01:
		addrLen = 4
	case 0x04:
		addrLen = 16
	case 0x03:
		lenBuf := make([]byte, 1)
		if _, err := io.ReadFull(conn, lenBuf); err != nil {
			return err
		}
		addrLen = int(lenBuf[0])
	default:
		return fmt.Errorf("socks5 响应地址类型异常: %d", head[3])
	}
	if _, err := io.ReadFull(conn, make([]byte, addrLen+2)); err != nil {
		return err
	}
	return nil
}
