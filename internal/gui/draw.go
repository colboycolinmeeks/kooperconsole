// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"image"
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	uv "github.com/charmbracelet/ultraviolet"
	"golang.org/x/image/math/fixed"

	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// metrics is the grid's cell: its size in pixels, and the baseline's
// height in it, for the terminal font at its size and the screen's scale.
type metrics struct {
	px   fixed.Int26_6 // the font's size in pixels
	w, h int
	base int
}

// measure works out the cell size when the font, its size or the
// screen's scale changes.
func (g *win) measure(gtx layout.Context) {
	px := fixed.I(gtx.Sp(unit.Sp(g.fontSize)))
	if px == g.m.px {
		return
	}
	g.shaper.LayoutString(text.Parameters{Font: g.mono, PxPerEm: px, MaxWidth: 1 << 24}, "M")
	gl, _ := g.shaper.NextGlyph()
	for _, ok := g.shaper.NextGlyph(); ok; _, ok = g.shaper.NextGlyph() {
	}
	asc, desc := gl.Ascent.Ceil(), gl.Descent.Ceil()
	gap := max(1, (asc+desc)/10) // a little air between lines
	g.m = metrics{px: px, w: max(1, gl.Advance.Round()), h: asc + desc + gap, base: asc + gap/2}
}

// palette is the window's colours, from kc's theme.
type palette struct {
	paneFG, paneBG       color.NRGBA
	stripBG, stripFG     color.NRGBA
	stripDim             color.NRGBA
	activeBG, activeFG   color.NRGBA
	tabBG, hoverBG       color.NRGBA // a tab that isn't current; under the mouse
	warn, good, bad      color.NRGBA
	menuBG, menuFG       color.NRGBA
	menuSelBG, menuSelFG color.NRGBA
	border               color.NRGBA
	header, label, dim   color.NRGBA // in kc's windows: titles, keys, hints
	folder               color.NRGBA
}

func nrgba(c color.Color) (color.NRGBA, bool) {
	if c == nil {
		return color.NRGBA{}, false
	}
	if _, none := c.(lipgloss.NoColor); none {
		return color.NRGBA{}, false
	}
	return color.NRGBAModel.Convert(c).(color.NRGBA), true
}

// colours resolves a style's colours against defaults, reverse video
// included.
func colours(st lipgloss.Style, fg, bg color.NRGBA) (color.NRGBA, color.NRGBA) {
	if c, ok := nrgba(st.GetForeground()); ok {
		fg = c
	}
	if c, ok := nrgba(st.GetBackground()); ok {
		bg = c
	}
	if st.GetReverse() {
		fg, bg = bg, fg
	}
	return fg, bg
}

func paletteFor(th ui.Theme) palette {
	var p palette
	p.paneFG, p.paneBG = color.NRGBA{0xe6, 0xe6, 0xe6, 0xff}, color.NRGBA{0x1d, 0x1f, 0x21, 0xff}
	if c, ok := nrgba(th.Pane.FG); ok {
		p.paneFG = c
	}
	if c, ok := nrgba(th.Pane.BG); ok {
		p.paneBG = c
	}
	if th.Name == "bw" {
		// A terminal's own colours, in a window: black on white.
		p.paneFG, p.paneBG = color.NRGBA{0, 0, 0, 0xff}, color.NRGBA{0xff, 0xff, 0xff, 0xff}
	}
	p.stripFG, p.stripBG = colours(th.Bar, p.paneFG, p.paneBG)
	p.stripDim = mix(p.stripFG, p.stripBG, 0.3)
	// The current tab takes the pane's colours: it opens onto the terminal
	// below it.
	p.activeFG, p.activeBG = p.paneFG, p.paneBG
	// The other tabs are a step of the way to the current one, so each
	// has edges of its own on the strip.
	p.tabBG = mix(p.stripBG, p.activeBG, 0.2)
	p.hoverBG = mix(p.stripBG, p.activeBG, 0.4)
	p.warn, _ = colours(th.Warn, p.paneFG, p.paneBG)
	p.good, _ = colours(th.Good, p.paneFG, p.paneBG)
	p.bad, _ = colours(th.Error, p.paneFG, p.paneBG)
	p.menuFG, p.menuBG = colours(th.Body, p.paneFG, p.paneBG)
	p.menuSelFG, p.menuSelBG = colours(th.Selected, p.paneBG, p.paneFG)
	if near := func(a, b color.NRGBA) bool {
		d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
		return d(a.R, b.R)+d(a.G, b.G)+d(a.B, b.B) < 30
	}; near(p.menuSelBG, p.menuBG) {
		p.menuSelFG, p.menuSelBG = p.menuBG, p.menuFG // a selection that shows (bw)
	}
	p.border, _ = colours(th.Border, p.paneFG, p.paneBG)
	p.header, _ = colours(th.Header, p.menuFG, p.menuBG)
	p.label, _ = colours(th.Label, p.menuFG, p.menuBG)
	p.folder, _ = colours(th.Folder, p.menuFG, p.menuBG)
	p.dim = mix(p.menuFG, p.menuBG, 0.42)
	return p
}

