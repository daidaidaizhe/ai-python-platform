//go:build !windows

package model

import "os/exec"

func configureModelProcess(cmd *exec.Cmd) {}
