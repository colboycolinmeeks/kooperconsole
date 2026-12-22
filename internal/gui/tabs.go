// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"image"
	"image/color"
	"runtime"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// uiFont is the typeface for the tab strip and menus: the system's own
// where Gio can find it, else Go's.
func uiFont() font.Font {
	switch runtime.GOOS {
	case "darwin":
		return font.Font{Typeface: "Helvetica Neue, Helvetica, Arial, Go"}
	case "windows":
		return font.Font{Typeface: "Segoe UI, Arial, Go"}
	}
	return font.Font{Typeface: "Cantarell, Noto Sans, DejaVu Sans, Go"}
}

// tabBox is where a tab is in the strip.
type tabBox struct {
	r, close image.Rectangle // close is empty when the tab can't be closed (pinned)
	pinned   bool
}

// strip is the tab strip's layout from the last frame, and the mouse
// over it.
type strip struct {
	tag        int
	boxes      []tabBox
	plus       image.Rectangle
	hover      int // the tab under the mouse, or -1
	hoverClose bool
	drag       int // the tab being dragged, or -1
	dragID     string
	lastClick  time.Duration
	lastTab    int
	pressed    pointer.Buttons
}

const doubleClick = 400 * time.Millisecond

func (g *win) uiPx(gtx layout.Context) fixed.Int26_6 { return fixed.I(gtx.Sp(unit.Sp(13))) }

