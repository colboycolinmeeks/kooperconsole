// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"image"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// linkKey is the key that, held, makes links clickable.
func linkKey() key.Name {
	if runtime.GOOS == "darwin" {
		return key.NameCommand
	}
	return key.NameCtrl
}

// Pressing ⌘ (ctrl) with the mouse still over a link shows it; letting
// go hides it.
func TestLinkShowsAsTheKeyIsPressed(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	g.eng.TabTerm(0).Feed([]byte("docs at https://example.com/kc here"))
	g.draw(t, r, 900, 500)
	row := g.grid.Min.Y
	for y := 0; y < g.rows; y++ {
		if c := g.buf.CellAt(8, y); c != nil && c.Content == "h" {
			row = g.grid.Min.Y + y*g.m.h
			break
		}
	}
	pos := pointPos(image.Pt(g.grid.Min.X+12*g.m.w+2, row+2))
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos, Time: time.Second})
	g.draw(t, r, 900, 500)
	if g.hover != nil {
		t.Fatal("a link shown without the key")
	}
	r.Queue(key.Event{Name: linkKey(), State: key.Press})
	g.draw(t, r, 900, 500)
	if g.hover == nil || g.hover.url != "https://example.com/kc" {
		t.Fatalf("pressing the key with the mouse still: hover %+v", g.hover)
	}
	r.Queue(key.Event{Name: linkKey(), State: key.Release})
	g.draw(t, r, 900, 500)
	if g.hover != nil {
		t.Error("the link stayed after the key was let go")
	}
}

// windowKey is the window's shortcut k: ⌘k on macOS, ctrl+shift+k
// elsewhere.
func windowKey(k key.Name) key.Event {
	if runtime.GOOS == "darwin" {
		return key.Event{Name: k, Modifiers: key.ModCommand, State: key.Press}
	}
	return key.Event{Name: k, Modifiers: key.ModCtrl | key.ModShift, State: key.Press}
}

func TestClearScrollbackKey(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	tm := g.eng.TabTerm(0)
	for i := 0; i < 200; i++ {
		tm.Feed([]byte("old output\r\n"))
	}
	if tm.ScrollbackLines() == 0 {
		t.Fatal("no scrollback")
	}
	r.Queue(windowKey("K"))
	g.draw(t, r, 900, 500)
	if n := tm.ScrollbackLines(); n != 0 {
		t.Errorf("%d lines still in the scrollback", n)
	}
	if g.eng.Menu() != nil {
		t.Error("the key opened kc's menu, as it used to")
	}
}

func TestScrollbar(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	tm := g.eng.TabTerm(0)
	if g.sbar.thumb != (image.Rectangle{}) {
		t.Fatalf("a scrollbar with nothing to scroll: %v", g.sbar.thumb)
	}
	for i := 0; i < 300; i++ {
		tm.Feed([]byte("line\r\n"))
	}
	img := g.draw(t, r, 900, 500)
	sb := &g.sbar
	if sb.thumb.Empty() || sb.thumb.Min.X < g.grid.Max.X {
		t.Fatalf("thumb %v: none, or over the text (which ends at %d)", sb.thumb, g.grid.Max.X)
	}
	room := sb.info.Lines - sb.info.Rows
	if sb.thumb.Max.Y < sb.track.Max.Y-1 {
		t.Errorf("at the bottom, the thumb is at %v in %v", sb.thumb, sb.track)
	}

	// It shows without being scrolled or pointed at.
	bg := paletteFor(g.eng.Theme()).paneBG
	if inked(img, sb.thumb, bg) == 0 || inked(img, sb.track, bg) == 0 {
		t.Error("at the bottom, the scrollbar isn't drawn")
	}

	// Scrolled back, the thumb is higher up.
	g.mu.Lock()
	g.eng.ScrollTo(room / 2)
	g.mu.Unlock()
	img = g.draw(t, r, 900, 500)
	mid := (sb.track.Min.Y + sb.track.Max.Y) / 2
	if sb.thumb.Min.Y > mid || sb.thumb.Max.Y < mid {
		t.Errorf("half way back, the thumb is at %v in %v", sb.thumb, sb.track)
	}
	if inked(img, sb.thumb, bg) == 0 {
		t.Error("scrolled back, the thumb isn't drawn")
	}

	// Dragging the thumb to the top goes to the oldest line; clicking
	// the bottom of the track, back to the newest.
	grab := pointPos(image.Pt(sb.thumb.Min.X+1, sb.thumb.Min.Y+2))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: grab, Time: time.Second},
		pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pointPos(image.Pt(sb.thumb.Min.X+1, 0)), Time: time.Second},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pointPos(image.Pt(sb.thumb.Min.X+1, 0)), Time: time.Second},
	)
	g.draw(t, r, 900, 500)
	if sb.info.Back != tm.ScrollbackLines() {
		t.Errorf("dragged to the top: %d back, want %d", sb.info.Back, tm.ScrollbackLines())
	}
	click(r, image.Pt(sb.track.Min.X+1, sb.track.Max.Y-1), pointer.ButtonPrimary, 2*time.Second)
	g.draw(t, r, 900, 500)
	if sb.info.Back != 0 {
		t.Errorf("clicked the bottom: %d back", sb.info.Back)
	}
	g.mu.Lock()
	sel := g.eng.Selected()
	g.mu.Unlock()
	if sel != "" {
		t.Errorf("using the scrollbar selected %q", sel)
	}
}

