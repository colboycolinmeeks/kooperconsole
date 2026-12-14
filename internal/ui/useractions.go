// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
	"github.com/colboycolinmeeks/kooperconsole/internal/useraction"
)

// Actions (ctrl+] a) are your own lists of commands, kept in the actions
// file. Choosing one (or typing its code) asks for each $N it uses in a
// small popup, one at a time; then, with action-review on, it shows the
// commands filled in, to run or cancel. They run in the tab one line at a
// time: each is typed when the one before has finished, and a line that
// fails stops the rest.
//
// The same window adds, changes, clones and deletes them: an action being
// changed is shown a row at a time (its name, code, description, commands
// and what each $N asks), and the filter line changes the row chosen.

// actionAsk is an action being started in the actions window: the
// values given so far, and the one being typed.
type actionAsk struct {
	a    useraction.Action
	vars []int
	vals map[int]string
	step int // the index in vars being asked for; len(vars) when all are in
}

func (q *actionAsk) confirming() bool { return q.step >= len(q.vars) }

var (
	actionListKeys = []menuItem{{"enter", "run"}, {"a code", "runs it"}, {"ctrl+a", "add"}, {"ctrl+e", "edit"},
		{"ctrl+y", "clone"}, {"ctrl+d", "delete"}, {"ctrl+o", "open the file"}, {"esc", "close"}}
	actionEditKeys = []menuItem{{"enter", "change"}, {"ctrl+a", "add a command"}, {"ctrl+d", "delete"},
		{"alt+↑↓", "move"}, {"ctrl+s", "save"}, {"esc", "back"}}
	actionRowKeys = []menuItem{{"enter", "keep it"}, {"esc", "cancel"}}
	actionRunKeys = []menuItem{{"enter", "run"}, {"esc", "cancel"}}
)

func (m *model) actionsFile() string {
	if m.cfg.Dirs.Config == "" {
		return ""
	}
	return useraction.File(m.cfg.Dirs)
}

func (m *model) actActions() tea.Cmd {
	t := m.cur()
	if t == nil {
		return nil
	}
	if t.actName != "" {
		name := t.actName
		m.confirm = &confirmState{
			question: fmt.Sprintf("Stop action %s? %s not run yet; the one running now carries on.",
				name, textutil.Plural(len(t.actLines), "line is", "lines are")),
			yes: func(m *model) tea.Cmd {
				if t.actName == name {
					m.endAction(t)
					m.flash("Stopped action "+name, false)
				}
				return nil
			},
		}
		return nil
	}
	file := m.actionsFile()
	if file == "" {
		m.flash("Actions need a config folder", true)
		return nil
	}
	m.openList(&listWin{kind: listActions})
	m.showActions("")
	return nil
}

// showActions puts the actions window back to its list of actions, read
// afresh, with the one called sel chosen.
func (m *model) showActions(sel string) {
	w := m.list
	w.ask, w.edit, w.placeholder, w.filter, w.compact = nil, nil, "", nil, false
	w.title, w.keys = "Actions · "+m.tilde(m.actionsFile()), actionListKeys
	w.sel, w.top = 0, 0
	m.loadActions()
	for i, it := range w.items {
		if it.value == sel {
			w.sel = i
		}
	}
}

// loadActions reads the actions file into the window. Each action's code
// is in the icon's place, so the codes line up on the left.
func (m *model) loadActions() {
	w := m.list
	file := m.actionsFile()
	as, err := useraction.Load(file)
	m.userActions = as
	w.all, w.err = nil, ""
	for _, a := range as {
		right := a.Desc
		if right == "" {
			right = a.Summary()
		}
		w.all = append(w.all, listItem{text: a.Name, right: right, value: a.Name, icon: fmt.Sprintf("%-2s", strings.ToLower(a.Code))})
	}
	switch {
	case err != nil:
		w.err = m.tilde(file) + ": " + err.Error() + " · ctrl+o opens it"
	case len(as) == 0:
		w.err = "No actions yet. ctrl+a adds one; ctrl+o opens " + m.tilde(file) + ", with an example to start from."
	}
	m.refilter()
}

// beginAction starts a: it asks for its values, then shows it to run,
// or (with action-review off) runs it once the values are in.
func (m *model) beginAction(a useraction.Action, t *tab) {
	q := &actionAsk{a: a, vars: a.Vars(), vals: map[int]string{}}
	if q.confirming() && !m.cfg.ActionReview {
		m.list = nil
		if t != nil {
			m.startAction(t, a.Name, a.Fill(q.vals))
		}
		return
	}
	m.list.ask = q
	m.askNext()
}

