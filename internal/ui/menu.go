// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// The menu is what the prefix key opens: every action, in groups, each
// with the one key that runs it. Press the key, or click the action.

// menuHit is an action in the menu on screen, for clicks: screen row and
// columns.
type menuHit struct {
	y, x0, x1 int
	key       string
}

// menuLabel is what the menu calls action a now: some say what they'd
// undo.
func (m *model) menuLabel(a action) string {
	t := m.cur()
	h := m.host()
	split := h != nil && h.group != nil
	switch a.key {
	case "p":
		if h != nil && h.pinned {
			return "unpin"
		}
	case "x":
		if split {
			return "close pane"
		}
	case "Z":
		if split && h.group.zoom {
			return "unzoom"
		}
	case "B":
		if m.broadcast {
			return "stop broadcast"
		}
	case "R":
		if t != nil && t.term != nil && t.term.Recording() != "" {
			return "stop recording"
		}
	case "l":
		if m.logging {
			return "stop logging"
		}
	case "n":
		if t != nil && t.notify {
			return "don't notify"
		}
	}
	return a.label
}

// menuColumn is one group's lines: its heading, then key and label.
type menuEntry struct {
	key, label string
	heading    bool
}

func (m *model) menuGroup(g string) []menuEntry {
	out := []menuEntry{{label: g, heading: true}}
	for _, a := range actions {
		if a.group == g {
			out = append(out, menuEntry{key: a.key, label: m.menuLabel(a)})
		}
	}
	return out
}

// menuColumns arranges the groups in as many columns as fit in width,
// preferring an arrangement that also fits in height: four, three, two
// or one.
func (m *model) menuColumns(width, height int) [][]menuEntry {
	group := map[string][]menuEntry{}
	for _, g := range menuGroups {
		group[g] = m.menuGroup(g)
	}
	tight := func(gs ...string) []menuEntry { // one column: the headings part the groups
		var out []menuEntry
		for _, g := range gs {
			out = append(out, group[g]...)
		}
		return out
	}
	join := func(gs ...string) []menuEntry {
		var out []menuEntry
		for i, g := range gs {
			if i > 0 {
				out = append(out, menuEntry{})
			}
			out = append(out, group[g]...)
		}
		return out
	}
	layouts := [][][]menuEntry{
		{group[groupTabs], group[groupFind], join(groupGo, groupPanes), group[groupKc]},
		{group[groupTabs], join(groupFind, groupKc), join(groupGo, groupPanes)},
		{join(groupTabs, groupGo), join(groupFind, groupPanes, groupKc)},
		{tight(menuGroups...)},
	}
	var fallback [][]menuEntry
	for _, cols := range layouts {
		if menuWidth(cols) > width {
			continue
		}
		if menuRows(cols)+4 <= height {
			return cols
		}
		if fallback == nil {
			fallback = cols
		}
	}
	if fallback != nil {
		return fallback
	}
	return layouts[len(layouts)-1]
}

func menuRows(cols [][]menuEntry) int {
	n := 0
	for _, c := range cols {
		n = max(n, len(c))
	}
	return n
}

const menuKeyWidth = 5 // "space"

func columnWidth(col []menuEntry) int {
	w := 0
	for _, e := range col {
		if e.heading {
			w = max(w, textutil.Width(e.label)+2)
		} else {
			w = max(w, 1+menuKeyWidth+2+textutil.Width(e.label)+1)
		}
	}
	return w
}

// menuWidth is the box's width for cols, borders included.
func menuWidth(cols [][]menuEntry) int {
	w := 2
	for _, c := range cols {
		w += columnWidth(c)
	}
	return w
}

// menuView draws the menu box for a screen pw by ph, and records where
// each action is, given that the box will be drawn at column x0, row y0.
func (m *model) menuView(pw, ph, x0, y0 int) []string {
	th := m.theme
	cols := m.menuColumns(pw, ph)
	note := m.menuNote()
	inner := m.menuInner(cols, note, pw)
	border := th.Border.Inherit(th.Body)
	rows := min(menuRows(cols), max(1, ph-4)) // a very short screen shows what fits
	m.menuHits = m.menuHits[:0]

	title := " " + keyLabel(m.cfg.Prefix) + " kc menu "
	out := []string{border.Render("┌─") + render(th.Body, inner-1, seg{title, th.Header}) + border.Render("┐")}
	for r := 0; r < rows; r++ {
		var segs []seg
		x := x0 + 1
		for _, c := range cols {
			cw := columnWidth(c)
			if r >= len(c) || c[r] == (menuEntry{}) {
				segs = append(segs, seg{strings.Repeat(" ", cw), th.Body})
				x += cw
				continue
			}
			e := c[r]
			if e.heading {
				segs = append(segs, seg{textutil.Pad(" "+e.label, cw), th.Label})
			} else {
				segs = append(segs, seg{" " + textutil.PadLeft(e.key, menuKeyWidth) + "  ", th.Label},
					seg{textutil.Pad(e.label, cw-menuKeyWidth-3), th.Body})
				if e.key != "1-9" && e.key != "← →" && e.key != "< >" && e.key != "↑ ↓" && e.key != "⇧←→" && e.key != "⌃←→" {
					m.menuHits = append(m.menuHits, menuHit{y: y0 + 1 + r, x0: x, x1: x + cw - 1, key: e.key})
				}
			}
			x += cw
		}
		out = append(out, border.Render("│")+render(th.Body, inner, segs...)+border.Render("│"))
	}
	out = append(out, border.Render("├"+strings.Repeat("─", inner)+"┤"))
	out = append(out, border.Render("│")+render(th.Body, inner, note...)+border.Render("│"))
	out = append(out, border.Render("└"+strings.Repeat("─", inner)+"┘"))
	return out
}

// menuNote is the menu's bottom line: how to use it, or the key that
// isn't in it.
func (m *model) menuNote() []seg {
	th := m.theme
	p := keyLabel(m.cfg.Prefix)
	if m.menuMiss != "" {
		return []seg{{" " + textutil.Clean(m.menuMiss) + " isn't in the menu", th.Warn}, {" · ", th.Dim}, {"esc", th.Label}, {" closes ", th.Dim}}
	}
	return []seg{{" press a key or click", th.Label}, {" · ", th.Dim}, {"esc", th.Label}, {" closes · ", th.Dim},
		{p + " " + p, th.Label}, {" sends " + p + " to the program ", th.Dim}}
}

// menuInner is the box's width inside its border: the columns, or the
// note if that's wider and fits.
func (m *model) menuInner(cols [][]menuEntry, note []seg, pw int) int {
	return max(menuWidth(cols)-2, min(segsWidth(note), pw-2))
}

// menuPlace is where the menu box goes on a screen pw by ph: centred.
func (m *model) menuPlace(pw, ph int) (int, int) {
	cols := m.menuColumns(pw, ph)
	h := min(menuRows(cols), max(1, ph-4)) + 4
	return max(0, (pw-m.menuInner(cols, m.menuNote(), pw)-2)/2), max(0, (ph-h)/2)
}

// clickMenu runs the action clicked, or closes the menu for a click
// outside it.
func (m *model) clickMenu(x, y int) tea.Cmd {
	for _, h := range m.menuHits {
		if y == h.y && x >= h.x0 && x <= h.x1 {
			return m.runPrefixed(h.key)
		}
	}
	m.prefix, m.menuMiss = false, ""
	return nil
}
