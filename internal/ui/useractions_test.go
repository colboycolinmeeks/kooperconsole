// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/useraction"
)

func TestActions(t *testing.T) {
	m := testModel(t)
	tb := m.cur()
	ev(m, tb, term.Event{Kind: term.EvHello, Text: "bash", Title: "request"})
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	typed := func() string {
		b, _ := os.ReadFile(filepath.Join(tb.dir, "request"))
		return strings.TrimPrefix(string(b), "insert\n")
	}

	// No file yet: the window says how to start one.
	press(m, "ctrl+]", "a")
	if m.list == nil || m.list.kind != listActions || !strings.Contains(m.list.err, "No actions yet") {
		t.Fatalf("empty window: %+v", m.list)
	}
	press(m, "esc")

	file := useraction.File(m.cfg.Dirs)
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte(`# Commit and push
action commit-push
  # $1: commit message
  git add .
  git commit -m "$1"
  git push origin $2
  echo "$1 is on $2"
`), 0o644)

	press(m, "ctrl+]", "a")
	if len(m.list.items) != 1 || m.list.items[0].right != "Commit and push" {
		t.Fatalf("items: %+v", m.list.items)
	}
	press(m, "enter")
	w := m.list
	// A small popup: a row for each value, the one asked for marked.
	if w.ask == nil || w.title != "commit-push · 1 of 2" || w.placeholder != "commit message" || !w.compact ||
		len(w.items) != 2 || w.items[0].text != "commit message" || w.items[1].text != "$2" || m.listRows() != 2 {
		t.Fatalf("asks for $1: %q %q %+v", w.title, w.placeholder, w.items)
	}
	typeText(m, "fix: typo")
	if w.items[0].right != "fix: typo" || w.items[0].icon != "›" {
		t.Fatalf("typed: %+v", w.items[0])
	}
	press(m, "enter")
	if w.title != "commit-push · 2 of 2" || w.placeholder != "$2" || len(w.filter) != 0 || w.items[0].right != "fix: typo" {
		t.Fatalf("asks for $2: %q %q %+v", w.title, string(w.filter), w.items)
	}
	// ↑ goes back to a value given, keeping what's in.
	typeText(m, "ma")
	press(m, "up")
	if string(w.filter) != "fix: typo" || w.step() != 0 {
		t.Fatalf("back: %q", string(w.filter))
	}
	press(m, "enter")
	if string(w.filter) != "ma" {
		t.Fatalf("forward again: %q", string(w.filter))
	}
	typeText(m, "in")
	press(m, "enter")
	// All in: the whole action, filled in, to run or cancel.
	if !strings.HasPrefix(w.title, "Run commit-push?") || len(w.items) != 4 || w.items[3].text != `echo "fix: typo is on main"` {
		t.Fatalf("confirm: %q %+v", w.title, w.items)
	}
	typeText(m, "x") // changes nothing now
	if len(w.filter) != 0 || len(w.items) != 4 {
		t.Errorf("typing while confirming: %q", string(w.filter))
	}
	press(m, "enter")
	if m.list != nil || tb.actName != "commit-push" || typed() != "git add ." {
		t.Fatalf("first line: %q (window %v)", typed(), m.list != nil)
	}

	// Each line waits for the one before it to finish.
	ev(m, tb, term.Event{Kind: term.EvCommand, Text: "git add ."})
	ev(m, tb, term.Event{Kind: term.EvPrompt}) // a stray prompt doesn't send the next line early
	if typed() != "git add ." {
		t.Fatalf("typed before the line finished: %q", typed())
	}
	ev(m, tb, term.Event{Kind: term.EvCommand, Text: "git add ."})
	ev(m, tb, term.Event{Kind: term.EvDone})
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	if typed() != `git commit -m "fix: typo"` || !strings.Contains(m.msg, "2 of 4") {
		t.Fatalf("second line: %q, %q", typed(), m.msg)
	}

	// A line that fails stops the rest.
	ev(m, tb, term.Event{Kind: term.EvCommand, Text: "git commit"})
	ev(m, tb, term.Event{Kind: term.EvDone, Code: 1})
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	if tb.actName != "" || typed() != `git commit -m "fix: typo"` ||
		!strings.Contains(m.msg, "line 2 failed (exit 1) · 2 lines not run") {
		t.Fatalf("after a failure: %q, %q", typed(), m.msg)
	}

	// Run it again to the end; esc on a value cancels, and the same
	// values are asked for afresh.
	press(m, "ctrl+]", "a", "enter", "esc")
	if m.list != nil || tb.actName != "" {
		t.Fatalf("esc should cancel")
	}
	press(m, "ctrl+]", "a", "enter")
	typeText(m, "a")
	press(m, "enter")
	typeText(m, "b")
	press(m, "enter", "enter")
	for range 4 {
		ev(m, tb, term.Event{Kind: term.EvCommand})
		ev(m, tb, term.Event{Kind: term.EvDone})
		ev(m, tb, term.Event{Kind: term.EvPrompt})
	}
	if tb.actName != "" || typed() != `echo "a is on b"` || !strings.Contains(m.msg, "done: 4 lines ran") {
		t.Errorf("finished: %q, %q", typed(), m.msg)
	}
}

