// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"image"
	"time"

	tea "charm.land/bubbletea/v2"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// scrollbar is the bar at the window's right edge that shows where in
// the scrollback the tab is, and can be dragged. Like macOS's own, it
// shows while there's somewhere to scroll and you're scrolled back, have
// just scrolled, or are over it; it sits in the window's margin, so it
// never covers the text.
type scrollbar struct {
	tag     int
	info    ui.PaneInfo     // the pane, as last drawn
	area    image.Rectangle // where it takes the mouse
	track   image.Rectangle
	thumb   image.Rectangle
	over    bool
	drag    bool
	grab    int       // where in the thumb it was taken, in pixels
	changed time.Time // when the place last changed, to show it a moment
	back    int       // the place then
}

// scrollShowFor is how long the bar stays after the place changes.
const scrollShowFor = 1200 * time.Millisecond

// layoutScrollbar works out the bar for the pane p, in a window size
// wide: none when there's nothing to scroll.
func (g *win) layoutScrollbar(gtx layout.Context, p ui.PaneInfo, size image.Point) {
	sb := &g.sbar
	if p.Back != sb.back {
		sb.back, sb.changed = p.Back, gtx.Now
	}
	sb.info = p
	sb.area, sb.track, sb.thumb = image.Rectangle{}, image.Rectangle{}, image.Rectangle{}
	if p.Rows <= 0 || p.Lines <= p.Rows {
		return
	}
	top := g.grid.Min.Y + p.Top*g.m.h
	// 4dp wide, 1dp in from the edge: inside the 6dp margin there always
	// is to the right of the text.
	w, in := gtx.Dp(4), gtx.Dp(1)
	right, areaLeft := size.X, max(g.grid.Max.X, size.X-gtx.Dp(12))
	if p.Cols > 0 && p.Left+p.Cols < g.cols {
		// A pane of a split tab, with another to its right: the bar goes
		// at the pane's right edge, over its last column.
		right = g.grid.Min.X + (p.Left+p.Cols)*g.m.w
		areaLeft = right - gtx.Dp(8)
	}
	sb.track = image.Rect(right-w-in, top+gtx.Dp(2), right-in, top+p.Rows*g.m.h-gtx.Dp(2))
	sb.area = image.Rect(areaLeft, top, right, top+p.Rows*g.m.h)
	th := max(gtx.Dp(24), sb.track.Dy()*p.Rows/p.Lines)
	th = min(th, sb.track.Dy())
	room := p.Lines - p.Rows
	y := sb.track.Min.Y + (sb.track.Dy()-th)*(room-p.Back)/room
	sb.thumb = image.Rect(sb.track.Min.X, y, sb.track.Max.X, y+th)
}

// drawScrollbar draws the bar, if it's showing now.
func (g *win) drawScrollbar(gtx layout.Context, pal palette) {
	sb := &g.sbar
	if sb.thumb.Empty() {
		return
	}
	since := gtx.Now.Sub(sb.changed)
	if !(sb.info.Back > 0 || sb.over || sb.drag || since < scrollShowFor) {
		return
	}
	if !sb.over && !sb.drag && sb.info.Back == 0 {
		// Just scrolled back to the bottom: go when the moment's up.
		gtx.Execute(op.InvalidateCmd{At: sb.changed.Add(scrollShowFor)})
	}
	r := gtx.Dp(2)
	if sb.over || sb.drag {
		fillRound(gtx.Ops, sb.track, r, mix(pal.paneBG, pal.paneFG, 0.08))
	}
	fillRound(gtx.Ops, sb.thumb, r, mix(pal.paneBG, pal.paneFG, 0.4))
}

// listenScrollbar takes the mouse over the bar, above the grid.
func (g *win) listenScrollbar(gtx layout.Context) {
	if g.sbar.area.Empty() {
		return
	}
	a := clip.Rect(g.sbar.area).Push(gtx.Ops)
	pointer.CursorDefault.Add(gtx.Ops)
	event.Op(gtx.Ops, &g.sbar.tag)
	a.Pop()
}

// handleScrollbar drags the bar, and jumps to a place clicked on its
// track. The wheel over it scrolls as it does over the text.
func (g *win) handleScrollbar(gtx layout.Context) {
	sb := &g.sbar
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &sb.tag,
			Kinds:   pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave | pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		y := int(e.Position.Y)
		switch e.Kind {
		case pointer.Enter:
			sb.over = true
		case pointer.Leave:
			sb.over = false
		case pointer.Press:
			if e.Buttons != pointer.ButtonPrimary || sb.thumb.Empty() {
				continue
			}
			sb.drag = true
			if y >= sb.thumb.Min.Y && y < sb.thumb.Max.Y {
				sb.grab = y - sb.thumb.Min.Y
			} else {
				sb.grab = sb.thumb.Dy() / 2 // the thumb's middle goes to the click
				g.scrollToBar(y)
			}
		case pointer.Drag:
			if sb.drag {
				g.scrollToBar(y)
			}
		case pointer.Release, pointer.Cancel:
			sb.drag = false
		case pointer.Scroll:
			// As over the text.
			g.wheel(tea.Mouse{X: g.cols - 1, Y: sb.info.Top + sb.info.Rows/2}, e.Scroll.Y)
		}
		g.invalidate()
	}
}

// scrollToBar scrolls so the thumb, held sb.grab pixels down, is at y.
func (g *win) scrollToBar(y int) {
	sb := &g.sbar
	p := sb.info
	room := p.Lines - p.Rows
	span := sb.track.Dy() - sb.thumb.Dy()
	if room <= 0 || span <= 0 {
		return
	}
	at := max(0, min(span, y-sb.grab-sb.track.Min.Y))
	back := room - (at*room+span/2)/span
	g.do(func(en *ui.Engine) tea.Cmd {
		en.ScrollTo(back)
		return nil
	})
}
