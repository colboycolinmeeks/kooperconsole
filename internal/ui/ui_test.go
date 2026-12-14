// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/colboycolinmeeks/kooperconsole/internal/history"
	"github.com/colboycolinmeeks/kooperconsole/internal/session"
	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

var clock = time.Date(2026, 12, 7, 14, 32, 0, 0, time.Local)

// testModel makes a UI whose tabs have no processes: their terminals are
// fed by hand.
func testModel(t *testing.T) *model {
	t.Helper()
	home := t.TempDir()
	hist, _ := history.Open("")
	th, _ := LookupTheme("blue")
	mod, err := New(Config{
		Theme: th, Shell: "/bin/zsh", Prefix: "ctrl+]", Restore: "pinned", Home: home, StartDir: home,
		Dirs:         session.Dirs{Config: filepath.Join(home, ".config"), State: filepath.Join(home, ".state"), Cache: filepath.Join(home, ".cache")},
		CopyOnSelect: true, ClockFormat: "Mon 2 Jan 15:04", TermProgram: "kc", ActionReview: true,
		Now:     func() time.Time { return clock },
		Start:   func(o term.Options) (*term.Term, error) { return term.New(o), nil },
		Copy:    func(string) error { return nil },
		Paste:   func() (string, error) { return "", nil },
		History: hist,
	})
	if err != nil {
		t.Fatal(err)
	}
	m := mod.(*model)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	t.Cleanup(func() { Shutdown(m) })
	return m
}

func key(s string) tea.KeyPressMsg {
	k, ok := ParseKey(s)
	if !ok {
		switch s {
		case "left":
			k = uv.KeyPressEvent{Code: uv.KeyLeft}
		case "right":
			k = uv.KeyPressEvent{Code: uv.KeyRight}
		case "up":
			k = uv.KeyPressEvent{Code: uv.KeyUp}
		case "down":
			k = uv.KeyPressEvent{Code: uv.KeyDown}
		case "alt+up":
			k = uv.KeyPressEvent{Code: uv.KeyUp, Mod: uv.ModAlt}
		case "alt+down":
			k = uv.KeyPressEvent{Code: uv.KeyDown, Mod: uv.ModAlt}
		default:
			panic("unknown key " + s)
		}
	}
	return tea.KeyPressMsg(k)
}

func press(m *model, keys ...string) {
	for _, k := range keys {
		m.Update(key(k))
	}
}

func typeText(m *model, s string) {
	for _, r := range s {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

// unsent returns what has been sent to tm's program, waiting up to a second
// for want: typed keys reach it through the emulator on another goroutine.
func unsent(tm *term.Term, want string) string {
	var b []byte
	for end := time.Now().Add(time.Second); ; time.Sleep(5 * time.Millisecond) {
		b = append(b, tm.Unsent()...)
		if string(b) == want || time.Now().After(end) {
			return string(b)
		}
	}
}

func screen(m *model) string { return ansi.Strip(m.View().Content) }

func names(m *model) string {
	var n []string
	for _, t := range m.tabs {
		s := m.tabLabel(t)
		if t.pinned {
			s += "*"
		}
		n = append(n, s)
	}
	return strings.Join(n, ",")
}

func TestTabsPinMoveClose(t *testing.T) {
	m := testModel(t)
	m.tabs[0].name = "a"
	for _, n := range []string{"b", "c"} {
		press(m, "ctrl+]", "t")
		m.cur().name = n
	}
	if names(m) != "a,b,c" || m.active != 2 {
		t.Fatalf("tabs %s active %d", names(m), m.active)
	}
	press(m, "ctrl+]", "p") // pin c: it moves first
	if names(m) != "c*,a,b" || m.active != 0 {
		t.Fatalf("after pin: %s active %d", names(m), m.active)
	}
	press(m, "ctrl+]", ">") // can't move across the pinned boundary
	if names(m) != "c*,a,b" {
		t.Errorf("moved a pinned tab among the others: %s", names(m))
	}
	press(m, "ctrl+]", "x") // pinned: refused
	if len(m.tabs) != 3 || !strings.Contains(m.msg, "pinned") {
		t.Errorf("closed a pinned tab: %s %q", names(m), m.msg)
	}
	press(m, "ctrl+]", "2", "ctrl+]", ">")
	if names(m) != "c*,b,a" || m.active != 2 {
		t.Errorf("move right: %s active %d", names(m), m.active)
	}
	press(m, "ctrl+]", "x")
	if names(m) != "c*,b" {
		t.Errorf("close: %s", names(m))
	}
	press(m, "ctrl+]", "u")
	if names(m) != "c*,b,a" {
		t.Errorf("reopen: %s", names(m))
	}
	// The session holds the pinned tab.
	f, _ := session.Load(m.sessionPath())
	if len(f.Tabs) != 3 || !f.Tabs[0].Pinned || f.Tabs[0].Name != "c" {
		t.Errorf("session: %+v", f)
	}
}

func TestRename(t *testing.T) {
	m := testModel(t)
	press(m, "ctrl+]", "r")
	typeText(m, "api server")
	if !strings.Contains(strings.Split(screen(m), "\n")[0], "api server") {
		t.Errorf("the name being typed should show in the tab bar:\n%s", screen(m))
	}
	press(m, "enter")
	if m.cur().name != "api server" {
		t.Errorf("name %q", m.cur().name)
	}
	press(m, "ctrl+]", "r", "ctrl+u", "enter")
	if m.cur().name != "" || m.tabLabel(m.cur()) != "~" {
		t.Errorf("an empty name goes back to automatic: %q %q", m.cur().name, m.tabLabel(m.cur()))
	}
}

func TestFooterFitsEveryWidth(t *testing.T) {
	m := testModel(t)
	for w := 20; w <= 200; w++ {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 24})
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != 24 {
			t.Fatalf("width %d: %d lines", w, len(lines))
		}
		for i, l := range lines {
			if lw := ansi.StringWidth(l); lw != w {
				t.Fatalf("width %d: line %d is %d wide: %q", w, i, lw, ansi.Strip(l))
			}
		}
		footer := ansi.Strip(lines[23])
		if !strings.Contains(footer, "^] menu") {
			t.Errorf("width %d: footer lost the menu: %q", w, footer)
		}
		if w >= 80 && !strings.Contains(footer, "Mon 7 Dec 14:32") {
			t.Errorf("width %d: no date and time: %q", w, footer)
		}
		if w >= 30 && !strings.Contains(footer, "14:32") {
			t.Errorf("width %d: no time: %q", w, footer)
		}
	}
}

