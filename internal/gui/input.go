// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"image"
	"image/color"
	"runtime"
	"sync"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

func nrgbaOf(r, g, b uint8) color.NRGBA { return color.NRGBA{r, g, b, 0xff} }

const allMods = key.ModCtrl | key.ModShift | key.ModAlt | key.ModCommand | key.ModSuper

// handleKeys takes the keyboard: the window's own shortcuts first, then
// everything else to kc, as keys and typed text.
func (g *win) handleKeys(gtx layout.Context) {
	gtx.Execute(key.FocusCmd{Tag: &g.keys})
	filters := []event.Filter{
		key.FocusFilter{Target: &g.keys},
		key.Filter{Focus: &g.keys, Optional: allMods},
		// Tab and shift+tab only come to filters that name them.
		key.Filter{Focus: &g.keys, Name: key.NameTab, Optional: allMods},
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		switch e := ev.(type) {
		case key.Event:
			g.modifier(e)
			if e.State == key.Press {
				g.key(e)
			}
		case key.EditEvent:
			g.typed(e.Text)
			// kc keeps no text of its own: empty the input method's.
			gtx.Execute(key.SnippetCmd{Tag: &g.keys})
			gtx.Execute(key.SelectionCmd{Tag: &g.keys})
		}
	}
}

// modifier follows ⌘ (ctrl elsewhere) going down and up on its own, so
// the link under a mouse that hasn't moved is shown as the key is
// pressed, and goes as it's let go.
func (g *win) modifier(e key.Event) {
	mods := map[key.Name]key.Modifiers{key.NameCommand: key.ModCommand, key.NameCtrl: key.ModCtrl,
		key.NameShift: key.ModShift, key.NameAlt: key.ModAlt, key.NameSuper: key.ModSuper}
	m, ok := mods[e.Name]
	if !ok {
		return
	}
	if e.State == key.Press {
		g.mouse.mods |= m
	} else {
		g.mouse.mods &^= m
	}
	g.invalidate()
}

// key handles a key press.
func (g *win) key(e key.Event) {
	if g.menu != nil {
		g.menu = nil
		g.invalidate()
		if e.Name == key.NameEscape {
			return
		}
	}
	if g.shortcut(e) {
		return
	}
	if msg, ok := teaKey(e, runtime.GOOS); ok {
		g.update(msg)
	}
}

// typed sends text typed (or composed) to kc, a key at a time.
func (g *win) typed(s string) {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue // control keys come as key events
		}
		k := tea.Key{Code: r, Text: string(r)}
		if r == ' ' {
			k.Code = tea.KeySpace
		}
		g.update(tea.KeyPressMsg(k))
	}
}

// teaKey turns a key press into kc's. Keys that type text (letters,
// digits, with or without shift, and option on macOS) are left to the
// text events, and give false.
func teaKey(e key.Event, goos string) (tea.KeyPressMsg, bool) {
	var k tea.Key
	m := e.Modifiers
	if m.Contain(key.ModCtrl) {
		k.Mod |= tea.ModCtrl
	}
	if m.Contain(key.ModAlt) {
		k.Mod |= tea.ModAlt
	}
	if m.Contain(key.ModShift) {
		k.Mod |= tea.ModShift
	}
	if m.Contain(key.ModCommand) || m.Contain(key.ModSuper) {
		return tea.KeyPressMsg{}, false // the window's own, or nothing
	}
	named := map[key.Name]rune{
		key.NameReturn: tea.KeyEnter, key.NameEnter: tea.KeyEnter, key.NameEscape: tea.KeyEscape,
		key.NameDeleteBackward: tea.KeyBackspace, key.NameDeleteForward: tea.KeyDelete, key.NameTab: tea.KeyTab,
		key.NameLeftArrow: tea.KeyLeft, key.NameRightArrow: tea.KeyRight, key.NameUpArrow: tea.KeyUp,
		key.NameDownArrow: tea.KeyDown, key.NameHome: tea.KeyHome, key.NameEnd: tea.KeyEnd,
		key.NamePageUp: tea.KeyPgUp, key.NamePageDown: tea.KeyPgDown,
		key.NameF1: tea.KeyF1, key.NameF2: tea.KeyF2, key.NameF3: tea.KeyF3, key.NameF4: tea.KeyF4,
		key.NameF5: tea.KeyF5, key.NameF6: tea.KeyF6, key.NameF7: tea.KeyF7, key.NameF8: tea.KeyF8,
		key.NameF9: tea.KeyF9, key.NameF10: tea.KeyF10, key.NameF11: tea.KeyF11, key.NameF12: tea.KeyF12,
	}
	if r, ok := named[e.Name]; ok {
		k.Code = r
		return tea.KeyPressMsg(k), true
	}
	if e.Name == key.NameSpace {
		if k.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			return tea.KeyPressMsg{}, false
		}
		k.Code = tea.KeySpace
		return tea.KeyPressMsg(k), true
	}
	r, size := utf8.DecodeRuneInString(string(e.Name))
	if size == 0 || size != len(e.Name) {
		return tea.KeyPressMsg{}, false // a modifier on its own, or a key kc doesn't know
	}
	// Text: no ctrl, and alt only where it doesn't type characters.
	if k.Mod&tea.ModCtrl == 0 && (k.Mod&tea.ModAlt == 0 || goos == "darwin") {
		return tea.KeyPressMsg{}, false
	}
	k.Code = unicode.ToLower(r)
	if k.Mod&tea.ModCtrl != 0 && k.Mod&tea.ModShift != 0 && unicode.IsLetter(r) {
		// ctrl+shift+a stays as it is; ctrl+a needs no shift.
	} else if unicode.IsLetter(r) {
		k.Mod &^= tea.ModShift
	}
	return tea.KeyPressMsg(k), true
}

