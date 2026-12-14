// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/places"
	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// state is what a tab's icon shows, most important first.
type state int

const (
	stIdle state = iota
	stExited
	stDone
	stFailed
	stRunning   // a command is running, quietly
	stWorking   // output is flowing, or a program says it's working
	stAttention // a bell, a notification, or a program waiting for you
)

// spinner frames, drawn while a tab is working.
var spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// tabState works out a tab's state now.
func (m *model) tabState(t *tab) state {
	switch {
	case t.exited:
		return stExited
	case t.attention || t.status.State == "blocked":
		return stAttention
	case m.working(t):
		return stWorking
	case t.badge == 2:
		return stFailed
	case t.badge == 1:
		return stDone
	case t.running:
		return stRunning
	}
	return stIdle
}

// working reports whether the tab is busy: a program says so (OSC 7501,
// kc status, a progress report), its title is animating, or a command is
// writing output.
func (m *model) working(t *tab) bool {
	return m.agentWorking(t) || t.running && m.now.Sub(t.term.LastOutput()) < 1500*time.Millisecond
}

// agentWorking reports whether a program in the tab says it's working, or
// animates its title as it does (Claude Code without kc's hooks). Unlike
// output, these last through a long quiet step, so they mark an agent's
// whole turn.
func (m *model) agentWorking(t *tab) bool {
	if t.status.State == "working" {
		return true
	}
	if t.status.State == "" && t.progress >= 0 {
		return true
	}
	n := len(t.titles)
	return n >= 3 && m.now.Sub(t.titles[n-3]) < 3*time.Second
}

// hasAgent reports whether an agent runs in the tab: one kc knows by
// name, or a program that reports its state (kc status, OSC 7501).
func hasAgent(t *tab) bool {
	return term.Agent(t.fgName) || t.status.State != ""
}

// watchAgents notices an agent's turn ending, in every pane: a ✓ on a tab
// you weren't looking at, and with ^] n or notify-after, a notification.
func (m *model) watchAgents() tea.Cmd {
	var cmds []tea.Cmd
	for _, t := range m.allPanes() {
		busy := hasAgent(t) && m.agentWorking(t)
		switch {
		case busy && !t.agentBusy:
			t.agentBusy, t.agentSince = true, m.now
		case !busy && t.agentBusy:
			t.agentBusy = false
			cmds = append(cmds, m.agentTurnEnded(t))
		}
	}
	return tea.Batch(cmds...)
}

// agentTurnEnded tells you an agent has finished its turn, or stopped to
// ask you something, in a tab you aren't looking at.
func (m *model) agentTurnEnded(t *tab) tea.Cmd {
	if t == m.cur() && m.focused {
		return nil
	}
	who := t.fgName
	if t.status.App != "" {
		who = t.status.App
	}
	if who == "" {
		who = "The program"
	}
	dur := m.now.Sub(t.agentSince)
	what := "Finished"
	if t.status.State == "blocked" {
		what = "Waiting for you"
	} else if t.badge == 0 {
		t.badge = 1
	}
	if !t.notify && (m.cfg.NotifyAfter <= 0 || dur < m.cfg.NotifyAfter) {
		return nil
	}
	text := who + " · " + shortDuration(dur)
	m.flash(what+" in "+m.tabLabel(t)+": "+text, false)
	return m.passNotification(t, term.Event{Title: what, Text: text})
}

// stateIcon is the icon after a tab's name.
func (m *model) stateIcon(s state) (string, int) {
	switch s {
	case stWorking:
		return spinner[int(m.now.UnixMilli()/100)%len(spinner)], 0
	case stAttention:
		return "●", 1
	case stDone:
		return "✓", 2
	case stFailed:
		return "✗", 3
	case stExited:
		return "◌", 0
	}
	return "", 0
}

// stateText says what a tab is doing, for the location line.
func (m *model) stateText(t *tab) string {
	who := t.fgName
	if t.status.App != "" {
		who = t.status.App
	}
	join := func(who, what string) string {
		if who == "" {
			return what
		}
		return who + " · " + what
	}
	since := func(at time.Time) string {
		if at.IsZero() {
			return ""
		}
		return " " + shortDuration(m.now.Sub(at))
	}
	switch {
	case t.exited:
		return fmt.Sprintf("exited %d", t.exitCode)
	case t.status.State == "blocked":
		s := join(who, "waiting for you")
		if t.status.Message != "" {
			s += ": " + t.status.Message
		}
		return s
	case t.status.State == "working":
		s := join(who, "working"+since(t.statusAt))
		if t.status.Message != "" {
			s += " · " + t.status.Message
		}
		if t.status.Progress >= 0 {
			s += fmt.Sprintf(" %d%%", t.status.Progress)
		}
		return s
	case t.running:
		s := "running " + t.cmd + since(t.cmdStart)
		if t.progress > 0 {
			s += fmt.Sprintf(" · %d%%", t.progress)
		}
		return s
	case term.Agent(t.fgName):
		if m.working(t) {
			return t.fgName + " · working"
		}
		return t.fgName
	case t.lastCmd != "":
		mark := "✓"
		if t.lastExit != 0 {
			mark = fmt.Sprintf("✗ %d", t.lastExit)
		}
		return fmt.Sprintf("last: %s %s %s", t.lastCmd, mark, shortDuration(t.lastDur))
	}
	return ""
}

// shortDuration writes d as 850ms, 4.2s, 2m 14s or 1h 05m.
func shortDuration(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < 10*time.Second:
		return fmt.Sprintf("%.1fs", d.Seconds())
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
}

// needsAnimation reports whether any tab shows a spinner.
func (m *model) needsAnimation() bool {
	if m.selEdge != 0 {
		return true // scrolling a selection
	}
	for _, t := range m.allPanes() {
		if m.tabState(t) == stWorking {
			return true
		}
	}
	return false
}

// pollForeground reads which program is in the foreground of each tab.
func (m *model) pollForeground() {
	h := m.host()
	for _, ht := range m.tabs {
		if ht != h && m.now.Unix()%3 != 0 {
			continue // other tabs every 3 seconds
		}
		for _, t := range panesOf(ht) {
			m.pollPane(t)
		}
	}
}

// pollPane reads which program is in the foreground of pane t.
func (m *model) pollPane(t *tab) {
	t.branch = places.GitBranch(t.folder)
	p, ok := t.term.Foreground()
	if !ok {
		return
	}
	t.fg = p
	if t.term.IsShell(p) {
		t.fgName = ""
	} else {
		t.fgName = term.ProgramName(p)
	}
}
