// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"sync/atomic"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// searchState is a search of the current tab's scrollback and screen,
// typed in the footer. Matches are found again as the query changes, and
// the pane scrolls to keep the current one in view.
type searchState struct {
	tab     *tab
	query   []rune
	matches []term.Selection
	idx     int // the current match, -1 for none
	origin  int // the line at the bottom of the view when the search began

	// A long scrollback is searched in the background (searchRun).
	found   term.Results // the last search's, which matches come from
	run     atomic.Int64 // the newest search's number: older ones give up
	pending bool         // it hasn't finished
	fresh   bool         // it's for a new query: start from origin
	move    int          // the ↑ and ↓ pressed meanwhile
	enter   bool         // enter was pressed meanwhile
}

// searchAtOnce is how many lines are searched while you wait; a longer
// scrollback is searched in the background, once typing has paused for
// searchPause.
const (
	searchAtOnce = 2000
	searchPause  = 40 * time.Millisecond
)

// searchMsg brings the results of a search in the background.
type searchMsg struct {
	s     *searchState
	run   int64
	found term.Results
}

func (m *model) actSearch() tea.Cmd {
	t := m.cur()
	if t == nil {
		return nil
	}
	_, ph := m.focusSize()
	m.search = &searchState{tab: t, idx: -1, origin: t.term.TopLine(t.scroll) + ph - 1}
	return nil
}

// handleSearchKey edits the query or moves between matches.
func (m *model) handleSearchKey(msg tea.KeyPressMsg) tea.Cmd {
	s := m.search
	t := s.tab
	switch msg.String() {
	case "esc", "ctrl+c", "ctrl+g":
		m.search = nil
		t.scroll = 0
		return nil
	case "enter":
		if s.pending {
			s.enter = true // once the match is known
			return nil
		}
		m.searchEnter()
		return nil
	case "up", "ctrl+p", "shift+tab":
		return m.searchMove(-1)
	case "down", "ctrl+n", "tab":
		return m.searchMove(1)
	case "backspace", "ctrl+h":
		if len(s.query) > 0 {
			s.query = s.query[:len(s.query)-1]
			return m.searchFind()
		}
		return nil
	case "ctrl+u":
		s.query = nil
		return m.searchFind()
	}
	if msg.Text != "" {
		for _, r := range msg.Text {
			if unicode.IsPrint(r) {
				s.query = append(s.query, r)
			}
		}
		return m.searchFind()
	}
	return nil
}

// searchEnter closes the search, keeping the view where it is, with the
// match selected for copying.
func (m *model) searchEnter() {
	s := m.search
	t := s.tab
	m.search = nil
	if s.idx >= 0 {
		t.sel = s.matches[s.idx]
		if m.cfg.CopyOnSelect {
			m.copySelection(t)
		}
	}
}

// searchFind finds the query's matches again, and makes current the
// nearest one at or above where the search began, as searching backwards
// in less does.
func (m *model) searchFind() tea.Cmd {
	s := m.search
	s.fresh, s.move, s.enter = true, 0, false
	return m.searchRun(searchPause)
}

// searchMove goes to an older (-1) or newer (+1) match, round the ends.
func (m *model) searchMove(d int) tea.Cmd {
	s := m.search
	s.move += d
	if s.pending {
		return nil
	}
	return m.searchRun(0) // output may have come
}

// searchRun searches for the query: at once if that's quick, or else in
// the background after pause, in place of any search still going there.
func (m *model) searchRun(pause time.Duration) tea.Cmd {
	s := m.search
	tm, q, prev := s.tab.term, string(s.query), s.found
	run := s.run.Add(1)
	if q == "" || tm.Current(prev) && !s.fresh || tm.ScrollbackLines() <= searchAtOnce {
		found, _ := tm.SearchFrom(q, prev, nil)
		m.searchDone(found)
		return nil
	}
	s.pending = true
	return func() tea.Msg {
		time.Sleep(pause)
		stop := func() bool { return s.run.Load() != run }
		if stop() {
			return nil
		}
		found, ok := tm.SearchFrom(q, prev, stop)
		if !ok {
			return nil
		}
		return searchMsg{s, run, found}
	}
}

// searchFound takes the results of a search in the background, unless
// it's been closed or another has begun.
func (m *model) searchFound(msg searchMsg) {
	if m.search == msg.s && msg.s.run.Load() == msg.run {
		m.searchDone(msg.found)
	}
}

// searchDone shows what a search found, then does what was pressed while
// it ran.
func (m *model) searchDone(found term.Results) {
	s := m.search
	s.found, s.matches, s.pending = found, found.Matches, false
	n := len(s.matches)
	if s.fresh {
		s.idx = -1
		for i, mt := range s.matches {
			if mt.Start.Line <= s.origin {
				s.idx = i
			}
		}
		s.idx = max(s.idx, 0)
	}
	move, enter := s.move, s.enter
	s.fresh, s.move, s.enter = false, 0, false
	if n == 0 {
		s.idx = -1
	} else {
		s.idx = ((max(0, min(s.idx, n-1))+move)%n + n) % n
		m.searchShow()
	}
	if enter {
		m.searchEnter()
	}
}

// searchShow scrolls the pane so the current match is in view, near the
// middle if it has to move.
func (m *model) searchShow() {
	s := m.search
	if s.idx < 0 {
		return
	}
	t := s.tab
	_, ph := m.focusSize()
	line := s.matches[s.idx].Start.Line
	top := t.term.TopLine(t.scroll)
	if line >= top && line < top+ph {
		return
	}
	t.scroll = max(0, min(t.term.ScrollbackLines(), t.term.TopLine(0)-(line-ph/2)))
}

// searchHighlights are the matches to draw over tab t.
func (m *model) searchHighlights(t *tab) term.Highlights {
	if m.search == nil || m.search.tab != t {
		return term.Highlights{Current: -1}
	}
	return term.Highlights{Matches: m.search.matches, Current: m.search.idx}
}

// searchFooter is the footer while searching: the query, where the
// current match is, and the keys.
func (m *model) searchFooter() ([]seg, int) {
	th := m.theme
	s := m.search
	q := string(s.query)
	segs := []seg{{" Search: ", th.BarAccent}, {q, th.Bar}}
	cursor := 9 + textutil.Width(q)
	switch {
	case len(s.query) == 0:
		segs = append(segs, seg{"   type to search (a capital letter makes case matter)", th.BarDim})
	case s.pending && s.fresh:
		segs = append(segs, seg{"   searching…", th.BarDim})
	case len(s.matches) == 0:
		segs = append(segs, seg{"   not found", th.BarAccent})
	default:
		segs = append(segs, seg{fmt.Sprintf("   %d of %d", s.idx+1, len(s.matches)), th.BarAccent})
	}
	segs = append(segs, seg{"  ", th.Bar})
	segs = append(segs, keySegs(th, []menuItem{{"↑↓", "older/newer"}, {"enter", "select"}, {"esc", "close"}})...)
	return segs, cursor
}
