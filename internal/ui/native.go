// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// With Config.NativeWindows, the window draws kc's list windows (history,
// folders, jump, scripts, layouts, themes) and the menu itself, from
// ListWindow and MenuWindow, instead of View drawing them as text. Keys
// still come to kc as before; the window turns clicks into ListActivate,
// ListScroll, Run and CloseWindow.

// ListWindow is the list window that's open.
type ListWindow struct {
	Title       string
	Filter      string // typed so far
	Placeholder string // shown while Filter is empty
	Message     string // when there's nothing to list: why
	Items       []ListEntry
	First       int // the index of Items[0] in the whole list
	Sel         int // the selected item, in the whole list
	Total       int
	Keys        [][2]string // the window's keys and what they do
}

// ListEntry is one row of a list window.
type ListEntry struct {
	Text     string
	Right    string // dim, on the right: a description, a time
	Icon     string
	IconKind int // 0 plain, 1 good, 2 bad
	Folder   bool
	Swatch   color.Color // the icon's own colour (a tab colour), or nil
}

// MenuWindow is the menu (the prefix key opens it).
type MenuWindow struct {
	Title  string
	Groups []MenuGroup
	Miss   string // a key pressed that isn't in it
	Note   string // how to use it
}

// MenuGroup is one of the menu's columns.
type MenuGroup struct {
	Title   string
	Entries []MenuEntry
}

// MenuEntry is an action in the menu. Run says whether clicking it does
// something (1-9 and the arrows are keys only).
type MenuEntry struct {
	Key, Label string
	Run        bool
}

var listPlaceholders = map[listKind]string{listHistory: "Type to filter commands",
	listFolders: "Type to filter, ~ for home", listJump: "Type part of a folder's path", listScripts: "Type to filter scripts", listSettings: "Type to find a setting", listActions: "Type to filter actions"}

// List is the list window that's open, showing rows items at most, or
// nil.
func (e *Engine) List(rows int) *ListWindow {
	m := e.m
	w := m.list
	if w == nil || m.viewer != nil {
		return nil
	}
	rows = max(1, rows)
	w.sel = max(0, min(w.sel, len(w.items)-1))
	if w.sel < w.top {
		w.top = w.sel
	}
	if w.sel >= w.top+rows {
		w.top = w.sel - rows + 1
	}
	w.top = max(0, min(w.top, max(0, len(w.items)-rows)))
	lw := &ListWindow{Title: w.title, Filter: string(w.filter), Placeholder: listPlaceholders[w.kind],
		First: w.top, Sel: w.sel, Total: len(w.items), Message: w.err}
	if w.placeholder != "" {
		lw.Placeholder = capitalise(w.placeholder)
	}
	if w.kind == listFolders && w.title == "" {
		lw.Title = m.tilde(w.dir)
	}
	if lw.Message == "" && len(w.items) == 0 {
		lw.Message = "Nothing matches"
	}
	for i := w.top; i < min(len(w.items), w.top+rows); i++ {
		it := w.items[i]
		en := ListEntry{Text: textutil.OneLine(it.text), Right: textutil.OneLine(it.right),
			Icon: it.icon, IconKind: it.iconSt, Folder: it.folder}
		if bg, _, ok := TabColour(it.swatch); ok {
			en.Swatch = bg
		}
		lw.Items = append(lw.Items, en)
	}
	for _, k := range w.keys {
		lw.Keys = append(lw.Keys, [2]string{k.key, k.desc})
	}
	return lw
}

// ListActivate does what enter does, on item i of the list window.
func (e *Engine) ListActivate(i int) tea.Cmd {
	m := e.m
	if m.list == nil || i < 0 || i >= len(m.list.items) {
		return nil
	}
	m.list.sel = i
	cmd := m.handleListKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.previewTheme()
	return cmd
}

// ListScroll moves the list window's selection by d items.
func (e *Engine) ListScroll(d int) {
	m := e.m
	if m.list == nil || len(m.list.items) == 0 {
		return
	}
	m.list.sel = max(0, min(len(m.list.items)-1, m.list.sel+d))
	m.previewTheme()
}

// Menu is the menu, while it's open, or nil.
func (e *Engine) Menu() *MenuWindow {
	m := e.m
	if !m.prefix || m.viewer != nil {
		return nil
	}
	mw := &MenuWindow{Title: "kc menu"}
	for _, g := range menuGroups {
		mg := MenuGroup{Title: g}
		for _, en := range m.menuGroup(g)[1:] {
			mg.Entries = append(mg.Entries, MenuEntry{Key: en.key, Label: capitalise(en.label), Run: clickable(en.key)})
		}
		mw.Groups = append(mw.Groups, mg)
	}
	if m.menuMiss != "" {
		mw.Miss = textutil.Clean(m.menuMiss) + " isn't in the menu"
	}
	p := keyLabel(m.cfg.Prefix)
	mw.Note = "Press a key or click · esc closes · " + p + " " + p + " sends " + p + " to the program"
	return mw
}

// CloseWindow closes the menu or the list window, as esc does.
func (e *Engine) CloseWindow() {
	m := e.m
	if m.list != nil {
		m.list = nil
		m.previewTheme()
	}
	m.prefix, m.menuMiss = false, ""
}

// clickable says whether the menu entry with key k runs an action.
func clickable(k string) bool {
	switch k {
	case "1-9", "← →", "< >", "↑ ↓", "⇧←→", "⌃←→":
		return false
	}
	return true
}

func capitalise(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}
