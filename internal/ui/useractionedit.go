// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/useraction"
)

// actionEdit is an action being added, changed or cloned in the actions
// window. Nothing is written until it's saved.
type actionEdit struct {
	a       useraction.Action
	orig    string // the name it's saved under; "" for one not saved yet
	from    string // a clone: the action it's a copy of
	changed bool
	row     int  // the row being changed, or -1
	adding  bool // the row being changed is a command just added
	fresh   bool // a new action: enter goes on to the next row to fill in
}

type editRowKind int

const (
	rowName editRowKind = iota
	rowCode
	rowDesc
	rowCmd
	rowAdd
	rowLabel
)

// editRow is one row of an action being changed. n is the command's
// index, or the variable's number.
type editRow struct {
	kind editRowKind
	n    int
}

// firstCmd is the row of an action's first command, after its name, code
// and description.
const firstCmd = 3

// editRows are a's rows: its name, code, description, commands, a row to
// add one, and what each variable asks for.
func editRows(a useraction.Action) []editRow {
	rows := []editRow{{kind: rowName}, {kind: rowCode}, {kind: rowDesc}}
	for i := range a.Lines {
		rows = append(rows, editRow{kind: rowCmd, n: i})
	}
	rows = append(rows, editRow{kind: rowAdd})
	for _, v := range a.Vars() {
		rows = append(rows, editRow{kind: rowLabel, n: v})
	}
	return rows
}

func rowValue(a useraction.Action, r editRow) string {
	switch r.kind {
	case rowName:
		return a.Name
	case rowCode:
		return a.Code
	case rowDesc:
		return a.Desc
	case rowCmd:
		return a.Lines[r.n]
	case rowLabel:
		return a.Labels[r.n]
	}
	return ""
}

func setRow(a *useraction.Action, r editRow, v string) {
	switch r.kind {
	case rowName:
		a.Name = v
	case rowCode:
		a.Code = v
	case rowDesc:
		a.Desc = v
	case rowCmd:
		a.Lines[r.n] = v
	case rowLabel:
		a.Labels[r.n] = v
	}
}

func rowTitle(r editRow) string {
	switch r.kind {
	case rowName:
		return "name"
	case rowCode:
		return "code"
	case rowDesc:
		return "description"
	case rowCmd:
		return fmt.Sprintf("command %d", r.n+1)
	case rowLabel:
		return fmt.Sprintf("what $%d asks for", r.n)
	}
	return ""
}

var rowHints = map[editRowKind]string{
	rowName:  "the action's name",
	rowCode:  "one or two letters or digits: ctrl+] a then these runs it; empty for none",
	rowDesc:  "what it does, shown in the list of actions",
	rowCmd:   "a command: $1, $2… are asked for when it runs; empty takes it out",
	rowLabel: "what to ask for, when it runs",
}

// cur is the row being changed, or ok false.
func (e *actionEdit) cur() (editRow, bool) {
	rows := editRows(e.a)
	if e.row < 0 || e.row >= len(rows) {
		return editRow{}, false
	}
	return rows[e.row], true
}

// actionEditItems are the window's rows, with the row being changed
// showing what's typed so far.
func (m *model) actionEditItems(e *actionEdit) []listItem {
	a := e.a
	if r, ok := e.cur(); ok {
		a = e.a.Copy()
		setRow(&a, r, string(m.list.filter))
	}
	var items []listItem
	for i, r := range editRows(a) {
		it := listItem{text: rowValue(a, r), right: rowTitle(r)}
		switch {
		case r.kind == rowAdd:
			it.icon, it.text = "+", "add a command"
		case r.kind == rowName && it.text == "":
			it.right = "name · needed"
		case r.kind == rowCode && it.text == "":
			it.right = "code · none: ctrl+] a and a code runs it"
		case r.kind == rowCmd && strings.HasPrefix(strings.TrimSpace(it.text), "#"):
			it.icon, it.iconSt, it.right = "✗", 2, "a command can't start with #"
		}
		if i == e.row {
			it.icon, it.iconSt = "›", 1
		}
		items = append(items, it)
	}
	return items
}

