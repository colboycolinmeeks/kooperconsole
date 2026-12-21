// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/creack/pty"
)

// host runs kc in a PTY and plays the terminal it runs in (Ghostty, say)
// with an emulator, so tests can type and read the screen.
type host struct {
	t    *testing.T
	pty  *os.File
	cmd  *exec.Cmd
	mu   sync.Mutex
	emu  *cvt.Emulator
	home string
	clip string // what kc copied, through OSC 52
}

func (h *host) clipboard() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.clip
}

var buildOnce sync.Once
var binPath string

func build(t *testing.T) string {
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "kc-e2e-bin")
		if err != nil {
			t.Fatal(err)
		}
		binPath = filepath.Join(dir, "kc")
		out, err := exec.Command("go", "build", "-o", binPath, ".").CombinedOutput()
		if err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
	})
	return binPath
}

func startKC(t *testing.T, cols, rows int, files map[string]string, args ...string) *host {
	return startKCEnv(t, cols, rows, files, nil, "", args...)
}

// startKCEnv is startKC with more environment, in the given home ("" for a
// new one).
func startKCEnv(t *testing.T, cols, rows int, files map[string]string, env []string, home string, args ...string) *host {
	t.Helper()
	if testing.Short() {
		t.Skip("end-to-end test")
	}
	shell := "zsh"
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "SHELL="); ok {
			shell = v
		}
	}
	if _, err := exec.LookPath(shell); err != nil {
		t.Skip("needs " + shell)
	}
	bin := build(t)
	if home == "" {
		home = t.TempDir()
	}
	for name, body := range files {
		p := filepath.Join(home, name)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, []byte(body), 0o600)
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "TERM=xterm-256color", "SHELL=/bin/zsh", "KC_UI=tui",
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"), "XDG_STATE_HOME=" + filepath.Join(home, ".state"),
		"LANG=en_US.UTF-8"}
	cmd.Env = append(cmd.Env, env...)
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		t.Fatal(err)
	}
	h := &host{t: t, pty: f, cmd: cmd, emu: cvt.NewEmulator(cols, rows), home: home}
	h.emu.RegisterOscHandler(52, func(data []byte) bool {
		if _, payload, ok := strings.Cut(string(data), ";c;"); ok {
			if b, err := base64.StdEncoding.DecodeString(payload); err == nil {
				h.clip = string(b)
			}
		}
		return true
	})
	go func() { // the host's answers to kc's queries
		buf := make([]byte, 1024)
		for {
			n, err := h.emu.Read(buf)
			if n > 0 {
				f.Write(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				h.mu.Lock()
				h.emu.Write(buf[:n])
				h.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
		f.Close()
	})
	h.waitFor("\n%", 10*time.Second)
	return h
}

func (h *host) screen() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.emu.String()
}

func (h *host) waitFor(s string, d time.Duration) string {
	h.t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if sc := h.screen(); strings.Contains(sc, s) {
			return sc
		}
		time.Sleep(50 * time.Millisecond)
	}
	h.t.Fatalf("waited %v for %q; screen:\n%s", d, s, h.screen())
	return ""
}

func (h *host) waitGone(s string, d time.Duration) string {
	h.t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if sc := h.screen(); !strings.Contains(sc, s) {
			return sc
		}
		time.Sleep(50 * time.Millisecond)
	}
	h.t.Fatalf("waited %v for %q to go; screen:\n%s", d, s, h.screen())
	return ""
}

func (h *host) typeText(s string) {
	h.pty.Write([]byte(s))
	time.Sleep(150 * time.Millisecond)
}

func (h *host) show(label string) {
	if os.Getenv("KC_SCREENS") != "" {
		h.t.Logf("── %s ──\n%s", label, h.screen())
	}
}

const zshrc = "PROMPT='%% '\n"

