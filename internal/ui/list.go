// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/history"
	"github.com/colboycolinmeeks/kooperconsole/internal/places"
	"github.com/colboycolinmeeks/kooperconsole/internal/tasks"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// listKind says what a list window shows.
type listKind int

const (
	listHistory listKind = iota
	listFolders
	listJump
	listScripts
	listLayouts
	listThemes
	listTabColours
	listSettings
	listActions
)

// listItem is one row of a list window.
type listItem struct {
	text   string // the main text, matched by the filter
	right  string // dim text on the right
	icon   string
	iconSt int // 0 plain, 1 good, 2 error, 3 folder
	folder bool
	value  string // what the item stands for: a command, a path, a key
	swatch string // a tab colour the icon is drawn in
	entry  history.Entry
	group  tasks.Group
}

// listWin is a window over the pane with a filter line and a list: the
// history, folders, jump, scripts and layouts all use it.
type listWin struct {
	kind   listKind
	title  string
	filter []rune
	all    []listItem // before filtering (all but history, which queries)
	items  []listItem
	sel    int
	top    int
	keys   []menuItem // the window's own keys, for its bottom line
	// editing is the setting whose value the filter line holds, while
	// the settings window is changing one.
	editing string

	scope  int    // history: 0 this tab, 1 this folder, 2 everywhere
	dir    string // folders: the folder shown
	hidden bool   // folders: show hidden files
	err    string
	tabID  string // the tab it acts on

	placeholder string      // the filter line's hint while it's empty, if not the kind's own
	compact     bool        // as tall as its items, not the usual height: a small popup
	ask         *actionAsk  // actions: the action being started
	edit        *actionEdit // actions: the action being added or changed
}

// menuItem is a key and what it does, for footers.
type menuItem struct{ key, desc string }

var historyScopes = []string{"this tab", "this folder", "everywhere"}

func (m *model) openList(w *listWin) {
	if t := m.cur(); t != nil {
		w.tabID = t.id
	}
	m.list = w
	m.refilter()
}

func (m *model) actHistory() tea.Cmd {
	if m.cfg.History == nil {
		return nil
	}
	m.openList(&listWin{kind: listHistory, title: "History", scope: 2,
		keys: []menuItem{{"enter", "put on the command line"}, {"alt+enter", "run"}, {"tab", "this tab/folder/all"},
			{"ctrl+y", "copy"}, {"ctrl+d", "forget"}, {"esc", "close"}}})
	if m.cfg.History.Len() == 0 {
		m.list.err = "No commands yet. Commands you run in kc's tabs appear here."
	}
	return nil
}

func (m *model) actFolders() tea.Cmd {
	dir := m.cfg.Home
	if t := m.cur(); t != nil {
		dir = t.folder
	}
	w := &listWin{kind: listFolders, dir: dir,
		keys: []menuItem{{"enter", "go there"}, {"→ ←", "into / up"}, {"ctrl+t", "new tab there"},
			{"tab", "insert the path"}, {"ctrl+o", "open"}, {"ctrl+a", "hidden"}, {"esc", "close"}}}
	m.openList(w)
	return m.readFolder(w.dir)
}

func (m *model) actJump() tea.Cmd {
	if m.cfg.Places == nil {
		return nil
	}
	m.openList(&listWin{kind: listJump, title: "Jump to a folder",
		keys: []menuItem{{"type", "part of the path"}, {"enter", "go there"}, {"ctrl+t", "new tab there"}, {"ctrl+d", "forget"}, {"esc", "close"}}})
	if len(m.list.items) == 0 && len(m.list.filter) == 0 {
		m.list.err = "No folders yet: the folders you go to in kc's tabs appear here, most used first."
	}
	return nil
}

