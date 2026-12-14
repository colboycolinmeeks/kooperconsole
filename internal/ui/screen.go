// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// screenBuilder is what kc's screen is composed on (model.compose): lines
// of text for a terminal (textScreen, for Bubble Tea), or lines of cells
// for the window (cellScreen), which draws cells itself and so needn't
// read text back. The tab's terminal, the bulk of the screen, goes in as
// text or as cells straight from the terminal; kc's own lines (the
// location line, the footer, boxes over the pane) are text either way,
// and few.
type screenBuilder interface {
	// line adds one of kc's own lines: rendered text, the screen's width.
	line(s string)
	// pane adds the tab's terminal, ph rows of pw cells, padded with
	// base, and returns its frame.
	pane(t *term.Term, look term.Look, scroll int, sel term.Selection, hl term.Highlights, pw, ph int, base lipgloss.Style) term.Frame
	// tiles adds a split tab's panes, ph rows of pw cells: each pane's
	// terminal in its part of them, and the dividers between, padded
	// with base. It returns the panes' frames, in order.
	tiles(ps []paneTile, divs []divTile, pw, ph int, base lipgloss.Style) []term.Frame
	// overlay draws box (lines of rendered text of equal width) over the
	// lines added so far, with its top left corner at x, y.
	overlay(box []string, x, y int)
	// rows is how many lines have been added.
	rows() int
}

// paneTile is a pane of a split tab to draw, and where.
type paneTile struct {
	t      *term.Term
	look   term.Look
	scroll int
	sel    term.Selection
	hl     term.Highlights
	r      rect
}

// divTile is a divider between panes: a column of │ or a row of ─.
type divTile struct {
	r     rect
	row   bool // a row (between panes one above the other), not a column
	style lipgloss.Style
}

// text is the divider's row i, rendered.
func (d divTile) text(int) string {
	if d.row {
		return d.style.Render(strings.Repeat("─", d.r.w))
	}
	return d.style.Render("│")
}

// textScreen composes the screen as text, for Bubble Tea.
type textScreen struct{ lines []string }

func (s *textScreen) line(l string)                  { s.lines = append(s.lines, l) }
func (s *textScreen) overlay(box []string, x, y int) { overlay(s.lines, box, x, y) }
func (s *textScreen) rows() int                      { return len(s.lines) }

func (s *textScreen) pane(t *term.Term, look term.Look, scroll int, sel term.Selection, hl term.Highlights, pw, ph int, base lipgloss.Style) term.Frame {
	f := t.RenderHighlights(look, scroll, sel, hl)
	blank := render(base, pw)
	for i := 0; i < ph; i++ {
		if i >= len(f.Lines) {
			s.lines = append(s.lines, blank)
			continue
		}
		l := f.Lines[i]
		if w := ansi.StringWidth(l); w < pw {
			l += render(base, pw-w)
		}
		s.lines = append(s.lines, l)
	}
	return f
}

func (s *textScreen) tiles(ps []paneTile, divs []divTile, pw, ph int, base lipgloss.Style) []term.Frame {
	type piece struct {
		x    int
		text string
	}
	rows := make([][]piece, ph)
	frames := make([]term.Frame, len(ps))
	for k, p := range ps {
		f := p.t.RenderHighlights(p.look, p.scroll, p.sel, p.hl)
		frames[k] = f
		for i := 0; i < p.r.h && p.r.y+i < ph; i++ {
			l := ""
			if i < len(f.Lines) {
				l = ansi.Truncate(f.Lines[i], p.r.w, "")
			}
			if w := ansi.StringWidth(l); w < p.r.w {
				l += render(base, p.r.w-w)
			}
			rows[p.r.y+i] = append(rows[p.r.y+i], piece{p.r.x, ansi.ResetStyle + l + ansi.ResetStyle})
		}
	}
	for _, d := range divs {
		for i := 0; i < d.r.h && d.r.y+i < ph; i++ {
			rows[d.r.y+i] = append(rows[d.r.y+i], piece{d.r.x, d.text(i)})
		}
	}
	for _, row := range rows {
		sort.Slice(row, func(a, b int) bool { return row[a].x < row[b].x })
		var b strings.Builder
		at := 0
		for _, p := range row {
			if p.x > at {
				b.WriteString(render(base, p.x-at))
			}
			b.WriteString(p.text)
			at = p.x + ansi.StringWidth(p.text)
		}
		if at < pw {
			b.WriteString(render(base, pw-at))
		}
		s.lines = append(s.lines, b.String())
	}
	return frames
}

// cellScreen composes the screen as cells, width wide, for the window.
type cellScreen struct {
	width int
	lines []uv.Line
	reuse []uv.Line // the last screen's pane rows, to write this one's in

	// For a split tab: each pane's rows from the last screen.
	reuseTiles map[*term.Term][]uv.Line
}

func (s *cellScreen) line(l string) { s.lines = append(s.lines, textCells(l, s.width)) }
func (s *cellScreen) rows() int     { return len(s.lines) }

