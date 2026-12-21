// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"image/color"
	"strings"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// Point is a cell in the tab's whole text: Line counts from the oldest line
// of scrollback (0) through the screen, so a point stays on its text while
// new output scrolls the screen.
type Point struct{ Line, Col int }

// Before reports whether p comes before q in reading order.
func (p Point) Before(q Point) bool {
	return p.Line < q.Line || p.Line == q.Line && p.Col < q.Col
}

// Selection is a stretch of text from Start to End, inclusive, in reading
// order once normalised.
type Selection struct {
	Start, End Point
	Active     bool
}

// Norm returns s with Start before End.
func (s Selection) Norm() Selection {
	if s.End.Before(s.Start) {
		s.Start, s.End = s.End, s.Start
	}
	return s
}

// Contains reports whether the cell at p is selected.
func (s Selection) Contains(p Point) bool {
	if !s.Active {
		return false
	}
	n := s.Norm()
	return !p.Before(n.Start) && !n.End.Before(p)
}

// Look is how the pane is drawn: the theme's colours for text that has
// none of its own.
type Look struct {
	FG, BG color.Color // the default colours; nil keeps the host terminal's
	// Remap changes basic colours (0–15) used as text colour on the default
	// background, which may be hard to read on BG. nil leaves them alone.
	Remap map[int]color.Color
	// Match and Current mark what a search found, and the match being
	// looked at.
	Match, Current Mark
}

// Mark is how highlighted text is drawn: colours (nil keeps the text's
// own) and attributes and underline added to its style.
type Mark struct {
	FG, BG    color.Color
	Attrs     uint8
	Underline bool
}

func (mk Mark) apply(st *uv.Style) {
	if mk.FG != nil {
		st.Fg = mk.FG
	}
	if mk.BG != nil {
		st.Bg = mk.BG
	}
	st.Attrs |= mk.Attrs
	if mk.Underline {
		st.Underline = uv.UnderlineSingle
	}
}

// Highlights are the search matches to draw, and which is current (-1 for
// none).
type Highlights struct {
	Matches []Selection
	Current int
}

// Frame is the pane as the UI draws it: as text (Render,
// RenderHighlights) or as cells (RenderCells).
type Frame struct {
	Lines        []string  // exactly Rows lines, each exactly Cols cells, as text
	Cells        []uv.Line // or exactly Rows lines of Cols cells
	CursorX      int
	CursorY      int
	CursorHidden bool // hidden by the program, or scrolled off
	CursorShape  int  // 0 block, 1 underline, 2 bar
	CursorBlink  bool
	Scroll       int // lines scrolled back, after clamping
	Total        int // lines of scrollback + screen
}

// Render draws the screen, scrolled back by scroll lines, with sel
// highlighted.
func (t *Term) Render(look Look, scroll int, sel Selection) Frame {
	return t.RenderHighlights(look, scroll, sel, Highlights{Current: -1})
}

// RenderHighlights is Render, with search matches marked.
func (t *Term) RenderHighlights(look Look, scroll int, sel Selection, hl Highlights) Frame {
	var b strings.Builder
	return t.render(scroll, hl, look, false, func(f *Frame, y, line, w int, marks []lineMark) {
		b.Reset()
		t.renderLine(&b, line, w, look, sel, marks)
		f.Lines[y] = b.String()
	})
}

// RenderCells is RenderHighlights as cells, for a window that draws them
// itself: the same cells parsing RenderHighlights' text would give. The
// rows of reuse (an earlier frame's Cells), where they're the right width,
// are written over rather than made anew.
func (t *Term) RenderCells(look Look, scroll int, sel Selection, hl Highlights, reuse []uv.Line) Frame {
	return t.render(scroll, hl, look, true, func(f *Frame, y, line, w int, marks []lineMark) {
		// As uv.Line.Set would, on a new line written left to right: each
		// wide character's second half is a zero-width placeholder.
		var l uv.Line
		if y < len(reuse) && len(reuse[y]) == w {
			l = reuse[y]
		} else {
			l = uv.NewLine(w)
		}
		// Columns eachCell skips (half a wide character with no first
		// half) are blank, as on a new line, not what a reused one held.
		end := 0
		t.eachCell(line, w, look, sel, marks, func(x int, c *uv.Cell) {
			for ; end < x; end++ {
				l[end] = uv.EmptyCell
			}
			l[x] = *c
			for j := 1; j < c.Width && x+j < w; j++ {
				l[x+j] = uv.Cell{}
			}
			end = min(w, x+c.Width)
		})
		for ; end < w; end++ {
			l[end] = uv.EmptyCell
		}
		f.Cells[y] = l
	})
}

