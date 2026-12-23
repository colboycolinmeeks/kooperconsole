// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"cmp"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/session"
	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// maxScreenLines is the most lines of a tab kept for next time.
const maxScreenLines = 5000

// saveScreensEvery is how often the screens that changed are kept while kc
// runs, so a crash loses no more than this.
const saveScreensEvery = 30 * time.Second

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

// screenSaver keeps the tabs' screens while kc runs. The files are written
// in the background, one save at a time.
type screenSaver struct {
	at    time.Time       // when the last save began
	busy  bool            // one is under way
	files map[string]bool // the keys this kc has files for

	mu      sync.Mutex // held to change a file in the background
	stopped bool       // kc is closing: saveScreens has the last word
}

// stop keeps a save under way from changing any more files.
func (s *screenSaver) stop() {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
}

// change runs f, which changes a file, unless kc is closing.
func (s *screenSaver) change(f func() error) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.stopped && f() == nil
}

// savedMark says what was showing when a pane's screen was last kept.
type savedMark struct {
	term    *term.Term
	changes uint64
	idle    bool // its idle prompt was left out
}

// screenSave is a pane's screen to keep, and once it's done, how it went.
type screenSave struct {
	id, key string
	mark    savedMark
	empty   bool // it shows nothing, so there's no file
	ok      bool
}

// screensMsg is a save in the background, finished.
type screensMsg struct {
	saves   []screenSave
	removed []string // keys whose files aren't needed any more
}

// autosaveScreens keeps, every saveScreensEvery, the screens that have
// changed since they were last kept, and removes the files of tabs closed
// or cleared since. Unlike saveScreens it leaves files it doesn't know
// alone: another kc that's open may have made them.
func (m *model) autosaveScreens() tea.Cmd {
	s := &m.screens
	if s.at.IsZero() {
		s.at = m.now
	}
	if m.cfg.Dirs.State == "" || s.busy || m.now.Sub(s.at) < saveScreensEvery {
		return nil
	}
	s.at = m.now
	if s.files == nil {
		s.files = map[string]bool{}
	}
	var msg screensMsg
	live := map[string]bool{}
	for _, t := range m.allPanes() {
		if h, _ := m.hostOf(t); !m.cfg.RestoreContent || h == nil || !m.restorable(h) {
			if t.screenKey != "" {
				s.files[t.screenKey] = true
			}
			t.screenKey, t.saved = "", savedMark{}
			continue
		}
		key := t.screenKey
		if key != "" {
			live[key], s.files[key] = true, true
		}
		mark := savedMark{t.term, t.term.Changes(), t.atPrompt && !t.running && !t.exited}
		if mark == t.saved {
			// Another kc removes the files it doesn't know as it closes.
			if key == "" {
				continue
			}
			if _, err := os.Stat(m.screenFile(key)); err == nil {
				continue
			}
		}
		if m.screenFile(key) == "" {
			key = newSecret()[:16]
		}
		msg.saves = append(msg.saves, screenSave{id: t.id, key: key, mark: mark})
	}
	for k := range s.files {
		if !live[k] {
			msg.removed = append(msg.removed, k)
		}
	}
	if len(msg.saves)+len(msg.removed) == 0 {
		return nil
	}
	s.busy = true
	return func() tea.Msg {
		for i := range msg.saves {
			sv := &msg.saves[i]
			text := sv.mark.term.Snapshot(maxScreenLines, sv.mark.idle)
			sv.empty = text == ""
			sv.ok = s.change(func() error {
				if sv.empty {
					return removeFile(m.screenFile(sv.key))
				}
				return session.WriteAtomic(m.screenFile(sv.key), []byte(text))
			})
		}
		for _, k := range msg.removed {
			s.change(func() error { return removeFile(m.screenFile(k)) })
		}
		return msg
	}
}

// removeFile removes a file, if it's there.
func removeFile(p string) error {
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// screensSaved notes what a save in the background kept, and saves the
// session, which says whose each file is. A screen that couldn't be
// written is tried again next time.
func (m *model) screensSaved(msg screensMsg) {
	s := &m.screens
	s.busy = false
	for _, k := range msg.removed {
		delete(s.files, k)
	}
	for _, sv := range msg.saves {
		if !sv.ok {
			continue
		}
		if !sv.empty {
			s.files[sv.key] = true // removed next time, if the tab has closed
		}
		t, _ := m.tabByID(sv.id)
		if t == nil {
			continue
		}
		t.saved, t.screenKey = sv.mark, sv.key
		if sv.empty {
			t.screenKey = ""
			delete(s.files, sv.key)
		}
	}
	if !m.quitting {
		m.save()
	}
}