func (s *cellScreen) pane(t *term.Term, look term.Look, scroll int, sel term.Selection, hl term.Highlights, pw, ph int, base lipgloss.Style) term.Frame {
	f := t.RenderCells(look, scroll, sel, hl, s.reuse)
	s.reuse = f.Cells
	var empty uv.Line // the pane's background, for what the terminal doesn't fill
	for i := 0; i < ph; i++ {
		if i < len(f.Cells) && len(f.Cells[i]) == s.width && pw == s.width {
			s.lines = append(s.lines, f.Cells[i]) // the usual case: the terminal fills the row
			continue
		}
		if empty == nil {
			empty = textCells(render(base, pw), s.width)
		}
		l := make(uv.Line, s.width)
		copy(l, empty)
		if i < len(f.Cells) {
			copy(l[:min(pw, len(l))], f.Cells[i])
		}
		s.lines = append(s.lines, l)
	}
	return f
}

func (s *cellScreen) tiles(ps []paneTile, divs []divTile, pw, ph int, base lipgloss.Style) []term.Frame {
	empty := textCells(render(base, pw), s.width)
	rows := make([]uv.Line, ph)
	for i := range rows {
		rows[i] = make(uv.Line, s.width)
		copy(rows[i], empty)
	}
	frames := make([]term.Frame, len(ps))
	next := make(map[*term.Term][]uv.Line, len(ps))
	for k, p := range ps {
		f := p.t.RenderCells(p.look, p.scroll, p.sel, p.hl, s.reuseTiles[p.t])
		next[p.t] = f.Cells
		frames[k] = f
		for i := 0; i < p.r.h && p.r.y+i < ph && i < len(f.Cells); i++ {
			row := rows[p.r.y+i]
			if p.r.x >= len(row) {
				continue
			}
			end := min(len(row), p.r.x+p.r.w)
			copy(row[p.r.x:end], f.Cells[i])
		}
	}
	s.reuseTiles = next
	for _, d := range divs {
		for i := 0; i < d.r.h && d.r.y+i < ph; i++ {
			cells := textCells(d.text(i), d.r.w)
			row := rows[d.r.y+i]
			for j := 0; j < d.r.w && d.r.x+j < len(row); j++ {
				row[d.r.x+j] = cells[j]
			}
		}
	}
	s.lines = append(s.lines, rows...)
	return frames
}

func (s *cellScreen) overlay(box []string, x, y int) {
	for i, b := range box {
		row := y + i
		if row < 0 || row >= len(s.lines) {
			continue
		}
		bw := ansi.StringWidth(b)
		cells := textCells(b, bw)
		l := s.lines[row]
		for j := 0; j < bw; j++ {
			if c := &cells[j]; c.Width > 0 || c.Content != "" {
				l.Set(x+j, c)
			}
		}
	}
}

// textCells parses rendered text into a line of width cells, as a
// terminal would show it from the left edge, cut at width.
func textCells(s string, width int) uv.Line {
	buf := uv.NewScreenBuffer(max(0, width), 1)
	uv.NewStyledString(s).Draw(buf, buf.Bounds())
	if len(buf.Lines) == 0 {
		return uv.Line{}
	}
	return buf.Lines[0]
}

// Screen is kc's screen below the window's tab strip, as cells.
type Screen struct {
	Lines  []uv.Line   // one per row of the screen, each its width
	Cursor *tea.Cursor // where the cursor is, or nil when it's hidden
	Title  string      // the window's title

	Pane    PaneInfo // where the tab's terminal is, and its scrolling
	Message string   // the footer's message now, "" for none
}

// Screen is kc's screen as cells: what View shows, for a window that
// draws cells itself. Its lines are good until the next call: the pane's
// rows are written again in place.
func (e *Engine) Screen() Screen {
	m := e.m
	s := &cellScreen{width: max(0, m.width), reuse: e.scratch, reuseTiles: e.scratchTiles}
	v := m.compose(s)
	e.scratch, e.scratchTiles = s.reuse, s.reuseTiles
	for len(s.lines) < m.height {
		s.lines = append(s.lines, uv.NewLine(s.width))
	}
	return Screen{Lines: s.lines, Cursor: v.Cursor, Title: v.WindowTitle, Pane: m.pane, Message: m.msg}
}

// PaneInfo is where the current tab's terminal is on the screen, and how
// far back it's scrolled: for a scrollbar.
type PaneInfo struct {
	Top, Rows  int // the screen lines it takes
	Left, Cols int // the columns it takes (Cols 0: the screen's width)
	Back       int // lines scrolled back from the bottom
	Lines      int // the lines there are: the scrollback and the screen
}

// ScrollTo scrolls the current tab back to back lines from the bottom (0
// is the bottom), as dragging a scrollbar does.
func (e *Engine) ScrollTo(back int) {
	t := e.m.cur()
	if t == nil || t.term.Modes().AltScreen {
		return
	}
	t.scroll = max(0, min(back, t.term.ScrollbackLines()))
}

// joinLines is the text screen as View's content.
func joinLines(lines []string) string { return strings.Join(lines, "\n") }