func (m *model) actScripts() tea.Cmd {
	t := m.cur()
	if t == nil {
		return nil
	}
	var items []listItem
	for _, g := range tasks.All(t.folder) {
		if g.Err != nil {
			items = append(items, listItem{text: filepath.Base(g.File) + ": " + g.Err.Error(), iconSt: 2, icon: "✗"})
			continue
		}
		for _, tk := range g.Tasks {
			text := g.Command(tk)
			if tk.Cmd != "" {
				text = tk.Name // a .kc command: its name, and what it does on the right
			}
			items = append(items, listItem{text: text, right: tk.Desc, value: g.Command(tk), group: g})
		}
	}
	w := &listWin{kind: listScripts, title: "Scripts in " + m.tilde(t.folder), all: items,
		keys: []menuItem{{"type", "to filter"}, {"enter", "run"}, {"tab", "put on the command line"}, {"esc", "close"}}}
	m.openList(w)
	if len(items) == 0 {
		w.err = "No .kc, package.json, deno.json, composer.json, Makefile, justfile, Taskfile, mise.toml or Cargo.toml here or above."
	}
	return nil
}

// folderMsg is a folder read in the background.
type folderMsg struct {
	dir     string
	entries []places.Entry
	err     error
}

// readFolder reads a folder in the background, so a slow disk never
// freezes the screen.
func (m *model) readFolder(dir string) tea.Cmd {
	hidden := m.list != nil && m.list.hidden
	return func() tea.Msg {
		es, err := places.List(dir, hidden)
		return folderMsg{dir: dir, entries: es, err: err}
	}
}

func (m *model) folderLoaded(msg folderMsg) {
	w := m.list
	if w == nil || w.kind != listFolders || msg.dir != w.dir {
		return
	}
	w.err = ""
	if msg.err != nil {
		w.err = msg.err.Error()
	}
	w.all = nil
	if parent := filepath.Dir(w.dir); parent != w.dir {
		w.all = append(w.all, listItem{text: "../", folder: true, value: parent, right: "up a level"})
	}
	for _, e := range msg.entries {
		it := listItem{text: e.Name, value: filepath.Join(w.dir, e.Name), folder: e.Dir}
		if e.Dir {
			it.text += "/"
			it.right = e.ModTime.Format("2006-01-02 15:04")
		} else {
			it.right = sizeText(e.Size) + "  " + e.ModTime.Format("2006-01-02 15:04")
		}
		w.all = append(w.all, it)
	}
	w.sel, w.top = 0, 0
	if len(w.all) > 1 {
		w.sel = 1 // the first entry, not ../
	}
	m.refilter()
}

func sizeText(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/1024/1024)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1024/1024/1024)
}

// refilter fills the window's items from its filter.
func (m *model) refilter() {
	w := m.list
	if w == nil {
		return
	}
	f := string(w.filter)
	switch w.kind {
	case listHistory:
		scope := history.Scope{}
		if t, _ := m.tabByID(w.tabID); t != nil {
			switch w.scope {
			case 0:
				scope.Tab = t.id
			case 1:
				scope.Dir = t.folder
			}
		}
		w.title = "History · " + historyScopes[w.scope]
		w.items = nil
		for _, e := range m.cfg.History.Query(f, scope) {
			it := listItem{text: textutil.OneLine(e.Cmd), value: e.Cmd, entry: e}
			if !e.Imported {
				it.icon, it.iconSt = "✓", 1
				if e.Exit != 0 {
					it.icon, it.iconSt = "✗", 2
				}
			}
			var right []string
			if e.Dir != "" {
				right = append(right, m.tilde(e.Dir))
			}
			if e.Ms > 0 {
				right = append(right, shortDuration(time.Duration(e.Ms)*time.Millisecond))
			}
			if !e.Start.IsZero() {
				right = append(right, ago(m.now.Sub(e.Start)))
			}
			it.right = strings.Join(right, " · ")
			w.items = append(w.items, it)
		}
	case listJump:
		w.items = nil
		for _, d := range m.cfg.Places.Query(f, m.now) {
			it := listItem{text: m.tilde(d), value: d, folder: true}
			if b := places.GitBranch(d); b != "" {
				it.right = "⎇ " + b
			}
			w.items = append(w.items, it)
		}
	case listFolders:
		w.title = m.tilde(w.dir)
		w.items = filterItems(w.all, f)
	case listSettings:
		w.all = m.settingItems()
		if w.editing != "" {
			f = "" // the line is the value being changed, not a filter
		}
		w.items = filterItems(w.all, f)
	case listActions:
		if w.edit != nil {
			w.items = m.actionEditItems(w.edit) // the line is a row's new value
		} else if w.ask != nil {
			w.items = m.actionItems(w.ask) // the line is a value, not a filter
		} else {
			w.items = filterItems(w.all, f)
		}
	default:
		w.items = filterItems(w.all, f)
	}
	w.sel = max(0, min(w.sel, len(w.items)-1))
}

