//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

func createDesktopShortcut(target, workingDirectory string) error {
	escape := func(value string) string {
		return strings.ReplaceAll(value, "'", "''")
	}
	script := fmt.Sprintf(
		"$w=New-Object -ComObject WScript.Shell; "+
			"$p=Join-Path ([Environment]::GetFolderPath('Desktop')) 'AI Python 创作台.lnk'; "+
			"$s=$w.CreateShortcut($p); "+
			"$s.TargetPath='%s'; $s.WorkingDirectory='%s'; $s.Description='AI Python 创作台'; $s.Save()",
		escape(target),
		escape(workingDirectory),
	)
	return exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script).Run()
}