// editAction shows e in the window, a row at a time.
func (m *model) editAction(e *actionEdit) {
	w := m.list
	w.ask, w.edit, w.err = nil, e, ""
	w.filter, w.sel, w.top = nil, 0, 0
	e.row = -1
	switch {
	case e.from != "":
		m.startRow(0, "") // a clone: its name first
	case e.orig == "":
		e.fresh = true
		if e.a.Name == "" {
			m.startRow(0, "")
		} else {
			e.changed = true
			m.startRow(1, "")
		}
	default:
		m.editTitle()
	}
}

// editTitle sets the window's title, keys and hint for what's happening.
func (m *model) editTitle() {
	w := m.list
	e := w.edit
	switch {
	case e.from != "":
		w.title = "Clone of " + e.from
	case e.orig == "":
		w.title = "New action"
	default:
		w.title = "Edit " + e.orig
	}
	if e.changed {
		w.title += " · not saved"
	}
	if r, ok := e.cur(); ok {
		w.title += " · " + rowTitle(r)
		w.placeholder, w.keys = rowHints[r.kind], actionRowKeys
		if r.kind == rowCmd && e.adding {
			w.keys = []menuItem{{"enter", "keep it, and add another"}, {"esc", "cancel"}}
		}
	} else {
		w.placeholder, w.keys = "choose a row and press enter to change it, ctrl+s to save", actionEditKeys
	}
	m.refilter()
}

// startRow starts changing row i, with typed after what it has. The add
// row adds a command at the end.
func (m *model) startRow(i int, typed string) {
	w := m.list
	e := w.edit
	rows := editRows(e.a)
	if i < 0 || i >= len(rows) {
		return
	}
	if rows[i].kind == rowAdd {
		m.addCommand(len(e.a.Lines), typed)
		return
	}
	e.row, w.sel = i, i
	w.filter = []rune(rowValue(e.a, rows[i]) + typed)
	m.editTitle()
}

// addCommand adds an empty command at index n, and starts changing it.
func (m *model) addCommand(n int, typed string) {
	e := m.list.edit
	e.a.Lines = slices.Insert(e.a.Lines, n, "")
	e.adding = true
	m.startRow(firstCmd+n, typed)
}

// endRow stops changing a row: keeping what's typed, or not.
func (m *model) endRow(keep, goOn bool) {
	w := m.list
	e := w.edit
	r, ok := e.cur()
	if !ok {
		return
	}
	v := strings.TrimSpace(string(w.filter))
	if !keep {
		if e.adding {
			e.a.Lines = slices.Delete(e.a.Lines, r.n, r.n+1)
		}
		e.row, e.adding, e.fresh, w.filter = -1, false, false, nil
		w.sel = max(0, min(w.sel, len(editRows(e.a))-1))
		m.editTitle()
		return
	}
	switch {
	case r.kind == rowName && v == "":
		m.flash("An action needs a name", true)
		return
	case r.kind == rowName && m.actionNameTaken(v, e.orig):
		m.flash("There's already an action called "+v, true)
		return
	case r.kind == rowCmd && strings.HasPrefix(v, "#"):
		m.flash("A command can't start with #: kc would read it as a comment", true)
		return
	case r.kind == rowCode:
		if err := useraction.CheckCode(v); err != nil {
			m.flash(capitalise(err.Error()), true)
			return
		}
		if other := useraction.CodeClash(m.userActions, v, e.orig); other != "" {
			m.flash("Code "+v+" clashes with "+other+"'s code ("+codeOf(m.userActions, other)+"): typing one would start the other", true)
			return
		}
	}
	adding := e.adding
	e.row, e.adding, w.filter = -1, false, nil
	switch {
	case r.kind == rowCmd && v == "":
		e.a.Lines = slices.Delete(e.a.Lines, r.n, r.n+1)
		e.changed = e.changed || !adding
	case v != rowValue(e.a, r):
		setRow(&e.a, r, v)
		e.changed = true
	}
	next := -1
	switch {
	case !goOn:
	case adding && v != "":
		m.addCommand(r.n+1, "")
		return
	case e.fresh && r.kind == rowName:
		next = 1
	case e.fresh && r.kind == rowCode:
		next = 2
	case e.fresh && r.kind == rowDesc && len(e.a.Lines) == 0:
		m.addCommand(0, "")
		return
	}
	if r.kind == rowCmd && v == "" {
		e.fresh = false
		w.sel = firstCmd + len(e.a.Lines) // the add row
		if !adding {
			w.sel = firstCmd + r.n
		}
	}
	if next >= 0 {
		m.startRow(next, "")
		return
	}
	m.editTitle()
}

