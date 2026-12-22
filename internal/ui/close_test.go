// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// While kc asks whether to close a tab, others may close or move: yes
// closes the tab it asked about, or nothing if that has gone.
func TestCloseAsksAboutOneTab(t *testing.T) {
	for _, split := range []bool{false, true} {
		for _, gone := range []bool{false, true} {
			t.Run(fmt.Sprintf("split %v, gone %v", split, gone), func(t *testing.T) {
				m := testModel(t)
				first := m.cur()
				press(m, "ctrl+]", "t")
				asked := m.cur()
				press(m, "ctrl+]", "t")
				last := m.cur()
				m.selectTab(1)
				if split {
					if m.split(false); asked.group == nil {
						t.Fatal("not split")
					}
				}
				asked.running, asked.cmd = true, "make"
				m.closeWholeTab()
				if m.confirm == nil {
					t.Fatal("it should ask")
				}
				m.closeTab(0, true) // first's shell exits
				want := 1
				if gone {
					_, i := m.hostOf(asked)
					m.closeTab(i, true)
				}
				press(m, "y")
				if len(m.tabs) != want || m.tabs[0] != last {
					t.Errorf("%d tabs left, want only the last (first %s, asked %s, last %s)", len(m.tabs), first.id, asked.id, last.id)
				}
			})
		}
	}
}

// A program can't flood you with notifications, nor use up the room for
// kc's own or another tab's.
func TestNotificationLimit(t *testing.T) {
	m := testModel(t)
	shown := 0
	m.cfg.Notify = func(string, string) { shown++ }
	a := m.cur()
	press(m, "ctrl+]", "t")
	b := m.cur()
	send := func(to *tab, n int, at time.Time) int {
		shown = 0
		for i := 0; i < n; i++ {
			ev(m, to, term.Event{Kind: term.EvNotify, Text: "hello", At: at})
		}
		return shown
	}
	if got := send(a, 1000, clock); got != maxNotes || !a.attention {
		t.Errorf("a flood shows %d, want %d; the tab is marked: %v", got, maxNotes, a.attention)
	}
	if got := send(b, 1, clock); got != 1 {
		t.Errorf("another tab's shows %d, want 1", got)
	}
	shown = 0
	a.notify = true
	ev(m, a, term.Event{Kind: term.EvCommand, Text: "make", At: clock})
	a.notify = true
	ev(m, a, term.Event{Kind: term.EvDone, At: clock.Add(time.Second)})
	if shown != 1 {
		t.Errorf("kc's own, after the flood, shows %d, want 1", shown)
	}
	if got := send(a, 1000, clock.Add(notesFor)); got != maxNotes {
		t.Errorf("later, it shows %d, want %d", got, maxNotes)
	}
}
