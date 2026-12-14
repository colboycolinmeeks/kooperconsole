// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"fmt"
	"image"
	"image/color"

	tea "charm.land/bubbletea/v2"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// kc's list windows (history, folders, jump, scripts, layouts, themes)
// and its menu are drawn here as the app's own panels, rather than as text
// in the terminal: a title, a text field for the filter, rows to click,
// and the keys at the bottom. Typing still goes to kc, which filters and
// moves the selection; clicks, hovering and the wheel are handled here.

// panel is the open list window or menu, as drawn: where things are, for
// the mouse.
type panel struct {
	tag, scrim int
	r          image.Rectangle
	hits       []panelHit
	hover      int // the hit under the mouse, or -1
	scroll     float32
	list       bool // the list window (else the menu)
	rowH       int
}

// panelHit is something to click: a list item, or a menu action.
type panelHit struct {
	r    image.Rectangle
	item int    // the list item
	key  string // the menu action
}

// panelMetrics are the sizes the panels are drawn with.
type panelMetrics struct {
	pad, radius, titleH, fieldH, rowH, footH int
	px                                       fixed.Int26_6 // the panels' own text
}

func (g *win) panelMetrics(gtx layout.Context) panelMetrics {
	px := fixed.I(gtx.Sp(unit.Sp(13)))
	return panelMetrics{
		pad: gtx.Dp(14), radius: gtx.Dp(10), titleH: gtx.Dp(34),
		fieldH: max(g.m.h+gtx.Dp(12), gtx.Dp(32)), rowH: max(g.m.h+gtx.Dp(8), gtx.Dp(26)),
		footH: gtx.Dp(30), px: px,
	}
}

// listRowsFit is how many rows of a list window fit in the window.
func (g *win) listRowsFit(gtx layout.Context, size image.Point) int {
	pm := g.panelMetrics(gtx)
	top := g.grid.Min.Y + g.m.h + gtx.Dp(10)
	avail := size.Y - top - gtx.Dp(16) - (pm.titleH + pm.fieldH + pm.footH + pm.pad + gtx.Dp(14))
	return max(3, min(20, avail/pm.rowH))
}

