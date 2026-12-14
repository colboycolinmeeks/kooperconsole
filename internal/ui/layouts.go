// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/layout"
	"github.com/colboycolinmeeks/kooperconsole/internal/places"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// openLayout opens l's tabs after the others, and returns how many it
// opened. A tab already open with the same name and folder (a pinned tab
// that came back) isn't opened twice.
func (m *model) openLayout(l layout.Layout) ([]*tab, error) {
	var opened []*tab
	for _, lt := range l.Tabs {
		dir := m.cfg.Home
		if lt.Folder != "" {
			dir = places.Expand(lt.Folder, m.cfg.Home)
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(m.cfg.Home, dir)
			}
		}
		if lt.Name != "" && m.hasTab(lt.Name, dir) {
			continue
		}
		t, err := m.openTab(dir, lt.Name, lt.Pinned, len(m.tabs))
		if err != nil {
			return opened, err
		}
		t.startCmd = lt.Run
		if ValidTabColour(lt.Colour) {
			t.colour = lt.Colour
		}
		opened = append(opened, t)
	}
	return opened, nil
}

func (m *model) hasTab(name, dir string) bool {
	for _, t := range m.tabs {
		if t.name == name && t.folder == dir {
			return true
		}
	}
	return false
}

// typeStartCmd types the tab's layout command, once.
func (m *model) typeStartCmd(t *tab) {
	if t.startCmd == "" || t.term == nil {
		return
	}
	t.term.SendText(t.startCmd + "\r")
	t.startCmd = ""
}

// typeStartCmdAtPrompt types the layout command at a prompt once kc knows
// the shell (its hello may come just before or just after the first
// prompt). A shell that reports the line being edited waits for that
// report instead: it says the line editor is ready, and typing before
// then would echo twice.
func (m *model) typeStartCmdAtPrompt(t *tab) {
	if t.atPrompt && t.shell != "" && !strings.Contains(t.caps, "buf") {
		m.typeStartCmd(t)
	}
}

func (m *model) layoutDir() string {
	if m.cfg.Dirs.Config == "" {
		return ""
	}
	return layout.Dir(m.cfg.Dirs)
}

func (m *model) actLayouts() tea.Cmd {
	dir := m.layoutDir()
	if dir == "" {
		m.flash("Layouts need a config folder", true)
		return nil
	}
	w := &listWin{kind: listLayouts, title: "Layouts · " + m.tilde(dir),
		keys: []menuItem{{"enter", "open its tabs"}, {"ctrl+s", "save these tabs as the name typed"},
			{"ctrl+e", "edit"}, {"ctrl+d", "delete"}, {"esc", "close"}}}
	w.all = m.layoutItems(dir)
	m.openList(w)
	if len(w.all) == 0 {
		w.err = "No layouts yet. Type a name and press ctrl+s to save these tabs as one; kc --layout NAME opens it."
	}
	return nil
}

func (m *model) layoutItems(dir string) []listItem {
	var items []listItem
	for _, name := range layout.Names(dir) {
		it := listItem{text: name, value: name}
		if l, err := layout.Load(dir, name); err != nil {
			it.right, it.icon, it.iconSt = err.Error(), "✗", 2
		} else {
			it.right = textutil.Plural(len(l.Tabs), "tab", "tabs") + ": " + l.Summary()
		}
		items = append(items, it)
	}
	return items
}

// currentLayout describes the open tabs as a layout. A tab running a
// command keeps it as the tab's run.
func (m *model) currentLayout(name string) layout.Layout {
	l := layout.Layout{Name: name}
	for _, t := range m.tabs {
		lt := layout.Tab{Name: t.name, Folder: m.tilde(t.folder), Pinned: t.pinned, Colour: t.colour}
		if t.running && t.cmd != "" {
			lt.Run = t.cmd
		}
		l.Tabs = append(l.Tabs, lt)
	}
	return l
}

// handleLayoutKey does the layout window's own keys; it reports whether
// the key was one.
func (m *model) handleLayoutKey(k string, cur *listItem, t *tab) bool {
	w := m.list
	dir := m.layoutDir()
	switch k {
	case "ctrl+s":
		name := string(w.filter)
		if name == "" && cur != nil {
			name = cur.value
		}
		if name == "" {
			w.err = "Type a name for the layout first, then ctrl+s."
			return true
		}
		if err := layout.Save(dir, m.currentLayout(name)); err != nil {
			w.err = err.Error()
			return true
		}
		m.list = nil
		m.flash("Saved "+textutil.Plural(len(m.tabs), "tab", "tabs")+" as layout "+name+": kc --layout "+name+" opens them", false)
	case "ctrl+e":
		if cur != nil && t != nil {
			m.list = nil
			m.editFile(t, filepath.Join(dir, cur.value))
		}
	case "ctrl+d", "delete":
		if cur != nil {
			if err := os.Remove(filepath.Join(dir, cur.value)); err != nil {
				w.err = err.Error()
				return true
			}
			w.all = m.layoutItems(dir)
			m.refilter()
		}
	default:
		return false
	}
	return true
}

// enterLayout opens the chosen layout's tabs.
func (m *model) enterLayout(cur *listItem) {
	m.list = nil
	l, err := layout.Load(m.layoutDir(), cur.value)
	if err != nil {
		m.flash(err.Error(), true)
		return
	}
	opened, err := m.openLayout(l)
	switch {
	case err != nil:
		m.flash(err.Error(), true)
	case len(opened) == 0:
		m.flash("Layout "+l.Name+": its tabs are open already", false)
	default:
		m.flash("Opened layout "+l.Name+": "+textutil.Plural(len(opened), "tab", "tabs"), false)
	}
	if len(opened) > 0 {
		m.selectTab(m.indexOf(opened[0]))
	}
	m.save()
}
