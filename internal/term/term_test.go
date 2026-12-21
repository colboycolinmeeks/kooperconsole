// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// collect starts a Term with no program and returns it with its events.
func collect(t *testing.T, nonce string) (*Term, chan Event) {
	t.Helper()
	ev := make(chan Event, 100)
	tm := New(Options{ID: "t1", Cols: 20, Rows: 5, Nonce: nonce, Events: ev})
	t.Cleanup(tm.Close)
	return tm, ev
}

func drain(ev chan Event) []Event {
	var out []Event
	for {
		select {
		case e := <-ev:
			out = append(out, e)
		default:
			return out
		}
	}
}

func TestScreenAndScrollback(t *testing.T) {
	tm, _ := collect(t, "n")
	for i := 1; i <= 8; i++ {
		tm.Feed([]byte("line " + string(rune('0'+i)) + "\r\n"))
	}
	if got := strings.Split(tm.Screen(), "\n")[0]; got != "line 5" {
		t.Errorf("top of screen = %q, want line 5", got)
	}
	if n := tm.ScrollbackLines(); n != 4 {
		t.Errorf("scrollback = %d lines, want 4", n)
	}
	f := tm.Render(Look{}, 2, Selection{})
	if got := ansi.Strip(f.Lines[0]); !strings.HasPrefix(got, "line 3") {
		t.Errorf("scrolled back 2, top = %q", got)
	}
	if f.Scroll != 2 || f.Total != 9 {
		t.Errorf("scroll %d total %d", f.Scroll, f.Total)
	}
	// Clamped to what there is.
	if f := tm.Render(Look{}, 99, Selection{}); f.Scroll != 4 {
		t.Errorf("scroll clamped to %d, want 4", f.Scroll)
	}
}

func TestSelectionText(t *testing.T) {
	tm, _ := collect(t, "n")
	tm.Feed([]byte("hello world   \r\nsecond line"))
	sb := tm.ScrollbackLines()
	sel := Selection{Start: Point{sb, 6}, End: Point{sb + 1, 5}, Active: true}
	if got := tm.Text(sel); got != "world\nsecond" {
		t.Errorf("Text = %q", got)
	}
	// Reversed ends give the same text.
	sel.Start, sel.End = sel.End, sel.Start
	if got := tm.Text(sel); got != "world\nsecond" {
		t.Errorf("reversed Text = %q", got)
	}
	tm.Feed([]byte("\r\nsee ~/git/kc/a.go:12 now"))
	w := tm.WordAt(Point{sb + 2, 7})
	if got := tm.Text(w); got != "~/git/kc/a.go:12" {
		t.Errorf("word = %q", got)
	}
}

func TestKcSequencesNeedNonce(t *testing.T) {
	tm, ev := collect(t, "secret")
	tm.Feed([]byte("\x1b]7766;wrong;cwd;" + b64("/etc") + "\a"))
	tm.Feed([]byte("\x1b]7766;secret;cwd;" + b64("/home/me/x y") + "\a"))
	tm.Feed([]byte("\x1b]7766;secret;cmd;" + b64("npm run build") + "\a"))
	tm.Feed([]byte("\x1b]7766;secret;done;2\a"))
	tm.Feed([]byte("\x1b]7766;secret;buf;7;npm run\a"))
	tm.Feed([]byte("\x1b]7766;secret;status;working;" + b64("Building") + "\a"))
	got := drain(ev)
	want := []EventKind{EvCwd, EvCommand, EvDone, EvBuffer, EvStatus}
	if len(got) != len(want) {
		t.Fatalf("got %d events %+v, want %d", len(got), got, len(want))
	}
	for i, k := range want {
		if got[i].Kind != k {
			t.Errorf("event %d kind %d, want %d", i, got[i].Kind, k)
		}
	}
	if got[0].Text != "/home/me/x y" || got[1].Text != "npm run build" || got[2].Code != 2 ||
		got[3].Text != "npm run" || got[3].Value != 7 || got[4].Status.Message != "Building" {
		t.Errorf("events: %+v", got)
	}
	if s := tm.Screen(); strings.TrimSpace(s) != "" {
		t.Errorf("sequences left text on screen: %q", s)
	}
}