func TestMenuAndHelpListEveryAction(t *testing.T) {
	m := testModel(t)
	help := strings.Join(m.helpLines(), "\n")
	for _, a := range actions {
		if !strings.Contains(help, a.desc) {
			t.Errorf("help is missing %q", a.desc)
		}
		if textutil.Width(a.desc) > 42 {
			t.Errorf("%q is too long for the help's column", a.desc)
		}
		if a.label == "" || !slices.Contains(menuGroups, a.group) {
			t.Errorf("%q needs a menu label and group", a.key)
		}
	}
	// The menu shows every action, at every size, inside the screen.
	for _, size := range [][2]int{{140, 30}, {90, 30}, {80, 24}, {50, 50}, {50, 14}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		press(m, "ctrl+]")
		sc := screen(m)
		for i, l := range strings.Split(m.View().Content, "\n") {
			if lw := ansi.StringWidth(l); lw != size[0] {
				t.Errorf("%v: line %d is %d wide", size, i, lw)
			}
		}
		if size[1] >= 24 {
			for _, a := range actions {
				if !strings.Contains(sc, a.label) {
					t.Errorf("%v: the menu is missing %q:\n%s", size, a.label, sc)
				}
			}
		}
		if !strings.Contains(sc, "kc menu") {
			t.Errorf("%v: no menu:\n%s", size, sc)
		}
		press(m, "esc")
		if m.prefix {
			t.Errorf("esc closes the menu")
		}
	}
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	// A key that isn't in the menu keeps it open, saying so.
	press(m, "ctrl+]", "Q")
	if !m.prefix || !strings.Contains(screen(m), "Q isn't in the menu") {
		t.Errorf("unknown key:\n%s", screen(m))
	}
	// The menu says what pin would do now.
	press(m, "p")
	press(m, "ctrl+]")
	if !strings.Contains(screen(m), "unpin") {
		t.Errorf("a pinned tab's menu offers unpin")
	}
	press(m, "esc")
	// A click runs the action.
	press(m, "ctrl+]")
	m.View()
	var zen menuHit
	for _, h := range m.menuHits {
		if h.key == "z" {
			zen = h
		}
	}
	m.Update(tea.MouseClickMsg{X: zen.x0 + 2, Y: zen.y, Button: tea.MouseLeft})
	if !m.zen || m.prefix {
		t.Errorf("clicking zen should run it and close the menu")
	}
	if strings.Contains(strings.Split(screen(m), "\n")[0], " kc ") {
		t.Errorf("zen hides the tab bar")
	}
	// The prefix twice goes to the program, and closes the menu.
	press(m, "ctrl+]", "ctrl+]")
	if m.prefix {
		t.Errorf("the prefix twice")
	}
}

func TestManyTabsKeepTheCurrentOneVisible(t *testing.T) {
	m := testModel(t)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	m.cur().name = "first-tab"
	for i := 0; i < 15; i++ {
		press(m, "ctrl+]", "t")
		m.cur().name = "tab-number-" + string(rune('a'+i))
	}
	for _, i := range []int{0, 7, 15} {
		m.selectTab(i)
		bar := strings.Split(screen(m), "\n")[0]
		shown := false
		for _, c := range m.tabLayout().cells {
			shown = shown || c.idx == i
		}
		if !shown {
			t.Errorf("tab %d isn't in the bar: %q", i, bar)
		}
		if i == 0 && !strings.Contains(bar, "›") || i == 15 && !strings.Contains(bar, "‹") {
			t.Errorf("tab %d: the bar should show more tabs are hidden: %q", i, bar)
		}
	}
}

func ev(m *model, t *tab, e term.Event) {
	e.Tab = t.id
	if e.At.IsZero() {
		e.At = m.now
	}
	m.Update(EventMsg(e))
}

func TestShellEventsAndIcons(t *testing.T) {
	m := testModel(t)
	t1 := m.cur()
	press(m, "ctrl+]", "t")
	t2 := m.cur()
	ev(m, t1, term.Event{Kind: term.EvHello, Text: "zsh", Title: "request,buf,cut"})
	dir := t.TempDir()
	ev(m, t1, term.Event{Kind: term.EvCwd, Text: dir})
	ev(m, t1, term.Event{Kind: term.EvCommand, Text: "make test", At: clock.Add(-20 * time.Second)})
	ev(m, t1, term.Event{Kind: term.EvDone, Code: 2})
	if t1.folder != dir || t1.badge != 2 {
		t.Errorf("a long command failing in a background tab: folder %q badge %d", t1.folder, t1.badge)
	}
	if got := m.cfg.History.Query("", history.Scope{}); len(got) != 1 || got[0].Exit != 2 || got[0].Ms != 20000 {
		t.Errorf("history: %+v", got)
	}
	if !strings.Contains(strings.Split(screen(m), "\n")[0], "✗") {
		t.Errorf("the tab should show ✗:\n%s", screen(m))
	}
	ev(m, t1, term.Event{Kind: term.EvStatus, Status: term.Status{State: "blocked", App: "claude", Message: "Edit main.go?", Progress: -1}})
	if m.tabState(t1) != stAttention {
		t.Errorf("blocked should need attention")
	}
	m.selectTab(0)
	m.Update(tea.WindowSizeMsg{Width: 250, Height: 24})
	if !strings.Contains(strings.Split(screen(m), "\n")[m.locationRow()], "claude · waiting for you: Edit main.go?") {
		t.Errorf("location line:\n%s", screen(m))
	}
	ev(m, t1, term.Event{Kind: term.EvStatus, Status: term.Status{State: "working", Progress: -1}})
	if m.tabState(t1) != stWorking {
		t.Errorf("working")
	}
	_ = t2
}