// render works out what's in view, scrolled back by scroll lines, and
// calls row for each row with the absolute line shown there and its
// highlights, to fill in the frame's Cells (cells) or Lines.
func (t *Term) render(scroll int, hl Highlights, look Look, cells bool, row func(f *Frame, y, line, w int, marks []lineMark)) Frame {
	t.mu.Lock()
	defer t.mu.Unlock()
	w, h := t.emu.Width(), t.emu.Height()
	sb := t.sbLen()
	scroll = max(0, min(scroll, sb))
	f := Frame{Scroll: scroll, Total: sb + h}
	if cells {
		f.Cells = make([]uv.Line, h)
	} else {
		f.Lines = make([]string, h)
	}
	first := sb - scroll // absolute line of the top row
	// The matches on each visible row.
	rows := make([][]lineMark, h)
	for i, m := range hl.Matches {
		if y := m.Start.Line - first; y >= 0 && y < h {
			mk := look.Match
			if i == hl.Current {
				mk = look.Current
			}
			rows[y] = append(rows[y], lineMark{m.Start.Col, m.End.Col, mk})
		}
	}
	for y := 0; y < h; y++ {
		row(&f, y, first+y, w, rows[y])
	}
	pos := t.emu.CursorPosition()
	f.CursorX, f.CursorY = pos.X, pos.Y+scroll
	f.CursorHidden = t.emu.CursorHidden() || f.CursorY >= h
	f.CursorShape = int(t.cursor.shape)
	f.CursorBlink = t.cursor.blink
	return f
}

// sbLen is the number of scrollback lines in view: none on the alternate
// screen, where full-screen programs draw.
func (t *Term) sbLen() int {
	if t.emu.IsAltScreen() {
		return 0
	}
	return t.emu.ScrollbackLen()
}

// cell returns the cell at column x of absolute line y, or nil.
func (t *Term) cell(x, y int) *uv.Cell {
	sb := t.sbLen()
	if y < sb {
		return t.emu.ScrollbackCellAt(x, y)
	}
	return t.emu.CellAt(x, y-sb)
}

// lineMark is a highlight on one line, from column From to To inclusive.
type lineMark struct {
	From, To int
	Mark     Mark
}

// eachCell calls put with each cell of absolute line `line`, w columns,
// as it's drawn: the look's colours, the marks and the selection applied,
// and a wide character the edge cuts in two drawn as a space. The second
// halves of wide characters are left out.
func (t *Term) eachCell(line, w int, look Look, sel Selection, marks []lineMark, put func(x int, c *uv.Cell)) {
	var out uv.Cell // one for the whole line: put gets a pointer to it
	for x := 0; x < w; {
		c := t.cell(x, line)
		out = uv.Cell{Content: " ", Width: 1}
		if c != nil {
			if c.Width == 0 && c.Content == "" {
				x++ // the second half of a wide character drawn before
				continue
			}
			if c.Content != "" {
				out.Content = c.Content
			}
			if c.Width > 1 {
				out.Width = c.Width
			}
			out.Style, out.Link = c.Style, c.Link
		}
		out.Style = look.apply(out.Style)
		for _, mk := range marks {
			if x >= mk.From && x <= mk.To {
				mk.Mark.apply(&out.Style)
			}
		}
		if sel.Contains(Point{line, x}) {
			out.Style.Attrs ^= uv.AttrReverse
		}
		if x+out.Width > w {
			out.Content, out.Width = " ", 1 // a wide character cut by the edge
		}
		put(x, &out)
		x += out.Width
	}
}

