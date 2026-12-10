//go:build linux

package core

import (
	"os/exec"
	"syscall"
)

// setChildAttrs: aerowrt 被 procd 强杀时, 内核向 sing-box 发 SIGTERM, 避免留下孤儿进程占着 tun0
func setChildAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
