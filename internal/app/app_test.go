// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/colboycolinmeeks/kooperconsole/internal/gui"
	"github.com/colboycolinmeeks/kooperconsole/internal/version"
)

// The tests never open a window: kc runs as it would in a terminal.
func TestMain(m *testing.M) {
	os.Setenv("KC_UI", "tui")
	os.Exit(m.Run())
}

func run(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestHelpDocumentsEveryFlag(t *testing.T) {
	_, help, _ := run("--help")
	fs, _ := newFlagSet(&bytes.Buffer{})
	fs.VisitAll(func(f *flag.Flag) {
		want := "--" + f.Name
		if len(f.Name) == 1 {
			want = "-" + f.Name + ","
		}
		if !strings.Contains(help, want) {
			t.Errorf("--help doesn't mention %s", want)
		}
	})
	for _, sub := range []string{"kc status", "kc hook claude", "kc integration"} {
		if !strings.Contains(help, sub) {
			t.Errorf("--help doesn't mention %s", sub)
		}
	}
}

func TestVersionAndSubcommands(t *testing.T) {
	if code, out, _ := run("--version"); code != 0 || !strings.Contains(out, version.Version) {
		t.Errorf("--version: %d %q", code, out)
	}
	code, out, _ := run("hook", "claude")
	var v map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || v["hooks"] == nil {
		t.Errorf("hook claude must print JSON with hooks: %d %s", code, out)
	}
	if code, out, _ := run("integration", "zsh"); code != 0 || !strings.Contains(out, "_kc_precmd") {
		t.Errorf("integration zsh: %d", code)
	}
	if code, _, _ := run("integration", "tcsh"); code != exitUsage {
		t.Errorf("integration tcsh: %d", code)
	}
	if code, out, _ := run("--setup-ghostty"); code != 0 || !strings.Contains(out, "performable:super+c=copy_to_clipboard") {
		t.Errorf("--setup-ghostty: %q", out)
	}
	if code, out, _ := run("--changelog"); code != 0 || !strings.Contains(out, "# Changelog") {
		t.Errorf("--changelog: %d", code)
	}
}

func TestStatus(t *testing.T) {
	t.Setenv("KC_NONCE", "")
	if code, _, _ := run("status", "working"); code != 0 {
		t.Errorf("outside kc, status does nothing and succeeds: %d", code)
	}
	if code, _, _ := run("status", "dancing"); code != exitUsage {
		t.Errorf("unknown state: %d", code)
	}
	// With no terminal to write to, the report goes to the tab's folder.
	dir := t.TempDir()
	t.Setenv("KC_NONCE", "n")
	t.Setenv("KC_DIR", dir)
	if _, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil {
		t.Skip("this test runs with a terminal")
	}
	run("status", "attention", "Approve", "this?")
	b, _ := os.ReadFile(filepath.Join(dir, "status"))
	if string(b) != "blocked\nApprove this?" {
		t.Errorf("status file = %q", b)
	}
}

func TestBadOptions(t *testing.T) {
	cases := [][]string{{"--theme", "pink"}, {"--prefix", "hyper+q"}, {"--restore", "some"}, {"--nope"}, {"a", "b"}}
	for _, c := range cases {
		if code, _, _ := run(c...); code != exitUsage {
			t.Errorf("%v: exit %d, want %d", c, code, exitUsage)
		}
	}
}

func TestNotATerminal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if runtime.GOOS != "windows" { // where the Command Prompt is the default
		t.Setenv("SHELL", "/bin/sh")
	}
	code, _, errOut := run()
	if code != exitError || !strings.Contains(errOut, "runs in a terminal") {
		t.Errorf("without a terminal: %d %q", code, errOut)
	}
}

func TestChooseWindow(t *testing.T) {
	for _, c := range []struct {
		tui, gui bool
		setting  string
		want     bool
		err      bool
	}{
		{true, false, "gui", false, false},
		{false, false, "tui", false, false},
		{false, true, "tui", gui.Available, !gui.Available},
		{false, false, "gui", gui.Available, !gui.Available},
		{true, true, "", false, true},
		{false, false, "sideways", false, true},
	} {
		got, err := chooseWindow(c.tui, c.gui, c.setting)
		if got != c.want || (err != nil) != c.err {
			t.Errorf("chooseWindow(%v, %v, %q) = %v, %v", c.tui, c.gui, c.setting, got, err)
		}
	}
	t.Setenv("SSH_TTY", "/dev/ttys001")
	if got, _ := chooseWindow(false, false, "auto"); got {
		t.Errorf("over ssh, auto should run in the terminal")
	}
}

func TestLoginShell(t *testing.T) {
	passwd := "root:x:0:0:root:/root:/bin/bash\n# comment\ncolin:x:1000:1000:Colin:/home/colin:/usr/bin/fish\n"
	if got := passwdShell(passwd, "colin"); got != "/usr/bin/fish" {
		t.Errorf("passwdShell = %q", got)
	}
	if got := passwdShell(passwd, "nobody"); got != "" {
		t.Errorf("passwdShell for someone not listed = %q", got)
	}
	// On this machine, whatever it says must be a program that exists.
	if sh := loginShell(); sh != "" {
		if _, err := os.Stat(sh); err != nil {
			t.Errorf("loginShell = %q: %v", sh, err)
		}
	}
	if defaultShell() == "" {
		t.Errorf("no default shell")
	}
}

func TestClipboardWriteSetting(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("SHELL", "/bin/sh")
	os.MkdirAll(filepath.Join(dir, "kc"), 0o700)
	os.WriteFile(filepath.Join(dir, "kc", "config"), []byte("clipboard-write = always\n"), 0o600)
	code, _, errOut := run()
	if code != exitUsage || !strings.Contains(errOut, "clipboard-write must be current, allow or deny") {
		t.Errorf("a wrong clipboard-write: %d %q", code, errOut)
	}
	os.WriteFile(filepath.Join(dir, "kc", "config"), []byte("clipboard-write = deny\n"), 0o600)
	if code, _, errOut := run(); strings.Contains(errOut, "clipboard-write") {
		t.Errorf("clipboard-write = deny is refused: %d %q", code, errOut)
	}
}
