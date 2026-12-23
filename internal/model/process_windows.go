//go:build windows

package model

import (
	"os/exec"
	"syscall"
)

func configureModelProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
}