func codeOf(as []useraction.Action, name string) string {
	for _, a := range as {
		if a.Name == name {
			return a.Code
		}
	}
	return ""
}

func (m *model) actionNameTaken(name, except string) bool {
	for _, a := range m.userActions {
		if a.Name != except && strings.EqualFold(a.Name, name) {
			return true
		}
	}
	return false
}

// handleActionEditKey does the keys of the window while it shows an
// action being changed, and reports whether k was one.
func (m *model) handleActionEditKey(msg tea.KeyPressMsg, k string) bool {
	w := m.list
	e := w.edit
	if e.row >= 0 {
		switch k {
		case "enter":
			m.endRow(true, true)
		case "esc", "ctrl+c", "ctrl+g":
			m.endRow(false, false)
		case "ctrl+s":
			m.endRow(true, false)
			if e.row < 0 {
				m.saveAction()
			}
		case "backspace", "ctrl+u":
			return false // as in the filter
		default:
			if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
				w.filter = append(w.filter, []rune(msg.Text)...)
				m.refilter()
			}
		}
		return true // other keys would move off the row
	}
	rows := editRows(e.a)
	var r editRow
	if w.sel >= 0 && w.sel < len(rows) {
		r = rows[w.sel]
	}
	switch k {
	case "enter":
		m.startRow(w.sel, "")
	case "ctrl+a":
		n := len(e.a.Lines)
		if r.kind == rowCmd {
			n = r.n + 1
		}
		m.addCommand(n, "")
	case "ctrl+d", "delete":
		switch r.kind {
		case rowCmd:
			e.a.Lines = slices.Delete(e.a.Lines, r.n, r.n+1)
		case rowCode, rowDesc, rowLabel:
			if rowValue(e.a, r) == "" {
				return true
			}
			setRow(&e.a, r, "")
		default:
			return true
		}
		e.changed = true
		w.sel = max(0, min(w.sel, len(editRows(e.a))-1))
		m.editTitle()
	case "alt+up", "alt+down":
		d := 1
		if k == "alt+up" {
			d = -1
		}
		if to := r.n + d; r.kind == rowCmd && to >= 0 && to < len(e.a.Lines) {
			e.a.Lines[r.n], e.a.Lines[to] = e.a.Lines[to], e.a.Lines[r.n]
			e.changed = true
			w.sel += d
			m.editTitle()
		}
	case "ctrl+s":
		m.saveAction()
	case "esc", "ctrl+c", "ctrl+g":
		back := e.orig
		if back == "" {
			back = e.from
		}
		if !e.changed {
			m.showActions(back)
			return true
		}
		q := "Discard the changes to " + e.orig + "?"
		if e.orig == "" {
			q = "Discard this new action?"
		}
		m.confirm = &confirmState{question: q, yes: func(m *model) tea.Cmd {
			if m.list != nil && m.list.edit == e {
				m.showActions(back)
			}
			return nil
		}}
	case "backspace", "ctrl+u":
	default:
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
			m.startRow(w.sel, msg.Text) // typing changes the row
			return true
		}
		return false // moving between rows
	}
	return true
}

// saveAction writes the action to the actions file, and goes back to the
// list of actions.
func (m *model) saveAction() {
	e := m.list.edit
	a, err := e.a.Clean()
	if err == nil {
		err = useraction.Save(m.actionsFile(), e.orig, a)
	}
	if err != nil {
		m.flash(err.Error(), true)
		return
	}
	verb := "Saved"
	if e.orig == "" {
		verb = "Added"
	}
	m.flash(verb+" action "+a.Name, false)
	m.showActions(a.Name)
}