func (w *listWin) step() int { return w.ask.step }

// Codes: typing one in the actions window starts its action; with
// action-review off, it runs as soon as its values are in.
func TestActionsCode(t *testing.T) {
	m := testModel(t)
	tb := m.cur()
	ev(m, tb, term.Event{Kind: term.EvHello, Text: "bash", Title: "request"})
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	file := useraction.File(m.cfg.Dirs)
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte("action git-update\n  # code: GU\n  git pull\n\naction tag\n  # code: t\n  git tag $1\n\naction gone\n  ls\n"), 0o644)

	press(m, "ctrl+]", "a")
	if m.list.items[0].icon != "gu" || m.list.items[2].icon != "  " {
		t.Fatalf("codes on the left: %+v", m.list.items)
	}
	press(m, "g")
	if m.list.ask != nil || string(m.list.filter) != "g" {
		t.Fatalf("g alone filters: %q", string(m.list.filter))
	}
	press(m, "u")
	if m.list.ask == nil || !strings.HasPrefix(m.list.title, "Run git-update?") {
		t.Fatalf("gu should start git-update: %q", m.list.title)
	}
	press(m, "esc")

	m.cfg.ActionReview = false
	press(m, "ctrl+]", "a", "t")
	typeText(m, "v1")
	press(m, "enter")
	if m.list != nil || tb.actName != "tag" || len(tb.actLines) != 0 {
		t.Fatalf("should run without review: %v %q", m.list != nil, tb.actName)
	}
}

func TestActionsWait(t *testing.T) {
	m := testModel(t)
	tb := m.cur()
	file := useraction.File(m.cfg.Dirs)
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte("action two\n  sleep 1\n  pwd\n"), 0o644)

	// zsh reports the line being edited: the next line waits for that
	// report, as the line editor isn't ready before.
	ev(m, tb, term.Event{Kind: term.EvHello, Text: "zsh", Title: "request,buf"})
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	press(m, "ctrl+]", "a", "enter", "enter")
	ev(m, tb, term.Event{Kind: term.EvCommand})
	ev(m, tb, term.Event{Kind: term.EvDone})
	ev(m, tb, term.Event{Kind: term.EvPrompt})
	if len(tb.actLines) != 1 {
		t.Fatalf("typed at the prompt, before the line editor was ready")
	}
	ev(m, tb, term.Event{Kind: term.EvBuffer})
	if len(tb.actLines) != 0 || !tb.actWait {
		t.Fatalf("should type once the line editor is ready")
	}

	// While it runs, ctrl+] a offers to stop it.
	press(m, "ctrl+]", "a")
	if m.confirm == nil || !strings.Contains(m.confirm.question, "Stop action two?") {
		t.Fatalf("no offer to stop: %+v", m.confirm)
	}
	press(m, "y")
	if tb.actName != "" {
		t.Errorf("should have stopped")
	}

	// A command still running: the action waits for you.
	ev(m, tb, term.Event{Kind: term.EvCommand, Text: "vim"})
	press(m, "ctrl+]", "a", "enter", "enter")
	if tb.actName != "" || !strings.Contains(m.msg, "Wait for vim") {
		t.Errorf("ran over a running command: %q", m.msg)
	}
}