func TestScriptsPopup(t *testing.T) {
	m := testModel(t)
	tb := m.cur()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{"dev":"vite","build":"vite build"}}`), 0o644)
	tb.folder = dir
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	ev(m, tb, term.Event{Kind: term.EvBuffer, Text: "npm run ", Value: 8})
	if !strings.Contains(screen(m), "vite build") {
		t.Fatalf("no popup:\n%s", screen(m))
	}
	press(m, "down")
	if tb.scrSel != 1 {
		t.Errorf("down should move in the popup, not go to the shell")
	}
	press(m, "esc")
	if tb.scripts != nil || strings.Contains(screen(m), "vite build") {
		t.Errorf("esc hides the popup")
	}
	ev(m, tb, term.Event{Kind: term.EvBuffer, Text: "npm run ", Value: 8})
	if tb.scripts != nil {
		t.Errorf("the popup stays hidden for the same line")
	}
	ev(m, tb, term.Event{Kind: term.EvBuffer, Text: "npm run d", Value: 9})
	// dev starts with d; build has a d in it, so it comes after.
	if tb.scripts == nil || len(tb.matches) != 2 || tb.matches[0].Name != "dev" {
		t.Errorf("typing more brings it back: %+v", tb.matches)
	}
}

func TestSelectionCopies(t *testing.T) {
	m := testModel(t)
	var copied string
	m.cfg.Copy = func(s string) error { copied = s; return nil }
	tb := m.cur()
	tb.term.Feed([]byte("hello world\r\n"))
	top := m.paneTop()
	m.Update(tea.MouseClickMsg{X: 6, Y: top, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 10, Y: top, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 10, Y: top, Button: tea.MouseLeft})
	if copied != "world" {
		t.Errorf("copied %q", copied)
	}
	// Double-click a word.
	m.now = m.now.Add(time.Second)
	m.Update(tea.MouseClickMsg{X: 1, Y: top, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 1, Y: top, Button: tea.MouseLeft})
	m.Update(tea.MouseClickMsg{X: 1, Y: top, Button: tea.MouseLeft})
	if copied != "hello" {
		t.Errorf("double-click copied %q", copied)
	}
}

func TestPrefixTwiceSendsIt(t *testing.T) {
	k, ok := ParseKey("ctrl+]")
	if !ok || k.Code != ']' || k.Mod != uv.ModCtrl {
		t.Errorf("ParseKey: %+v %v", k, ok)
	}
	if _, ok := ParseKey("hyper+x"); ok {
		t.Error("hyper isn't a modifier kc knows")
	}
	if keyLabel("ctrl+]") != "^]" || keyLabel("f1") != "f1" {
		t.Error("keyLabel")
	}
}

func TestSearchScrollback(t *testing.T) {
	m := testModel(t)
	var copied string
	m.cfg.Copy = func(s string) error { copied = s; return nil }
	tb := m.cur()
	var out strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&out, "line %d\r\n", i)
		if i == 10 || i == 70 {
			out.WriteString("needle here\r\n")
		}
	}
	tb.term.Feed([]byte(out.String()))
	press(m, "ctrl+]", "/")
	typeText(m, "needle")
	sc := screen(m)
	footer := strings.Split(sc, "\n")[23]
	if !strings.Contains(footer, "Search: needle") || !strings.Contains(footer, "2 of 2") {
		t.Fatalf("footer: %q", footer)
	}
	if tb.scroll == 0 || !strings.Contains(sc, "needle here") {
		t.Errorf("the newest match should be scrolled into view:\n%s", sc)
	}
	press(m, "up")
	if m.search.idx != 0 || !strings.Contains(screen(m), "\nline 10 ") {
		t.Errorf("up goes to the older match:\n%s", screen(m))
	}
	press(m, "up")
	if m.search.idx != 1 {
		t.Errorf("round the end: %d", m.search.idx)
	}
	typeText(m, "x")
	if !strings.Contains(strings.Split(screen(m), "\n")[23], "not found") {
		t.Errorf("not found")
	}
	press(m, "backspace", "enter")
	if m.search != nil || copied != "needle" || tb.scroll == 0 {
		t.Errorf("enter keeps the view and selects the match: copied %q scroll %d", copied, tb.scroll)
	}
	press(m, "ctrl+]", "/", "esc")
	if m.search != nil || tb.scroll != 0 {
		t.Errorf("esc returns to the bottom")
	}
}

func TestHintPattern(t *testing.T) {
	cases := map[string][]string{
		"see https://example.com/a?b=1 (and http://x.io/p).":   {"https://example.com/a?b=1", "http://x.io/p"},
		"main.go:12:5: undefined: foo":                         {"main.go:12:5"},
		"internal/ui/view.go:40 and ~/git/kc/ and /etc/hosts.": {"internal/ui/view.go:40", "~/git/kc/", "/etc/hosts"},
		"commit 3f9a2c1d0e and deadbeef and 1234567":           {"3f9a2c1d0e"},
		"listening on 192.168.1.20:8080, ok":                   {"192.168.1.20:8080"},
		"nothing / here ..":                                    nil,
	}
	for in, want := range cases {
		var got []string
		for _, r := range hintPattern.FindAllStringIndex(in, -1) {
			s := trimHint(in[r[0]:r[1]])
			if keepHint(s) {
				got = append(got, s)
			}
		}
		if strings.Join(got, " | ") != strings.Join(want, " | ") {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
	if l := hintLabels(30); len(l) != 30 || l[0] != "aa" || l[29] != "sf" {
		t.Errorf("two-letter labels: %v", l)
	}
}

func TestHints(t *testing.T) {
	m := testModel(t)
	var copied string
	m.cfg.Copy = func(s string) error { copied = s; return nil }
	tb := m.cur()
	press(m, "ctrl+]", "space")
	if m.hints != nil || !strings.Contains(m.msg, "Nothing on screen") {
		t.Errorf("no hints on an empty screen: %q", m.msg)
	}
	tb.term.Feed([]byte("clone https://github.com/x/y.git\r\nerror at src/app.ts:4:2\r\nagain https://github.com/x/y.git\r\n"))
	press(m, "ctrl+]", "space")
	if m.hints == nil || len(m.hints.hints) != 3 {
		t.Fatalf("hints: %+v", m.hints)
	}
	// The lowest gets the first label; the repeated URL shares one.
	sc := screen(m)
	if !strings.Contains(sc, "\nagain attps://") || !strings.Contains(sc, "\nclone attps://") {
		t.Errorf("labels:\n%s", sc)
	}
	for _, h := range m.hints.hints {
		if h.text == "src/app.ts:4:2" && h.label != "s" {
			t.Errorf("the path's label is %q", h.label)
		}
	}
	if !strings.Contains(strings.Split(sc, "\n")[23], "Hints:") {
		t.Errorf("footer")
	}
	typeText(m, "s")
	if m.hints != nil || copied != "src/app.ts:4:2" {
		t.Errorf("copied %q", copied)
	}
	press(m, "ctrl+]", "space")
	typeText(m, "q")
	if m.hints != nil || !strings.Contains(m.msg, "No hint") {
		t.Errorf("a label that isn't there cancels: %q", m.msg)
	}
}

func TestLayouts(t *testing.T) {
	m := testModel(t)
	site := filepath.Join(m.cfg.Home, "site")
	os.MkdirAll(site, 0o755)
	m.cur().name = "main"
	press(m, "ctrl+]", "L")
	if m.list == nil || !strings.Contains(m.list.err, "No layouts yet") {
		t.Fatalf("empty layout window: %+v", m.list)
	}
	// Save the open tab, with a second, as "dev".
	press(m, "esc", "ctrl+]", "t")
	m.cur().name, m.cur().folder = "server", site
	ev(m, m.cur(), term.Event{Kind: term.EvCommand, Text: "npm run dev"})
	press(m, "ctrl+]", "L")
	typeText(m, "dev")
	press(m, "ctrl+s")
	if m.list != nil || !strings.Contains(m.msg, "Saved 2 tabs as layout dev") {
		t.Fatalf("save: %q", m.msg)
	}
	b, _ := os.ReadFile(filepath.Join(m.cfg.Dirs.Config, "layouts", "dev"))
	if !strings.Contains(string(b), "tab server\n  folder "+filepath.FromSlash("~/site")+"\n  run    npm run dev\n") {
		t.Errorf("layout file:\n%s", b)
	}
	// Opening it again opens nothing new: those tabs are open.
	press(m, "ctrl+]", "L", "enter")
	if len(m.tabs) != 2 || !strings.Contains(m.msg, "open already") {
		t.Errorf("reopened: %d tabs, %q", len(m.tabs), m.msg)
	}
	// After closing one, it comes back, and its command is typed at its
	// first prompt.
	press(m, "ctrl+]", "x", "y") // it's running something: kc asks
	if len(m.tabs) != 1 {
		t.Fatalf("close: %d", len(m.tabs))
	}
	press(m, "ctrl+]", "L", "enter")
	if len(m.tabs) != 2 || m.cur().name != "server" || m.cur().startCmd != "npm run dev" {
		t.Fatalf("opened: %s, start %q", names(m), m.cur().startCmd)
	}
	// zsh says hello after its first prompt, and can report the line:
	// the command waits for that report.
	srv := m.cur()
	ev(m, srv, term.Event{Kind: term.EvPrompt})
	ev(m, srv, term.Event{Kind: term.EvHello, Text: "zsh", Title: "request,buf,cut"})
	if srv.startCmd == "" {
		t.Errorf("typed before the line editor was ready")
	}
	ev(m, srv, term.Event{Kind: term.EvBuffer})
	if srv.startCmd != "" {
		t.Errorf("the command should be typed once the line editor is ready")
	}
	// A shell that can't report the line gets it at the prompt.
	press(m, "ctrl+]", "x", "y", "ctrl+]", "L", "enter")
	srv = m.cur()
	ev(m, srv, term.Event{Kind: term.EvHello, Text: "bash"})
	ev(m, srv, term.Event{Kind: term.EvPrompt})
	if srv.startCmd != "" {
		t.Errorf("bash 3.2: the command should be typed at the first prompt")
	}
}

func TestNotifyWhenDone(t *testing.T) {
	m := testModel(t)
	tb := m.cur()
	press(m, "ctrl+]", "n")
	if !strings.Contains(m.msg, "Nothing is running") {
		t.Errorf("idle: %q", m.msg)
	}
	ev(m, tb, term.Event{Kind: term.EvCommand, Text: "make test", At: clock.Add(-3 * time.Second)})
	press(m, "ctrl+]", "n")
	if !tb.notify || !strings.Contains(strings.Split(screen(m), "\n")[m.locationRow()], "notify when done") {
		t.Fatalf("notify: %v", tb.notify)
	}
	press(m, "ctrl+]", "t") // look elsewhere
	_, cmd := m.Update(EventMsg(term.Event{Tab: tb.id, Kind: term.EvDone, Code: 2, At: clock}))
	if cmd == nil || tb.notify || tb.badge != 2 || !strings.Contains(m.msg, "Failed (exit status 2) in ~: make test · 3.0s") {
		t.Errorf("after: cmd %v notify %v badge %d msg %q", cmd != nil, tb.notify, tb.badge, m.msg)
	}
	// notify-after: any long command finishing unseen.
	m.cfg.NotifyAfter = 30 * time.Second
	ev(m, tb, term.Event{Kind: term.EvCommand, Text: "sleep 40", At: clock.Add(-40 * time.Second)})
	_, cmd = m.Update(EventMsg(term.Event{Tab: tb.id, Kind: term.EvDone, At: clock}))
	if cmd == nil || !strings.Contains(m.msg, "Finished in ~: sleep 40") {
		t.Errorf("notify-after: %q", m.msg)
	}
}

func TestTabColours(t *testing.T) {
	m := testModel(t)
	tb := m.cur()
	// ctrl+] k opens the colour window, on "none"; moving tries each.
	press(m, "ctrl+]", "k")
	if m.list == nil || m.list.kind != listTabColours || len(m.list.items) != len(tabColours)+1 || m.list.sel != 0 {
		t.Fatalf("the colour window, on none")
	}
	press(m, "down", "down")
	if tb.colour != "orange" {
		t.Errorf("down down tries orange: %q", tb.colour)
	}
	press(m, "esc")
	if tb.colour != "" || m.list != nil {
		t.Errorf("esc puts none back: %q", tb.colour)
	}
	// Typing filters; enter keeps it, and it's saved.
	press(m, "ctrl+]", "k")
	typeText(m, "purple")
	press(m, "enter")
	if tb.colour != "purple" || !strings.Contains(m.msg, "Tab colour: purple") {
		t.Errorf("enter keeps purple: %q %q", tb.colour, m.msg)
	}
	f, _ := session.Load(m.sessionPath())
	if f.Tabs[0].Colour != "purple" {
		t.Errorf("the colour is saved: %+v", f.Tabs)
	}
	// It opens on the colour in use; the whole tab takes it.
	press(m, "ctrl+]", "k")
	if m.list.items[m.list.sel].value != "purple" {
		t.Errorf("opens on purple: %+v", m.list.items[m.list.sel])
	}
	press(m, "esc")
	if segs, fill := m.tabSegs(0, tb, 20); fill.GetBackground() != lipgloss.Color("92") || segs[1].style.GetBackground() != lipgloss.Color("92") {
		t.Errorf("the tab is filled with purple")
	}
	e := &Engine{m: m}
	e.SetTabColour(0, "green")
	if tb.colour != "green" || e.TabColourOf(0) != "green" || e.Tabs()[0].Colour == nil {
		t.Errorf("SetTabColour: %q", tb.colour)
	}
	e.SetTabColour(0, "mauve")
	if tb.colour != "green" {
		t.Errorf("an unknown colour is ignored: %q", tb.colour)
	}
	e.SetTabColour(0, "")
	if tb.colour != "" || e.Tabs()[0].Colour != nil {
		t.Errorf("none: %q", tb.colour)
	}
	// Rules colour tabs by what they run.
	tb.colour = ""
	rules, err := ParseColourRules("ssh*prod*=red, ~/work/*=Blue")
	if err != nil {
		t.Fatal(err)
	}
	m.cfg.ColourRules = rules
	ev(m, tb, term.Event{Kind: term.EvCommand, Text: "ssh deploy@PROD-1"})
	if got := m.tabColour(tb); got != "red" {
		t.Errorf("ssh to prod: %q", got)
	}
	ev(m, tb, term.Event{Kind: term.EvDone})
	tb.folder = filepath.Join(m.cfg.Home, "work", "app")
	if got := m.tabColour(tb); got != "blue" {
		t.Errorf("work folder: %q", got)
	}
	for _, bad := range []string{"x=mauve", "nocolour", "=red"} {
		if _, err := ParseColourRules(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestSelectionScrollsAndExtends(t *testing.T) {
	m := testModel(t)
	var copied string
	m.cfg.Copy = func(s string) error { copied = s; return nil }
	tb := m.cur()
	var out strings.Builder
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&out, "row %d\r\n", i)
	}
	tb.term.Feed([]byte(out.String()))
	top := m.paneTop()
	m.Update(tea.MouseClickMsg{X: 0, Y: top + 5, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 0, Y: 0, Button: tea.MouseLeft}) // above the pane
	if tb.scroll != 1 || m.selEdge != -1 {
		t.Fatalf("dragging above scrolls: scroll %d edge %d", tb.scroll, m.selEdge)
	}
	for i := 0; i < 4; i++ {
		m.Update(animMsg{}) // held there
	}
	if tb.scroll != 5 {
		t.Errorf("holding keeps scrolling: %d", tb.scroll)
	}
	m.Update(tea.MouseReleaseMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if m.selEdge != 0 || !strings.HasPrefix(copied, "row 36\n") || strings.Count(copied, "\n") != 10 {
		t.Errorf("copied %q", copied)
	}
	// Shift+click moves its far end: from where the drag began, down to here.
	m.Update(tea.MouseClickMsg{X: 5, Y: top + 15, Button: tea.MouseLeft, Mod: tea.ModShift})
	if !strings.HasPrefix(copied, "row 46\n") || !strings.HasSuffix(copied, "row 51") {
		t.Errorf("extended: %q", copied)
	}
}

func TestEveryThemeDraws(t *testing.T) {
	m := testModel(t)
	m.cur().term.Feed([]byte("\x1b[31mred\x1b[0m \x1b[90mgrey\x1b[0m https://example.com\r\n"))
	if got := strings.Join(ThemeNames(), ","); got != "amber,blue,bw,green,kooper,wb" {
		t.Errorf("themes: %s", got)
	}
	for _, name := range ThemeNames() {
		th, _ := LookupTheme(name)
		m.theme = th
		for _, w := range []int{40, 120} {
			m.Update(tea.WindowSizeMsg{Width: w, Height: 12})
			press(m, "ctrl+]", "space") // hints and their highlights
			for i, l := range strings.Split(m.View().Content, "\n") {
				if lw := ansi.StringWidth(l); lw != w {
					t.Errorf("%s at %d: line %d is %d wide", name, w, i, lw)
				}
			}
			press(m, "esc")
		}
	}
	if len(ThemeOrder) != len(ThemeNames()) {
		t.Errorf("ThemeOrder misses a theme: %v", ThemeOrder)
	}
	for _, name := range ThemeOrder {
		if ThemeAbout(name) == "" {
			t.Errorf("%s has no description", name)
		}
	}
}

func TestThemeWindow(t *testing.T) {
	m := testModel(t)
	if m.theme.Name != "blue" {
		t.Fatalf("the default is %s", m.theme.Name)
	}
	press(m, "ctrl+]", "c")
	if m.list == nil || m.list.kind != listThemes || len(m.list.items) != len(ThemeOrder) || m.list.sel != 0 {
		t.Fatalf("the theme window, on the theme in use")
	}
	// Moving shows each theme; esc goes back.
	press(m, "down")
	if m.theme.Name != "kooper" || !strings.Contains(screen(m), "bright blue") {
		t.Errorf("down shows kooper: %s", m.theme.Name)
	}
	press(m, "esc")
	if m.theme.Name != "blue" || m.chosenTheme != "" {
		t.Errorf("esc goes back to blue: %s", m.theme.Name)
	}
	// Enter keeps one, for next time too.
	press(m, "ctrl+]", "c")
	typeText(m, "bw")
	press(m, "enter")
	if m.theme.Name != "bw" || m.list != nil || !strings.Contains(m.msg, "Theme: bw") {
		t.Errorf("enter keeps bw: %s %q", m.theme.Name, m.msg)
	}
	f, _ := session.Load(m.sessionPath())
	if f.Theme != "bw" {
		t.Errorf("the session keeps the theme: %+v", f)
	}
	cfg := m.cfg
	again, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer Shutdown(again)
	if got := again.(*model).theme.Name; got != "bw" {
		t.Errorf("next time: %s", got)
	}
	// --theme wins over the choice.
	cfg.ThemeFixed = true
	cfg.Theme, _ = LookupTheme("green")
	fixed, _ := New(cfg)
	defer Shutdown(fixed)
	if got := fixed.(*model).theme.Name; got != "green" {
		t.Errorf("--theme green: %s", got)
	}
}

func TestRecordTab(t *testing.T) {
	m := testModel(t)
	tb := m.cur()
	tb.name = "my demo!"
	press(m, "ctrl+]", "R")
	path := tb.term.Recording()
	if path == "" || filepath.Base(path) != "my-demo-2026-12-07-143200.cast" || !strings.HasPrefix(path, filepath.Join(m.cfg.Home, "kc-recordings")) {
		t.Fatalf("recording to %q (%s)", path, m.msg)
	}
	if !strings.Contains(strings.Split(screen(m), "\n")[0], "⏺") {
		t.Errorf("the tab shows it's recording")
	}
	tb.term.Feed([]byte("hi\r\n"))
	press(m, "ctrl+]", "R")
	if tb.term.Recording() != "" || !strings.Contains(m.msg, "Saved the recording") {
		t.Errorf("stop: %q", m.msg)
	}
	if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), `"hi\r\n"`) {
		t.Errorf("file: %s %v", b, err)
	}
	// Closing the tab stops a recording.
	press(m, "ctrl+]", "t", "ctrl+]", "R")
	p2 := m.cur().term.Recording()
	press(m, "ctrl+]", "x")
	if _, err := os.Stat(p2); err != nil || !strings.Contains(m.msg, "Saved the recording") {
		t.Errorf("closing the tab: %v %q", err, m.msg)
	}
}

func TestBroadcast(t *testing.T) {
	m := testModel(t)
	press(m, "ctrl+]", "t", "ctrl+]", "t")
	press(m, "ctrl+]", "B")
	footer := strings.Split(screen(m), "\n")[23]
	if !m.broadcast || !strings.Contains(footer, "BROADCAST") || !strings.Contains(footer, "3 tabs") {
		t.Fatalf("footer: %q", footer)
	}
	if got := len(m.keyTargets(m.cur())); got != 3 {
		t.Errorf("targets %d", got)
	}
	m.tabs[1].exited = true
	if got := len(m.keyTargets(m.cur())); got != 2 {
		t.Errorf("an exited tab isn't typed into: %d", got)
	}
	press(m, "ctrl+]", "B")
	if m.broadcast || len(m.keyTargets(m.cur())) != 1 {
		t.Errorf("off")
	}
}

func TestCommandMarks(t *testing.T) {
	m := testModel(t)
	var copied string
	m.cfg.Copy = func(s string) error { copied = s; return nil }
	tb := m.cur()
	osc := func(kind, payload string) string {
		return "\x1b]7766;" + tb.nonce + ";" + kind + ";" + payload + "\a"
	}
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	tb.term.Feed([]byte(osc("prompt", "") + "% make test\r\n" + osc("cmd", b64("make test")) +
		"FAIL one\r\nFAIL two\r\n" + osc("done", "2") + osc("prompt", "") + "% true\r\n" + osc("cmd", b64("true")) +
		osc("done", "0") + osc("prompt", "") + "% "))
	sc := strings.Split(screen(m), "\n")
	top := m.paneTop()
	if !strings.HasSuffix(strings.TrimRight(sc[top], " "), "% make test") && !strings.Contains(sc[top], "✗ 2") {
		t.Fatalf("no mark:\n%s", strings.Join(sc, "\n"))
	}
	if !strings.Contains(sc[top], "✗ 2") || strings.Contains(sc[top+3], "✓") {
		t.Errorf("a failure is marked; a quick success isn't:\n%s", strings.Join(sc, "\n"))
	}
	x := strings.Index(sc[top], "✗")
	m.Update(tea.MouseClickMsg{X: textutil.Width(sc[top][:x]), Y: top, Button: tea.MouseLeft})
	if copied != "FAIL one\nFAIL two" {
		t.Errorf("clicking the mark selects the output: %q", copied)
	}
	m.cfg.HideMarks = true
	if strings.Contains(screen(m), "✗ 2") {
		t.Errorf("command-marks = false hides them")
	}
}

func TestLogTabs(t *testing.T) {
	m := testModel(t)
	first := m.cur()
	if first.term.Logging() != "" {
		t.Fatalf("logging is off by default")
	}
	press(m, "ctrl+]", "t")
	second := m.cur()
	second.name = "build box"
	press(m, "ctrl+]", "l")
	dir := filepath.Join(m.cfg.Home, "kc-logs")
	p1, p2 := first.term.Logging(), second.term.Logging()
	if filepath.Dir(p1) != dir || filepath.Base(p1) != "2026-12-07-143200.log" {
		t.Errorf("an unnamed tab logs to %q (%s)", p1, m.msg)
	}
	if filepath.Base(p2) != "build-box-2026-12-07-143200.log" {
		t.Errorf("a named tab logs to %q", p2)
	}
	// A new tab in the same second gets a file of its own.
	press(m, "ctrl+]", "t")
	if p3 := m.cur().term.Logging(); filepath.Base(p3) != "2026-12-07-143200-2.log" {
		t.Errorf("a third tab logs to %q", p3)
	}
	second.term.Feed([]byte("\x1b[31mmake\x1b[m ok\r\n"))
	if m.menuLabel(action{key: "l"}) != "stop logging" {
		t.Errorf("the menu offers to stop")
	}
	// Remembered for next time.
	sess, _ := session.Load(m.sessionPath())
	if !sess.Log {
		t.Errorf("not saved in the session")
	}
	cfg := m.cfg
	cfg.StartDir = cfg.Home
	again, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.(*model).cur().term.Logging(); got == "" {
		t.Errorf("logging isn't on next time")
	}
	Shutdown(again)
	// Off: every log is finished.
	press(m, "ctrl+]", "l")
	if second.term.Logging() != "" {
		t.Errorf("still logging")
	}
	if b, err := os.ReadFile(p2); err != nil || string(b) != "make ok\n" {
		t.Errorf("log: %q %v", b, err)
	}
	if sess, _ := session.Load(m.sessionPath()); sess.Log {
		t.Errorf("off isn't saved")
	}
}

func TestEngineNativeWindows(t *testing.T) {
	m := testModel(t)
	m.cfg.NativeWindows = true
	e := &Engine{m: m}
	for i := 0; i < 30; i++ {
		m.cfg.History.Add(history.Entry{Cmd: fmt.Sprintf("echo %d", i), Start: clock, Exit: i % 2})
	}
	press(m, "ctrl+]")
	if strings.Contains(screen(m), "┌") {
		t.Errorf("the menu is drawn as text:\n%s", screen(m))
	}
	mw := e.Menu()
	if mw == nil || len(mw.Groups) != len(menuGroups) || mw.Groups[0].Entries[0] != (MenuEntry{"t", "New tab", true}) {
		t.Fatalf("menu: %+v", mw)
	}
	press(m, "Q")
	if mw := e.Menu(); mw == nil || !strings.Contains(mw.Miss, "Q") {
		t.Errorf("a key not in the menu: %+v", mw)
	}
	e.CloseWindow()
	if e.Menu() != nil {
		t.Errorf("CloseWindow leaves the menu open")
	}
	press(m, "ctrl+]", "h")
	if strings.Contains(screen(m), "History") {
		t.Errorf("the history is drawn as text")
	}
	lw := e.List(10)
	if lw == nil || lw.Total != 30 || len(lw.Items) != 10 || lw.Items[0].Text != "echo 29" || lw.Placeholder == "" {
		t.Fatalf("list: %+v", lw)
	}
	e.ListScroll(12)
	if lw := e.List(10); lw.Sel != 12 || lw.First != 3 {
		t.Errorf("scrolled: sel %d first %d", lw.Sel, lw.First)
	}
	press(m, "e", "c", "h", "o", " ", "7")
	if lw := e.List(10); lw.Filter != "echo 7" || lw.Total != 3 {
		t.Errorf("filtered: %+v", lw)
	}
	e.ListActivate(0)
	if m.list != nil {
		t.Errorf("activating an item closes the window")
	}
}

func TestLocationLineAboveTheFooter(t *testing.T) {
	m := testModel(t)
	tb := m.cur()
	ev(m, tb, term.Event{Kind: term.EvHello, Text: "zsh", Title: "request,buf,cut"})
	dir := filepath.Join(m.cfg.Home, "git", "site")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ev(m, tb, term.Event{Kind: term.EvCwd, Text: dir})
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	tb.term.Feed([]byte("first line"))

	// The tab bar, then the terminal, then the location line and the footer.
	lines := strings.Split(screen(m), "\n")
	if len(lines) != 24 || m.locationRow() != 22 {
		t.Fatalf("%d lines, location line at %d", len(lines), m.locationRow())
	}
	if !strings.HasPrefix(lines[1], "first line") {
		t.Errorf("the terminal should start under the tab bar:\n%s", screen(m))
	}
	if !strings.HasPrefix(lines[22], " "+filepath.FromSlash("~/git/site")) || !strings.Contains(lines[23], "menu") {
		t.Errorf("the location line should be just above the footer:\n%s", screen(m))
	}
	if _, h := m.paneSize(); h != 21 {
		t.Errorf("pane height %d, want 21", h)
	}

	// Each part of its folder is still a link.
	m.Update(tea.MouseClickMsg{X: 4, Y: m.locationRow(), Button: tea.MouseLeft})
	b, err := os.ReadFile(filepath.Join(tb.dir, "request"))
	want := " cd ~/git"
	if runtime.GOOS == "windows" { // ~/ is only for zsh and bash
		want = " cd " + textutil.ShellQuote(filepath.Join(m.cfg.Home, "git"))
	}
	if err != nil || string(b) != "line\n"+want {
		t.Errorf("clicking git in the location line: %q, %v", b, err)
	}

	// Zen hides it, and the terminal takes its row.
	press(m, "ctrl+]", "z")
	if m.locationRow() != -1 || strings.Contains(screen(m), "~/git/site") {
		t.Errorf("zen should hide the location line:\n%s", screen(m))
	}
	if _, h := m.paneSize(); h != 23 {
		t.Errorf("zen pane height %d, want 23", h)
	}
}

func TestLocationLineHasItsOwnBackground(t *testing.T) {
	same := func(a, b any) bool { return fmt.Sprint(a) == fmt.Sprint(b) }
	for _, name := range ThemeOrder {
		th, _ := LookupTheme(name)
		bg := th.Location.GetBackground()
		if _, none := bg.(lipgloss.NoColor); none || bg == nil {
			t.Errorf("%s: the location line has no background", name)
			continue
		}
		if same(bg, th.Pane.BG) {
			t.Errorf("%s: the location line's background is the terminal's", name)
		}
		if same(bg, th.Bar.GetBackground()) {
			t.Errorf("%s: the location line's background is the footer's", name)
		}
	}
}

func TestEscClearsTheCommandLine(t *testing.T) {
	m := testModel(t)
	m.cfg.EscClears = true
	tb := m.cur()
	req := filepath.Join(tb.dir, "request")
	asked := func() string {
		b, _ := os.ReadFile(req)
		os.Remove(req)
		return string(b)
	}
	ev(m, tb, term.Event{Kind: term.EvHello, Text: "zsh", Title: "request,buf,cut"})
	ev(m, tb, term.Event{Kind: term.EvPrompt})

	// Nothing typed: esc goes to the shell (esc . and vi mode still work).
	press(m, "esc")
	if got := asked(); got != "" {
		t.Errorf("esc on an empty line asked %q", got)
	}
	// Something typed: esc empties it.
	ev(m, tb, term.Event{Kind: term.EvBuffer, Text: "rm -rf build", Value: 12})
	press(m, "esc")
	if got := asked(); got != "insert\n" {
		t.Errorf("esc with a command typed asked %q, want it emptied", got)
	}
	// bash doesn't say what's typed: esc always empties its line.
	ev(m, tb, term.Event{Kind: term.EvHello, Text: "bash", Title: "request,cut"})
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	press(m, "esc")
	if got := asked(); got != "insert\n" {
		t.Errorf("esc in bash asked %q", got)
	}
	// While a program runs, esc is the program's.
	ev(m, tb, term.Event{Kind: term.EvCommand, Text: "vim"})
	press(m, "esc")
	if got := asked(); got != "" {
		t.Errorf("esc while vim runs asked %q", got)
	}
	// Turned off, esc always goes to the shell.
	m.cfg.EscClears = false
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	press(m, "esc")
	if got := asked(); got != "" {
		t.Errorf("esc-clears off asked %q", got)
	}
}

func TestCmdCd(t *testing.T) {
	for dir, want := range map[string]string{
		`C:\Users\colin`:     `cd /d C:\Users\colin`,
		`D:\My Projects\kc`:  `cd /d "D:\My Projects\kc"`,
		`C:\Users\colin\a&b`: `cd /d "C:\Users\colin\a&b"`,
	} {
		if got := cmdCd(dir); got != want {
			t.Errorf("cmdCd(%q) = %s, want %s", dir, got, want)
		}
	}
}

// A window that reads the clipboard in the background says so with
// ErrPasteLater: no error is shown, and Engine.Paste pastes the text later.
func TestPasteLater(t *testing.T) {
	m := testModel(t)
	m.cfg.Paste = func() (string, error) { return "", ErrPasteLater }
	m.cfg.PasteConfirm = true
	m.actPaste()
	if m.msg != "" {
		t.Errorf("a paste to come showed %q", m.msg)
	}
	m.cur().atPrompt = true
	(&Engine{m: m}).Paste("echo one\necho two")
	if m.confirm == nil || !strings.Contains(m.confirm.question, "2 lines") {
		t.Errorf("Engine.Paste didn't paste as the paste action does: %+v", m.confirm)
	}
}

func TestClearScrollbackAction(t *testing.T) {
	m := testModel(t)
	tb := m.cur()
	for i := 0; i < 60; i++ {
		tb.term.Feed([]byte("output line\r\n"))
	}
	tb.term.Unsent()
	tb.scroll = 10
	tb.shell, tb.atPrompt = "zsh", true
	press(m, "ctrl+]", "K")
	if n := tb.term.ScrollbackLines(); n != 0 || tb.scroll != 0 {
		t.Errorf("after clearing: %d lines back, scrolled %d", n, tb.scroll)
	}
	if got := unsent(tb.term, "\x0c"); got != "\x0c" {
		t.Errorf("at a zsh prompt, sent %q, want ctrl+L to redraw it at the top", got)
	}

	// A program running, or a shell kc doesn't know, keeps its screen.
	for _, c := range []struct {
		shell   string
		running bool
	}{{"zsh", true}, {"", false}, {"pwsh", false}} {
		tb.shell, tb.running = c.shell, c.running
		press(m, "ctrl+]", "K")
		if got := tb.term.Unsent(); len(got) != 0 {
			t.Errorf("shell %q, running %v: sent %q", c.shell, c.running, got)
		}
	}
}