// shortcut runs the window's own key for e, if it is one: ⌘ on macOS,
// ctrl+shift elsewhere, and ctrl+tab everywhere.
func (g *win) shortcut(e key.Event) bool {
	m := e.Modifiers
	next := func(d int) {
		g.do(func(en *ui.Engine) tea.Cmd {
			tabs := en.Tabs()
			for i, t := range tabs {
				if t.Active {
					en.SelectTab((i + d + len(tabs)) % len(tabs))
					break
				}
			}
			return nil
		})
	}
	if m.Contain(key.ModCtrl) && !m.Contain(key.ModCommand) {
		switch e.Name {
		case key.NameTab:
			if m.Contain(key.ModShift) {
				next(-1)
			} else {
				next(1)
			}
			return true
		case key.NamePageUp:
			if !m.Contain(key.ModShift) {
				next(-1)
				return true
			}
		case key.NamePageDown:
			if !m.Contain(key.ModShift) {
				next(1)
				return true
			}
		}
	}
	mine := m.Contain(key.ModCommand)
	if runtime.GOOS != "darwin" {
		mine = m.Contain(key.ModCtrl) && m.Contain(key.ModShift)
	}
	if !mine {
		return false
	}
	shift := m.Contain(key.ModShift) && runtime.GOOS == "darwin"
	run := func(k string) { g.do(func(en *ui.Engine) tea.Cmd { return en.Run(k) }) }
	if m.Contain(key.ModAlt) {
		// ⌘⌥ and an arrow: go to the pane that way, as in iTerm.
		if k, ok := paneArrows[e.Name]; ok {
			run(k)
			return true
		}
	}
	switch e.Name {
	case "D":
		if shift {
			run("-") // split below
		} else {
			run("|") // split beside
		}
	case "E":
		if runtime.GOOS == "darwin" {
			return false
		}
		run("-") // ctrl+shift+e: split below, where ctrl+shift+d splits beside
	case key.NameReturn, key.NameEnter:
		if !shift && runtime.GOOS == "darwin" {
			return false
		}
		run("Z") // ⌘⇧↩: zoom the pane, as in iTerm
	case "T", "N":
		if shift {
			run("u")
		} else {
			run("t")
		}
	case "W":
		run("x") // the tab, or the pane in a split one
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		n := int(e.Name[0] - '1')
		g.do(func(en *ui.Engine) tea.Cmd {
			if n == 8 {
				n = len(en.Tabs()) - 1
			}
			en.SelectTab(n)
			return nil
		})
	case "[", "{":
		next(-1)
	case "]", "}":
		next(1)
	case "C":
		run("y")
	case "X":
		run("X")
	case "V":
		run("v")
	case "F":
		run("/")
	case "R":
		g.do(func(en *ui.Engine) tea.Cmd {
			for i, t := range en.Tabs() {
				if t.Active {
					return en.RenameTab(i)
				}
			}
			return nil
		})
	case "P":
		// The menu: kc's prefix key opens it.
		if k, ok := ui.ParseKey(g.prefix); ok {
			g.update(tea.KeyPressMsg(k))
		}
	case "K":
		run("K") // clear the scrollback, as in Terminal and iTerm
	case "Q":
		run("q")
	case ",":
		run("S") // settings, where a Mac app keeps them
	case "+", "=":
		g.zoom(1)
	case "-":
		g.zoom(-1)
	case "0":
		g.zoom(0)
	default:
		return false
	}
	return true
}

// paneArrows are the arrow keys, as kc's menu takes them to go to the
// pane that way.
var paneArrows = map[key.Name]string{
	key.NameLeftArrow: "shift+left", key.NameRightArrow: "shift+right",
	key.NameUpArrow: "shift+up", key.NameDownArrow: "shift+down",
}

// zoom makes the terminal's text bigger (d > 0), smaller, or its usual
// size (0).
func (g *win) zoom(d int) {
	if d == 0 {
		g.fontSize = g.baseSize
	} else {
		g.fontSize = max(7, min(40, g.fontSize+float32(d)))
	}
	g.invalidate()
}

