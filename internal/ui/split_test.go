// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// arrowKey is an arrow key with mod held: shift+left, ctrl+up…
func arrowKey(code rune, mod uv.KeyMod) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Mod: mod}
}

func paneWidths(m *model) []int {
	var out []int
	for _, p := range panesOf(m.host()) {
		w, _ := p.term.Size()
		out = append(out, w)
	}
	return out
}

func TestSplitPanes(t *testing.T) {
	m := testModel(t) // 100 by 24: a pane area of 100 by 21, from row 1
	host := m.cur()
	host.term.Feed([]byte("LEFT"))

	press(m, "ctrl+]", "|")
	if len(m.tabs) != 1 || len(panesOf(m.host())) != 2 {
		t.Fatalf("split beside: %d tabs, %d panes", len(m.tabs), len(panesOf(m.host())))
	}
	right := m.cur()
	if right == host || m.host() != host {
		t.Fatalf("the new pane should have the keyboard, and the tab stay the first pane's")
	}
	if got := paneWidths(m); got[0]+got[1]+1 != 100 || got[0] < 49 || got[1] < 49 {
		t.Errorf("widths %v: they and the divider should fill 100", got)
	}
	right.term.Feed([]byte("RIGHT"))
	lines := strings.Split(m.View().Content, "\n")
	for i, l := range lines {
		if w := ansi.StringWidth(l); w != 100 {
			t.Errorf("line %d is %d wide", i, w)
		}
	}
	if row := ansi.Strip(lines[1]); !strings.HasPrefix(row, "LEFT") || !strings.Contains(row, "│RIGHT") {
		t.Errorf("first row %q", row)
	}
	e := &Engine{m: m}
	scr := e.Screen()
	if p := scr.Pane; p.Left != paneWidths(m)[0]+1 || p.Cols != paneWidths(m)[1] {
		t.Errorf("pane info %+v", p)
	}
	if scr.Cursor == nil || scr.Cursor.X != paneWidths(m)[0]+1+5 {
		t.Errorf("the cursor should be in the right pane, after RIGHT: %+v", scr.Cursor)
	}

	// Keys go to the pane with the keyboard.
	right.term.Unsent()
	typeText(m, "z")
	if got := unsent(right.term, "z"); got != "z" {
		t.Errorf("typed into the right pane: %q", got)
	}
	if got := string(host.term.Unsent()); got != "" {
		t.Errorf("the left pane got %q", got)
	}

	// Below the right pane, then round them with shift+arrows.
	press(m, "ctrl+]", "-")
	below := m.cur()
	if len(panesOf(host)) != 3 || below == right {
		t.Fatalf("split below: %d panes", len(panesOf(host)))
	}
	if _, h := below.term.Size(); h < 9 || h > 11 {
		t.Errorf("the lower pane is %d high", h)
	}
	press(m, "ctrl+]")
	m.Update(arrowKey(uv.KeyUp, uv.ModShift))
	if m.cur() != right {
		t.Errorf("shift+up should go to the pane above")
	}
	press(m, "ctrl+]")
	m.Update(arrowKey(uv.KeyLeft, uv.ModShift))
	if m.cur() != host {
		t.Errorf("shift+left should go to the left pane")
	}
	press(m, "ctrl+]", ";")
	if m.cur() != right {
		t.Errorf("; should go to the next pane")
	}

	// A click gives a pane the keyboard; a wheel scrolls the pane under it.
	m.Update(tea.MouseClickMsg{X: 80, Y: 18, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 80, Y: 18, Button: tea.MouseLeft})
	if m.cur() != below {
		t.Errorf("clicking the lower right pane should give it the keyboard")
	}
	for i := 0; i < 60; i++ {
		host.term.Feed([]byte("\r\nline"))
	}
	m.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelUp})
	if host.scroll == 0 || m.cur() != below {
		t.Errorf("the wheel should scroll the left pane, and leave the keyboard: %d", host.scroll)
	}

	// Drag the divider left; ctrl+arrows move it too.
	divX := paneWidths(m)[0]
	m.Update(tea.MouseClickMsg{X: divX, Y: 3, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 30, Y: 3, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: 30, Y: 3, Button: tea.MouseLeft})
	if w := paneWidths(m)[0]; w != 30 {
		t.Errorf("dragged the divider to 30: the left pane is %d wide", w)
	}
	m.selectTab(0) // drop the drag's selection, if any
	press(m, "ctrl+]")
	m.Update(arrowKey(uv.KeyRight, uv.ModCtrl))
	m.focusPane(host)
	press(m, "ctrl+]")
	m.Update(arrowKey(uv.KeyRight, uv.ModCtrl))
	if w := paneWidths(m)[0]; w <= 30 {
		t.Errorf("ctrl+right should widen the left pane: %d", w)
	}
	press(m, "ctrl+]", "=")
	if got := paneWidths(m); got[0] < 49 || got[0] > 50 {
		t.Errorf("equal sizes: %v", got)
	}

	// Zoom fills the tab with the pane, and back.
	press(m, "ctrl+]", "Z")
	if w, h := host.term.Size(); w != 100 || h != 21 {
		t.Errorf("zoomed: %dx%d", w, h)
	}
	if strings.Contains(screen(m), "│RIGHT") {
		t.Errorf("zoomed, the other panes shouldn't show")
	}
	press(m, "ctrl+]", "Z")
	if w, _ := host.term.Size(); w == 100 {
		t.Errorf("unzoomed, the pane should be its part again")
	}

	// Closing the first pane: the next keeps the tab's name.
	host.name = "work"
	press(m, "ctrl+]", "x")
	if m.host() != right || right.name != "work" || len(panesOf(right)) != 2 {
		t.Fatalf("closed the first pane: host %v, %d panes", m.host() == right, len(panesOf(m.host())))
	}
	press(m, "ctrl+]", "x")
	if len(m.tabs) != 1 || m.host().group != nil {
		t.Fatalf("one pane left: it should be a plain tab again")
	}
	if w, _ := m.cur().term.Size(); w != 100 {
		t.Errorf("the last pane should fill the tab: %d", w)
	}
}

