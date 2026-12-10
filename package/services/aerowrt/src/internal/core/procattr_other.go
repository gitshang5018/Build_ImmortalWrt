//go:build !linux

package core

import "os/exec"

func setChildAttrs(cmd *exec.Cmd) {}