// drawStrip draws the tabs: each with its name, ◆ when pinned, its state
// icon and, on the current one or under the mouse, × to close it; then +
// for a new tab. The current tab takes the colour of the terminal below
// it, so they read as one.
func (g *win) drawStrip(gtx layout.Context, tabs []ui.TabInfo, p palette, width int) {
	ops := gtx.Ops
	s := &g.strip
	fill(ops, image.Rect(0, 0, width, g.tabH), p.stripBG)
	px := g.uiPx(gtx)
	sans := uiFont()
	pad, gap := gtx.Dp(12), gtx.Dp(3)
	closeW := gtx.Dp(18)
	top := gtx.Dp(6)
	left := gtx.Dp(8)
	plusW := gtx.Dp(34)
	avail := width - left - plusW - gtx.Dp(8)

	// Natural widths, then shrink to fit.
	widths := make([]int, len(tabs))
	total := 0
	for i, t := range tabs {
		w := pad*2 + g.textWidth(sans, px, t.Label) + closeW
		if t.Pinned {
			w += g.textWidth(sans, px, "◆ ")
		}
		if t.Icon != "" {
			w += g.textWidth(sans, px, " "+t.Icon)
		}
		widths[i] = max(gtx.Dp(90), min(gtx.Dp(240), w))
		total += widths[i] + gap
	}
	if total > avail && len(tabs) > 0 {
		each := max(gtx.Dp(44), avail/len(tabs)-gap)
		for i := range widths {
			widths[i] = min(widths[i], each)
		}
	}

	s.boxes = s.boxes[:0]
	x := left
	baseline := top + (g.tabH-top)/2 + g.textWidth(sans, px, "")/2 + int(px.Round())*3/10
	for i, t := range tabs {
		r := image.Rect(x, top, x+widths[i], g.tabH)
		box := tabBox{r: r, pinned: t.Pinned}
		radius := gtx.Dp(7)
		fg, bg := p.stripFG, p.tabBG
		switch {
		case t.Active:
			fg, bg = p.activeFG, p.activeBG
		case i == s.hover:
			bg = p.hoverBG
		}
		// A coloured tab is filled with its colour: in full when it's the
		// current one, a little quieter otherwise, so the current tab
		// still stands out.
		if tc, ok := nrgba(t.Colour); ok {
			switch {
			case t.Active:
				bg = tc
			case i == s.hover:
				bg = mix(tc, p.stripBG, 0.15)
			default:
				bg = mix(tc, p.stripBG, 0.3)
			}
			fg = textOn(bg)
		}
		if t.Active {
			// The current tab opens onto the terminal below it.
			paint.FillShape(ops, bg, clip.RRect{Rect: r, NW: radius, NE: radius}.Op(ops))
		} else {
			// The others stop short of it.
			fr := r
			fr.Max.Y -= gtx.Dp(3)
			paint.FillShape(ops, bg, clip.RRect{Rect: fr, NW: radius, NE: radius, SW: radius / 2, SE: radius / 2}.Op(ops))
		}
		showClose := !t.Pinned && (t.Active || i == s.hover) && widths[i] >= gtx.Dp(70)
		tx := r.Min.X + pad
		right := r.Max.X - pad
		if showClose || !t.Pinned {
			right -= closeW
		}
		if t.Pinned {
			g.drawText(ops, sans, px, "◆", tx, baseline, 0, fg)
			tx += g.textWidth(sans, px, "◆ ")
		}
		icon := t.Icon
		if t.Recording {
			icon = "⏺ " + icon
		}
		iconW := 0
		if icon != "" {
			iconW = g.textWidth(sans, px, " "+icon)
		}
		label := g.fit(sans, px, t.Label, right-tx-iconW)
		g.drawText(ops, sans, px, label, tx, baseline, 0, fg)
		if t.Editing {
			cx := tx + g.textWidth(sans, px, string([]rune(t.Label)[:min(t.Cursor, len([]rune(t.Label)))]))
			fill(ops, image.Rect(cx, baseline-int(px.Round())*8/10, cx+max(1, gtx.Dp(1.5)), baseline+gtx.Dp(3)), fg)
			fill(ops, image.Rect(tx, baseline+gtx.Dp(4), right-iconW, baseline+gtx.Dp(5)), mix(fg, bg, 0.5))
		}
		if icon != "" {
			ic := fg
			switch {
			case t.Colour != nil:
				// Its own colours would clash with the tab's.
			case t.IconKind == 1:
				ic = p.warn
			case t.IconKind == 2:
				ic = p.good
			case t.IconKind == 3:
				ic = p.bad
			}
			if t.Recording && t.Icon == "" && t.Colour == nil {
				ic = p.bad
			}
			ix := tx + g.textWidth(sans, px, label+" ")
			g.drawIcon(ops, sans, px, icon, ix, baseline, ic)
		}
		if showClose {
			cr := image.Rect(r.Max.X-pad/2-closeW, r.Min.Y+(r.Dy()-closeW)/2, r.Max.X-pad/2, r.Min.Y+(r.Dy()+closeW)/2)
			box.close = cr
			if s.hoverClose && i == s.hover {
				fillRound(ops, cr, closeW/2, mix(fg, bg, 0.75))
			}
			g.drawCross(gtx, cr, fg)
		} else if !t.Pinned {
			box.close = image.Rect(r.Max.X-pad/2-closeW, r.Min.Y, r.Max.X-pad/2, r.Max.Y)
		}
		s.boxes = append(s.boxes, box)
		x += widths[i] + gap
	}
	s.plus = image.Rect(x+gtx.Dp(2), top+gtx.Dp(3), x+gtx.Dp(2)+plusW-gtx.Dp(6), g.tabH-gtx.Dp(3))
	if s.hover == -2 {
		fillRound(ops, s.plus, gtx.Dp(6), p.hoverBG)
	}
	c := s.plus.Min.Add(s.plus.Size().Div(2))
	arm, thick := gtx.Dp(6), max(1, gtx.Dp(1.5))
	fill(ops, image.Rect(c.X-arm, c.Y-thick/2, c.X+arm, c.Y-thick/2+thick), p.stripFG)
	fill(ops, image.Rect(c.X-thick/2, c.Y-arm, c.X-thick/2+thick, c.Y+arm), p.stripFG)
}

// drawIcon draws a tab's icon s with its baseline at y. The spinner's
// braille frames and the recording mark ⏺ are drawn as shapes: the
// window's fonts haven't got them, so they'd show as a still, empty box.
func (g *win) drawIcon(ops *op.Ops, f font.Font, px fixed.Int26_6, s string, x, y int, c color.NRGBA) {
	em := px.Round()
	for _, r := range s {
		ch := string(r)
		w := g.textWidth(f, px, ch)
		switch {
		case isBraille(r):
			// A cell one em tall, its top three rows of dots (all a
			// spinner uses) centred on the text's middle.
			top := y - em*35/100 - em*3/8
			drawBraille(ops, r, image.Rect(x, top, x+w, top+em), c)
		case r == '⏺':
			d := max(2, em*6/10)
			cx, cy := x+w/2, y-em*35/100
			fillRound(ops, image.Rect(cx-d/2, cy-d/2, cx-d/2+d, cy-d/2+d), d/2, c)
		default:
			g.drawText(ops, f, px, ch, x, y, 0, c)
		}
		x += w
	}
}