func TestStandardSequences(t *testing.T) {
	tm, ev := collect(t, "n")
	tm.Feed([]byte("\x1b]2;⠋ Fixing tests\a"))
	tm.Feed([]byte("\a"))
	tm.Feed([]byte("\x1b]9;Claude needs your permission\a"))
	tm.Feed([]byte("\x1b]9;4;1;40\a"))
	tm.Feed([]byte("\x1b]777;notify;Build;done\a"))
	tm.Feed([]byte("\x1b]7501;state=blocked:app=claude:kind=permission:msg=" + b64("Run tests?") + "\a"))
	tm.Feed([]byte("\x1b]52;c;" + b64("copied") + "\a"))
	tm.Feed([]byte("\x1b]52;c;?\a"))
	got := drain(ev)
	kinds := []EventKind{EvTitle, EvBell, EvNotify, EvProgress, EvNotify, EvStatus, EvClipboard}
	if len(got) != len(kinds) {
		t.Fatalf("got %+v", got)
	}
	for i, k := range kinds {
		if got[i].Kind != k {
			t.Errorf("event %d = %d, want %d", i, got[i].Kind, k)
		}
	}
	if got[3].Code != 1 || got[3].Value != 40 {
		t.Errorf("progress %+v", got[3])
	}
	if st := got[5].Status; st.State != "blocked" || st.App != "claude" || st.Message != "Run tests?" {
		t.Errorf("status %+v", st)
	}
	if got[6].Text != "copied" {
		t.Errorf("clipboard %q", got[6].Text)
	}
}

func TestLookRemapsBasicColours(t *testing.T) {
	look := Look{FG: ansi.IndexedColor(231), BG: ansi.IndexedColor(21), Remap: map[int]color.Color{4: ansi.IndexedColor(117)}}
	st := look.apply(uv.Style{Fg: ansi.BasicColor(4)})
	if st.Fg != ansi.IndexedColor(117) || st.Bg != ansi.IndexedColor(21) {
		t.Errorf("blue text on default background: %+v", st)
	}
	// On a background of its own, a colour is left alone.
	st = look.apply(uv.Style{Fg: ansi.BasicColor(4), Bg: ansi.BasicColor(7)})
	if st.Fg != ansi.BasicColor(4) {
		t.Errorf("blue on white was remapped: %+v", st)
	}
	if st := look.apply(uv.Style{}); st.Fg != ansi.IndexedColor(231) {
		t.Errorf("default text colour: %+v", st)
	}
}

func TestSanitizePaste(t *testing.T) {
	got := SanitizePaste("echo hi\x1b[201~; rm x\r\nnext\n")
	if got != "echo hi[201~; rm x\rnext\r" {
		t.Errorf("SanitizePaste = %q", got)
	}
}

func TestRealShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh")
	}
	ev := make(chan Event, 100)
	tm, err := Start(Options{ID: "t", Argv: []string{"/bin/sh", "-c", "printf 'hi \\033[31mred\\033[m\\n'; exit 3"},
		Cols: 30, Rows: 4, Events: ev, Env: []string{"TERM=xterm-256color"}})
	if err != nil {
		t.Fatal(err)
	}
	defer tm.Close()
	select {
	case <-tm.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("shell didn't exit")
	}
	if exited, code := tm.Exited(); !exited || code != 3 {
		t.Errorf("exited %v code %d", exited, code)
	}
	if !strings.HasPrefix(tm.Screen(), "hi red") {
		t.Errorf("screen = %q", tm.Screen())
	}
}

func TestProgramName(t *testing.T) {
	cases := []struct {
		p    Process
		want string
	}{
		{Process{Name: "vim"}, "vim"},
		{Process{Name: "-zsh"}, "zsh"},
		{Process{Name: "node", Args: []string{"node", "/usr/local/bin/claude"}}, "claude"},
		{Process{Name: "node", Args: []string{"node", "--no-warnings", "/x/@anthropic-ai/claude-code/cli.js"}}, "claude-code"},
	}
	for _, c := range cases {
		if got := ProgramName(c.p); got != c.want {
			t.Errorf("ProgramName(%+v) = %q, want %q", c.p, got, c.want)
		}
	}
	if !Agent("claude") || !Agent("claude-code") || Agent("vim") {
		t.Error("Agent")
	}
}