// mix is a, moved part of the way towards b.
func mix(a, b color.NRGBA, part float32) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(float32(x)*(1-part) + float32(y)*part) }
	return color.NRGBA{f(a.R, b.R), f(a.G, b.G), f(a.B, b.B), 0xff}
}

func fill(ops *op.Ops, r image.Rectangle, c color.NRGBA) {
	if r.Empty() {
		return
	}
	paint.FillShape(ops, c, clip.Rect(r).Op())
}

func fillRound(ops *op.Ops, r image.Rectangle, radius int, c color.NRGBA) {
	paint.FillShape(ops, c, clip.UniformRRect(r, radius).Op(ops))
}

// textWidth is how wide s is in font f at size px.
func (g *win) textWidth(f font.Font, px fixed.Int26_6, s string) int {
	g.shaper.LayoutString(text.Parameters{Font: f, PxPerEm: px, MaxWidth: 1 << 24}, s)
	var w fixed.Int26_6
	for gl, ok := g.shaper.NextGlyph(); ok; gl, ok = g.shaper.NextGlyph() {
		w += gl.Advance
	}
	return w.Round()
}

// drawText draws s with its baseline starting at (x, y). With cell > 0,
// each glyph is put in its own cell of that width, as on the grid.
func (g *win) drawText(ops *op.Ops, f font.Font, px fixed.Int26_6, s string, x, y, cell int, c color.NRGBA) {
	g.shaper.LayoutString(text.Parameters{Font: f, PxPerEm: px, MaxWidth: 1 << 24}, s)
	var gs []text.Glyph
	for gl, ok := g.shaper.NextGlyph(); ok; gl, ok = g.shaper.NextGlyph() {
		gs = append(gs, gl)
	}
	if len(gs) == 0 {
		return
	}
	if cell > 0 {
		placeInCells(gs, cell)
	}
	g.paintGlyphs(ops, gs, x, y, c)
}

// paintGlyphs draws shaped glyphs with their origin at (x, y): outlines in
// colour c, bitmaps (colour emoji) as they are.
func (g *win) paintGlyphs(ops *op.Ops, gs []text.Glyph, x, y int, c color.NRGBA) {
	t := op.Offset(image.Pt(x, y)).Push(ops)
	path := g.shaper.Shape(gs)
	outline := clip.Outline{Path: path}.Op().Push(ops)
	paint.ColorOp{Color: c}.Add(ops)
	paint.PaintOp{}.Add(ops)
	outline.Pop()
	if call := g.shaper.Bitmaps(gs); call != (op.CallOp{}) {
		call.Add(ops)
	}
	t.Pop()
}

// placeInCells puts each glyph cluster in the cell of its first character,
// one character a cell, so a run's glyphs keep to the grid however the
// font's advances round. A ligature (one glyph for "->") starts at its
// first character's cell; glyphs within a cluster keep their offsets.
func placeInCells(gs []text.Glyph, cell int) {
	x0 := gs[0].X
	chars, start := 0, 0
	for i := range gs {
		if gs[i].Flags&text.FlagClusterBreak == 0 && i < len(gs)-1 {
			continue
		}
		base := gs[start].X
		for j := start; j <= i; j++ {
			gs[j].X = x0 + fixed.I(chars*cell) + (gs[j].X - base)
		}
		chars += max(1, int(gs[i].Runes))
		start = i + 1
	}
}