// mouseGrid is the mouse over kc's screen.
type mouseGrid struct {
	tag     int
	pressed pointer.Buttons
	last    image.Point // the cell of the last motion sent
	scroll  float32     // scrolling not yet sent, in pixels

	// For links: where the mouse is, and the keys held as it got there.
	at        image.Point
	over      bool // the mouse is over the grid
	mods      key.Modifiers
	linkPress bool // the press opened a link, so its release is kc's own
}

// cell is the grid cell at p, kept inside the grid.
func (g *win) cell(p image.Point) image.Point {
	x := (p.X - g.grid.Min.X) / max(1, g.m.w)
	y := (p.Y - g.grid.Min.Y) / max(1, g.m.h)
	if p.X < g.grid.Min.X {
		x = 0
	}
	return image.Pt(max(0, min(g.cols-1, x)), max(-1, min(g.rows, y)))
}

func teaMod(m key.Modifiers) tea.KeyMod {
	var k tea.KeyMod
	if m.Contain(key.ModCtrl) {
		k |= tea.ModCtrl
	}
	if m.Contain(key.ModAlt) {
		k |= tea.ModAlt
	}
	if m.Contain(key.ModShift) {
		k |= tea.ModShift
	}
	return k
}

func teaButton(b pointer.Buttons) tea.MouseButton {
	switch {
	case b.Contain(pointer.ButtonPrimary):
		return tea.MouseLeft
	case b.Contain(pointer.ButtonSecondary):
		return tea.MouseRight
	case b.Contain(pointer.ButtonTertiary):
		return tea.MouseMiddle
	}
	return tea.MouseNone
}

// handleGrid sends the mouse over kc's screen to kc, in cells, as a
// terminal would.
func (g *win) handleGrid(gtx layout.Context) {
	mg := &g.mouse
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target:  &mg.tag,
			Kinds:   pointer.Press | pointer.Release | pointer.Drag | pointer.Move | pointer.Scroll | pointer.Enter | pointer.Leave,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20},
		})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		c := g.cell(e.Position.Round())
		mouse := tea.Mouse{X: c.X, Y: c.Y, Mod: teaMod(e.Modifiers)}
		mg.at, mg.mods = c, e.Modifiers
		mg.over = e.Kind != pointer.Leave && e.Position.Round().In(g.grid)
		switch e.Kind {
		case pointer.Press:
			g.menu = nil
			// ⌘-click (ctrl-click elsewhere) on a link opens it, and
			// isn't a click for kc or the program in the tab.
			if e.Buttons&^mg.pressed == pointer.ButtonPrimary && e.Modifiers.Contain(linkMod()) && mg.over {
				if l := linkAt(g.buf, c); l != nil {
					mg.pressed = e.Buttons
					mg.linkPress = true
					if g.openLink != nil {
						_ = g.openLink(l.url)
					}
					continue
				}
			}
			mouse.Button = teaButton(e.Buttons &^ mg.pressed)
			mg.pressed = e.Buttons
			mg.last = c
			g.update(tea.MouseClickMsg(mouse))
		case pointer.Release:
			mouse.Button = teaButton(mg.pressed &^ e.Buttons)
			mg.pressed = e.Buttons
			if mg.linkPress {
				mg.linkPress = e.Buttons != 0
				continue
			}
			g.update(tea.MouseReleaseMsg(mouse))
		case pointer.Drag, pointer.Move:
			if c == mg.last || mg.linkPress {
				continue
			}
			mg.last = c
			mouse.Button = teaButton(e.Buttons)
			g.update(tea.MouseMotionMsg(mouse))
		case pointer.Scroll:
			g.wheel(mouse, e.Scroll.Y)
		}
	}
}

// wheel sends kc wheel steps for dy pixels of scrolling, at mouse: a
// step every two lines' worth, the rest kept for next time.
func (g *win) wheel(mouse tea.Mouse, dy float32) {
	mg := &g.mouse
	mg.scroll += dy
	step := float32(max(1, g.m.h) * 2)
	for mg.scroll >= step || mg.scroll <= -step {
		mouse.Button = tea.MouseWheelDown
		if mg.scroll < 0 {
			mouse.Button = tea.MouseWheelUp
			mg.scroll += step
		} else {
			mg.scroll -= step
		}
		g.update(tea.MouseWheelMsg(mouse))
	}
}

// menuQueue holds what was chosen in the menu bar, which AppKit reports
// on its own thread, until the window's goroutine takes it.
type menuQueue struct {
	mu      sync.Mutex
	choices []menuChoice
}

// menuChoice is a menu bar item chosen: a shortcut, run as if pressed, so
// a menu item and its key always do the same; or, for an item with no
// key, the action with that key in kc's menu.
type menuChoice struct {
	key key.Event
	run string
}

// handleMenuBar runs what was chosen in the menu bar.
func (g *win) handleMenuBar() {
	g.menuQ.mu.Lock()
	choices := g.menuQ.choices
	g.menuQ.choices = nil
	g.menuQ.mu.Unlock()
	for _, c := range choices {
		if c.run == "" {
			g.key(c.key)
			continue
		}
		g.menu = nil
		g.do(func(en *ui.Engine) tea.Cmd { return en.Run(c.run) })
	}
}
