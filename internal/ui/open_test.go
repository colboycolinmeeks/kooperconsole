// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// TestOpenFromHints: after space, a label opens what it names.
func TestOpenFromHints(t *testing.T) {
	t.Setenv("SSH_TTY", "")
	t.Setenv("SSH_CONNECTION", "")
	m := testModel(t)
	m.cfg.Editor = "nvim"
	var opened, copied []string
	m.cfg.OpenURL = func(u string) error { opened = append(opened, u); return nil }
	m.cfg.Copy = func(s string) error { copied = append(copied, s); return nil }
	repo := filepath.Join(m.cfg.Home, "it's a repo")
	os.MkdirAll(filepath.Join(repo, ".git"), 0o700)
	os.MkdirAll(filepath.Join(repo, "web", "src"), 0o700)
	os.WriteFile(filepath.Join(repo, "web", "src", "app.ts"), nil, 0o600)
	tb := m.cur()
	tb.folder = filepath.Join(repo, "web")
	tb.atPrompt = true
	tb.term.Unsent()
	open := func(text string) string {
		t.Helper()
		m.msg = ""
		tb.term.Feed([]byte("\x1b[H\x1b[2J" + text + "\r\n"))
		press(m, "ctrl+]", "space", "space")
		if m.hints == nil || !m.hints.open {
			t.Fatalf("no hints for %q", text)
		}
		typeText(m, "a")
		return string(tb.term.Unsent())
	}

	open("see https://example.com/x.")
	if strings.Join(opened, " ") != "https://example.com/x" || len(copied) != 0 {
		t.Errorf("opened %q, copied %q", opened, copied)
	}
	// Never what the system might run, or anything else.
	for _, u := range []string{"file:///Applications/X.app", "ssh://host/x"} {
		if sent := open(u); len(opened) != 1 || sent != "" || !m.msgErr {
			t.Errorf("%s: opened %q, sent %q, said %q", u, opened, sent, m.msg)
		}
	}

	file := strings.ReplaceAll(filepath.Join(repo, "web", "src", "app.ts"), "'", `'\''`)
	for in, want := range map[string]string{
		"src/app.ts:4:2: error":       "\x15 nvim +4 '" + file + "'\r",
		"--- a/web/src/app.ts":        "\x15 nvim '" + file + "'\r", // from the top of the repository
		"web/src/app.ts:12 is broken": "\x15 nvim +12 '" + file + "'\r",
		"src/missing.ts:3":            "",
	} {
		if sent := open(in); sent != want {
			t.Errorf("%q sent %q, want %q (%s)", in, sent, want, m.msg)
		}
	}

	// Over ssh, the paths are the other machine's.
	tb.fgName = "ssh"
	if sent := open("src/app.ts:4"); sent != "" || !strings.Contains(m.msg, "connected to") {
		t.Errorf("in ssh: sent %q, said %q", sent, m.msg)
	}
	tb.fgName = ""

	// Something running: the editor gets a tab of its own.
	tb.atPrompt, tb.running = false, true
	if sent := open("src/app.ts:4"); sent != "" || len(m.tabs) != 2 || m.cur() == tb || !strings.HasPrefix(m.cur().startCmd, " nvim +4 ") {
		t.Errorf("while busy: sent %q, %d tabs", sent, len(m.tabs))
	}
	ev(m, m.cur(), term.Event{Kind: term.EvHello, Text: "bash"})
	ev(m, m.cur(), term.Event{Kind: term.EvPrompt})
	if m.cur().startCmd != "" {
		t.Error("the editor should start at the first prompt")
	}
}

func TestEditCommand(t *testing.T) {
	m := testModel(t)
	for editor, want := range map[string]string{
		"vim":           " vim +4 /x/a.go",
		"/usr/bin/nano": " /usr/bin/nano +4 /x/a.go",
		"code --wait":   " code --wait -g /x/a.go:4:2",
		"hx":            " hx /x/a.go:4:2",
		"mate -w":       " mate -w -l 4 /x/a.go",
		"some-editor":   " some-editor /x/a.go",
	} {
		m.cfg.Editor = editor
		if got := m.editCommand("/x/a.go", 4, 2); got != want {
			t.Errorf("%s: %q, want %q", editor, got, want)
		}
	}
	m.cfg.Editor, m.cfg.Shell = "vim", "/usr/local/bin/pwsh"
	if got := m.editCommand("/x/it's.go", 4, 0); got != " vim +4 '/x/it''s.go'" {
		t.Errorf("in PowerShell: %q", got)
	}
}