func TestEndToEnd(t *testing.T) {
	h := startKC(t, 100, 24, map[string]string{
		".zshrc":            zshrc,
		"site/package.json": `{"scripts":{"dev":"vite","build":"tsc && vite build","test":"vitest"}}`,
		"site/src/index.ts": "",
		"proj/Makefile":     "build: ## Build it\n\tgo build\ntest: ## Run the tests\n\tgo test\n",
		".state/kc/.keep":   "",
		".config/kc/config": "clock-format = %H:%M\n",
	})
	sc := h.screen()
	h.show("start")
	if !strings.Contains(sc, " kc ") || !strings.Contains(sc, "menu") {
		t.Fatalf("no tab bar or footer:\n%s", sc)
	}
	if !strings.Contains(strings.Split(sc, "\n")[23], time.Now().Format("15:")) {
		t.Errorf("no clock in the footer:\n%s", sc)
	}

	// A command, and the location line follows cd.
	h.typeText("cd site\r")
	h.waitFor("~/site", 5*time.Second)
	h.typeText("echo hello-kc\r")
	h.waitFor("hello-kc", 5*time.Second)

	// Typing npm run shows the scripts.
	h.typeText("npm run b")
	sc = h.waitFor("tsc && vite build", 5*time.Second)
	h.show("npm run popup")
	if strings.Contains(sc, "vitest") {
		t.Errorf("popup shows scripts that don't match b:\n%s", sc)
	}
	h.typeText("\t") // complete
	h.waitGone("tsc && vite build", 3*time.Second)
	h.waitFor("npm run build", 3*time.Second)
	h.typeText("\x15") // ctrl+u clears the line

	// A new tab, named and pinned.
	h.typeText("\x1d" + "t")
	h.waitFor(" 2 ", 5*time.Second)
	h.waitFor("\n%", 5*time.Second)
	h.typeText("\x1d" + "r")
	h.typeText("server\r")
	h.waitFor("server", 3*time.Second)
	h.typeText("\x1d" + "p")
	// Pinning moves the tab to the front.
	h.waitFor("1◆ server", 3*time.Second)
	h.show("pinned and named")
	// A pinned tab can't be closed.
	h.typeText("\x1d" + "x")
	h.waitFor("pinned", 3*time.Second)

	// History has the commands run so far.
	h.typeText("\x1d" + "h")
	sc = h.waitFor("History", 3*time.Second)
	h.show("history")
	if !strings.Contains(sc, "echo hello-kc") || !strings.Contains(sc, "cd site") {
		t.Errorf("history is missing commands:\n%s", sc)
	}
	h.typeText("hello")
	h.waitGone("cd site", 3*time.Second)
	h.typeText("\r")
	h.waitGone("History", 3*time.Second)
	h.waitFor("% echo hello-kc", 3*time.Second)
	h.typeText("\r")

	// Folders: browse into proj and go there.
	h.typeText("\x1d" + "f")
	h.waitFor("package.json", 3*time.Second) // opens in this tab's folder
	h.typeText("~")
	h.waitFor("proj/", 3*time.Second)
	h.typeText("proj")
	h.typeText("\r")
	sc = h.waitFor("~/proj", 5*time.Second)
	h.show("after folders")
	if !strings.Contains(sc, " cd ~/proj") || strings.Contains(sc, "builtin") {
		t.Errorf("kc should type a short cd:\n%s", sc)
	}

	// make shows targets with their ## descriptions.
	h.typeText("make ")
	h.waitFor("Run the tests", 5*time.Second)
	h.show("make popup")
	h.typeText("\x1b")
	h.waitGone("Run the tests", 3*time.Second)
	h.typeText("\x15")

	// The menu lists actions; a key runs one.
	h.typeText("\x1d")
	h.waitFor("kc menu", 3*time.Second)
	h.typeText("c")
	h.waitFor("bright blue", 3*time.Second)
	h.typeText("bw\r")
	h.waitFor("Theme: bw", 3*time.Second)
	h.show("bw")

	// Help.
	h.typeText("\x1d" + "?")
	h.waitFor("Kooper Console", 3*time.Second)
	h.typeText("\x1b")

	// The session is saved with the pinned tab.
	b, err := os.ReadFile(filepath.Join(h.home, ".state", "kc", "session.json"))
	if err != nil || !strings.Contains(string(b), `"name": "server"`) || !strings.Contains(string(b), `"pinned": true`) {
		t.Errorf("session.json: %s %v", b, err)
	}

	// Quit, confirming.
	h.typeText("\x1d" + "q")
	h.waitFor("Quit kc", 3*time.Second)
	h.typeText("y")
	done := make(chan error, 1)
	go func() { done <- h.cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("kc exited with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("kc didn't quit")
	}
}

// bash can't report the line being typed: kc reads it off the screen.
func TestEndToEndBashScripts(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("needs bash")
	}
	h := startKCEnv(t, 100, 24, map[string]string{
		".bash_profile": "PS1='% '\n",
		"package.json":  `{"scripts":{"dev":"vite","build":"tsc && vite build","test":"vitest"}}`,
		"Makefile":      "build: ## Build it\n\t@echo made-it\ntest: ## Run the tests\n\t@echo tested\n",
	}, []string{"SHELL=" + bash}, "")

	h.typeText("npm run")
	h.waitFor("vitest", 5*time.Second)
	h.show("bash npm run popup")
	h.typeText(" b")
	h.waitGone("vitest", 3*time.Second)
	h.waitFor("tsc && vite build", 3*time.Second)
	h.typeText("\t")
	h.waitFor("% npm run build", 3*time.Second)
	h.waitGone("tsc && vite build", 3*time.Second)
	h.typeText("\x15")

	// After the screen is cleared, and by enter.
	h.typeText("\x0c")
	h.typeText("make ")
	h.waitFor("Run the tests", 5*time.Second)
	h.typeText("b")
	h.waitGone("Run the tests", 3*time.Second)
	h.typeText("\r")
	h.waitFor("\nmade-it", 5*time.Second)
	h.waitGone("Build it", 3*time.Second)
}