// actionItems are the popup's rows while an action is being started:
// each value asked for, with what's typed so far, or, once they're all
// in, the action's lines filled in.
func (m *model) actionItems(q *actionAsk) []listItem {
	var items []listItem
	if !q.confirming() {
		for i, v := range q.vars {
			it := listItem{text: varLabel(q.a, v), right: q.vals[v]}
			if i == q.step {
				it.icon, it.iconSt, it.right = "›", 1, string(m.list.filter)
			}
			items = append(items, it)
		}
		return items
	}
	for i, l := range q.a.Fill(q.vals) {
		items = append(items, listItem{text: l, value: l, right: fmt.Sprint(i + 1)})
	}
	return items
}

// varLabel is what $v of a is for: its label, or just $v.
func varLabel(a useraction.Action, v int) string {
	if l := a.Labels[v]; l != "" {
		return l
	}
	return fmt.Sprintf("$%d", v)
}

// askNext sets the popup up for the value being asked for, with what was
// given for it before (after going back), or, when every one is in, for
// running.
func (m *model) askNext() {
	w := m.list
	q := w.ask
	w.compact, w.sel, w.top, w.filter = true, 0, 0, nil
	if q.confirming() {
		w.title = "Run " + q.a.Name + "? " + textutil.Plural(len(q.a.Lines), "line", "lines")
		w.placeholder = "enter runs these in the tab, a line at a time, stopping if one fails"
		w.keys = actionRunKeys
		if len(q.vars) > 0 {
			w.keys = []menuItem{{"enter", "run"}, {"↑", "change a value"}, {"esc", "cancel"}}
		}
	} else {
		v := q.vars[q.step]
		w.title = q.a.Name
		if len(q.vars) > 1 {
			w.title += fmt.Sprintf(" · %d of %d", q.step+1, len(q.vars))
		}
		w.placeholder = varLabel(q.a, v)
		w.filter, w.sel = []rune(q.vals[v]), q.step
		next := "next"
		if q.step == len(q.vars)-1 {
			next = "review"
			if !m.cfg.ActionReview {
				next = "run"
			}
		}
		w.keys = []menuItem{{"enter", next}}
		if q.step > 0 {
			w.keys = append(w.keys, menuItem{"↑", "back"})
		}
		w.keys = append(w.keys, menuItem{"esc", "cancel"})
	}
	m.refilter()
}

// handleActionKey does the actions window's own keys, and reports whether
// k was one.
func (m *model) handleActionKey(msg tea.KeyPressMsg, k string, cur *listItem, t *tab) bool {
	w := m.list
	q := w.ask
	if w.edit != nil {
		return m.handleActionEditKey(msg, k)
	}
	if q == nil {
		var a *useraction.Action
		if cur != nil {
			for i := range m.userActions {
				if m.userActions[i].Name == cur.value {
					a = &m.userActions[i]
				}
			}
		}
		switch k {
		case "ctrl+a", "ctrl+e", "ctrl+y":
			if _, err := useraction.Load(m.actionsFile()); err != nil {
				m.flash("Put the actions file right first, with ctrl+o: "+err.Error(), true)
				return true
			}
		}
		switch k {
		case "ctrl+o":
			m.editActions(t)
		case "enter":
			if a != nil {
				m.beginAction(*a, t)
			}
		case "ctrl+a":
			m.editAction(&actionEdit{a: useraction.Action{Name: strings.TrimSpace(string(w.filter)), Labels: map[int]string{}}})
		case "ctrl+e":
			if a != nil {
				m.editAction(&actionEdit{a: a.Copy(), orig: a.Name})
			}
		case "ctrl+y":
			if a != nil {
				c := a.Copy()
				c.Name, c.Code = useraction.CopyName(m.userActions, a.Name), "" // a code is one action's
				m.editAction(&actionEdit{a: c, from: a.Name, changed: true})
			}
		case "ctrl+d", "delete":
			if a != nil {
				name := a.Name
				m.confirm = &confirmState{
					question: "Delete action " + name + "?",
					yes: func(m *model) tea.Cmd {
						if err := useraction.Delete(m.actionsFile(), name); err != nil {
							m.flash(err.Error(), true)
						} else {
							m.flash("Deleted action "+name, false)
						}
						if w := m.list; w != nil && w.kind == listActions && w.edit == nil && w.ask == nil {
							sel := w.sel
							m.showActions("")
							w.sel = max(0, min(sel, len(w.items)-1))
						}
						return nil
					},
				}
			}
		default:
			// Typing an action's code starts it.
			if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
				if a, ok := useraction.ByCode(m.userActions, string(w.filter)+msg.Text); ok {
					w.filter = nil
					m.beginAction(a, t)
					return true
				}
			}
			return false
		}
		return true
	}
	switch k {
	case "esc", "ctrl+c", "ctrl+g":
		m.list = nil
	case "up", "shift+tab":
		if q.step > 0 {
			if !q.confirming() {
				q.vals[q.vars[q.step]] = string(w.filter)
			}
			q.step--
			m.askNext()
		}
	case "down", "tab", "pgup", "pgdown", "home", "end":
		if q.confirming() {
			return false // scrolling a long action
		}
		if (k == "down" || k == "tab") && q.step < len(q.vars)-1 {
			return m.handleActionKey(msg, "enter", cur, t)
		}
	case "enter":
		if !q.confirming() {
			q.vals[q.vars[q.step]] = string(w.filter)
			q.step++
			if !q.confirming() || m.cfg.ActionReview {
				m.askNext()
				return true
			}
		}
		m.list = nil
		if t != nil {
			m.startAction(t, q.a.Name, q.a.Fill(q.vals))
		}
	case "backspace", "ctrl+u":
		return q.confirming() // nothing to change while confirming
	default:
		if msg.Text != "" && q.confirming() {
			return true // typing changes nothing now
		}
		return false
	}
	return true
}