// drawList draws the list window.
func (g *win) drawList(gtx layout.Context, lw *ui.ListWindow, p palette, size image.Point) {
	ops := gtx.Ops
	pm := g.panelMetrics(gtx)
	sans := uiFont()
	bold := sans
	bold.Weight = font.Bold
	pn := g.openPanel(true)
	pn.rowH = pm.rowH

	n := max(1, len(lw.Items))
	w := min(g.grid.Dx()-gtx.Dp(32), gtx.Dp(820))
	w = max(w, min(g.grid.Dx(), gtx.Dp(300)))
	h := pm.pad + pm.titleH + pm.fieldH + gtx.Dp(8) + n*pm.rowH + gtx.Dp(6) + pm.footH
	x := g.grid.Min.X + (g.grid.Dx()-w)/2
	y := g.grid.Min.Y + g.m.h + gtx.Dp(10)
	pn.r = image.Rect(x, y, x+w, y+h)
	g.drawPanelBox(gtx, pn.r, pm.radius, p)

	// The title.
	cx := x + pm.pad
	inner := w - 2*pm.pad
	g.drawText(ops, bold, pm.px, g.fit(bold, pm.px, lw.Title, inner), cx, y+pm.pad+pm.titleH/2, 0, p.header)
	yy := y + pm.pad + pm.titleH - gtx.Dp(6)

	// The filter, in a text field.
	field := image.Rect(cx, yy, x+w-pm.pad, yy+pm.fieldH)
	fillRound(ops, field.Inset(-1), gtx.Dp(7), mix(p.menuFG, p.menuBG, 0.55))
	fillRound(ops, field, gtx.Dp(6), mix(p.menuBG, p.paneBG, 0.5))
	base := field.Min.Y + (field.Dy()-g.m.h)/2 + g.m.base
	tx := field.Min.X + gtx.Dp(10)
	g.drawText(ops, bold, pm.px, "›", tx, base, 0, p.label)
	tx += g.textWidth(bold, pm.px, "› ")
	if lw.Filter == "" {
		g.drawText(ops, sans, pm.px, g.fit(sans, pm.px, lw.Placeholder, field.Max.X-tx-gtx.Dp(8)), tx+gtx.Dp(2), base, 0, p.dim)
	} else {
		cells := (field.Max.X - tx - gtx.Dp(10)) / max(1, g.m.w)
		shown := textutil.TruncLeft(lw.Filter, cells)
		g.drawText(ops, g.mono, g.m.px, shown, tx, base, g.m.w, p.menuFG)
		tx += textutil.Width(shown) * g.m.w
	}
	if g.focused {
		fill(ops, image.Rect(tx, field.Min.Y+(field.Dy()-g.m.h)/2, tx+max(1, gtx.Dp(2)), field.Min.Y+(field.Dy()+g.m.h)/2), p.label)
	}
	yy = field.Max.Y + gtx.Dp(8)

	// The rows.
	pn.hits = pn.hits[:0]
	if len(lw.Items) == 0 {
		g.drawText(ops, sans, pm.px, g.fit(sans, pm.px, lw.Message, inner), cx+gtx.Dp(8), yy+pm.rowH/2+int(pm.px.Round())*35/100, 0, p.dim)
	}
	for i, it := range lw.Items {
		r := image.Rect(x+gtx.Dp(6), yy, x+w-gtx.Dp(6), yy+pm.rowH)
		index := lw.First + i
		pn.hits = append(pn.hits, panelHit{r: r, item: index})
		fg, dim, folder := p.menuFG, p.dim, p.folder
		switch {
		case index == lw.Sel:
			fillRound(ops, r, gtx.Dp(6), p.menuSelBG)
			fg, dim, folder = p.menuSelFG, mix(p.menuSelFG, p.menuSelBG, 0.3), p.menuSelFG
		case len(pn.hits)-1 == pn.hover:
			fillRound(ops, r, gtx.Dp(6), mix(p.menuBG, p.menuSelBG, 0.25))
		}
		base := r.Min.Y + (r.Dy()-g.m.h)/2 + g.m.base
		tx := r.Min.X + pm.pad - gtx.Dp(6)
		if it.Icon != "" {
			ic := fg
			switch {
			case index == lw.Sel:
			case it.IconKind == 1:
				ic = p.good
			case it.IconKind == 2:
				ic = p.bad
			}
			if c, ok := nrgba(it.Swatch); ok {
				ic = c
			}
			g.drawText(ops, g.mono, g.m.px, it.Icon, tx, base, 0, ic)
		}
		tx += 2 * g.m.w
		right := ""
		rw := 0
		if it.Right != "" {
			right = it.Right
			room := r.Dx() - (tx - r.Min.X) - textutil.Width(it.Text)*g.m.w - 2*pm.pad
			maxR := max(r.Dx()/2, room) / max(1, g.m.w)
			if textutil.Width(right) > maxR {
				right = textutil.TruncLeft(right, maxR)
			}
			rw = g.textWidth(sans, pm.px, right)
			g.drawText(ops, sans, pm.px, right, r.Max.X-pm.pad+gtx.Dp(6)-rw, base, 0, dim)
		}
		cells := (r.Max.X - pm.pad - rw - gtx.Dp(12) - tx) / max(1, g.m.w)
		text := textutil.Truncate(it.Text, max(1, cells))
		c := fg
		if it.Folder {
			c = folder
		}
		g.drawText(ops, g.mono, g.m.px, text, tx, base, g.m.w, c)
		yy += pm.rowH
	}

	// The keys, and where in the list.
	yy = pn.r.Max.Y - pm.footH
	fill(ops, image.Rect(x+1, yy, x+w-1, yy+1), mix(p.menuFG, p.menuBG, 0.82))
	base = yy + pm.footH/2 + int(pm.px.Round())*35/100
	count := ""
	if lw.Total > len(lw.Items) {
		count = fmt.Sprintf("%d–%d of %d", lw.First+1, lw.First+len(lw.Items), lw.Total)
	}
	cw := g.textWidth(sans, pm.px, count)
	if count != "" {
		g.drawText(ops, sans, pm.px, count, x+w-pm.pad-cw, base, 0, p.dim)
	}
	g.drawKeys(ops, lw.Keys, cx, base, x+w-pm.pad-cw-gtx.Dp(12), pm.px, p)
}

