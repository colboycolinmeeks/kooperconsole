// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build !darwin

package term

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// processInfo reads a process's name and arguments from /proc (Linux;
// FreeBSD with procfs mounted). Elsewhere it finds nothing, and tabs are
// named after their folder.
func processInfo(pid int) (Process, bool) {
	dir := "/proc/" + strconv.Itoa(pid)
	p := Process{Pid: pid}
	if b, err := os.ReadFile(dir + "/comm"); err == nil {
		p.Name = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(dir + "/cmdline"); err == nil && len(b) > 0 {
		p.Args = strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
		if p.Name == "" || len(p.Name) >= 15 {
			p.Name = filepath.Base(p.Args[0])
		}
	}
	return p, p.Name != ""
}
