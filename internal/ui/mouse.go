// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// dragState is a tab being dragged to a new place.
type dragState struct{ id string }

// clickState tells double and triple clicks from single ones.
type clickState struct {
	at    time.Time
	x, y  int
	count int
}

const multiClick = 400 * time.Millisecond

func (m *model) countClick(x, y int) int {
	if m.now.Sub(m.click.at) < multiClick && abs(x-m.click.x) <= 1 && y == m.click.y {
		m.click.count++
	} else {
		m.click.count = 1
	}
	m.click.at, m.click.x, m.click.y = m.now, x, y
	return m.click.count
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// handleMouse routes the mouse: the tab bar and location line are kc's; in
// the pane, events go to the program if it asked for them (and shift isn't
// held), and otherwise select text or scroll.
func (m *model) handleMouse(msg tea.MouseMsg) tea.Cmd {
	if m.viewer != nil || m.confirm != nil || m.rename != nil {
		if w, ok := msg.(tea.MouseWheelMsg); ok && m.viewer != nil {
			if w.Button == tea.MouseWheelUp {
				m.viewer.top = max(0, m.viewer.top-3)
			} else {
				m.viewer.top += 3
				m.viewer.top = max(0, min(m.viewer.top, len(m.viewerLines())-m.viewerRows()))
			}
		}
		return nil
	}
	mo := msg.Mouse()
	t := m.cur()
	if t == nil {
		return nil
	}
	if m.prefix {
		if _, ok := msg.(tea.MouseClickMsg); ok {
			return m.clickMenu(mo.X, mo.Y)
		}
		return nil
	}
	top := m.paneTop()
	_, ph := m.paneSize()
	inArea := mo.Y >= top && mo.Y < top+ph
	if h := m.host(); h != nil && h.group != nil && m.list == nil {
		// A split tab: a click gives the pane under it the keyboard, a
		// wheel scrolls the pane under it, and a divider can be dragged.
		ax, ay := mo.X, mo.Y-top
		switch msg.(type) {
		case tea.MouseClickMsg:
			if d, ok := m.dividerAt(ax, ay); inArea && ok && mo.Button == tea.MouseLeft {
				m.dragging = &d
				return nil
			}
			if p := m.paneAt(ax, ay); inArea && p != nil && p != t {
				m.focusPane(p)
				t = p
			}
		case tea.MouseWheelMsg:
			if p := m.paneAt(ax, ay); inArea && p != nil {
				t = p
			}
		case tea.MouseMotionMsg:
			if m.dragging != nil {
				m.dragDivider(ax, ay)
				return nil
			}
		case tea.MouseReleaseMsg:
			if m.dragging != nil {
				m.dragging = nil
				m.save()
				return nil
			}
		}
	}
	// From here on, the pane is t's part of the pane area: its terminal's
	// cell x, y is at screen column x+r.x, row y+top.
	r := m.rectOf(t)
	top += r.y
	ph = r.h
	inPane := inArea && mo.Y >= top && mo.Y < top+ph && mo.X >= r.x && mo.X < r.x+r.w
	px := max(0, min(mo.X-r.x, r.w-1)) // the column in t's terminal

	if m.list != nil {
		if w, ok := msg.(tea.MouseWheelMsg); ok {
			if w.Button == tea.MouseWheelUp {
				m.list.sel = max(0, m.list.sel-1)
			} else {
				m.list.sel = min(len(m.list.items)-1, m.list.sel+1)
			}
		}
		return nil
	}

	switch msg.(type) {
	case tea.MouseClickMsg:
		switch {
		case !m.zen && !m.cfg.Chrome && mo.Y == 0:
			return m.clickTabBar(mo)
		case mo.Y == m.locationRow() && mo.Button == tea.MouseLeft:
			for _, c := range m.crumbs(t) {
				if mo.X >= c.x && mo.X < c.x+c.w && c.path != t.folder {
					m.cd(t, c.path)
					return nil
				}
			}
		case inPane:
			if t.term.Modes().Mouse && mo.Mod&tea.ModShift == 0 {
				t.term.SendMouse(uv.MouseClickEvent(paneMouse(mo, r.x, top)))
				return nil
			}
			if mo.Button != tea.MouseLeft {
				return nil
			}
			if m.clickMark(t, px, mo.Y-top) {
				return nil
			}
			p := term.Point{Line: t.term.TopLine(t.scroll) + mo.Y - top, Col: px}
			if mo.Mod&tea.ModShift != 0 && t.sel.Active {
				// Shift+click extends the selection to here.
				t.sel.End = p
				m.copyOnSelect(t)
				return nil
			}
			switch m.countClick(mo.X, mo.Y) {
			case 2:
				t.sel = t.term.WordAt(p)
				t.selecting = false
				m.copyOnSelect(t)
			case 3:
				t.sel = t.term.LineAt(p)
				t.selecting = false
				m.copyOnSelect(t)
			default:
				t.sel = term.Selection{Start: p, End: p}
				t.selecting = true
			}
		}
	case tea.MouseMotionMsg:
		if m.drag != nil {
			_, i := m.tabByID(m.drag.id)
			if j := m.tabAt(mo.X); i >= 0 && j >= 0 && j != i {
				m.moveTabTo(i, j)
			}
			return nil
		}
		if t.selecting {
			y := mo.Y
			m.selEdge, m.selX = 0, px
			if y < top {
				m.selEdge = -1
				y = top
			} else if y >= top+ph {
				m.selEdge = 1
				y = top + ph - 1
			}
			t.sel.End = term.Point{Line: t.term.TopLine(t.scroll) + y - top, Col: px}
			t.sel.Active = true
			m.scrollSelection()
			return nil
		}
		if inPane && t.term.Modes().Mouse {
			t.term.SendMouse(uv.MouseMotionEvent(paneMouse(mo, r.x, top)))
		}
	case tea.MouseReleaseMsg:
		if m.drag != nil {
			m.drag = nil
			return nil
		}
		m.selEdge = 0
		if t.selecting {
			t.selecting = false
			if t.sel.Active {
				m.copyOnSelect(t)
			} else {
				t.sel = term.Selection{}
			}
			return nil
		}
		if inPane && t.term.Modes().Mouse {
			t.term.SendMouse(uv.MouseReleaseEvent(paneMouse(mo, r.x, top)))
		}
	case tea.MouseWheelMsg:
		if !inPane {
			return nil
		}
		modes := t.term.Modes()
		switch {
		case modes.Mouse && mo.Mod&tea.ModShift == 0:
			t.term.SendMouse(uv.MouseWheelEvent(paneMouse(mo, r.x, top)))
		case modes.AltScreen:
			// Programs on the alternate screen without the mouse (less,
			// man) scroll with the arrow keys.
			k := keyPress{Code: uv.KeyDown}
			if mo.Button == tea.MouseWheelUp {
				k.Code = uv.KeyUp
			}
			for i := 0; i < 3; i++ {
				t.term.SendKey(k)
			}
		case mo.Button == tea.MouseWheelUp:
			t.scroll = min(t.scroll+3, t.term.ScrollbackLines())
		case mo.Button == tea.MouseWheelDown:
			t.scroll = max(0, t.scroll-3)
		}
	}
	return nil
}

// paneMouse is mo in the terminal of a pane whose top left cell is at
// screen column left, row top.
func paneMouse(mo tea.Mouse, left, top int) uv.Mouse {
	return uv.Mouse{X: mo.X - left, Y: mo.Y - top, Button: mo.Button, Mod: mo.Mod}
}

func (m *model) copyOnSelect(t *tab) {
	if m.cfg.CopyOnSelect && t.sel.Active {
		m.copySelection(t)
	}
}

// clickTabBar handles a click in the tab bar: go to a tab (and start
// dragging it), rename it on a double-click, close it with the middle
// button, or open a new one with +.
func (m *model) clickTabBar(mo tea.Mouse) tea.Cmd {
	layout := m.tabLayout()
	if mo.X >= layout.plusX && mo.X < layout.plusX+3 && mo.Button == tea.MouseLeft {
		return m.actNewTab()
	}
	i := m.tabAt(mo.X)
	if i < 0 {
		switch {
		case layout.left && mo.X == layout.leftX:
			m.selectTab(max(0, m.active-1))
		case layout.right && mo.X == layout.rightX:
			m.selectTab(min(len(m.tabs)-1, m.active+1))
		}
		return nil
	}
	switch mo.Button {
	case tea.MouseMiddle:
		return m.closeTab(i, false)
	case tea.MouseLeft:
		m.selectTab(i)
		if m.countClick(mo.X, 0) == 2 {
			return m.actRename()
		}
		m.drag = &dragState{id: m.tabs[i].id}
	}
	return nil
}

func (m *model) tabAt(x int) int {
	for _, c := range m.tabLayout().cells {
		if x >= c.x && x < c.x+c.w {
			return c.idx
		}
	}
	return -1
}

// scrollSelection scrolls a line while a selection is dragged past the
// top or bottom of the pane, and takes the selection with it. It runs on
// each mouse move there and on each animation frame, so holding the mouse
// still keeps scrolling.
func (m *model) scrollSelection() {
	t := m.cur()
	if m.selEdge == 0 || t == nil || !t.selecting {
		m.selEdge = 0
		return
	}
	_, ph := m.focusSize()
	row := 0
	if m.selEdge < 0 {
		t.scroll = min(t.scroll+1, t.term.ScrollbackLines())
	} else {
		t.scroll = max(0, t.scroll-1)
		row = ph - 1
	}
	t.sel.End = term.Point{Line: t.term.TopLine(t.scroll) + row, Col: m.selX}
}