// filterItems keeps the items whose text (or right-hand text) has every
// word of f, ignoring case.
func filterItems(items []listItem, f string) []listItem {
	words := strings.Fields(strings.ToLower(f))
	if len(words) == 0 {
		return items
	}
	var out []listItem
	for _, it := range items {
		s := strings.ToLower(it.text + " " + it.right)
		ok := true
		for _, w := range words {
			if !strings.Contains(s, w) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	return out
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 60*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
	return fmt.Sprintf("%dmo ago", int(d.Hours()/24/30))
}

// listRows is how many items a window shows.
func (m *model) listRows() int {
	_, h := m.paneSize()
	if m.list != nil && m.list.kind == listThemes {
		return max(3, min(len(ThemeOrder), h-5)) // a short list: no room for more
	}
	if m.list != nil && m.list.kind == listTabColours {
		return max(3, min(len(tabColours)+1, h-5))
	}
	if m.list != nil && m.list.compact {
		return max(1, min(len(m.list.items), h-5))
	}
	return max(3, min(20, h-5))
}

// handleListKey handles a key while a list window is open.
func (m *model) handleListKey(msg tea.KeyPressMsg) tea.Cmd {
	w := m.list
	k := msg.String()
	t, _ := m.tabByID(w.tabID)
	var cur *listItem
	if w.sel >= 0 && w.sel < len(w.items) {
		cur = &w.items[w.sel]
	}
	if w.kind == listLayouts && m.handleLayoutKey(k, cur, t) {
		return nil
	}
	if w.kind == listSettings && m.handleSettingsKey(msg, k, cur) {
		return nil
	}
	if w.kind == listActions && m.handleActionKey(msg, k, cur, t) {
		return nil
	}
	switch k {
	case "esc", "ctrl+c", "ctrl+g":
		m.list = nil
		return nil
	case "up", "ctrl+p":
		w.sel--
	case "down", "ctrl+n":
		w.sel++
	case "pgup":
		w.sel -= m.listRows()
	case "pgdown":
		w.sel += m.listRows()
	case "home":
		w.sel = 0
	case "end":
		w.sel = len(w.items) - 1
	case "backspace":
		if len(w.filter) > 0 {
			w.filter = w.filter[:len(w.filter)-1]
			m.refilter()
		} else if w.kind == listFolders {
			return m.folderUp()
		}
	case "ctrl+u":
		w.filter = nil
		m.refilter()
	case "enter":
		return m.listEnter(cur, t, false)
	case "alt+enter":
		return m.listEnter(cur, t, true)
	case "tab":
		switch w.kind {
		case listHistory:
			w.scope = (w.scope + 1) % len(historyScopes)
			w.sel = 0
			m.refilter()
		case listScripts, listFolders:
			if cur != nil && t != nil {
				v := cur.value
				if w.kind == listFolders {
					v = m.quote(v)
					m.list = nil
					t.term.SendText(v + " ")
					m.selectTab(m.indexOf(t))
					return nil
				}
				m.list = nil
				m.insert(t, v, false)
			}
		}
	case "right":
		if w.kind == listFolders && cur != nil && cur.folder {
			w.dir, w.filter = cur.value, nil
			return m.readFolder(w.dir)
		}
	case "left":
		if w.kind == listFolders {
			return m.folderUp()
		}
	case "ctrl+t":
		if (w.kind == listFolders || w.kind == listJump) && cur != nil {
			dir := cur.value
			if !cur.folder {
				dir = filepath.Dir(dir)
			}
			m.list = nil
			if _, err := m.openTab(dir, "", false, m.active+1); err != nil {
				m.flash(err.Error(), true)
			}
			m.save()
		}
	case "ctrl+o":
		if w.kind == listFolders && cur != nil {
			if err := openInFileManager(cur.value); err != nil {
				m.flash(err.Error(), true)
			}
		}
	case "ctrl+a":
		if w.kind == listFolders {
			w.hidden = !w.hidden
			return m.readFolder(w.dir)
		}
	case "ctrl+y":
		if w.kind == listHistory && cur != nil {
			if err := m.copyText(cur.value); err == nil {
				m.flash("Copied: "+textutil.OneLine(cur.value), false)
			}
		}
	case "ctrl+d", "delete":
		switch {
		case w.kind == listHistory && cur != nil:
			_ = m.cfg.History.Remove(cur.value)
			m.refilter()
		case w.kind == listJump && cur != nil:
			m.cfg.Places.Forget(cur.value)
			_ = m.cfg.Places.Save()
			m.refilter()
		}
	default:
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
			if w.kind == listFolders && len(w.filter) == 0 && msg.Text == "~" {
				w.dir = m.cfg.Home
				return m.readFolder(w.dir)
			}
			w.filter = append(w.filter, []rune(msg.Text)...)
			w.sel, w.top = 0, 0
			m.refilter()
		}
	}
	w.sel = max(0, min(w.sel, len(w.items)-1))
	return nil
}

// handleListPaste adds pasted text to the filter.
func (m *model) handleListPaste(s string) {
	if q := m.list.ask; q != nil && q.confirming() {
		return
	}
	if e := m.list.edit; e != nil && e.row < 0 {
		return
	}
	m.list.filter = append(m.list.filter, []rune(textutil.OneLine(s))...)
	m.refilter()
}

func (m *model) folderUp() tea.Cmd {
	w := m.list
	parent := filepath.Dir(w.dir)
	if parent == w.dir {
		return nil
	}
	w.dir, w.filter = parent, nil
	return m.readFolder(w.dir)
}

// listEnter does a window's main action on the chosen item.
func (m *model) listEnter(cur *listItem, t *tab, alt bool) tea.Cmd {
	w := m.list
	if cur == nil || t == nil {
		return nil
	}
	switch w.kind {
	case listHistory:
		m.list = nil
		m.insert(t, cur.value, alt)
	case listScripts:
		if cur.value == "" {
			return nil
		}
		m.list = nil
		m.insert(t, cur.value, !alt)
	case listFolders:
		dir := cur.value
		if !cur.folder {
			dir = filepath.Dir(dir)
		}
		if alt && cur.folder {
			w.dir, w.filter = dir, nil
			return m.readFolder(dir)
		}
		m.list = nil
		m.cd(t, dir)
		m.selectTab(m.indexOf(t))
	case listJump:
		m.list = nil
		m.cd(t, cur.value)
		m.selectTab(m.indexOf(t))
	case listThemes:
		m.list = nil
		m.chooseTheme(cur.value)
	case listTabColours:
		m.list = nil
		m.chooseTabColour(t, cur.value)
	case listLayouts:
		m.enterLayout(cur)
	}
	return nil
}

func openInFileManager(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", path)
	case "windows":
		cmd = exec.Command("explorer.exe", "/select,", path)
	default:
		cmd = exec.Command("xdg-open", filepath.Dir(path))
	}
	return cmd.Start()
}

