package dnsmasq

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureAndRemoveForward(t *testing.T) {
	dir := t.TempDir()
	origPath := ConfPath
	ConfPath = filepath.Join(dir, "aerowrt.conf")
	defer func() { ConfPath = origPath }()

	restarts := 0
	origRestart := restartFunc
	restartFunc = func() error { restarts++; return nil }
	defer func() { restartFunc = origRestart }()

	// 首次写入: 文件生成 + 重启一次
	if err := EnsureForward(); err != nil {
		t.Fatalf("EnsureForward: %v", err)
	}
	data, err := os.ReadFile(ConfPath)
	if err != nil {
		t.Fatalf("conf not written: %v", err)
	}
	if !strings.Contains(string(data), "server=127.0.0.1#5354") {
		t.Fatalf("conf missing server line: %q", string(data))
	}
	if !strings.Contains(string(data), "no-resolv") {
		t.Fatalf("conf missing no-resolv: %q", string(data))
	}
	if restarts != 1 {
		t.Fatalf("expected 1 restart, got %d", restarts)
	}

	// 内容已正确时再次调用: 不重启
	if err := EnsureForward(); err != nil {
		t.Fatalf("EnsureForward again: %v", err)
	}
	if restarts != 1 {
		t.Fatalf("idempotent EnsureForward should not restart, got %d restarts", restarts)
	}

	// 删除: 文件消失 + 再重启一次
	if err := RemoveForward(); err != nil {
		t.Fatalf("RemoveForward: %v", err)
	}
	if _, err := os.Stat(ConfPath); !os.IsNotExist(err) {
		t.Fatalf("conf should be removed")
	}
	if restarts != 2 {
		t.Fatalf("expected 2 restarts, got %d", restarts)
	}

	// 文件已不存在时再次删除: 不重启
	if err := RemoveForward(); err != nil {
		t.Fatalf("RemoveForward again: %v", err)
	}
	if restarts != 2 {
		t.Fatalf("idempotent RemoveForward should not restart, got %d restarts", restarts)
	}
}
