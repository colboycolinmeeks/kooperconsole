// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"bytes"
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
)

// Results are what a search found, for the next one to start from.
type Results struct {
	Matches []Selection // oldest first
	query   string
	changes uint64 // Term.changes when it was found
	whole   bool   // nothing changed while searching
}

// searchBatch is how many lines a search reads before it lets go of the
// terminal for a moment, for the UI to draw and output to come.
const searchBatch = 500

// Search finds every place q occurs in the scrollback and on the screen,
// oldest first. It ignores case unless q has a capital letter in it, as
// less and vim's smartcase do. Matches don't run across lines.
func (t *Term) Search(q string) []Selection {
	r, _ := t.SearchFrom(q, Results{}, nil)
	return r.Matches
}

// SearchFrom is Search, starting from an earlier search's results: when q
// only adds to what was searched for, and nothing has been written since,
// just the lines that matched are read again. It gives up, returning
// false, when stop (which may be nil) says to.
func (t *Term) SearchFrom(q string, prev Results, stop func() bool) (Results, bool) {
	if q == "" {
		return Results{}, true
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.current(prev) && strings.Contains(q, prev.query) {
		if q == prev.query {
			return prev, true
		}
		r := Results{query: q, changes: t.changes, whole: true}
		s := newLineSearch(t, q)
		last := -1
		for _, m := range prev.Matches {
			if m.Start.Line != last {
				last = m.Start.Line
				r.Matches = s.line(last, r.Matches)
			}
		}
		return r, true
	}
	r := Results{query: q, changes: t.changes}
	s := newLineSearch(t, q)
	for line, n := t.top(), 0; line < t.screenTop()+t.emu.Height(); line, n = line+1, n+1 {
		if n > 0 && n%searchBatch == 0 {
			t.mu.Unlock()
			stopped := stop != nil && stop()
			t.mu.Lock()
			if stopped {
				return Results{}, false
			}
		}
		r.Matches = s.line(line, r.Matches)
	}
	r.whole = r.changes == t.changes
	return r, true
}

// Current reports whether r is still what a search would find.
func (t *Term) Current(r Results) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.current(r)
}

func (t *Term) current(r Results) bool { return r.whole && r.changes == t.changes }

// lineSearch looks for text in one line after another. Most lines don't
// have it, so each is first read as plain text, into the same buffer; only
// one that has it is read again with the columns.
type lineSearch struct {
	t    *Term
	q    string
	fold bool
	buf  []byte
}

func newLineSearch(t *Term, q string) *lineSearch {
	return &lineSearch{t: t, q: q, fold: strings.ToLower(q) == q}
}

// line adds the matches on absolute line y to out. t.mu must be held.
func (s *lineSearch) line(y int, out []Selection) []Selection {
	s.read(y)
	if !bytes.Contains(s.buf, []byte(s.q)) {
		return out
	}
	lt := s.t.indexLine(y, s.fold)
	for i := 0; i <= len(lt.text)-len(s.q); {
		j := strings.Index(lt.text[i:], s.q)
		if j < 0 {
			break
		}
		i += j
		out = append(out, lt.sel(y, i, i+len(s.q)))
		i += len(s.q)
	}
	return out
}

// read puts line y's text in s.buf: the same text as indexLine's.
func (s *lineSearch) read(y int) {
	t, w := s.t, s.t.emu.Width()
	var row uv.Line // a line of the scrollback, whose end may be left out
	top := t.screenTop()
	if y < top {
		row = t.emu.Scrollback().Line(y - t.gone)
	}
	s.buf = s.buf[:0]
	for x := 0; x < w; {
		var c *uv.Cell
		if y >= top {
			c = t.emu.CellAt(x, y-top)
		} else if x < len(row) {
			c = &row[x]
		}
		if c == nil || c.Content == "" && c.Width != 0 {
			s.buf = append(s.buf, ' ')
			x++
			if c != nil {
				x += max(1, c.Width) - 1
			}
			continue
		}
		if c.Content == "" {
			x++ // the second half of a wide character
			continue
		}
		switch {
		case !s.fold:
			s.buf = append(s.buf, c.Content...)
		case len(c.Content) == 1:
			b := c.Content[0]
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			s.buf = append(s.buf, b)
		default:
			s.buf = append(s.buf, strings.ToLower(c.Content)...)
		}
		x += max(1, c.Width)
	}
}