// drawEmoji draws a wide character (an emoji) to fill its cells, r,
// centred: a colour emoji's bitmap otherwise sits where the emoji font's
// own ascent puts it, above the row.
func (g *win) drawEmoji(ops *op.Ops, f font.Font, s string, r image.Rectangle, c color.NRGBA) {
	shape := func(px fixed.Int26_6) []text.Glyph {
		g.shaper.LayoutString(text.Parameters{Font: f, PxPerEm: px, MaxWidth: 1 << 24}, s)
		var gs []text.Glyph
		for gl, ok := g.shaper.NextGlyph(); ok; gl, ok = g.shaper.NextGlyph() {
			gs = append(gs, gl)
		}
		return gs
	}
	px := g.m.px
	gs := shape(px)
	if len(gs) == 0 {
		return
	}
	bounds := func(gs []text.Glyph) (minX, minY, maxX, maxY fixed.Int26_6) {
		minX, minY, maxX, maxY = 1<<30, 1<<30, -1<<30, -1<<30
		for _, gl := range gs {
			x := gl.X - gs[0].X
			minX, maxX = min(minX, x+gl.Bounds.Min.X), max(maxX, x+gl.Bounds.Max.X)
			minY, maxY = min(minY, gl.Bounds.Min.Y), max(maxY, gl.Bounds.Max.Y)
		}
		return
	}
	x0, y0, x1, y1 := bounds(gs)
	w, h := (x1 - x0).Ceil(), (y1 - y0).Ceil()
	if w <= 0 || h <= 0 {
		return
	}
	// Scale to fit the cells, leaving a pixel of air.
	scale := min(float64(r.Dx()-1)/float64(w), float64(r.Dy()-1)/float64(h), 1.25)
	if scale != 1 {
		px = fixed.Int26_6(float64(px) * scale)
		gs = shape(px)
		x0, y0, x1, y1 = bounds(gs)
	}
	ox := r.Min.X + (r.Dx()-(x1-x0).Round())/2 - x0.Round()
	oy := r.Min.Y + (r.Dy()-(y1-y0).Round())/2 - y0.Round()
	g.paintGlyphs(ops, gs, ox, oy, c)
}

// isEmoji says whether a wide cell holds an emoji, to draw as a picture.
func isEmoji(s string) bool {
	for _, r := range s {
		switch {
		case r == 0xFE0F, r == 0x200D, r >= 0x1F000 && r <= 0x1FAFF, r >= 0x2600 && r <= 0x27BF, r >= 0x1F1E6 && r <= 0x1F1FF:
			return true
		}
	}
	return false
}

// cellColours are a cell's text and background colours.
func cellColours(st uv.Style, p palette) (color.NRGBA, color.NRGBA) {
	fg, bg := p.paneFG, p.paneBG
	if c, ok := nrgba(st.Fg); ok {
		fg = c
	}
	if c, ok := nrgba(st.Bg); ok {
		bg = c
	}
	if st.Attrs&uv.AttrReverse != 0 {
		fg, bg = bg, fg
	}
	if st.Attrs&uv.AttrFaint != 0 {
		fg = mix(fg, bg, 0.4)
	}
	return fg, bg
}

func (g *win) cellFont(st uv.Style) font.Font {
	f := g.mono
	if st.Attrs&uv.AttrBold != 0 {
		f.Weight = font.Bold
	}
	if st.Attrs&uv.AttrItalic != 0 {
		f.Style = font.Italic
	}
	return f
}

// drawGrid draws kc's screen: the tab's terminal, the location line and
// the footer, as text on the grid. A line drawn as a bar (with its own
// background) reaches the window's edges. Rows are kept drawn between
// frames (rowCache): only those whose cells changed are shaped again.
func (g *win) drawGrid(gtx layout.Context, scr ui.Screen, p palette, size image.Point) {
	ops := gtx.Ops
	g.cache.begin(rowEnv{m: g.m, pal: p, cols: g.cols, width: size.X, left: g.grid.Min.X, mono: g.mono, ligatures: g.ligatures})
	buf := &uv.Buffer{Lines: make([]uv.Line, g.rows)}
	for y := 0; y < g.rows; y++ {
		var cells uv.Line
		if y < len(scr.Lines) {
			cells = scr.Lines[y]
		}
		if len(cells) != g.cols {
			l := uv.NewLine(g.cols)
			copy(l, cells)
			cells = l
		}
		top := g.grid.Min.Y + y*g.m.h
		h := g.m.h
		if y == g.rows-1 {
			h = size.Y - top
		}
		call := g.cache.get(cells, h, func(ops *op.Ops) { g.drawRow(ops, cells, h, p, size.X) })
		buf.Lines[y] = cells
		t := op.Offset(image.Pt(0, top)).Push(ops)
		call.Add(ops)
		t.Pop()
	}
	g.cache.end()
	g.buf = buf
	g.hover = nil
	if mg := &g.mouse; mg.over && mg.pressed == 0 && mg.mods.Contain(linkMod()) {
		g.hover = linkAt(buf, mg.at)
	}
	g.drawLink(ops, buf, p)
	g.drawCursor(gtx, scr.Cursor, buf, p)
	g.drawLinkTip(ops, p, size)
}