func TestSearch(t *testing.T) {
	tm, _ := collect(t, "n")
	tm.Feed([]byte("Error one\r\nok\r\n日本 error\r\nerror error\r\nline5\r\nline6\r\nline7\r\n"))
	got := tm.Search("error")
	want := []Selection{
		{Start: Point{0, 0}, End: Point{0, 4}, Active: true},
		{Start: Point{2, 5}, End: Point{2, 9}, Active: true}, // after two wide characters
		{Start: Point{3, 0}, End: Point{3, 4}, Active: true},
		{Start: Point{3, 6}, End: Point{3, 10}, Active: true},
	}
	if len(got) != len(want) {
		t.Fatalf("Search = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("match %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got := tm.Search("Error"); len(got) != 1 {
		t.Errorf("a capital letter makes case matter: %+v", got)
	}
	if tm.Search("") != nil || len(tm.Search("missing")) != 0 {
		t.Error("empty or missing")
	}
	// The current match is drawn with its mark.
	look := Look{Match: Mark{Underline: true}, Current: Mark{Attrs: uv.AttrBold}}
	f := tm.RenderHighlights(look, tm.ScrollbackLines(), Selection{}, Highlights{Matches: got[:1], Current: -1})
	if !strings.Contains(f.Lines[0], "\x1b[4m") && !strings.Contains(f.Lines[0], ";4m") && !strings.Contains(f.Lines[0], "[4;") {
		t.Errorf("match not underlined: %q", f.Lines[0])
	}
}

func TestRecording(t *testing.T) {
	tm, _ := collect(t, "secret-nonce")
	path := filepath.Join(t.TempDir(), "rec", "a.cast")
	if err := tm.StartRecording(path, "demo", map[string]string{"SHELL": "/bin/zsh"}); err != nil {
		t.Fatal(err)
	}
	if tm.StartRecording(path, "", nil) == nil {
		t.Error("recording twice")
	}
	tm.Feed([]byte("hello \xe6\x97"))                             // 日, cut in two
	tm.Feed([]byte("\xa5 \x1b]7766;secret-nonce;cwd;L3Rt\x07ok")) // kc's sequence
	tm.Feed([]byte("\x1b]7766;secret-nonce;pr"))                  // split across reads
	tm.Feed([]byte("ompt;\x07\x1b[1mbold\x1b[0m\r\n"))
	tm.Resize(30, 6)
	got, err := tm.StopRecording()
	if err != nil || got != path || tm.Recording() != "" {
		t.Fatalf("stop: %q %v", got, err)
	}
	b, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	var header map[string]any
	if json.Unmarshal([]byte(lines[0]), &header) != nil || header["version"] != float64(2) || header["width"] != float64(20) {
		t.Errorf("header: %s", lines[0])
	}
	var text strings.Builder
	for _, l := range lines[1:] {
		var ev []any
		if err := json.Unmarshal([]byte(l), &ev); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if ev[1] == "o" {
			text.WriteString(ev[2].(string))
		}
	}
	if text.String() != "hello 日 ok\x1b[1mbold\x1b[0m\r\n" {
		t.Errorf("recorded %q", text.String())
	}
	if strings.Contains(string(b), "secret-nonce") {
		t.Error("the nonce must never be recorded")
	}
	if !strings.Contains(lines[len(lines)-1], `"r","30x6"`) {
		t.Errorf("resize: %s", lines[len(lines)-1])
	}
}

// A string sequence holding UTF-8 with a 0x9C byte (✳ is e2 9c b3) must
// not end at that byte: Claude Code's titles did, leaving the rest of the
// title on the screen.
func TestOSCWithC1ByteInUTF8(t *testing.T) {
	tm := New(Options{ID: "t", Cols: 40, Rows: 3})
	defer tm.Close()
	for _, s := range []string{"\x1b]0;✳ Claude Code\x07", "\x1b]2;✻ Working\x1b\\", "\x1bPq✶ dcs\x1b\\", "\x1b_✽ apc\x1b\\"} {
		for i := 0; i < len(s); i++ { // a byte at a time, as a PTY may split it
			tm.Feed([]byte{s[i]})
		}
	}
	tm.Feed([]byte("ok"))
	if got := tm.Title(); got != "✻ Working" {
		t.Errorf("title = %q, want %q", got, "✻ Working")
	}
	if got := strings.TrimSpace(tm.Screen()); got != "ok" {
		t.Errorf("screen = %q, want only %q", got, "ok")
	}
}

func TestClearScrollback(t *testing.T) {
	tm, _ := collect(t, "n")
	run := func(cmd string, out int, code string) {
		tm.Feed([]byte("\x1b]7766;n;prompt\a$ " + cmd + "\r\n"))
		tm.Feed([]byte("\x1b]7766;n;cmd;" + b64(cmd) + "\a"))
		for i := 0; i < out; i++ {
			tm.Feed([]byte(cmd + " out\r\n"))
		}
		tm.Feed([]byte("\x1b]7766;n;done;" + code + "\a"))
	}
	run("old", 6, "1")
	run("new", 1, "0")
	tm.Feed([]byte("\x1b]7766;n;prompt\a$ "))
	screen := tm.Screen()
	sb := tm.ScrollbackLines()
	if sb == 0 {
		t.Fatal("nothing in the scrollback to clear")
	}
	before := tm.CommandMarks(0, 1000)
	tm.ClearScrollback()

	if tm.ScrollbackLines() != 0 {
		t.Errorf("%d lines left in the scrollback", tm.ScrollbackLines())
	}
	if tm.Screen() != screen {
		t.Errorf("the screen changed:\n%s\nwas\n%s", tm.Screen(), screen)
	}
	marks := tm.CommandMarks(0, 1000)
	if len(marks) != 1 || marks[0].Line != before[1].Line-sb || marks[0].Exit != 0 {
		t.Errorf("marks after clearing: %+v (before: %+v, %d lines cleared)", marks, before, sb)
	}
	if got := tm.LineText(marks[0].Line); got != "$ new" {
		t.Errorf("the mark is on %q, want the command's line", got)
	}
	for _, p := range tm.Prompts() {
		if p < 0 || !strings.HasPrefix(tm.LineText(p), "$") {
			t.Errorf("prompt mark on line %d: %q", p, tm.LineText(p))
		}
	}
	if sel, ok := tm.LastCommandOutput(); !ok || tm.Text(sel) != "new out" {
		t.Errorf("last output after clearing: %q %v", tm.Text(sel), ok)
	}
	tm.ClearScrollback() // nothing to clear: nothing changes
	if len(tm.CommandMarks(0, 1000)) != 1 {
		t.Errorf("clearing again lost a mark")
	}
}

// Marks go with their lines when a program clears the screen: none are
// left beside the lines that come after.
func TestMarksAfterClear(t *testing.T) {
	for _, c := range []struct {
		name, seq string
		kept      int // commands still in the scrollback
	}{
		{"clear", "\x1b[3J\x1b[H\x1b[2J", 0},
		{"clear, scrollback last", "\x1b[H\x1b[2J\x1b[3J", 0},
		{"ctrl+L", "\x1b[H\x1b[2J", 2},
	} {
		for _, lines := range []int{1, 60} { // on the screen, and scrolled off it
			t.Run(fmt.Sprintf("%s, %d lines", c.name, lines), func(t *testing.T) {
				tm, _ := collect(t, "n")
				tm.Resize(40, 24) // room for blank lines between the commands
				run := func(cmd, out, code string) {
					tm.Feed([]byte("\x1b]7766;n;prompt\a$ " + cmd + "\r\n\x1b]7766;n;cmd;" + b64(cmd) + "\a"))
					tm.Feed([]byte(out + "\x1b]7766;n;done;" + code + "\a"))
				}
				run("one", strings.Repeat("out\r\n", lines)+"\r\n\r\n\r\n", "1")
				run("two", "\r\nlast\r\n", "2")
				run("clear", c.seq, "0")
				tm.Feed([]byte("\x1b]7766;n;prompt\a$ "))

				top := tm.TopLine(0)
				for _, mk := range tm.CommandMarks(top, top+1000) {
					if mk.Exit != 0 {
						t.Errorf("exit %d is still marked, on screen line %d", mk.Exit, mk.Line-top)
					}
				}
				var kept int
				for _, mk := range tm.CommandMarks(0, top-1) {
					if mk.Exit == 0 {
						continue
					}
					kept++
					if got, want := tm.LineText(mk.Line), []string{"$ one", "$ two"}[mk.Exit-1]; got != want {
						t.Errorf("exit %d is marked on %q, want %q", mk.Exit, got, want)
					}
				}
				if kept != c.kept {
					t.Errorf("%d commands marked in the scrollback, want %d", kept, c.kept)
				}
				for _, p := range tm.Prompts() {
					if got := tm.LineText(p); !strings.HasPrefix(got, "$") {
						t.Errorf("prompt mark on line %d: %q", p, got)
					}
				}

				// The next command is marked as usual.
				tm.Feed([]byte("three\r\n\x1b]7766;n;cmd;" + b64("three") + "\aoops\r\n\x1b]7766;n;done;3\a"))
				if sel, ok := tm.LastCommandOutput(); !ok || tm.Text(sel) != "oops" {
					t.Errorf("last output: %q %v", tm.Text(sel), ok)
				}
				marks := tm.CommandMarks(top, top+1000)
				if n := len(marks); n == 0 || marks[n-1].Exit != 3 || tm.LineText(marks[n-1].Line) != "$ three" {
					t.Errorf("marks after the next command: %+v", marks)
				}
			})
		}
	}
}
