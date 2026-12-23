// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package shellint

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// pwshTab is PowerShell started as kc starts it, in a terminal of kc's: it
// asks the terminal things, and waits for the answers.
type pwshTab struct {
	t      *testing.T
	tm     *term.Term
	events chan term.Event
	dir    string // $KC_DIR
}

func startPwsh(t *testing.T, profile string) *pwshTab {
	t.Helper()
	path, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("pwsh isn't installed")
	}
	home, tabDir := t.TempDir(), t.TempDir()
	conf := filepath.Join(home, ".config", "powershell")
	os.MkdirAll(conf, 0o700)
	if err := os.WriteFile(filepath.Join(conf, "profile.ps1"), []byte(profile), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, err := Install(filepath.Join(t.TempDir(), "integration"))
	if err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"XDG_DATA_HOME="+filepath.Join(home, ".local"), "XDG_CACHE_HOME="+filepath.Join(home, ".cache"),
		"TERM=xterm-256color", "KC_NONCE=n0nce", "KC_DIR="+tabDir, "POWERSHELL_UPDATECHECK=Off", "POWERSHELL_TELEMETRY_OPTOUT=1")
	l := Prepare(path, dir, true, env)
	p := &pwshTab{t: t, events: make(chan term.Event, 1024), dir: tabDir}
	p.tm, err = term.Start(term.Options{ID: "p", Argv: l.Argv, Arg0: l.Arg0, Dir: home, Env: l.Env,
		Cols: 100, Rows: 40, Nonce: "n0nce", Events: p.events})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.tm.Close)
	return p
}

// wait reads events until one matches.
func (p *pwshTab) wait(what string, match func(term.Event) bool) term.Event {
	p.t.Helper()
	timeout := time.After(20 * time.Second)
	for {
		select {
		case ev := <-p.events:
			if match(ev) {
				return ev
			}
		case <-timeout:
			p.t.Fatalf("no %s; the screen:\n%s", what, p.tm.Screen())
		}
	}
}

func (p *pwshTab) kind(k term.EventKind, text string) term.Event {
	p.t.Helper()
	return p.wait(text, func(ev term.Event) bool { return ev.Kind == k && (text == "" || ev.Text == text) })
}

// run types a line and checks what kc hears of it.
func (p *pwshTab) run(line string, code int) {
	p.t.Helper()
	p.tm.SendText(line + "\r")
	p.kind(term.EvCommand, line)
	if ev := p.wait("end of "+line, func(ev term.Event) bool { return ev.Kind == term.EvDone }); ev.Code != code {
		p.t.Errorf("%s ended %d, want %d", line, ev.Code, code)
	}
	p.kind(term.EvPrompt, "")
}

func (p *pwshTab) request(s string) {
	if err := os.WriteFile(filepath.Join(p.dir, "request"), []byte(s), 0o600); err != nil {
		p.t.Fatal(err)
	}
	p.tm.SendText(term.RequestKeyF12)
}

func (p *pwshTab) output() string {
	sel, _ := p.tm.LastCommandOutput()
	return p.tm.Text(sel)
}

func TestPwsh(t *testing.T) {
	p := startPwsh(t, "Write-Host PROFILE-RAN\nfunction prompt { \"$?/$LASTEXITCODE> \" }\n")
	if ev := p.wait("hello", func(ev term.Event) bool { return ev.Kind == term.EvHello }); ev.Text != "pwsh" || ev.Title != "request,cut,f12" {
		t.Errorf("hello: %+v", ev)
	}
	p.kind(term.EvPrompt, "")
	if !strings.Contains(p.tm.Screen(), "PROFILE-RAN") {
		t.Errorf("the profile didn't run:\n%s", p.tm.Screen())
	}

	// How commands end: a program, PowerShell's own, and then a program
	// again with an old error still there.
	p.run("sh -c 'exit 7'", 7)
	p.run("Get-Item /nowhere", 1)
	p.run("sh -c 'exit 3'", 3)
	p.run("nosuchcommand", 1)
	p.run("echo 'héllo'", 0)
	if got := p.output(); got != "héllo" {
		t.Errorf("output %q", got)
	}

	p.tm.SendText("cd /\r")
	p.kind(term.EvCwd, "/")
	p.kind(term.EvPrompt, "")

	// What's being typed, read off the screen, without what PSReadLine
	// suggests from its history.
	p.tm.SendText("ech")
	p.wait("typed ech", func(ev term.Event) bool { return ev.Kind == term.EvTyped && ev.Text == "ech" && ev.Value == 3 })
	// Your prompt still sees how the last command ended.
	for _, want := range []string{"False/7> ", "True/3> "} {
		if !strings.Contains(p.tm.Screen(), want) {
			t.Errorf("no prompt %q:\n%s", want, p.tm.Screen())
		}
	}

	// Requests: insert replaces what's typed, cut takes some out, and an
	// empty insert clears the line.
	p.request("insert\necho 'in serted' 'a  b'")
	p.kind(term.EvTyped, "echo 'in serted' 'a  b'")
	p.request("cut\n4 16")
	p.kind(term.EvTyped, "echo 'a  b'")
	p.tm.SendText("\r")
	p.kind(term.EvCommand, "echo 'a  b'")
	p.kind(term.EvPrompt, "")
	p.tm.SendText("junk")
	p.kind(term.EvTyped, "junk")
	p.request("insert\n")
	p.wait("an empty line", func(ev term.Event) bool { return ev.Kind == term.EvTyped && ev.Text == "" })
	p.run("echo cleared", 0)
}