var _ = io.EOF

// mouse sends an SGR mouse event at a cell (0-based): button 0 left, 32
// motion with the left button; release with up.
func (h *host) mouse(button, x, y int, up bool) {
	end := "M"
	if up {
		end = "m"
	}
	h.pty.Write([]byte(fmt.Sprintf("\x1b[<%d;%d;%d%s", button, x+1, y+1, end)))
	time.Sleep(80 * time.Millisecond)
}

func (h *host) row(y int) string {
	return strings.Split(h.screen(), "\n")[y]
}

func TestEndToEndTabs(t *testing.T) {
	bin := filepath.Dir(build(t))
	home := t.TempDir()
	env := []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "SSH_TTY=/dev/fake"}
	h := startKCEnv(t, 90, 20, map[string]string{".zshrc": zshrc}, env, home)

	// The pane is blue in the blue theme.
	h.mu.Lock()
	c := h.emu.CellAt(5, 10)
	h.mu.Unlock()
	if c == nil || c.Style.Bg == nil {
		t.Errorf("pane background = %v, want blue", c)
	} else if r, g, b, _ := c.Style.Bg.RGBA(); b <= r || b <= g {
		t.Errorf("pane background = %v, want blue", c.Style.Bg)
	}

	// Copy a selection with the mouse: drag over "hello".
	h.typeText("echo hello world\r")
	h.waitFor("\nhello world", 5*time.Second)
	y := strings.Index(h.screen()[0:], "\nhello world")
	line := strings.Count(h.screen()[:y+1], "\n")
	h.mouse(0, 0, line, false)
	h.mouse(32, 4, line, false)
	h.mouse(0, 4, line, true)
	h.waitFor("Copied 5 characters", 3*time.Second)
	if got := h.clipboard(); got != "hello" {
		t.Errorf("copied %q, want hello", got)
	}

	// Copy the last command's output.
	h.typeText("printf 'a\\nb\\n'\r")
	h.waitFor("\nb\n", 5*time.Second)
	time.Sleep(300 * time.Millisecond)
	h.typeText("\x1d" + "o")
	h.waitFor("Copied the output", 3*time.Second)
	if got := h.clipboard(); got != "a\nb" {
		t.Errorf("copied output %q, want a\\nb", got)
	}

	// Paste goes to the shell.
	h.typeText("\x1b[200~echo pasted-text\x1b[201~")
	h.typeText("\r")
	h.waitFor("\npasted-text", 5*time.Second)

	// A second tab; kc status in the first shows on its tab.
	h.typeText("\x1d" + "p") // pin tab 1
	h.typeText("\x1d" + "t")
	h.waitFor(" 2 ", 5*time.Second)
	h.typeText("\x1d" + "1")
	h.typeText("kc status working Building\r")
	h.waitFor("working", 5*time.Second)
	h.typeText("\x1d" + "2")
	h.typeText("\x1d" + "1")
	h.typeText("(sleep 1; kc status attention 'Approve?') &\r")
	h.typeText("\x1d" + "2")
	time.Sleep(1800 * time.Millisecond)
	if tb := h.row(0); !strings.Contains(tb, "●") {
		t.Errorf("tab 1 should need attention: %q", tb)
	}
	h.typeText("\x1d" + "1")
	h.waitFor("waiting for you: Approve?", 3*time.Second)
	h.show("attention")

	// A pinned tab whose shell exits stays, and enter restarts it.
	h.typeText("exit\r")
	h.waitFor("enter starts a new shell", 5*time.Second)
	h.typeText("\r")
	h.waitGone("enter starts a new shell", 5*time.Second)

	// An unpinned tab whose shell exits closes.
	h.typeText("\x1d" + "2")
	h.typeText("exit\r")
	h.waitGone(" 2 ", 5*time.Second)

	// Name the pinned tab, quit, start again: it comes back.
	h.typeText("\x1d" + "r" + "keeper\r")
	h.waitFor("keeper", 3*time.Second)
	h.typeText("\x1d" + "q" + "y")
	h.cmd.Wait()
	h2 := startKCEnv(t, 90, 20, nil, env, home)
	sc := h2.waitFor("keeper", 5*time.Second)
	h2.show("restored")
	if !strings.Contains(sc, "1◆ keeper") {
		t.Errorf("pinned tab not restored first:\n%s", sc)
	}
}