// drawCross draws × in r.
func (g *win) drawCross(gtx layout.Context, r image.Rectangle, c interface{ RGBA() (r, g, b, a uint32) }) {
	col, _ := nrgba(c)
	ctr := layout.FPt(r.Min.Add(r.Size().Div(2)))
	arm := float32(r.Dx()) * 0.22
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(ctr.Sub(f32.Pt(arm, arm)))
	path.LineTo(ctr.Add(f32.Pt(arm, arm)))
	path.MoveTo(ctr.Add(f32.Pt(arm, -arm)))
	path.LineTo(ctr.Add(f32.Pt(-arm, arm)))
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: path.End(), Width: float32(max(1, gtx.Dp(1.5)))}.Op())
}

// fit shortens s with … until it's at most w wide.
func (g *win) fit(f font.Font, px fixed.Int26_6, s string, w int) string {
	if g.textWidth(f, px, s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 {
		r = r[:len(r)-1]
		if t := string(r) + "…"; g.textWidth(f, px, t) <= w {
			return t
		}
	}
	return ""
}

// tabID names tab i for as long as it's open.
func (g *win) tabID(i int) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.eng.TabID(i)
}

// followTabs keeps the open menu and the drag on their tab when others
// close or move, and ends them if it's gone.
func (g *win) followTabs() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if s := &g.strip; s.drag >= 0 && s.dragID != "" {
		s.drag = g.eng.TabIndex(s.dragID)
	}
	if mn := g.menu; mn != nil && mn.id != "" {
		if mn.tab = g.eng.TabIndex(mn.id); mn.tab < 0 {
			g.menu = nil
		}
	}
}

// tabAt is the tab at p, and whether p is on its ×; -1 for none, -2 for
// the + button.
func (s *strip) tabAt(p image.Point) (int, bool) {
	if p.In(s.plus) {
		return -2, false
	}
	for i, b := range s.boxes {
		if p.In(b.r) || p.X >= b.r.Min.X && p.X < b.r.Max.X && p.Y >= 0 && p.Y < b.r.Max.Y {
			return i, p.In(b.close)
		}
	}
	return -1, false
}

// handleStrip handles the mouse on the tab strip: click a tab to go to
// it and drag it to move it; double-click to rename; × or the middle
// button closes; right-click for the tab's menu; + or a double-click on
// the empty strip opens a tab.
func (g *win) handleStrip(gtx layout.Context) {
	s := &g.strip
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.tag, Kinds: pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Leave | pointer.Cancel})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pt := e.Position.Round()
		switch e.Kind {
		case pointer.Move:
			i, onClose := s.tabAt(pt)
			if i != s.hover || onClose != s.hoverClose {
				s.hover, s.hoverClose = i, onClose
				g.invalidate()
			}
		case pointer.Leave, pointer.Cancel:
			s.hover, s.hoverClose, s.drag = -1, false, -1
			g.invalidate()
		case pointer.Press:
			pressed := e.Buttons &^ s.pressed
			s.pressed = e.Buttons
			i, onClose := s.tabAt(pt)
			g.menu = nil
			switch {
			case pressed.Contain(pointer.ButtonPrimary):
				double := i == s.lastTab && e.Time-s.lastClick < doubleClick
				s.lastClick, s.lastTab = e.Time, i
				switch {
				case i == -2:
					g.do(func(e *ui.Engine) tea.Cmd { return e.Run("t") })
				case i == -1 && double:
					g.do(func(e *ui.Engine) tea.Cmd { return e.Run("t") })
				case i >= 0 && onClose:
					g.do(func(e *ui.Engine) tea.Cmd { return e.CloseTab(i) })
				case i >= 0 && double:
					g.do(func(e *ui.Engine) tea.Cmd { return e.RenameTab(i) })
				case i >= 0:
					g.do(func(e *ui.Engine) tea.Cmd { e.SelectTab(i); return nil })
					s.drag, s.dragID = i, g.tabID(i)
				}
			case pressed.Contain(pointer.ButtonTertiary) && i >= 0:
				g.do(func(e *ui.Engine) tea.Cmd { return e.CloseTab(i) })
			case pressed.Contain(pointer.ButtonSecondary) && i >= 0:
				g.do(func(e *ui.Engine) tea.Cmd { e.SelectTab(i); return nil })
				g.menu = &tabMenu{tab: i, id: g.tabID(i), at: pt, sel: -1}
			case pressed.Contain(pointer.ButtonSecondary):
				// The empty strip: the themes.
				g.menu = &tabMenu{tab: -1, at: pt, sel: -1}
			}
		case pointer.Drag:
			if s.drag < 0 || s.drag >= len(s.boxes) {
				continue
			}
			for j, b := range s.boxes {
				if j != s.drag && pt.X >= b.r.Min.X && pt.X < b.r.Max.X && b.pinned == s.boxes[s.drag].pinned {
					from := s.drag
					g.do(func(e *ui.Engine) tea.Cmd { e.MoveTab(from, j); return nil })
					s.drag = j
					break
				}
			}
		case pointer.Release:
			s.pressed = e.Buttons
			s.drag = -1
		}
	}
}

