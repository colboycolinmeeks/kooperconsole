// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package shellint

import (
	"bytes"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

// run starts shell with the integration, as kc does, in a temporary HOME
// with the given dotfiles, types input, and returns what the shell wrote.
func run(t *testing.T, shell string, dotfiles map[string]string, steps []string) string {
	t.Helper()
	path, err := exec.LookPath(shell)
	if err != nil {
		t.Skipf("%s isn't installed", shell)
	}
	home := t.TempDir()
	for name, body := range dotfiles {
		p := filepath.Join(home, name)
		os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dir, err := Install(filepath.Join(t.TempDir(), "integration"))
	if err != nil {
		t.Fatal(err)
	}
	tabDir := t.TempDir()
	env := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "TERM=xterm-256color",
		"KC_NONCE=n0nce", "KC_DIR=" + tabDir, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config")}
	l := Prepare(path, dir, true, env)
	cmd := exec.Command(l.Argv[0], l.Argv[1:]...)
	cmd.Args[0] = l.Arg0
	cmd.Env = l.Env
	cmd.Dir = home
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 120, Rows: 40})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out bytes.Buffer
	done := make(chan struct{})
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := f.Read(buf)
			out.Write(buf[:n])
			if err != nil {
				close(done)
				return
			}
		}
	}()
	time.Sleep(1500 * time.Millisecond)
	for _, line := range steps {
		if strings.HasPrefix(line, "@request:") {
			// Write a request and press the request key, as kc does.
			req := strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(line, "@request:"), "\n"), `\n`, "\n")
			os.WriteFile(filepath.Join(tabDir, "request"), []byte(req), 0o600)
			f.Write([]byte("\x1b[9919~"))
			time.Sleep(300 * time.Millisecond)
			continue
		}
		f.Write([]byte(line))
		time.Sleep(400 * time.Millisecond)
	}
	f.Write([]byte("exit\n"))
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		cmd.Process.Kill()
	}
	cmd.Wait()
	return out.String()
}

var kcSeq = regexp.MustCompile(`\x1b\]7766;([^;\a]*);([^;\a]*);?([^\a]*)\a`)

type seq struct{ kind, payload string }

func sequences(t *testing.T, out string) []seq {
	var got []seq
	for _, m := range kcSeq.FindAllStringSubmatch(out, -1) {
		if m[1] != "n0nce" {
			t.Errorf("sequence with nonce %q", m[1])
		}
		p := m[3]
		if m[2] == "cwd" || m[2] == "cmd" {
			b, err := base64.StdEncoding.DecodeString(p)
			if err != nil {
				t.Errorf("%s payload %q: %v", m[2], p, err)
			}
			p = string(b)
		}
		got = append(got, seq{m[2], p})
	}
	return got
}

func has(got []seq, kind, payload string) bool {
	for _, s := range got {
		if s.kind == kind && s.payload == payload {
			return true
		}
	}
	return false
}

func checkShell(t *testing.T, shell string, dotfiles map[string]string, marker, caps string) {
	requests := strings.Contains(caps, "request")
	buf := strings.Contains(caps, "buf")
	steps := []string{"echo", " one\n", "mkdir -p sub && cd sub\n", "false\n"}
	if requests {
		// Two words, quoted, so what it prints isn't the line shown: bash
		// once ran an inserted command without its arguments.
		steps = append(steps, "@request:insert\\necho 'in serted' 'a  b'", "\n")
		// An empty insert (esc in kc) clears what's typed.
		steps = append(steps, "echo junk", "@request:insert\\n", "echo cleared\n")
	}
	out := run(t, shell, dotfiles, steps)
	got := sequences(t, out)
	if !strings.Contains(out, marker) {
		t.Errorf("the user's own startup file didn't run (no %q in output)", marker)
	}
	if !has(got, "hello", shell+";"+caps) {
		t.Errorf("no hello: %q", got)
	}
	want := []seq{{"cmd", "echo one"}, {"done", "0"}, {"cmd", "false"}, {"done", "1"}}
	if requests {
		want = append(want, seq{"cmd", "echo 'in serted' 'a  b'"}, seq{"cmd", "echo cleared"})
	}
	for _, want := range want {
		if !has(got, want.kind, want.payload) {
			t.Errorf("missing %s %q in %q", want.kind, want.payload, got)
		}
	}
	sub := false
	for _, s := range got {
		if s.kind == "cwd" && strings.HasSuffix(s.payload, "/sub") {
			sub = true
		}
	}
	if !sub {
		t.Errorf("no cwd for sub: %q", got)
	}
	if requests && !strings.Contains(out, "in serted a  b\r\n") {
		t.Errorf("the inserted command didn't run")
	}
	if buf && !has(got, "buf", "4;echo") {
		t.Errorf("no buf report while typing: %q", got)
	}
}