func TestEndToEndFullScreenPrograms(t *testing.T) {
	if _, err := exec.LookPath("vim"); err != nil {
		t.Skip("needs vim")
	}
	h := startKC(t, 80, 20, map[string]string{".zshrc": zshrc, "notes.txt": strings.Repeat("line\n", 100)})
	// vim on the alternate screen: edit, save, quit.
	h.typeText("vim -u NONE new.txt\r")
	// Wait for vim's own message, `"new.txt" [New]`: the command line
	// already shows new.txt, and keys typed before vim is up are lost.
	h.waitFor(`"new.txt"`, 5*time.Second)
	h.typeText("ihello from vim\x1b")
	h.typeText(":wq\r")
	h.waitFor("\n%", 5*time.Second)
	b, err := os.ReadFile(filepath.Join(h.home, "new.txt"))
	if err != nil || strings.TrimSpace(string(b)) != "hello from vim" {
		t.Errorf("vim wrote %q, %v", b, err)
	}
	// less: the wheel scrolls it with arrow keys.
	h.typeText("less -N notes.txt\r")
	h.waitFor("1 line", 5*time.Second)
	for i := 0; i < 3; i++ {
		h.mouse(65, 10, 10, false) // wheel down
	}
	sc := h.waitFor("10 line", 3*time.Second)
	h.show("less scrolled")
	if strings.Contains(sc, "  1 line") {
		t.Errorf("less didn't scroll:\n%s", sc)
	}
	h.typeText("q")
	h.waitFor("\n%", 5*time.Second)
}

func TestEndToEndLayout(t *testing.T) {
	files := map[string]string{
		".zshrc": zshrc,
		"site/x": "",
		".config/kc/layouts/dev": `tab server
  folder ~/site
  run    echo started-$((40+2))
  pinned
tab notes
`,
	}
	h := startKC(t, 90, 20, files, "--layout", "dev")
	sc := h.waitFor("started-42", 8*time.Second)
	h.show("layout")
	if !strings.Contains(sc, "1◆ server") || !strings.Contains(sc, "2 notes") || strings.Contains(sc, " 3 ") {
		t.Errorf("the layout's tabs, and no other:\n%s", sc)
	}
	if !strings.Contains(sc, "~/site") {
		t.Errorf("server starts in ~/site:\n%s", sc)
	}
	h.typeText("\x1d" + "q" + "y")
	h.cmd.Wait()

	// An unknown layout is an error before the screen is taken.
	bin := build(t)
	out, err := exec.Command(bin, "--layout", "nope").CombinedOutput()
	if err == nil || !strings.Contains(string(out), `no layout called "nope"`) {
		t.Errorf("unknown layout: %v %s", err, out)
	}
}

func TestEndToEndMarksAndSearch(t *testing.T) {
	h := startKC(t, 80, 16, map[string]string{".zshrc": zshrc})
	h.waitFor("\n%", 5*time.Second)
	h.typeText("sleep 1.1; false\r")
	sc := h.waitFor("✗ 1 ·", 6*time.Second)
	h.show("marks")
	if !strings.Contains(sc, "% sleep 1.1; false") {
		t.Errorf("the mark goes on the command's line:\n%s", sc)
	}
	for i := 0; i < 30; i++ {
		h.typeText(fmt.Sprintf("echo line-%d\r", i))
	}
	h.waitFor("line-29\n", 5*time.Second)
	h.typeText("\x1d/line-3")
	h.waitFor("2 of 2", 3*time.Second) // the command and its output
	h.show("search")
	h.typeText("\x1b")
	h.waitGone("Search:", 3*time.Second)
}

func TestEndToEndMenu(t *testing.T) {
	h := startKC(t, 80, 24, map[string]string{".zshrc": zshrc})
	h.waitFor("\n%", 5*time.Second)
	if !strings.Contains(h.row(23), "^] menu") {
		t.Errorf("footer: %q", h.row(23))
	}
	h.typeText("\x1d")
	h.waitFor("kc menu", 3*time.Second)
	h.show("menu")
	h.typeText("t")
	h.waitFor(" 2 ", 3*time.Second)
	h.waitGone("kc menu", 3*time.Second)
	h.typeText("\x1d" + "q" + "y")
	h.cmd.Wait()
}