// tabMenu is a tab's right-click menu, or (tab -1) the strip's: the
// themes.
type tabMenu struct {
	tab     int
	id      string // the tab's, which stays when its place changes
	colours bool   // the tab's colours, from its menu
	at      image.Point
	sel     int // the item under the mouse, or -1
	r       image.Rectangle
	rows    []image.Rectangle
	tag     int
	scrim   int
}

type menuItem struct{ key, label string }

// menuItems are the tab menu's actions, labelled as kc's menu labels
// them now. g.mu is held.
func (g *win) menuItems() []menuItem {
	var out []menuItem
	if g.menu != nil && g.menu.tab < 0 {
		for _, name := range ui.ThemeOrder {
			label := name + " theme"
			if name == g.eng.ThemeName() {
				label += "  ✓"
			}
			out = append(out, menuItem{"theme:" + name, label})
		}
		return out
	}
	if g.menu != nil && g.menu.colours {
		now := g.eng.TabColourOf(g.menu.tab)
		for _, name := range append([]string{""}, ui.TabColourNames()...) {
			label := name
			if name == "" {
				label = "no colour"
			}
			if name == now {
				label += "  ✓"
			}
			out = append(out, menuItem{"colour:" + name, label})
		}
		return out
	}
	for _, k := range []string{"r", "p", "k", "n", "R", "l", "", "c", "u", "x"} {
		if k == "" {
			out = append(out, menuItem{})
			continue
		}
		label := g.eng.Label(k)
		switch k {
		case "x":
			label = "close tab"
		case "c":
			label = "colours / theme…"
		case "k":
			label = "tab colour…"
		}
		out = append(out, menuItem{k, label})
	}
	return out
}

func (g *win) drawMenu(gtx layout.Context, items []menuItem, p palette) {
	mn := g.menu
	ops := gtx.Ops
	px := g.uiPx(gtx)
	sans := uiFont()
	rowH, sepH, pad := gtx.Dp(26), gtx.Dp(9), gtx.Dp(14)
	w := 0
	h := gtx.Dp(6) * 2
	for _, it := range items {
		if it.key == "" {
			h += sepH
			continue
		}
		lw := g.textWidth(sans, px, capital(it.label))
		if strings.HasPrefix(it.key, "colour:") {
			lw += swatchW(gtx)
		}
		w = max(w, lw)
		h += rowH
	}
	w += pad * 2
	size := gtx.Constraints.Max
	at := mn.at
	at.X = max(0, min(at.X, size.X-w-1))
	at.Y = max(0, min(at.Y, size.Y-h-1))
	mn.r = image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}
	shadow := mn.r.Add(image.Pt(0, gtx.Dp(2)))
	fillRound(ops, shadow.Inset(-1), gtx.Dp(7), mix(p.paneBG, colorBlack, 0.5))
	fillRound(ops, mn.r.Inset(-1), gtx.Dp(7), p.border)
	fillRound(ops, mn.r, gtx.Dp(6), p.menuBG)
	mn.rows = mn.rows[:0]
	y := at.Y + gtx.Dp(6)
	for i, it := range items {
		if it.key == "" {
			fill(ops, image.Rect(at.X+pad/2, y+sepH/2, at.X+w-pad/2, y+sepH/2+1), mix(p.menuFG, p.menuBG, 0.7))
			mn.rows = append(mn.rows, image.Rectangle{})
			y += sepH
			continue
		}
		r := image.Rect(at.X+gtx.Dp(4), y, at.X+w-gtx.Dp(4), y+rowH)
		mn.rows = append(mn.rows, r)
		fg := p.menuFG
		if i == mn.sel {
			fillRound(ops, r, gtx.Dp(4), p.menuSelBG)
			fg = p.menuSelFG
		}
		tx := at.X + pad
		if name, ok := strings.CutPrefix(it.key, "colour:"); ok {
			d := gtx.Dp(12)
			sr := image.Rect(tx, y+(rowH-d)/2, tx+d, y+(rowH-d)/2+d)
			if bg, _, ok := ui.TabColour(name); ok {
				c, _ := nrgba(bg)
				fillRound(ops, sr.Inset(-1), d/2+1, mix(fg, c, 0.6))
				fillRound(ops, sr, d/2, c)
			} else {
				fillRound(ops, sr, d/2, mix(fg, p.menuBG, 0.4))
				fillRound(ops, sr.Inset(max(1, gtx.Dp(1.5))), d/2, p.menuBG)
				if i == mn.sel {
					fillRound(ops, sr.Inset(max(1, gtx.Dp(1.5))), d/2, p.menuSelBG)
				}
			}
			tx += swatchW(gtx)
		}
		g.drawText(ops, sans, px, capital(it.label), tx, y+rowH/2+int(px.Round())*35/100, 0, fg)
		y += rowH
	}
}