func (t *Term) renderLine(b *strings.Builder, line, w int, look Look, sel Selection, marks []lineMark) {
	b.WriteString(ansi.ResetStyle)
	var prev uv.Style
	var link uv.Link
	t.eachCell(line, w, look, sel, marks, func(_ int, c *uv.Cell) {
		if c.Link != link {
			b.WriteString(ansi.SetHyperlink(c.Link.URL, c.Link.Params))
			link = c.Link
		}
		if !c.Style.Equal(&prev) {
			b.WriteString(uv.StyleDiff(&prev, &c.Style))
			prev = c.Style
		}
		b.WriteString(c.Content)
	})
	if link.URL != "" {
		b.WriteString(ansi.ResetHyperlink())
	}
	b.WriteString(ansi.ResetStyle)
}

// apply gives a cell's style the look's default colours and remaps.
func (l Look) apply(st uv.Style) uv.Style {
	if st.Fg == nil {
		st.Fg = l.FG
	} else if st.Bg == nil && l.Remap != nil {
		if i, ok := basicIndex(st.Fg); ok {
			if c, ok := l.Remap[i]; ok {
				st.Fg = c
			}
		}
	}
	if st.Bg == nil {
		st.Bg = l.BG
	}
	return st
}

// basicIndex reports which of the 16 basic colours c is, if it is one.
func basicIndex(c color.Color) (int, bool) {
	switch v := c.(type) {
	case ansi.BasicColor:
		return int(v), true
	case ansi.IndexedColor:
		if v < 16 {
			return int(v), true
		}
	}
	return 0, false
}

// LineText returns absolute line y as plain text, without trailing spaces.
func (t *Term) LineText(y int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.lineText(y, 0, t.emu.Width()-1)
}

func (t *Term) lineText(y, from, to int) string {
	return strings.TrimRight(t.lineCells(y, from, to), " ")
}

// lineCells is the text of columns from to to of absolute line y, with its
// trailing spaces; t.mu must be held.
func (t *Term) lineCells(y, from, to int) string {
	var b strings.Builder
	for x := from; x <= to && x < t.emu.Width(); x++ {
		c := t.cell(x, y)
		switch {
		case c == nil:
			b.WriteByte(' ')
		case c.Width == 0 && c.Content == "":
		case c.Content == "":
			b.WriteByte(' ')
		default:
			b.WriteString(c.Content)
		}
	}
	return b.String()
}

// Text returns the selected text: lines joined with "\n", trailing spaces
// removed.
func (t *Term) Text(sel Selection) string {
	if !sel.Active {
		return ""
	}
	s := sel.Norm()
	t.mu.Lock()
	defer t.mu.Unlock()
	w := t.emu.Width()
	var lines []string
	for y := s.Start.Line; y <= s.End.Line; y++ {
		from, to := 0, w-1
		if y == s.Start.Line {
			from = s.Start.Col
		}
		if y == s.End.Line {
			to = s.End.Col
		}
		lines = append(lines, t.lineText(y, from, to))
	}
	return strings.Join(lines, "\n")
}

// TopLine is the absolute line shown at the top of the pane when scrolled
// back by scroll lines.
func (t *Term) TopLine(scroll int) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	sb := t.sbLen()
	return sb - max(0, min(scroll, sb))
}

// ScrollbackLines is how many lines can be scrolled back.
func (t *Term) ScrollbackLines() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.sbLen()
}

// CursorLine is the cursor's absolute line and column.
func (t *Term) CursorLine() Point {
	t.mu.Lock()
	defer t.mu.Unlock()
	p := t.emu.CursorPosition()
	return Point{Line: t.sbLen() + p.Y, Col: p.X}
}

// wordChars are the characters, besides letters and digits, that a
// double-click keeps in a word, so a path or URL is one word.
const wordChars = "/._-~:@%+=?&#,$!*"

