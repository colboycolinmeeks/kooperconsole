// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestSearchInBackground: a long scrollback is searched off the UI's path,
// a newer search replaces an older one, and keys pressed meanwhile count.
func TestSearchInBackground(t *testing.T) {
	m := testModel(t)
	var copied string
	m.cfg.Copy = func(s string) error { copied = s; return nil }
	tb := m.cur()
	var out strings.Builder
	for i := 0; i < searchAtOnce+500; i++ {
		if i%1000 == 0 {
			fmt.Fprintf(&out, "Needle %d\r\n", i)
		} else {
			fmt.Fprintf(&out, "line %d\r\n", i)
		}
	}
	tb.term.Feed([]byte(out.String()))
	press(m, "ctrl+]", "/")
	find := func(q string) tea.Cmd {
		m.search.query = []rune(q)
		cmd := m.searchFind()
		if cmd == nil || !m.search.pending {
			t.Fatalf("%q: a long scrollback should be searched in the background", q)
		}
		return cmd
	}
	footer := func() string { return strings.Split(screen(m), "\n")[23] }

	old := find("line")
	cmd := find("needle")
	if !strings.Contains(footer(), "searching") {
		t.Errorf("footer while searching: %q", footer())
	}
	if msg := old(); msg != nil {
		t.Errorf("a search a newer one replaced should give up: %+v", msg)
	}
	m.Update(cmd())
	if m.search.pending || !strings.Contains(footer(), "3 of 3") {
		t.Fatalf("footer once found: %q", footer())
	}

	// Nothing has changed: moving needs no new search.
	press(m, "up")
	if m.search.pending || m.search.idx != 1 {
		t.Errorf("up: pending %v idx %d", m.search.pending, m.search.idx)
	}

	// ↑ and enter pressed before the search ends apply when it does.
	cmd = find("needle")
	press(m, "up", "enter")
	if m.search == nil {
		t.Fatal("enter should wait for the match")
	}
	m.Update(cmd())
	if m.search != nil || copied != "Needle" || m.cur().sel.Start.Line != 1000 {
		t.Errorf("enter: search %v copied %q at %+v", m.search, copied, m.cur().sel)
	}

	// Results that come after the search is closed are ignored.
	press(m, "ctrl+]", "/")
	cmd = find("needle")
	press(m, "esc")
	m.Update(cmd())
	if m.search != nil {
		t.Error("late results opened the search again")
	}
}