// drawKeys draws keys and what they do, as many as fit before limit.
func (g *win) drawKeys(ops *op.Ops, keys [][2]string, x, base, limit int, px fixed.Int26_6, p palette) {
	sans := uiFont()
	bold := sans
	bold.Weight = font.Bold
	gap := g.textWidth(sans, px, "   ")
	for _, k := range keys {
		kw := g.textWidth(bold, px, k[0]+" ")
		dw := g.textWidth(sans, px, k[1])
		if x+kw+dw > limit {
			break
		}
		g.drawText(ops, bold, px, k[0], x, base, 0, p.label)
		g.drawText(ops, sans, px, k[1], x+kw, base, 0, p.dim)
		x += kw + dw + gap
	}
}

// drawKcMenu draws kc's menu: its groups side by side when they fit, each
// action with its key in a chip.
func (g *win) drawKcMenu(gtx layout.Context, mw *ui.MenuWindow, p palette, size image.Point) {
	ops := gtx.Ops
	pm := g.panelMetrics(gtx)
	sans := uiFont()
	bold := sans
	bold.Weight = font.Bold
	pn := g.openPanel(false)
	rowH := gtx.Dp(26)

	chipW := 0
	labelW := 0
	for _, gr := range mw.Groups {
		labelW = max(labelW, g.textWidth(bold, pm.px, gr.Title))
		for _, e := range gr.Entries {
			chipW = max(chipW, g.textWidth(sans, pm.px, e.Key))
			labelW = max(labelW, g.textWidth(sans, pm.px, e.Label))
		}
	}
	chipW += gtx.Dp(14)
	colW := chipW + gtx.Dp(10) + labelW + gtx.Dp(22)
	avail := size.X - gtx.Dp(40) - 2*pm.pad
	ncols := 4
	for ncols > 1 && ncols*colW > avail {
		ncols /= 2
	}
	// Put the groups in columns, in order, about as tall as each other.
	cols := make([][]ui.MenuGroup, ncols)
	total := 0
	for _, gr := range mw.Groups {
		total += len(gr.Entries) + 2
	}
	c, height := 0, 0
	for _, gr := range mw.Groups {
		if c < ncols-1 && height > 0 && height+len(gr.Entries)/2 >= total/ncols*(c+1) {
			c++
		}
		cols[c] = append(cols[c], gr)
		height += len(gr.Entries) + 2
	}
	tallest := 0
	for _, col := range cols {
		h := 0
		for i, gr := range col {
			if i > 0 {
				h += gtx.Dp(10)
			}
			h += rowH + len(gr.Entries)*rowH
		}
		tallest = max(tallest, h)
	}
	w := ncols*colW + 2*pm.pad
	h := pm.pad + pm.titleH + tallest + gtx.Dp(8) + pm.footH
	x := max(0, (size.X-w)/2)
	y := max(g.tabH/2, (size.Y-h)/2)
	pn.r = image.Rect(x, y, x+w, y+h)
	g.drawPanelBox(gtx, pn.r, pm.radius, p)

	g.drawText(ops, bold, pm.px, mw.Title, x+pm.pad, y+pm.pad+pm.titleH/2-gtx.Dp(4), 0, p.header)
	pn.hits = pn.hits[:0]
	for ci, col := range cols {
		cx := x + pm.pad + ci*colW
		yy := y + pm.pad + pm.titleH
		for gi, gr := range col {
			if gi > 0 {
				yy += gtx.Dp(10)
			}
			g.drawText(ops, bold, pm.px, gr.Title, cx+gtx.Dp(6), yy+rowH/2+int(pm.px.Round())*35/100, 0, p.label)
			yy += rowH
			for _, e := range gr.Entries {
				r := image.Rect(cx, yy, cx+colW-gtx.Dp(8), yy+rowH)
				fg := p.menuFG
				if e.Run {
					pn.hits = append(pn.hits, panelHit{r: r, key: e.Key})
					if len(pn.hits)-1 == pn.hover {
						fillRound(ops, r, gtx.Dp(6), p.menuSelBG)
						fg = p.menuSelFG
					}
				} else {
					fg = mix(p.menuFG, p.menuBG, 0.25)
				}
				chip := image.Rect(r.Min.X+gtx.Dp(4), r.Min.Y+gtx.Dp(3), r.Min.X+gtx.Dp(4)+chipW, r.Max.Y-gtx.Dp(3))
				fillRound(ops, chip, gtx.Dp(5), mix(p.menuBG, p.menuFG, 0.14))
				base := r.Min.Y + rowH/2 + int(pm.px.Round())*35/100
				kw := g.textWidth(sans, pm.px, e.Key)
				g.drawText(ops, sans, pm.px, e.Key, chip.Min.X+(chip.Dx()-kw)/2, base, 0, fg)
				g.drawText(ops, sans, pm.px, g.fit(sans, pm.px, e.Label, r.Max.X-chip.Max.X-gtx.Dp(14)), chip.Max.X+gtx.Dp(10), base, 0, fg)
				yy += rowH
			}
		}
	}
	yy := pn.r.Max.Y - pm.footH
	fill(ops, image.Rect(x+1, yy, x+w-1, yy+1), mix(p.menuFG, p.menuBG, 0.82))
	note, c2 := mw.Note, p.dim
	if mw.Miss != "" {
		note, c2 = mw.Miss+" · esc closes", p.warn
	}
	g.drawText(ops, sans, pm.px, g.fit(sans, pm.px, note, w-2*pm.pad), x+pm.pad, yy+pm.footH/2+int(pm.px.Round())*35/100, 0, c2)
}