// drawRow draws one row of cells with its top at 0, h pixels high, in a
// window width pixels wide: backgrounds first, then text, in runs of the
// same style.
func (g *win) drawRow(ops *op.Ops, cells uv.Line, h int, p palette, width int) {
	cw, ch := g.m.w, g.m.h
	at := func(x int) *uv.Cell {
		if x < 0 || x >= len(cells) {
			return nil
		}
		return &cells[x]
	}
	if c := at(0); c != nil {
		if _, bg := cellColours(c.Style, p); bg != p.paneBG {
			fill(ops, image.Rect(0, 0, width, h), bg)
		}
	}
	for x := 0; x < g.cols; {
		c := at(x)
		if c == nil {
			x++
			continue
		}
		w := max(1, c.Width)
		if _, bg := cellColours(c.Style, p); bg != p.paneBG {
			r := image.Rect(g.grid.Min.X+x*cw, 0, g.grid.Min.X+(x+w)*cw, ch)
			if x == 0 {
				r.Min.X = 0
			}
			if x+w >= g.cols {
				r.Max.X = width
			}
			fill(ops, r, bg)
		}
		x += w
	}
	for x := 0; x < g.cols; {
		c := at(x)
		if c == nil || c.Content == "" || c.Content == " " || c.Style.Attrs&uv.AttrConceal != 0 {
			if c != nil {
				g.decorate(ops, c, x, 0, p)
			}
			x++
			continue
		}
		fg, _ := cellColours(c.Style, p)
		cellR := image.Rect(g.grid.Min.X+x*cw, 0, g.grid.Min.X+(x+max(1, c.Width))*cw, ch)
		if drawBox(ops, c.Content, cellR, fg) {
			x += max(1, c.Width)
			continue
		}
		if (c.Width > 1 || strings.ContainsRune(c.Content, 0xFE0F)) && isEmoji(c.Content) {
			ef := g.cellFont(c.Style)
			ef.Typeface = font.Typeface(emojiFont()) + ", " + ef.Typeface
			g.drawEmoji(ops, ef, c.Content, cellR, fg)
			g.decorate(ops, c, x, 0, p)
			x += max(1, c.Width)
			continue
		}
		// A run of plain ASCII in one style is shaped at once, so a
		// font's ligatures can join it; without ligatures, each
		// character alone.
		run := c.Content
		end := x + max(1, c.Width)
		if len(c.Content) == 1 && c.Width == 1 && g.ligatures {
			for end < g.cols {
				n := at(end)
				if n == nil || len(n.Content) != 1 || n.Width != 1 || !n.Style.Equal(&c.Style) {
					break
				}
				run += n.Content
				end++
			}
		}
		cell := 0
		if len(c.Content) == 1 {
			cell = cw
		}
		g.drawText(ops, g.cellFont(c.Style), g.m.px, run, g.grid.Min.X+x*cw, g.m.base, cell, fg)
		for i := x; i < end; i++ {
			if d := at(i); d != nil {
				g.decorate(ops, d, i, 0, p)
			}
		}
		x = end
	}
}

