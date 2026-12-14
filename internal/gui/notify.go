// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package gui

import (
	"os/exec"
	"runtime"
	"strings"
)

// notify shows a desktop notification, with the system's own tool:
// osascript on macOS, notify-send on Linux and the BSDs. Where there's
// none it does nothing.
func notify(title, body string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		q := func(s string) string {
			return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
		}
		cmd = exec.Command("osascript", "-e", "display notification "+q(body)+" with title "+q(title))
	case "windows":
		return
	default:
		if _, err := exec.LookPath("notify-send"); err != nil {
			return
		}
		cmd = exec.Command("notify-send", "--app-name=Kooper Console", title, body)
	}
	go func() { _ = cmd.Run() }()
}