// editActions puts the editor on the actions file on the tab's command
// line, writing the example first if there's no file yet.
func (m *model) editActions(t *tab) {
	file := m.actionsFile()
	if t == nil || file == "" {
		return
	}
	if _, err := os.Stat(file); os.IsNotExist(err) {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err == nil {
			_ = os.WriteFile(file, []byte(useraction.Example), 0o644)
		}
	}
	m.list = nil
	m.editFile(t, file)
}

// editFile puts "$EDITOR FILE" (or vi, or notepad) on the tab's command
// line.
func (m *model) editFile(t *tab, file string) {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
		if m.cmdShell() {
			editor = "notepad"
		}
	}
	m.insert(t, editor+" "+m.quote(file), false)
	m.selectTab(m.indexOf(t))
}

// startAction runs lines in tab t, one at a time. A shell kc has no
// integration with doesn't say when a command ends: it gets every line at
// once, as if typed ahead.
func (m *model) startAction(t *tab, name string, lines []string) {
	switch {
	case t.exited:
		m.flash("The shell in this tab has exited", true)
		return
	case t.running:
		m.flash("Wait for "+textutil.Truncate(textutil.OneLine(t.cmd), 30)+" to finish, then run the action", true)
		return
	case t.shell == "":
		for _, l := range lines {
			t.term.SendText(l + "\r")
		}
		t.scroll = 0
		m.flash("Action "+name+": typed "+textutil.Plural(len(lines), "line", "lines")+
			". This shell doesn't tell kc when each ends, so kc can't stop if one fails", false)
		return
	case !t.atPrompt:
		m.flash("The tab isn't at a prompt: run the action when it is", true)
		return
	}
	t.actName, t.actLines, t.actTotal = name, lines, len(lines)
	m.nextActionLine(t)
}

// nextActionLine types the action's next line, once the one before has
// finished and the shell is ready for another.
func (m *model) nextActionLine(t *tab) {
	if t.actName == "" || t.actWait || !t.atPrompt || t.running || t.exited {
		return
	}
	if len(t.actLines) == 0 {
		m.flash("Action "+t.actName+" done: "+textutil.Plural(t.actTotal, "line", "lines")+" ran", false)
		m.endAction(t)
		return
	}
	line := t.actLines[0]
	t.actLines, t.actWait = t.actLines[1:], true
	n := t.actTotal - len(t.actLines)
	m.flash(fmt.Sprintf("Action %s: %d of %d · %s", t.actName, n, t.actTotal, textutil.OneLine(line)), false)
	t.scroll = 0
	if m.cmdShell() || !m.request(t, "insert", line) {
		t.term.SendText(line)
	}
	t.term.SendText("\r")
}

// actionLineDone notes that the action's line has finished with code: a
// line that failed (or was interrupted) stops the rest.
func (m *model) actionLineDone(t *tab, code int) {
	if t.actName == "" || !t.actWait {
		return
	}
	t.actWait = false
	if code == 0 {
		return // the next line goes at the next prompt
	}
	n := t.actTotal - len(t.actLines)
	msg := fmt.Sprintf("Action %s stopped: line %d failed (exit %d)", t.actName, n, code)
	if code == 130 {
		msg = fmt.Sprintf("Action %s stopped: line %d was interrupted", t.actName, n)
	}
	if left := len(t.actLines); left > 0 {
		msg += " · " + textutil.Plural(left, "line", "lines") + " not run"
	}
	m.flash(msg, true)
	m.endAction(t)
}

func (m *model) endAction(t *tab) {
	t.actName, t.actLines, t.actTotal, t.actWait = "", nil, 0, false
}