// drawLinkTip shows where the link under the mouse goes, at the bottom
// of the terminal as a browser does: a program's link (OSC 8) can say
// one thing and go to another.
func (g *win) drawLinkTip(ops *op.Ops, p palette, size image.Point) {
	if g.hover == nil || g.rows < 4 {
		return
	}
	s := g.hover.url
	if fit := max(8, (size.X-4*g.m.w)/max(1, g.m.w)); len([]rune(s)) > fit {
		r := []rune(s)
		half := (fit - 1) / 2
		s = string(r[:half]) + "…" + string(r[len(r)-(fit-1-half):])
	}
	// Just above the location line, or at the top when the link is there.
	row := g.rows - 3
	if g.hover.end.Y >= row {
		row = 0
	}
	top := g.grid.Min.Y + row*g.m.h
	w := g.textWidth(g.mono, g.m.px, s)
	pad := g.m.w / 2
	box := image.Rect(g.grid.Min.X, top, g.grid.Min.X+w+2*pad, top+g.m.h)
	fill(ops, box.Inset(-1), p.border)
	fill(ops, box, p.menuBG)
	g.drawText(ops, g.mono, g.m.px, s, box.Min.X+pad, top+g.m.base, 0, p.menuFG)
}

// drawLink underlines the link under the mouse, while ⌘ (ctrl) is held,
// to show a click will open it.
func (g *win) drawLink(ops *op.Ops, buf *uv.Buffer, p palette) {
	if g.hover == nil {
		return
	}
	thick := max(1, g.m.h/16)
	for _, r := range g.hover.rows(g.cols) {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := buf.CellAt(x, r.Min.Y)
			if c == nil {
				continue
			}
			fg, _ := cellColours(c.Style, p)
			left := g.grid.Min.X + x*g.m.w
			at := g.grid.Min.Y + r.Min.Y*g.m.h + g.m.base + thick + 1
			fill(ops, image.Rect(left, at, left+g.m.w, at+thick), fg)
		}
	}
}

// decorate draws a cell's underline and strikethrough, in a row whose
// top is at top.
func (g *win) decorate(ops *op.Ops, c *uv.Cell, x, top int, p palette) {
	if c.Style.Underline == uv.UnderlineNone && c.Style.Attrs&uv.AttrStrikethrough == 0 {
		return
	}
	fg, _ := cellColours(c.Style, p)
	left := g.grid.Min.X + x*g.m.w
	right := left + max(1, c.Width)*g.m.w
	thick := max(1, g.m.h/16)
	if c.Style.Underline != uv.UnderlineNone {
		uc := fg
		if col, ok := nrgba(c.Style.UnderlineColor); ok {
			uc = col
		}
		at := top + g.m.base + thick + 1
		fill(ops, image.Rect(left, at, right, at+thick), uc)
	}
	if c.Style.Attrs&uv.AttrStrikethrough != 0 {
		at := top + g.m.base - g.m.base/3
		fill(ops, image.Rect(left, at, right, at+thick), fg)
	}
}

// drawCursor draws the terminal's cursor where kc's screen puts it.
func (g *win) drawCursor(gtx layout.Context, cur *tea.Cursor, buf *uv.Buffer, p palette) {
	if cur == nil || cur.X < 0 || cur.Y < 0 || cur.X >= g.cols || cur.Y >= g.rows {
		return
	}
	ops := gtx.Ops
	c := buf.CellAt(cur.X, cur.Y)
	w := 1
	if c != nil && c.Width > 1 {
		w = c.Width
	}
	fg, bg := p.paneFG, p.paneBG
	if c != nil {
		fg, bg = cellColours(c.Style, p)
	}
	r := image.Rectangle{Min: image.Pt(g.grid.Min.X+cur.X*g.m.w, g.grid.Min.Y+cur.Y*g.m.h)}
	r.Max = r.Min.Add(image.Pt(w*g.m.w, g.m.h))
	thick := max(1, gtx.Dp(2))
	switch {
	case !g.focused:
		fill(ops, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1), fg)
		fill(ops, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y), fg)
		fill(ops, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y), fg)
		fill(ops, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), fg)
	case cur.Shape == tea.CursorBar:
		fill(ops, image.Rect(r.Min.X, r.Min.Y, r.Min.X+thick, r.Max.Y), fg)
	case cur.Shape == tea.CursorUnderline:
		fill(ops, image.Rect(r.Min.X, r.Max.Y-thick, r.Max.X, r.Max.Y), fg)
	default:
		fill(ops, r, fg)
		if c != nil && c.Content != "" && c.Content != " " {
			g.drawText(ops, g.cellFont(c.Style), g.m.px, c.Content, r.Min.X, r.Min.Y+g.m.base, 0, bg)
		}
	}
}