// openPanel is the panel's state, kept while the same kind stays open.
func (g *win) openPanel(list bool) *panel {
	if g.panel == nil || g.panel.list != list {
		g.panel = &panel{hover: -1, list: list}
	}
	return g.panel
}

// drawPanelBox draws a panel's shadow, border and background.
func (g *win) drawPanelBox(gtx layout.Context, r image.Rectangle, radius int, p palette) {
	ops := gtx.Ops
	for i, a := range []float32{0.18, 0.12, 0.06} {
		sh := r.Add(image.Pt(0, gtx.Dp(2)+i*gtx.Dp(2))).Inset(-1 - i*gtx.Dp(2))
		fillRound(ops, sh, radius+i*gtx.Dp(2), color.NRGBA{A: uint8(a * 255)})
	}
	fillRound(ops, r.Inset(-1), radius+1, mix(p.border, p.menuBG, 0.35))
	fillRound(ops, r, radius, p.menuBG)
}

// handlePanel handles the mouse on the open list window or menu: hover
// highlights, a click runs, the wheel moves through the list, a click
// outside closes it.
func (g *win) handlePanel(gtx layout.Context) {
	pn := g.panel
	if pn == nil {
		return
	}
	for {
		ev, ok := gtx.Event(
			pointer.Filter{Target: &pn.tag, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Leave | pointer.Scroll,
				ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
			pointer.Filter{Target: &pn.scrim, Kinds: pointer.Press | pointer.Release},
		)
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pt := e.Position.Round()
		hit := -1
		for i, h := range pn.hits {
			if pt.In(h.r) {
				hit = i
			}
		}
		switch e.Kind {
		case pointer.Release:
			// Taken so the mouse isn't left held by a panel a press closed.
		case pointer.Move, pointer.Leave:
			if e.Kind == pointer.Leave {
				hit = -1
			}
			if hit != pn.hover {
				pn.hover = hit
				g.invalidate()
			}
		case pointer.Scroll:
			if !pn.list {
				continue
			}
			pn.scroll += e.Scroll.Y
			step := float32(max(1, pn.rowH))
			for pn.scroll >= step || pn.scroll <= -step {
				d := 1
				if pn.scroll < 0 {
					d = -1
				}
				pn.scroll -= float32(d) * step
				g.do(func(e *ui.Engine) tea.Cmd { e.ListScroll(d); return nil })
			}
		case pointer.Press:
			if !pt.In(pn.r) {
				g.panel = nil
				g.do(func(e *ui.Engine) tea.Cmd { e.CloseWindow(); return nil })
				return
			}
			if hit < 0 || e.Buttons != pointer.ButtonPrimary {
				continue
			}
			h := pn.hits[hit]
			pn.hover = -1
			if pn.list {
				g.do(func(e *ui.Engine) tea.Cmd { return e.ListActivate(h.item) })
			} else {
				g.do(func(e *ui.Engine) tea.Cmd { return e.Run(h.key) })
			}
			return
		}
	}
}

// listenPanel takes the mouse for the open panel: over it, and (to close
// it) everywhere else.
func (g *win) listenPanel(gtx layout.Context, size image.Point) {
	pn := g.panel
	if pn == nil {
		return
	}
	ops := gtx.Ops
	sc := clip.Rect{Max: size}.Push(ops)
	pointer.CursorDefault.Add(ops)
	event.Op(ops, &pn.scrim)
	sc.Pop()
	pr := clip.Rect(pn.r).Push(ops)
	pointer.CursorPointer.Add(ops)
	event.Op(ops, &pn.tag)
	pr.Pop()
}