// listView draws the open window, to lay over the pane.
func (m *model) listView() []string {
	w := m.list
	th := m.theme
	pw, ph := m.paneSize()
	width := max(30, min(pw-4, 110))
	if w.compact {
		width = max(30, min(pw-4, 76)) // a popup: no wider than it needs
	}
	rows := min(m.listRows(), max(1, ph-4))
	inner := width - 2
	border := th.Border.Inherit(th.Body)
	var out []string
	title := " " + w.title + " "
	if w.kind == listFolders && w.title == "" {
		title = " " + m.tilde(w.dir) + " "
	}
	top := "┌" + strings.Repeat("─", 1)
	out = append(out, border.Render(top)+render(th.Body, inner-1, seg{title, th.Header})+border.Render("┐"))
	// The filter line.
	prompt := "› "
	filter := string(w.filter)
	if filter == "" {
		filter = map[listKind]string{listHistory: "type to filter commands",
			listFolders: "type to filter, ~ for home", listJump: "type part of a folder's path", listScripts: "type to filter scripts", listActions: "type to filter actions"}[w.kind]
		if w.placeholder != "" {
			filter = w.placeholder
		}
		out = append(out, border.Render("│")+render(th.Body, inner, seg{" " + prompt, th.Label}, seg{filter, th.Dim})+border.Render("│"))
	} else {
		out = append(out, border.Render("│")+render(th.Body, inner, seg{" " + prompt, th.Label}, seg{filter, lipgloss.NewStyle()})+border.Render("│"))
	}
	out = append(out, border.Render("├"+strings.Repeat("─", inner)+"┤"))
	if w.sel < w.top {
		w.top = w.sel
	}
	if w.sel >= w.top+rows {
		w.top = w.sel - rows + 1
	}
	w.top = max(0, min(w.top, max(0, len(w.items)-rows)))
	for i := w.top; i < w.top+rows; i++ {
		if i >= len(w.items) {
			text := ""
			if i == 0 && w.err != "" {
				text = " " + w.err
			} else if i == 0 && len(w.items) == 0 {
				text = " nothing matches"
			}
			out = append(out, border.Render("│")+render(th.Body, inner, seg{text, th.Dim})+border.Render("│"))
			continue
		}
		out = append(out, border.Render("│")+m.listRow(w.items[i], i == w.sel, inner)+border.Render("│"))
	}
	// Bottom line: the window's keys, and where in the list.
	var keys []seg
	for i, k := range w.keys {
		if i > 0 {
			keys = append(keys, seg{"  ", th.Dim})
		}
		keys = append(keys, seg{k.key, th.Label}, seg{" " + k.desc, th.Dim})
	}
	count := ""
	if len(w.items) > rows {
		count = fmt.Sprintf(" %d–%d of %d ", w.top+1, min(len(w.items), w.top+rows), len(w.items))
	}
	kw := inner - textutil.Width(count) - 1
	for segsWidth(keys) > kw && len(keys) > 3 {
		keys = keys[:len(keys)-3]
	}
	line := render(th.Body, kw, append([]seg{{" ", th.Dim}}, keys...)...) + render(th.Body, inner-kw, seg{count, th.Dim})
	out = append(out, border.Render("│")+line+border.Render("│"))
	out = append(out, border.Render("└"+strings.Repeat("─", inner)+"┘"))
	return out
}

func (m *model) listRow(it listItem, selected bool, width int) string {
	th := m.theme
	base := th.Body
	if selected {
		base = th.Selected
	}
	iconStyle := lipgloss.NewStyle()
	switch it.iconSt {
	case 1:
		iconStyle = th.Good
	case 2:
		iconStyle = th.Error
	}
	if st, ok := tabColourStyle(it.swatch); ok && th.Name != "bw" {
		iconStyle = lipgloss.NewStyle().Foreground(st.GetBackground())
	}
	textStyle := lipgloss.NewStyle()
	if it.folder && !selected {
		textStyle = th.Folder
	}
	icon := "  "
	if it.icon != "" {
		icon = it.icon + " "
	}
	right := it.right
	rw := min(textutil.Width(right), width/2)
	leftW := width - rw - 2
	left := render(base, leftW, seg{" " + icon, iconStyle}, seg{it.text, textStyle})
	return left + render(base, width-leftW, seg{" " + textutil.TruncLeft(right, rw) + " ", th.Dim})
}
