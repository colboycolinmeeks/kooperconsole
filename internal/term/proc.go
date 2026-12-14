// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"path/filepath"
	"strings"
)

// Process is a program running in a tab.
type Process struct {
	Pid  int
	Name string   // the command's base name, e.g. "vim"
	Args []string // its arguments, when the system lets kc read them
}

// Foreground returns the process in the foreground of the tab: the leader
// of the PTY's foreground process group, which is the shell at a prompt and
// the command while one runs.
func (t *Term) Foreground() (Process, bool) {
	if t.ptmx == nil || t.exited.Load() {
		return Process{}, false
	}
	pgid, err := foregroundGroup(t.ptmx)
	if err != nil || pgid <= 0 {
		return Process{}, false
	}
	p, ok := processInfo(pgid)
	if !ok {
		return Process{}, false
	}
	return p, true
}

// IsShell reports whether p is the tab's own shell (so nothing is running).
func (t *Term) IsShell(p Process) bool { return p.Pid == t.Pid() }

// ProgramName is the name to show for p: for a script run by an
// interpreter (`node …/bin/claude`, `python -m x`), the script's name.
func ProgramName(p Process) string {
	name := strings.TrimPrefix(p.Name, "-")
	switch name {
	case "node", "bun", "deno", "python", "python3", "ruby", "perl":
		for _, a := range p.Args[min(1, len(p.Args)):] {
			if a == "" || strings.HasPrefix(a, "-") {
				continue
			}
			base := filepath.Base(a)
			base = strings.TrimSuffix(base, filepath.Ext(base))
			if base == "cli" || base == "index" || base == "main" {
				// …/@anthropic-ai/claude-code/cli.js: the package's name says more.
				dir := filepath.Base(filepath.Dir(a))
				if dir != "." && dir != "/" {
					base = dir
				}
			}
			return base
		}
	}
	return name
}

// Agent reports whether name is a coding agent kc knows, whose working and
// waiting states are shown on its tab.
func Agent(name string) bool {
	switch strings.ToLower(name) {
	case "claude", "claude-code", "codex", "aider", "gemini", "opencode", "goose", "amp", "cursor-agent", "crush":
		return true
	}
	return false
}
