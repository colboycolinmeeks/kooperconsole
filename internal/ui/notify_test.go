// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// TestNotifyAgentTurns: with ^] n on a tab running Claude Code, kc notifies
// each time a turn ends while you're elsewhere, not only when claude exits.
func TestNotifyAgentTurns(t *testing.T) {
	m := testModel(t)
	var got []string
	m.cfg.Notify = func(title, text string) { got = append(got, title+" | "+text) }
	cl := m.cur()
	at := func(d time.Duration) {
		m.cfg.Now = func() time.Time { return clock.Add(d) }
		m.Update(tickMsg(clock.Add(d)))
	}
	// A turn: Claude animates its title, then stops.
	turn := func(from, to time.Duration) {
		for d := from; d <= to; d += 200 * time.Millisecond {
			m.cfg.Now = func() time.Time { return clock.Add(d) }
			ev(m, cl, term.Event{Kind: term.EvTitle, Text: "✳ Working"})
			if d%time.Second == 0 {
				at(d)
			}
		}
		at(to + 5*time.Second) // the title has been still for a while
	}

	cl.running, cl.cmd, cl.fgName = true, "claude", "claude"
	press(m, "ctrl+]", "n")
	if !cl.notify || !strings.Contains(m.msg, "each time claude finishes") {
		t.Fatalf("^] n on claude: notify %v, %q", cl.notify, m.msg)
	}
	press(m, "ctrl+]", "t") // another tab, which you look at
	if m.cur() == cl {
		t.Fatal("should be in the new tab")
	}

	turn(0, 20*time.Second)
	if len(got) != 1 || !strings.Contains(got[0], "Finished") || !strings.Contains(got[0], "claude · 2") {
		t.Fatalf("after a turn: %q", got)
	}
	if cl.badge != 1 {
		t.Errorf("the tab should show ✓, badge %d", cl.badge)
	}
	// It stays on for the next turn.
	turn(60*time.Second, 70*time.Second)
	if len(got) != 2 || !cl.notify {
		t.Fatalf("after a second turn: %q, notify %v", got, cl.notify)
	}

	// Watching it: no notification.
	press(m, "ctrl+]", "1")
	turn(100*time.Second, 110*time.Second)
	if len(got) != 2 {
		t.Errorf("a turn you watched: %q", got)
	}
	// Claude asks for something (kc's hooks): "Waiting for you".
	press(m, "ctrl+]", "2")
	ev(m, cl, term.Event{Kind: term.EvStatus, Status: term.Status{State: "working", Progress: -1}})
	at(121 * time.Second)
	ev(m, cl, term.Event{Kind: term.EvStatus, Status: term.Status{State: "blocked", Progress: -1}})
	at(122 * time.Second)
	if len(got) != 3 || !strings.Contains(got[2], "Waiting for you") {
		t.Errorf("claude waiting: %q", got)
	}

	// Quitting claude while you watch: no notification, and it's off.
	ev(m, cl, term.Event{Kind: term.EvStatus, Status: term.Status{State: "clear"}})
	press(m, "ctrl+]", "1")
	ev(m, cl, term.Event{Kind: term.EvDone})
	if len(got) != 3 || cl.notify {
		t.Errorf("claude quit while watched: %q, notify %v", got, cl.notify)
	}
}

// TestAgentTurnWithoutNotify: without ^] n, a turn ending elsewhere only
// marks the tab ✓; notify-after notifies for long ones.
func TestAgentTurnWithoutNotify(t *testing.T) {
	m := testModel(t)
	var got []string
	m.cfg.Notify = func(title, text string) { got = append(got, title+" | "+text) }
	cl := m.cur()
	cl.running, cl.cmd, cl.fgName = true, "claude", "claude"
	press(m, "ctrl+]", "t")
	work := func(from, to time.Duration) {
		for d := from; d <= to; d += 500 * time.Millisecond {
			m.cfg.Now = func() time.Time { return clock.Add(d) }
			ev(m, cl, term.Event{Kind: term.EvTitle, Text: "✳ Working"})
			m.Update(tickMsg(clock.Add(d)))
		}
		d := to + 5*time.Second
		m.cfg.Now = func() time.Time { return clock.Add(d) }
		m.Update(tickMsg(clock.Add(d)))
	}
	work(0, 5*time.Second)
	if len(got) != 0 || cl.badge != 1 {
		t.Errorf("a short turn: %q, badge %d", got, cl.badge)
	}
	m.cfg.NotifyAfter = 30 * time.Second
	work(time.Minute, 2*time.Minute)
	if len(got) != 1 {
		t.Errorf("a long turn with notify-after 30: %q", got)
	}
}

// TestUnrecordedCommandsHaveTheirOwnTime: a command that starts with a
// space isn't shown as the last one, but is timed like any other.
func TestUnrecordedCommandsHaveTheirOwnTime(t *testing.T) {
	m := testModel(t)
	var got []string
	m.cfg.Notify = func(title, text string) { got = append(got, text) }
	m.cfg.NotifyAfter = 30 * time.Second
	tb := m.cur()
	press(m, "ctrl+]", "t") // look elsewhere
	run := func(cmd string, d time.Duration) {
		ev(m, tb, term.Event{Kind: term.EvCommand, Text: cmd, At: clock.Add(-d)})
		ev(m, tb, term.Event{Kind: term.EvDone, At: clock})
	}
	run("make", time.Minute)
	if len(got) != 1 || tb.badge != 1 {
		t.Fatalf("a long command: %q, badge %d", got, tb.badge)
	}
	tb.badge = 0
	run(" ls", time.Second)
	if len(got) != 1 || tb.badge != 0 {
		t.Errorf("a quick one after it: %q, badge %d", got, tb.badge)
	}
	run(" sleep 40", 40*time.Second)
	if len(got) != 2 || !strings.HasSuffix(got[1], "sleep 40 · 40.0s") && !strings.HasSuffix(got[1], "sleep 40 · 40s") || tb.badge != 1 {
		t.Errorf("a long one: %q, badge %d", got, tb.badge)
	}
	if tb.lastCmd != "make" || tb.lastDur != time.Minute {
		t.Errorf("last: %q %v", tb.lastCmd, tb.lastDur)
	}
}