func TestZsh(t *testing.T) {
	checkShell(t, "zsh", map[string]string{
		".zshenv": "export FROM_ZSHENV=1\n",
		".zshrc":  "echo ZSHRC-RAN-$FROM_ZSHENV\nPROMPT='%% '\n",
	}, "ZSHRC-RAN-1", "request,buf,cut")
}

func TestBash(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("kc has no shell integration on Windows yet")
	}
	// macOS's own bash is 3.2, which reports commands but can't take
	// requests (no READLINE_LINE).
	caps := "request,cut"
	if out, _ := exec.Command("bash", "--version").Output(); strings.Contains(string(out), "version 3.") {
		caps = ""
	}
	checkShell(t, "bash", map[string]string{
		".bash_profile": "echo PROFILE-RAN\nPS1='$ '\n",
	}, "PROFILE-RAN", caps)
}

// bash marks the end of its prompt, where kc reads what's typed, even when
// PROMPT_COMMAND sets PS1 each time; and what PROMPT_COMMAND runs isn't
// taken for a command.
func TestBashPromptMark(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("kc has no shell integration on Windows yet")
	}
	for name, pc := range map[string]string{
		"none":   "PS1='P> '\n",
		"string": "setps() { PS1='P> '; }\nPROMPT_COMMAND='setps; true;'\n",
		// bash before 5.1 (macOS's) runs only the array's first element,
		// so setps doesn't run there.
		"array":     "PS1='P> '\nsetps() { PS1='P> '; }\nPROMPT_COMMAND=(true setps)\n",
		"two lines": "PS1='top\\nP> '\n",
	} {
		t.Run(name, func(t *testing.T) {
			out := run(t, "bash", map[string]string{".bash_profile": pc}, []string{"echo one\n", "\n", "false\n"})
			if n := strings.Count(out, "P> \x1b]7766;n0nce;input;\a"); n < 4 {
				t.Errorf("%d marked prompts, want 4 or more: %q", n, out)
			}
			var cmds []string
			for _, s := range sequences(t, out) {
				if s.kind == "cmd" {
					cmds = append(cmds, s.payload)
				}
			}
			if got := strings.Join(cmds, "|"); got != "echo one|false|exit" {
				t.Errorf("commands %q", got)
			}
		})
	}
}

func TestFish(t *testing.T) {
	checkShell(t, "fish", map[string]string{
		".config/fish/config.fish": "echo FISH-CONFIG-RAN\n",
	}, "FISH-CONFIG-RAN", "request,cut")
}

func TestKind(t *testing.T) {
	for shell, want := range map[string]string{
		"/bin/zsh": "zsh", "-bash": "bash", "fish": "fish", "/bin/sh": "", "": "",
		`C:\Program Files\PowerShell\7\pwsh.exe`: "pwsh", "PowerShell.exe": "pwsh", "/usr/local/bin/pwsh": "pwsh",
		`C:\Windows\System32\cmd.exe`: "",
	} {
		if got := Kind(shell); got != want {
			t.Errorf("Kind(%q) = %q, want %q", shell, got, want)
		}
	}
}

func TestPrepare(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("kc has no shell integration on Windows yet")
	}
	l := Prepare("/bin/zsh", "/kc", true, []string{"ZDOTDIR=/z", "A=1"})
	env := strings.Join(l.Env, " ")
	if l.Arg0 != "-zsh" || !strings.Contains(env, "ZDOTDIR=/kc/zsh") || !strings.Contains(env, "KC_ZDOTDIR=/z") {
		t.Errorf("zsh: %+v", l)
	}
	l = Prepare("/bin/bash", "/kc", true, nil)
	if l.Arg0 != "bash" || strings.Join(l.Argv, " ") != "/bin/bash --rcfile /kc/bashrc -i" {
		t.Errorf("bash: %+v", l)
	}
	l = Prepare("/bin/sh", "/kc", true, []string{"A=1"})
	if l.Arg0 != "-sh" || len(l.Env) != 1 {
		t.Errorf("sh: %+v", l)
	}
	if _, err := Script("tcsh"); err == nil {
		t.Error("Script(tcsh) should fail")
	}
}

func TestIsCmd(t *testing.T) {
	for shell, want := range map[string]bool{
		`C:\Windows\System32\cmd.exe`:            true,
		`C:\WINDOWS\system32\CMD.EXE`:            true,
		"cmd.exe":                                true,
		"cmd":                                    true,
		`C:\Program Files\PowerShell\7\pwsh.exe`: false,
		"/bin/zsh":                               false,
		"/usr/local/bin/cmdx":                    false,
	} {
		if got := IsCmd(shell); got != want {
			t.Errorf("IsCmd(%q) = %v, want %v", shell, got, want)
		}
	}
}