var colorBlack = nrgbaOf(0, 0, 0)

// handleMenu handles the mouse on the tab menu: hover chooses, a click
// runs, a click outside closes.
func (g *win) handleMenu(gtx layout.Context) {
	mn := g.menu
	if mn == nil {
		return
	}
	for {
		ev, ok := gtx.Event(
			// Release too, so a press that closes the menu doesn't leave
			// the mouse held by it, losing the next click.
			pointer.Filter{Target: &mn.tag, Kinds: pointer.Press | pointer.Release | pointer.Move | pointer.Leave},
			pointer.Filter{Target: &mn.scrim, Kinds: pointer.Press | pointer.Release},
		)
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		pt := e.Position.Round()
		row := -1
		for i, r := range mn.rows {
			if pt.In(r) {
				row = i
			}
		}
		switch e.Kind {
		case pointer.Move, pointer.Leave:
			if row != mn.sel {
				mn.sel = row
				g.invalidate()
			}
		case pointer.Press:
			if !pt.In(mn.r) {
				g.menu = nil
				g.invalidate()
				return
			}
			if row < 0 {
				continue
			}
			g.mu.Lock()
			items := g.menuItems()
			g.mu.Unlock()
			it, tab := items[row], mn.tab
			g.menu = nil
			if it.key == "k" {
				// The tab's colours, in place of its menu.
				g.menu = &tabMenu{tab: tab, id: mn.id, at: mn.at, sel: -1, colours: true}
				g.invalidate()
				return
			}
			g.do(func(e *ui.Engine) tea.Cmd {
				if name, ok := strings.CutPrefix(it.key, "theme:"); ok {
					e.SetTheme(name)
					return nil
				}
				if name, ok := strings.CutPrefix(it.key, "colour:"); ok {
					e.SetTabColour(tab, name)
					return nil
				}
				switch it.key {
				case "r":
					return e.RenameTab(tab)
				case "x":
					return e.CloseTab(tab)
				}
				e.SelectTab(tab)
				return e.Run(it.key)
			})
			return
		}
	}
}

// listen says where the window wants the mouse and the keyboard, for the
// next frame's events.
func (g *win) listen(gtx layout.Context, size image.Point) {
	ops := gtx.Ops
	all := clip.Rect{Max: size}.Push(ops)
	event.Op(ops, &g.keys)
	all.Pop()

	gr := clip.Rect{Min: image.Pt(0, g.tabH), Max: size}.Push(ops)
	if g.hover != nil {
		pointer.CursorPointer.Add(ops)
	} else {
		pointer.CursorText.Add(ops)
	}
	event.Op(ops, &g.mouse.tag)
	gr.Pop()

	st := clip.Rect{Max: image.Pt(size.X, g.tabH)}.Push(ops)
	event.Op(ops, &g.strip.tag)
	st.Pop()

	if mn := g.menu; mn != nil {
		sc := clip.Rect{Max: size}.Push(ops)
		event.Op(ops, &mn.scrim)
		sc.Pop()
		mr := clip.Rect(mn.r).Push(ops)
		pointer.CursorDefault.Add(ops)
		event.Op(ops, &mn.tag)
		mr.Pop()
	}
}

// capital starts s with a capital letter.
func capital(s string) string {
	r := []rune(s)
	if len(r) > 0 && r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 'a' - 'A'
	}
	return string(r)
}

// swatchW is the room a colour's swatch takes before its name in a menu.
func swatchW(gtx layout.Context) int { return gtx.Dp(12 + 8) }

// textOn is black or white, whichever reads better on bg.
func textOn(bg color.NRGBA) color.NRGBA {
	lum := 0.2126*float64(bg.R) + 0.7152*float64(bg.G) + 0.0722*float64(bg.B)
	if lum > 150 {
		return nrgbaOf(0, 0, 0)
	}
	return nrgbaOf(255, 255, 255)
}