func TestSplitPaneExitAndCloseTab(t *testing.T) {
	m := testModel(t)
	press(m, "ctrl+]", "t")
	press(m, "ctrl+]", "|")
	p := m.cur()
	m.handleEvent(term.Event{Tab: p.id, Kind: term.EvExit})
	if len(m.tabs) != 2 || m.host().group != nil {
		t.Fatalf("a pane's shell exiting should close just the pane")
	}
	press(m, "ctrl+]", "-")
	e := &Engine{m: m}
	e.CloseTab(m.active)
	if len(m.tabs) != 1 {
		t.Fatalf("closing a split tab from the tab bar closes all of it: %d tabs", len(m.tabs))
	}
}

func TestSplitPanesComeBack(t *testing.T) {
	home := t.TempDir()
	proj := filepath.Join(home, "proj")
	os.Mkdir(proj, 0o700)
	m := restartModel(t, home, "all", true, home)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	press(m, "ctrl+]", "|")
	right := m.cur()
	right.folder = proj
	right.term.Feed([]byte("from the right pane\r\n"))
	press(m, "ctrl+]", "-")
	m.focusPane(right)
	m.host().group.root.ratio = 0.3
	m.save()
	Shutdown(m)

	m2 := restartModel(t, home, "all", true, "")
	t.Cleanup(func() { Shutdown(m2) })
	m2.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	h := m2.host()
	if len(m2.tabs) != 1 || h.group == nil {
		t.Fatalf("the split tab should come back split: %d tabs", len(m2.tabs))
	}
	panes := panesOf(h)
	if len(panes) != 3 || panes[1].folder != proj || h.group.focus != panes[1] {
		t.Fatalf("panes %d, folder %q, focus on the second %v", len(panes), panes[1].folder, h.group.focus == panes[1])
	}
	if r := h.group.root.ratio; r != 0.3 || h.group.root.b.down != true {
		t.Errorf("ratio %v, below %v", r, h.group.root.b.down)
	}
	if !strings.Contains(screen(m2), "from the right pane") {
		t.Errorf("the right pane's screen should come back:\n%s", screen(m2))
	}
}