// WordAt returns the selection of the word at p (double-click).
func (t *Term) WordAt(p Point) Selection {
	t.mu.Lock()
	defer t.mu.Unlock()
	isWord := func(x int) bool {
		c := t.cell(x, p.Line)
		if c == nil || c.Content == "" || c.Content == " " {
			return false
		}
		r := []rune(c.Content)[0]
		return r > 127 || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune(wordChars, r)
	}
	if !isWord(p.Col) {
		return Selection{Start: p, End: p, Active: true}
	}
	from, to := p.Col, p.Col
	for from > 0 && isWord(from-1) {
		from--
	}
	for to < t.emu.Width()-1 && isWord(to+1) {
		to++
	}
	return Selection{Start: Point{p.Line, from}, End: Point{p.Line, to}, Active: true}
}

// LineAt returns the selection of the whole line at p (triple-click).
func (t *Term) LineAt(p Point) Selection {
	t.mu.Lock()
	defer t.mu.Unlock()
	return Selection{Start: Point{p.Line, 0}, End: Point{p.Line, t.emu.Width() - 1}, Active: true}
}

// Screen returns the visible screen as plain text, for tests.
func (t *Term) Screen() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	var lines []string
	sb := t.sbLen()
	for y := 0; y < t.emu.Height(); y++ {
		lines = append(lines, t.lineText(sb+y, 0, t.emu.Width()-1))
	}
	return strings.Join(lines, "\n")
}

var _ = cvt.CursorBlock

// Search finds every place q occurs in the scrollback and on the screen,
// oldest first. It ignores case unless q has a capital letter in it, as
// less and vim's smartcase do. Matches don't run across lines.
func (t *Term) Search(q string) []Selection {
	if q == "" {
		return nil
	}
	fold := strings.ToLower(q) == q
	t.mu.Lock()
	defer t.mu.Unlock()
	var out []Selection
	for line := 0; line < t.sbLen()+t.emu.Height(); line++ {
		lt := t.indexLine(line, fold)
		for i := 0; i <= len(lt.text)-len(q); {
			j := strings.Index(lt.text[i:], q)
			if j < 0 {
				break
			}
			i += j
			out = append(out, lt.sel(line, i, i+len(q)))
			i += len(q)
		}
	}
	return out
}

// Find returns the stretches of lines first to last (absolute, inclusive)
// that find picks out of each line's text: it returns [start, end) byte
// offsets, as regexp's FindAllStringIndex does.
func (t *Term) Find(first, last int, find func(string) [][]int) []Selection {
	t.mu.Lock()
	defer t.mu.Unlock()
	first, last = max(0, first), min(last, t.sbLen()+t.emu.Height()-1)
	var out []Selection
	for line := first; line <= last; line++ {
		lt := t.indexLine(line, false)
		for _, r := range find(lt.text) {
			if r[1] > r[0] {
				out = append(out, lt.sel(line, r[0], r[1]))
			}
		}
	}
	return out
}

// indexedLine is a line's text, with the first and last column of the
// cell each byte came from.
type indexedLine struct {
	text     string
	from, to []int
}

func (l indexedLine) sel(line, start, end int) Selection {
	return Selection{Start: Point{line, l.from[start]}, End: Point{line, l.to[end-1]}, Active: true}
}

// indexLine reads absolute line y, lower-cased if fold. t.mu must be held.
func (t *Term) indexLine(y int, fold bool) indexedLine {
	var l indexedLine
	var b strings.Builder
	for x, w := 0, t.emu.Width(); x < w; {
		c := t.cell(x, y)
		content, width := " ", 1
		if c != nil {
			if c.Width == 0 && c.Content == "" {
				x++
				continue
			}
			if c.Content != "" {
				content = c.Content
			}
			width = max(1, c.Width)
		}
		if fold {
			content = strings.ToLower(content)
		}
		b.WriteString(content)
		for range len(content) {
			l.from = append(l.from, x)
			l.to = append(l.to, x+width-1)
		}
		x += width
	}
	l.text = b.String()
	return l
}
