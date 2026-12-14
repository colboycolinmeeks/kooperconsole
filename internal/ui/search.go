// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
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
		// Keep the view where it is, with the match selected for copying.
		m.search = nil
		if s.idx >= 0 {
			t.sel = s.matches[s.idx]
			if m.cfg.CopyOnSelect {
				m.copySelection(t)
			}
		}
		return nil
	case "up", "ctrl+p", "shift+tab":
		m.searchMove(-1)
		return nil
	case "down", "ctrl+n", "tab":
		m.searchMove(1)
		return nil
	case "backspace", "ctrl+h":
		if len(s.query) > 0 {
			s.query = s.query[:len(s.query)-1]
			m.searchFind()
		}
		return nil
	case "ctrl+u":
		s.query = nil
		m.searchFind()
		return nil
	}
	if msg.Text != "" {
		for _, r := range msg.Text {
			if unicode.IsPrint(r) {
				s.query = append(s.query, r)
			}
		}
		m.searchFind()
	}
	return nil
}

// searchFind finds the query's matches again, and makes current the
// nearest one at or above where the search began, as searching backwards
// in less does.
func (m *model) searchFind() {
	s := m.search
	s.matches = s.tab.term.Search(string(s.query))
	s.idx = -1
	for i, mt := range s.matches {
		if mt.Start.Line <= s.origin {
			s.idx = i
		}
	}
	if s.idx < 0 && len(s.matches) > 0 {
		s.idx = 0
	}
	m.searchShow()
}

// searchMove goes to an older (-1) or newer (+1) match, round the ends.
func (m *model) searchMove(d int) {
	s := m.search
	s.matches = s.tab.term.Search(string(s.query)) // output may have come
	if len(s.matches) == 0 {
		s.idx = -1
		return
	}
	s.idx = (max(0, min(s.idx, len(s.matches)-1)) + d + len(s.matches)) % len(s.matches)
	m.searchShow()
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
	sb := t.term.ScrollbackLines()
	t.scroll = max(0, min(sb, sb-(line-ph/2)))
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
	case len(s.matches) == 0:
		segs = append(segs, seg{"   not found", th.BarAccent})
	default:
		segs = append(segs, seg{fmt.Sprintf("   %d of %d", s.idx+1, len(s.matches)), th.BarAccent})
	}
	segs = append(segs, seg{"  ", th.Bar})
	segs = append(segs, keySegs(th, []menuItem{{"↑↓", "older/newer"}, {"enter", "select"}, {"esc", "close"}})...)
	return segs, cursor
}
