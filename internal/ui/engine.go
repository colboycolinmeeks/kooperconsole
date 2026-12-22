// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"errors"
	"image/color"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/colboycolinmeeks/kooperconsole/internal/history"
	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// Engine is kc for a window (the GUI): the same tabs, shells, keys and
// windows as in a terminal, with the tab strip left to the window. The
// window sends it Bubble Tea messages (keys, the mouse in cells, sizes),
// runs the commands it returns, draws View below its own tab strip, and
// calls the tab methods for clicks on that strip.
//
// An Engine isn't safe for concurrent use: the window serialises calls.
type Engine struct {
	m       *model
	scratch []uv.Line // the pane's rows from the last Screen, written over by the next

	scratchTiles map[*term.Term][]uv.Line // the same, for each pane of a split tab
}

// NewEngine starts kc for a window: cfg.Chrome is set.
func NewEngine(cfg Config) (*Engine, error) {
	cfg.Chrome = true
	mod, err := New(cfg)
	if err != nil {
		return nil, err
	}
	return &Engine{m: mod.(*model)}, nil
}

// Init is the first command to run.
func (e *Engine) Init() tea.Cmd { return e.m.Init() }

// Update applies a message and returns the command to run next.
func (e *Engine) Update(msg tea.Msg) tea.Cmd {
	_, cmd := e.m.Update(msg)
	return cmd
}

// ErrPasteLater is what a Config.Paste that reads the clipboard in the
// background returns: nothing to paste yet. Engine.Paste pastes the text
// when it comes.
var ErrPasteLater = errors.New("the clipboard is being read")

// Paste pastes text from the clipboard into the current tab, as the paste
// action does (asking first for several lines at a prompt).
func (e *Engine) Paste(s string) tea.Cmd { return e.m.paste(s) }

// View is kc's screen below the tab strip: the tab's terminal with
// anything open over it, the location line and the footer.
func (e *Engine) View() tea.View { return e.m.View() }

// Theme is the theme in use now.
func (e *Engine) Theme() Theme { return e.m.theme }

// Quitting reports whether kc has finished: the window should close.
func (e *Engine) Quitting() bool { return e.m.quitting }

// Shutdown closes every tab's shell.
func (e *Engine) Shutdown() { Shutdown(e.m) }

// TabInfo is what the tab strip shows for a tab.
type TabInfo struct {
	Label     string
	Pinned    bool
	Active    bool
	Editing   bool // its name is being edited: Label is the text so far
	Cursor    int  // where in Label, in runes, while editing
	Icon      string
	IconKind  int         // 0 plain, 1 needs you, 2 done, 3 failed
	Colour    color.Color // the tab's colour, filling it, or nil
	ColourFG  color.Color // the text on it
	Recording bool
}

// Tabs describes every tab, in order.
func (e *Engine) Tabs() []TabInfo {
	m := e.m
	out := make([]TabInfo, len(m.tabs))
	for i, t := range m.tabs {
		ti := TabInfo{
			Label:  textutil.OneLine(m.hostLabel(t)),
			Pinned: t.pinned,
			Active: i == m.active,
		}
		if m.rename != nil && m.rename.id == t.id {
			ti.Editing, ti.Label, ti.Cursor = true, string(m.rename.text), m.rename.cur
		}
		ti.Icon, ti.IconKind = m.stateIcon(m.hostState(t))
		if bg, fg, ok := TabColour(m.tabColour(t)); ok {
			ti.Colour, ti.ColourFG = bg, fg
		}
		ti.Recording = t.term != nil && t.term.Recording() != ""
		out[i] = ti
	}
	return out
}

// SetTabColour gives tab i the colour name: one of TabColourNames, or ""
// for none.
func (e *Engine) SetTabColour(i int, name string) {
	if i >= 0 && i < len(e.m.tabs) {
		e.m.setTabColour(e.m.tabs[i], name)
	}
}

// TabColourOf is the colour tab i was given, "" if none.
func (e *Engine) TabColourOf(i int) string {
	if i >= 0 && i < len(e.m.tabs) {
		return e.m.tabs[i].colour
	}
	return ""
}

// TabID names tab i for as long as it's open, whatever its place; "" if
// there's no such tab.
func (e *Engine) TabID(i int) string {
	if i < 0 || i >= len(e.m.tabs) {
		return ""
	}
	return e.m.tabs[i].id
}

// TabIndex is the place of the tab named id now, or -1 if it's gone.
func (e *Engine) TabIndex(id string) int {
	_, i := e.m.tabByID(id)
	return i
}

// SelectTab makes tab i current.
func (e *Engine) SelectTab(i int) { e.m.selectTab(i) }

// MoveTab moves tab i to place j, within its group (pinned or not).
func (e *Engine) MoveTab(i, j int) { e.m.moveTabTo(i, j) }

// CloseTab closes tab i, every pane of it, asking first if something is
// running in it.
func (e *Engine) CloseTab(i int) tea.Cmd {
	e.m.selectTab(i)
	return e.m.closeWholeTab()
}

// RenameTab starts editing tab i's name; keys then go to the name.
func (e *Engine) RenameTab(i int) tea.Cmd {
	e.m.selectTab(i)
	return e.m.actRename()
}

// Run runs the action with key k in the menu ("t" new tab, "/" search…).
func (e *Engine) Run(k string) tea.Cmd { return e.m.runPrefixed(k) }

// Label is what the menu calls the action with key k now (it may say
// what it would undo: "unpin").
func (e *Engine) Label(k string) string {
	for _, a := range actions {
		if a.key == k {
			return e.m.menuLabel(a)
		}
	}
	return ""
}

// Busy reports whether tab i is running something, so closing it asks.
func (e *Engine) Busy(i int) bool {
	if i < 0 || i >= len(e.m.tabs) {
		return false
	}
	return e.m.busyPane(e.m.tabs[i]) != nil
}

// Selected is the text selected in the current tab.
func (e *Engine) Selected() string {
	t := e.m.cur()
	if t == nil || !t.sel.Active {
		return ""
	}
	return t.term.Text(t.sel)
}

// ThemeName is the theme in use.
func (e *Engine) ThemeName() string { return e.m.theme.Name }

// SetTheme makes name the theme, now and next time.
func (e *Engine) SetTheme(name string) { e.m.chooseTheme(name) }

// TabTerm is tab i's terminal.
func (e *Engine) TabTerm(i int) *term.Term {
	if i < 0 || i >= len(e.m.tabs) {
		return nil
	}
	return e.m.tabs[i].term
}

// Animating reports whether a spinner is turning, so the strip needs
// drawing again soon.
func (e *Engine) Animating() bool { return e.m.needsAnimation() }

// History is kc's command history (tests fill it).
func (e *Engine) History() *history.Store { return e.m.cfg.History }
