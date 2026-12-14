// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"cmp"
	"os"
	"path/filepath"
	"strings"

	"github.com/colboycolinmeeks/kooperconsole/internal/session"
)

// maxScreenLines is the most lines of a tab kept for next time.
const maxScreenLines = 5000

// screenFile is where the tab with screen key k is kept, or "" if k isn't
// a key kc made (the session file could have been edited).
func (m *model) screenFile(k string) string {
	if m.cfg.Dirs.State == "" || k == "" || len(k) > 32 || strings.Trim(k, "0123456789abcdef") != "" {
		return ""
	}
	return filepath.Join(session.ScreensDir(m.cfg.Dirs.State), k+".txt")
}

// openRestored opens a tab from the last session, with what it showed then
// above its new shell's prompt.
func (m *model) openRestored(st session.Tab) (*tab, error) {
	restore, key := m.savedScreen(st.Screen)
	t, err := m.openTabRestoring(st.Folder, st.Name, st.Pinned, len(m.tabs), restore)
	if err != nil {
		return nil, err
	}
	t.screenKey = key
	if st.Panes.Split() {
		m.restorePanes(t, st.Panes)
	}
	return t, nil
}

// savedScreen is the text a pane showed last time, from the screens
// file key, for its new terminal to show first; and key, or "" if
// there's none.
func (m *model) savedScreen(key string) ([]byte, string) {
	p := m.screenFile(key)
	if p == "" || !m.cfg.RestoreContent {
		return nil, ""
	}
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		return nil, ""
	}
	restore := append(b, "\r\n"...)
	if fi, err := os.Stat(p); err == nil {
		restore = append(restore, "\x1b[0;2m── Restored from "+fi.ModTime().Format(m.cfg.ClockFormat)+" ──\x1b[0m\r\n"...)
	}
	return restore, key
}

// restorePanes splits the tab h as it was: sp is its panes, the first of
// them h itself. A pane whose shell won't start is left out.
func (m *model) restorePanes(h *tab, sp *session.Pane) {
	var focus *tab
	var build func(n *session.Pane, first bool) *splitNode
	build = func(n *session.Pane, first bool) *splitNode {
		if !n.Split() {
			t := h
			if !first {
				restore, key := m.savedScreen(n.Screen)
				p, err := m.newPane(n.Folder, restore)
				if err != nil {
					return nil
				}
				p.screenKey = key
				t = p
			}
			if n.Focus {
				focus = t
			}
			return &splitNode{pane: t}
		}
		a, b := build(n.A, first), build(n.B, false)
		switch {
		case a == nil:
			return b
		case b == nil:
			return a
		}
		ratio := n.Ratio
		if ratio <= 0 || ratio >= 1 {
			ratio = 0.5
		}
		return &splitNode{down: n.Down, ratio: clampRatio(ratio), a: a, b: b}
	}
	root := build(sp, true)
	if root == nil || root.pane != nil {
		return // no split after all
	}
	g := &paneGroup{root: root, focus: cmp.Or(focus, h)}
	for _, p := range root.leaves() {
		p.group = g
	}
	m.resizeAll()
}

// savedPanes is how the split tab h is, for the session file.
func savedPanes(h *tab) *session.Pane {
	if h.group == nil {
		return nil
	}
	var walk func(n *splitNode) *session.Pane
	walk = func(n *splitNode) *session.Pane {
		if n.pane != nil {
			return &session.Pane{Folder: n.pane.folder, Screen: n.pane.screenKey, Focus: n.pane == h.group.focus}
		}
		return &session.Pane{Down: n.down, Ratio: n.ratio, A: walk(n.a), B: walk(n.b)}
	}
	return walk(h.group.root)
}

// restorable says whether a tab comes back next time.
func (m *model) restorable(t *tab) bool {
	return m.cfg.Restore == "all" || m.cfg.Restore == "pinned" && t.pinned
}

// saveScreens keeps what each tab that comes back next time shows, and
// removes what's kept for tabs that don't.
func (m *model) saveScreens() {
	if m.cfg.Dirs.State == "" {
		return
	}
	dir := session.ScreensDir(m.cfg.Dirs.State)
	keep := map[string]bool{}
	for _, t := range m.allPanes() {
		if h, _ := m.hostOf(t); !m.cfg.RestoreContent || h == nil || !m.restorable(h) {
			t.screenKey = ""
			continue
		}
		// An idle shell's prompt is left out: the new shell draws its own.
		text := t.term.Snapshot(maxScreenLines, t.atPrompt && !t.running && !t.exited)
		if text == "" {
			t.screenKey = ""
			continue
		}
		if m.screenFile(t.screenKey) == "" {
			t.screenKey = newSecret()[:16]
		}
		if err := session.WriteAtomic(m.screenFile(t.screenKey), []byte(text)); err != nil {
			t.screenKey = ""
			continue
		}
		keep[t.screenKey+".txt"] = true
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !keep[e.Name()] {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