func TestScreenText(t *testing.T) {
	line := func(s string, w int) uv.Line {
		l := uv.NewLine(w)
		x := 0
		for _, r := range s {
			l[x] = uv.Cell{Content: string(r), Width: 1}
			x++
		}
		return l
	}
	scr := ui.Screen{Lines: []uv.Line{line("hello", 10), line("😀 $ ls", 10), line("", 10)}}
	scr.Cursor = tea.NewCursor(6, 1) // just after "ls"
	text, caret, row := screenText(scr)
	if text != "hello\n😀 $ ls\n" {
		t.Errorf("text %q", text)
	}
	// "hello\n" is 6, the emoji 2 UTF-16 units, then " $ ls".
	if caret != 6+2+5 || row != 1 {
		t.Errorf("caret %d on row %d, want 13 on 1", caret, row)
	}
	scr.Cursor = tea.NewCursor(4, 2)
	if text, caret, _ := screenText(scr); caret != len("hello\n😀 $ ls\n")-2+4 || !strings.HasSuffix(text, "    ") {
		t.Errorf("caret past the text: %d in %q", caret, text)
	}
	scr.Cursor = nil
	if text, caret, _ := screenText(scr); caret != utf16Len(text) {
		t.Errorf("no cursor: caret %d, want the end", caret)
	}
	if got := accessLabel([]ui.TabInfo{{Label: "a"}, {Label: "~/src", Active: true}}); got != "Terminal, tab 2 of 2: ~/src" {
		t.Errorf("label %q", got)
	}
}

func TestSettingsKeyAndFonts(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	r.Queue(windowKey(","))
	g.draw(t, r, 900, 500)
	g.mu.Lock()
	lw := g.eng.List(10)
	open := lw != nil && strings.HasPrefix(lw.Title, "Settings")
	g.mu.Unlock()
	if !open {
		t.Error("⌘, (ctrl+shift+,) didn't open the settings")
	}

	// A font size chosen there: the next frame draws bigger text.
	before := g.m
	g.windowSetting("font-size", "20")
	g.draw(t, r, 900, 500)
	if g.fontSize != 20 || g.baseSize != 20 || g.m.h <= before.h {
		t.Errorf("font-size 20: size %v, cell %+v (was %+v)", g.fontSize, g.m, before)
	}
	g.windowSetting("font", "Go Mono")
	g.windowSetting("font-ligatures", "false")
	g.draw(t, r, 900, 500)
	if g.ligatures || g.m.px == 0 {
		t.Errorf("ligatures %v, measured %v", g.ligatures, g.m.px)
	}
}

func TestSplitKeys(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	r.Queue(windowKey("D"))
	g.draw(t, r, 900, 500)
	right := g.eng.Screen().Pane
	if right.Left == 0 || right.Left+right.Cols != g.cols {
		t.Fatalf("after split beside, the pane with the keyboard is at %+v of %d columns", right, g.cols)
	}
	// ⌘⌥← (ctrl+shift+alt+← elsewhere): the left pane, the tab's first.
	left := windowKey(key.NameLeftArrow)
	left.Modifiers |= key.ModAlt
	r.Queue(left)
	g.draw(t, r, 900, 500)
	if p := g.eng.Screen().Pane; p.Left != 0 {
		t.Fatalf("⌘⌥← should go to the left pane: %+v", p)
	}
	// Its scrollbar is at its own right edge, not the window's.
	tm := g.eng.TabTerm(0)
	for i := 0; i < 300; i++ {
		tm.Feed([]byte("line\r\n"))
	}
	g.draw(t, r, 900, 500)
	p := g.eng.Screen().Pane
	if edge := g.grid.Min.X + (p.Left+p.Cols)*g.m.w; g.sbar.thumb.Empty() || g.sbar.thumb.Max.X > edge {
		t.Errorf("the left pane's scrollbar %v should end by its edge at %d", g.sbar.thumb, edge)
	}
	r.Queue(windowKey("W"))
	g.draw(t, r, 900, 500)
	if p := g.eng.Screen().Pane; p.Left != 0 || p.Cols != g.cols || len(g.eng.Tabs()) != 1 {
		t.Errorf("⌘W should close the pane, leaving one tab of one pane: %+v, %d tabs", p, len(g.eng.Tabs()))
	}
}
