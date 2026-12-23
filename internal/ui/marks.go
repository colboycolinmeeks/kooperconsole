// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// markHit is a command mark on screen, for clicks.
type markHit struct {
	y, x0, x1 int // pane row and columns
	mark      term.CommandMark
}

// markWorthShowing: a failure, or a command that took a second or more.
// Quick successes, most commands, stay unmarked.
func markWorthShowing(mk term.CommandMark) bool {
	return mk.Done && !mk.NoExit && (mk.Exit != 0 || mk.Ended.Sub(mk.Started) >= time.Second)
}

// drawMarks puts ✓ or ✗ and how long it took at the right of each
// finished command's line, where the line is empty there, and records
// where they are for clicks.
func (m *model) drawMarks(s screenBuilder, at int, r rect, t *tab) {
	m.marks = m.marks[:0]
	if m.cfg.HideMarks || t.term == nil {
		return
	}
	pw, rows := r.w, r.h
	top := t.term.TopLine(t.scroll)
	th := m.theme
	for _, mk := range t.term.CommandMarks(top, top+rows-1) {
		if !markWorthShowing(mk) {
			continue
		}
		dur := shortDuration(mk.Ended.Sub(mk.Started))
		var segs []seg
		switch {
		case mk.Exit == 0:
			segs = []seg{{"✓", th.Good}, {" " + dur, th.Dim}}
		case mk.Ended.Sub(mk.Started) >= time.Second:
			segs = []seg{{"✗ " + fmt.Sprint(mk.Exit), th.Error}, {" · " + dur, th.Dim}}
		default:
			segs = []seg{{"✗ " + fmt.Sprint(mk.Exit), th.Error}}
		}
		segs = append([]seg{{" ", th.Dim}}, append(segs, seg{" ", th.Dim})...)
		w := segsWidth(segs)
		x := pw - w
		y := mk.Line - top
		text := strings.TrimRight(t.term.LineText(mk.Line), " ")
		if x < 0 || textutil.Width(text) >= x {
			continue // the line is too full there
		}
		s.overlay([]string{render(m.paneBase(), w, segs...)}, r.x+x, at+r.y+y)
		m.marks = append(m.marks, markHit{y: y, x0: x, x1: x + w - 1, mark: mk})
	}
}

// clickMark selects the output of the command whose mark is at pane row
// y, column x. It reports whether there was one.
func (m *model) clickMark(t *tab, x, y int) bool {
	for _, h := range m.marks {
		if h.y == y && x >= h.x0 && x <= h.x1 {
			w, _ := t.term.Size()
			sel, ok := h.mark.Output(w)
			if !ok {
				m.flash("That command printed nothing", false)
				return true
			}
			t.sel = sel
			t.selecting = false
			m.copyOnSelect(t)
			return true
		}
	}
	return false
}
