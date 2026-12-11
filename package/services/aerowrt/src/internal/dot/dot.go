// Package dot 提供内置 DoT (DNS over TLS) 服务: 在 853 端口终止 TLS,
// 把解密后的 DNS 查询转发到本机明文 DNS 入口 (DotPort, 127.0.0.1)。
//
// 用途: 外网 Android 私人 DNS。Lucky 的端口转发是原始字节转发, 不能在
// TCP 流上终止 TLS, 所以 TLS 必须在路由器上终止: 手机 → NAS Lucky
// (TCP 853 端口转发, 加密字节原样透传) → 路由器 853 (这里终止 TLS)
// → 本机 DNS 入口 → sing-box DNS (分流/拦截全生效)。
// 证书 (Lucky 里 ACME 申请的) 需复制到路由器, 续期后替换文件即可,
// GetCertificate 按需读盘, 文件更新后自动生效, 不用重启。
package dot

import (
	"crypto/tls"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"time"
)

// Server 为 DoT TLS 终止服务: 监听 :853, 每条连接解密后透传到本机明文 DNS 入口。
// DNS over TCP 与 DoT 都是 2 字节长度前缀的 DNS 消息, 不用解析, 直接双向透传。
type Server struct {
	mu       sync.Mutex
	listener net.Listener
	certFile string
	keyFile  string
	backend  string // 如 127.0.0.1:8853
	running  bool
	stopCh   chan struct{}

	cert     *tls.Certificate
	certMod  time.Time
	keyMod   time.Time
}

// New 建一个 DoT 服务。certFile/keyFile 为路由器上的证书与私钥 (PEM),
// backend 为本机明文 DNS 入口地址 (如 127.0.0.1:8853)。
func New(certFile, keyFile, backend string) *Server {
	return &Server{certFile: certFile, keyFile: keyFile, backend: backend}
}

// SetBackend 改转发目标 (DotPort 变化时调用, 已建立的连接不受影响)。
func (s *Server) SetBackend(backend string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.backend = backend
}

// getCertificate 按需加载证书: 文件更新 (mtime 变化) 后自动重载, 续期不用重启。
func (s *Server) getCertificate(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	certStat, err := os.Stat(s.certFile)
	if err != nil {
		return nil, err
	}
	keyStat, err := os.Stat(s.keyFile)
	if err != nil {
		return nil, err
	}
	if s.cert == nil || !certStat.ModTime().Equal(s.certMod) || !keyStat.ModTime().Equal(s.keyMod) {
		cert, err := tls.LoadX509KeyPair(s.certFile, s.keyFile)
		if err != nil {
			return nil, err
		}
		s.cert = &cert
		s.certMod = certStat.ModTime()
		s.keyMod = keyStat.ModTime()
		log.Printf("[DoT] 证书已加载: %s", s.certFile)
	}
	return s.cert, nil
}

// Start 在 0.0.0.0:853 上启动 DoT 服务 (已在运行则什么都不做)。
// 证书缺失时返回错误 (调用方据此提示用户上传证书)。
func (s *Server) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil
	}
	if _, err := os.Stat(s.certFile); err != nil {
		return err
	}
	if _, err := os.Stat(s.keyFile); err != nil {
		return err
	}
	cfg := &tls.Config{
		GetCertificate: s.getCertificate,
		MinVersion:     tls.VersionTLS12,
		NextProtos:     []string{"dot"},
	}
	ln, err := tls.Listen("tcp", ":853", cfg)
	if err != nil {
		return err
	}
	s.listener = ln
	s.running = true
	s.stopCh = make(chan struct{})
	go s.acceptLoop()
	log.Printf("[DoT] DoT 服务已启动: 0.0.0.0:853 -> %s", s.backend)
	return nil
}

// Stop 停止 DoT 服务 (未运行则什么都不做)。
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	close(s.stopCh)
	s.listener.Close()
	s.running = false
	log.Printf("[DoT] DoT 服务已停止")
}

// IsRunning 返回 DoT 服务是否在运行。
func (s *Server) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

func (s *Server) acceptLoop() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.stopCh:
				return
			default:
				log.Printf("[DoT] Accept 失败: %v", err)
				continue
			}
		}
		go s.handleConn(conn)
	}
}

func (s *Server) handleConn(client net.Conn) {
	defer client.Close()
	backend, err := net.DialTimeout("tcp", s.backend, 5*time.Second)
	if err != nil {
		log.Printf("[DoT] 连接后端 %s 失败: %v", s.backend, err)
		return
	}
	defer backend.Close()
	done := make(chan struct{}, 2)
	go func() {
		io.Copy(backend, client)
		done <- struct{}{}
	}()
	go func() {
		io.Copy(client, backend)
		done <- struct{}{}
	}()
	<-done
}