func TestActionsManage(t *testing.T) {
	m := testModel(t)
	file := useraction.File(m.cfg.Dirs)
	load := func() []useraction.Action {
		t.Helper()
		as, err := useraction.Load(file)
		if err != nil {
			t.Fatal(err)
		}
		return as
	}

	// Add: name, code, description, then commands one after another; an
	// empty one ends them.
	press(m, "ctrl+]", "a", "ctrl+a")
	w := m.list
	if w.edit == nil || w.edit.row != 0 || !strings.Contains(w.title, "New action · name") {
		t.Fatalf("add: %q %+v", w.title, w.edit)
	}
	typeText(m, "greet")
	press(m, "enter")
	if w.edit.row != 1 {
		t.Fatalf("should go on to the code: %d", w.edit.row)
	}
	typeText(m, "abc")
	press(m, "enter")
	if w.edit.row != 1 || !strings.Contains(m.msg, "one or two letters or digits") {
		t.Fatalf("a bad code: %q", m.msg)
	}
	press(m, "ctrl+u")
	typeText(m, "gr")
	press(m, "enter")
	if w.edit.row != 2 {
		t.Fatalf("should go on to the description: %d", w.edit.row)
	}
	typeText(m, "Say hello")
	press(m, "enter")
	typeText(m, "echo hello $1")
	if w.items[3].text != "echo hello $1" || w.items[len(w.items)-1].right != "what $1 asks for" {
		t.Fatalf("preview: %+v", w.items)
	}
	press(m, "enter")
	typeText(m, "echo bye")
	press(m, "enter", "enter") // an empty command: done
	if w.edit.row != -1 || len(w.edit.a.Lines) != 2 {
		t.Fatalf("commands: %+v", w.edit)
	}
	// Say what $1 asks for: the last row.
	press(m, "down")
	typeText(m, "who")
	press(m, "enter", "ctrl+s")
	as := load()
	if len(as) != 1 || as[0].Name != "greet" || as[0].Code != "gr" || as[0].Desc != "Say hello" || as[0].Labels[1] != "who" ||
		strings.Join(as[0].Lines, ";") != "echo hello $1;echo bye" {
		t.Fatalf("added: %+v", as)
	}
	if w.edit != nil || len(w.items) != 1 || !strings.Contains(m.msg, "Added action greet") {
		t.Fatalf("back to the list: %+v %q", w.items, m.msg)
	}

	// Edit: change a command, move it, delete one, save.
	press(m, "ctrl+e")
	if !strings.HasPrefix(w.title, "Edit greet") {
		t.Fatalf("edit: %q", w.title)
	}
	press(m, "down", "down", "down", "enter", "ctrl+u") // the first command
	typeText(m, "echo hi $1")
	press(m, "enter", "alt+down")
	if w.edit.a.Lines[1] != "echo hi $1" || w.sel != 4 {
		t.Fatalf("moved: %+v sel %d", w.edit.a.Lines, w.sel)
	}
	press(m, "up", "ctrl+d") // takes out echo bye
	press(m, "ctrl+s")
	if as = load(); strings.Join(as[0].Lines, ";") != "echo hi $1" {
		t.Fatalf("edited: %+v", as[0])
	}

	// Leaving with changes asks first.
	press(m, "ctrl+e", "down", "down", "ctrl+d", "esc")
	if m.confirm == nil || !strings.Contains(m.confirm.question, "Discard the changes to greet") {
		t.Fatalf("no question: %+v", m.confirm)
	}
	press(m, "y")
	if w.edit != nil || load()[0].Desc != "Say hello" {
		t.Fatalf("discarded: %+v", load())
	}

	// Clone: a copy with a name of its own, changed before it's saved.
	press(m, "ctrl+y")
	if w.edit == nil || string(w.filter) != "greet-copy" {
		t.Fatalf("clone: %q", string(w.filter))
	}
	press(m, "ctrl+u")
	typeText(m, "GREET")
	press(m, "enter")
	if w.edit.row != 0 || !strings.Contains(m.msg, "already an action called GREET") {
		t.Fatalf("same name: %q", m.msg)
	}
	press(m, "ctrl+u")
	typeText(m, "wave")
	press(m, "ctrl+s")
	if as = load(); len(as) != 2 || as[1].Name != "wave" || as[1].Code != "" || as[1].Lines[0] != "echo hi $1" || as[1].Labels[1] != "who" {
		t.Fatalf("cloned: %+v", as)
	}

	// Delete asks first. The clone is the one chosen, after saving.
	if w.items[w.sel].value != "wave" {
		t.Fatalf("chosen: %d", w.sel)
	}
	press(m, "up", "ctrl+d")
	if m.confirm == nil || m.confirm.question != "Delete action greet?" {
		t.Fatalf("no question: %+v", m.confirm)
	}
	press(m, "n")
	if len(load()) != 2 {
		t.Fatal("deleted on no")
	}
	press(m, "ctrl+d", "y")
	if as = load(); len(as) != 1 || as[0].Name != "wave" || len(w.items) != 1 {
		t.Fatalf("deleted: %+v", as)
	}

	// A file with a mistake in it isn't changed from the window.
	os.WriteFile(file, []byte("ls\n"), 0o644)
	press(m, "esc", "ctrl+]", "a", "ctrl+a")
	if m.list.edit != nil || !strings.Contains(m.msg, "Put the actions file right first") {
		t.Fatalf("broken file: %q", m.msg)
	}
}
