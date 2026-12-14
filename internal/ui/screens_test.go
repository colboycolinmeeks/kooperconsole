// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/history"
	"github.com/colboycolinmeeks/kooperconsole/internal/session"
	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// restartModel makes a UI kept in home, as kc started again would be.
func restartModel(t *testing.T, home, restore string, content bool, start string) *model {
	t.Helper()
	return startModel(t, home, restore, content, start, false)
}

// startModel is restartModel, with fresh as Config.Fresh: another kc is
// already open.
func startModel(t *testing.T, home, restore string, content bool, start string, fresh bool) *model {
	t.Helper()
	hist, _ := history.Open("")
	th, _ := LookupTheme("blue")
	mod, err := New(Config{
		Theme: th, Shell: "/bin/zsh", Prefix: "ctrl+]", Restore: restore, RestoreContent: content,
		Home: home, StartDir: start, StartReuse: true, Fresh: fresh,
		Dirs:        session.Dirs{Config: filepath.Join(home, ".config"), State: filepath.Join(home, ".state"), Cache: filepath.Join(home, ".cache")},
		ClockFormat: "Mon 2 Jan 15:04", TermProgram: "kc",
		Now:     func() time.Time { return clock },
		Start:   func(o term.Options) (*term.Term, error) { return term.New(o), nil },
		Copy:    func(string) error { return nil },
		Paste:   func() (string, error) { return "", nil },
		History: hist,
	})
	if err != nil {
		t.Fatal(err)
	}
	return mod.(*model)
}

func TestTabsAndScreensComeBack(t *testing.T) {
	home := t.TempDir()
	proj := filepath.Join(home, "proj")
	os.Mkdir(proj, 0o700)

	m := restartModel(t, home, "all", true, home)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	if _, err := m.openTab(proj, "claude", false, 1); err != nil {
		t.Fatal(err)
	}
	tb := m.cur()
	tb.term.Feed([]byte("\x1b]7766;" + tb.nonce + ";prompt;\a% claude\r\n" +
		"Resume this session with:\r\n\x1b[1mclaude --resume 1234\x1b[m\r\n" +
		"\x1b]7766;" + tb.nonce + ";prompt;\a% "))
	tb.atPrompt = true
	m.tabs[0].term.Feed([]byte("just the first tab\r\n"))
	Shutdown(m)

	// Opened from the Finder (no folder): just last time's tabs.
	m2 := restartModel(t, home, "all", true, "")
	t.Cleanup(func() { Shutdown(m2) })
	if len(m2.tabs) != 2 || m2.tabs[1].name != "claude" || m2.tabs[1].folder != proj {
		t.Fatalf("tabs: %d %+v", len(m2.tabs), m2.tabs)
	}
	if m2.active != 1 {
		t.Errorf("the tab active when kc closed should be again: %d", m2.active)
	}
	m2.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m2.tabs[1].term.Feed([]byte("% "))
	got := m2.tabs[1].term.Screen()
	for _, want := range []string{"% claude", "claude --resume 1234", "── Restored from "} {
		if !strings.Contains(got, want) {
			t.Errorf("restored screen lacks %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "%") != 2 {
		t.Errorf("the old idle prompt should be gone, the new one there:\n%s", got)
	}
	if !strings.Contains(m2.tabs[0].term.Screen(), "just the first tab") {
		t.Errorf("first tab: %q", m2.tabs[0].term.Screen())
	}

	// Started from a terminal in a folder a tab is already in: that tab,
	// not another one.
	Shutdown(m2)
	m3 := restartModel(t, home, "all", true, proj)
	t.Cleanup(func() { Shutdown(m3) })
	if len(m3.tabs) != 2 || m3.active != 1 {
		t.Errorf("reuse: %d tabs, active %d", len(m3.tabs), m3.active)
	}

	// With restore-content off, the tabs come back empty and the screens
	// are deleted.
	Shutdown(m3)
	m4 := restartModel(t, home, "all", false, "")
	t.Cleanup(func() { Shutdown(m4) })
	m4.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	if len(m4.tabs) != 2 || strings.TrimSpace(m4.tabs[1].term.Screen()) != "" {
		t.Errorf("without content: %d tabs, %q", len(m4.tabs), m4.tabs[1].term.Screen())
	}
	if _, err := os.Stat(session.ScreensDir(filepath.Join(home, ".state"))); !os.IsNotExist(err) {
		t.Errorf("screens should be removed: %v", err)
	}
}

func TestScreenKeysAreChecked(t *testing.T) {
	m := testModel(t)
	for _, k := range []string{"", "../../etc/passwd", "ABC", strings.Repeat("a", 33)} {
		if p := m.screenFile(k); p != "" {
			t.Errorf("%q gave %q", k, p)
		}
	}
	if p := m.screenFile("0123abcd"); !strings.HasSuffix(p, filepath.Join("screens", "0123abcd.txt")) {
		t.Errorf("good key: %q", p)
	}
}

func TestSecondKcStartsFresh(t *testing.T) {
	home := t.TempDir()
	proj := filepath.Join(home, "proj")
	os.Mkdir(proj, 0o700)

	first := restartModel(t, home, "all", true, home)
	first.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	if _, err := first.openTab(proj, "claude", true, 1); err != nil {
		t.Fatal(err)
	}
	first.tabs[1].term.Feed([]byte("from the first kc\r\n"))
	first.chosenTheme = "amber"
	Shutdown(first)

	// Opened from the Finder while another kc is open: one tab in home,
	// nothing from last time but the theme.
	second := startModel(t, home, "all", true, "", true)
	if len(second.tabs) != 1 || second.tabs[0].folder != home || second.tabs[0].name != "" {
		t.Fatalf("a second kc should start with one tab in home: %+v", second.tabs)
	}
	if second.chosenTheme != "amber" {
		t.Errorf("the chosen theme should still apply: %q", second.chosenTheme)
	}
	second.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	if strings.Contains(second.tabs[0].term.Screen(), "from the first kc") {
		t.Error("a second kc shouldn't show what was restored")
	}
	if _, err := second.openTab(home, "notes", false, 1); err != nil {
		t.Fatal(err)
	}
	second.tabs[1].term.Feed([]byte("from the second kc\r\n"))
	Shutdown(second)

	// The second closed last, so it's what comes back.
	third := restartModel(t, home, "all", true, "")
	t.Cleanup(func() { Shutdown(third) })
	if len(third.tabs) != 2 || third.tabs[1].name != "notes" {
		t.Fatalf("the kc closed last should be the one kept: %+v", third.tabs)
	}
	third.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	third.tabs[1].term.Feed([]byte("% "))
	if !strings.Contains(third.tabs[1].term.Screen(), "from the second kc") {
		t.Errorf("the second kc's screen should come back:\n%s", third.tabs[1].term.Screen())
	}
	if third.chosenTheme != "amber" {
		t.Errorf("theme: %q", third.chosenTheme)
	}
}
