// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"github.com/colboycolinmeeks/kooperconsole/internal/history"
	"github.com/colboycolinmeeks/kooperconsole/internal/session"
	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

var clock = time.Date(2026, 12, 7, 14, 32, 0, 0, time.Local)

// testWin is a window with no screen: tabs whose terminals have no
// programs, drawn headlessly. Its font is Go Mono, the same everywhere.
func testWin(t *testing.T, theme string) (*win, *input.Router) {
	t.Helper()
	return testWinWith(t, theme, nil)
}

// testWinWith is testWin, with its engine's settings changed by change
// first.
func testWinWith(t testing.TB, theme string, change func(*ui.Config)) (*win, *input.Router) {
	t.Helper()
	home := t.TempDir()
	hist, _ := history.Open("")
	th, _ := ui.LookupTheme(theme)
	cfg := ui.Config{
		Theme: th, Shell: "/bin/zsh", Prefix: "ctrl+]", Restore: "pinned", Home: home, StartDir: home,
		Dirs:         session.Dirs{Config: filepath.Join(home, ".config"), State: filepath.Join(home, ".state"), Cache: filepath.Join(home, ".cache")},
		CopyOnSelect: true, ClockFormat: "Mon 2 Jan 15:04", TermProgram: "kc",
		Now:           func() time.Time { return clock },
		Start:         func(o term.Options) (*term.Term, error) { return term.New(o), nil },
		Copy:          func(string) error { return nil },
		Paste:         func() (string, error) { return "", nil },
		History:       hist,
		Notify:        func(string, string) {},
		NativeWindows: true,
	}
	if change != nil {
		change(&cfg)
	}
	eng, err := ui.NewEngine(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(eng.Shutdown)
	g := &win{eng: eng, focused: true, prefix: "ctrl+]", baseSize: 13, fontSize: 13}
	g.strip.hover, g.strip.drag = -1, -1
	g.mono = font.Font{Typeface: "Go Mono"}
	g.shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Collection()))
	return g, new(input.Router)
}

// draw renders a frame w by h and returns it.
func (g *win) draw(t *testing.T, r *input.Router, w, h int) *image.RGBA {
	t.Helper()
	hw, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skip("no GPU to draw with:", err)
	}
	defer hw.Release()
	var ops op.Ops
	gtx := layout.Context{
		Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, h)), Now: time.Now(), Source: r.Source(),
	}
	g.frame(gtx)
	r.Frame(&ops)
	if err := hw.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: image.Pt(w, h)})
	if err := hw.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("KC_FRAMES"); dir != "" {
		f, _ := os.Create(filepath.Join(dir, strings.ReplaceAll(t.Name(), "/", "-")+".png"))
		png.Encode(f, img)
		f.Close()
	}
	return img
}

func near(a color.Color, b color.NRGBA) bool {
	r, g, bl, _ := a.RGBA()
	d := func(x uint32, y uint8) int { return abs(int(x>>8) - int(y)) }
	return d(r, b.R) < 12 && d(g, b.G) < 12 && d(bl, b.B) < 12
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// inked counts the pixels in r that aren't bg.
func inked(img *image.RGBA, r image.Rectangle, bg color.NRGBA) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if !near(img.At(x, y), bg) {
				n++
			}
		}
	}
	return n
}

func TestWindowDrawsTheStripTheGridAndTheCursor(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	g.eng.TabTerm(0).Feed([]byte("hello"))
	img := g.draw(t, r, 900, 500)
	g.mu.Lock()
	p := paletteFor(g.eng.Theme())
	view := g.eng.View()
	g.mu.Unlock()
	if !near(img.At(450, 3), p.stripBG) {
		t.Errorf("the strip: %v, want %v", img.At(450, 3), p.stripBG)
	}
	if !near(img.At(450, g.grid.Min.Y+5*g.m.h), p.paneBG) {
		t.Errorf("the pane: %v", img.At(450, g.grid.Min.Y+5*g.m.h))
	}
	// "hello" on the terminal's first line, at the top of the grid (the
	// location line is at the bottom, above the footer).
	row := image.Rect(g.grid.Min.X, g.grid.Min.Y, g.grid.Min.X+5*g.m.w, g.grid.Min.Y+g.m.h)
	if n := inked(img, row, p.paneBG); n < 40 {
		t.Errorf("hello has %d pixels of text", n)
	}
	// The location line, a band of its own colour just above the footer.
	loc := g.grid.Min.Y + (g.rows-2)*g.m.h + g.m.h/2
	foot := g.grid.Min.Y + (g.rows-1)*g.m.h + g.m.h/2
	if c := img.At(890, loc); near(c, p.paneBG) || near(c, color.NRGBAModel.Convert(img.At(890, foot)).(color.NRGBA)) {
		t.Errorf("the location line %v should differ from the pane %v and the footer %v", c, p.paneBG, img.At(890, foot))
	}
	if view.Cursor == nil {
		t.Fatalf("no cursor in the view")
	}
	cell := image.Rectangle{Min: image.Pt(g.grid.Min.X+view.Cursor.X*g.m.w, g.grid.Min.Y+view.Cursor.Y*g.m.h)}
	cell.Max = cell.Min.Add(image.Pt(g.m.w, g.m.h))
	if n := inked(img, cell, p.paneBG); n < g.m.w*g.m.h/2 {
		t.Errorf("cursor at %d,%d: %d pixels drawn", view.Cursor.X, view.Cursor.Y, n)
	}
}

func TestBoxLinesMeetAcrossRows(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 600, 300)
	g.eng.TabTerm(0).Feed([]byte("┌──┐\r\n│  │\r\n└──┘"))
	img := g.draw(t, r, 600, 300)
	p := paletteFor(g.eng.Theme())
	// The │ runs unbroken down the first column, from the corner to the
	// one below.
	x := g.grid.Min.X + g.m.w/2
	for y := g.grid.Min.Y + g.m.h/2; y < g.grid.Min.Y+2*g.m.h+g.m.h/2; y++ {
		if near(img.At(x, y), p.paneBG) {
			t.Fatalf("a gap in the line at y=%d (cell height %d)", y, g.m.h)
		}
	}
}

func (g *win) content() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.eng.View().Content
}

func (g *win) tabs() []ui.TabInfo {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.eng.Tabs()
}

// settle waits for the commands the engine started to deliver.
func settle() { time.Sleep(50 * time.Millisecond) }

func TestKeysAndTextGoToKc(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	r.Queue(key.Event{Name: "]", Modifiers: key.ModCtrl, State: key.Press})
	g.draw(t, r, 900, 500)
	if !strings.Contains(g.content(), "kc menu") {
		t.Fatalf("ctrl+] should open the menu:\n%s", g.content())
	}
	r.Queue(key.EditEvent{Text: "t"})
	g.draw(t, r, 900, 500)
	if n := len(g.tabs()); n != 2 {
		t.Errorf("t in the menu: %d tabs", n)
	}
	// A shortcut: ⌘W on macOS, ctrl+shift+W elsewhere.
	mods := key.ModCommand
	if runtime.GOOS != "darwin" {
		mods = key.ModCtrl | key.ModShift
	}
	r.Queue(key.Event{Name: "W", Modifiers: mods, State: key.Press})
	g.draw(t, r, 900, 500)
	if n := len(g.tabs()); n != 1 {
		t.Errorf("close tab: %d tabs", n)
	}
	r.Queue(key.Event{Name: "=", Modifiers: mods, State: key.Press})
	g.draw(t, r, 900, 500)
	if g.fontSize != 14 {
		t.Errorf("zoom in: %v", g.fontSize)
	}
}

func TestTeaKey(t *testing.T) {
	for _, c := range []struct {
		name key.Name
		mods key.Modifiers
		goos string
		want string // "" for text, left to the edit events
	}{
		{"A", 0, "darwin", ""},
		{"A", key.ModShift, "linux", ""},
		{"A", key.ModCtrl, "darwin", "ctrl+a"},
		{"A", key.ModCtrl | key.ModShift, "linux", "ctrl+shift+a"},
		{"]", key.ModCtrl, "darwin", "ctrl+]"},
		{"A", key.ModAlt, "darwin", ""},
		{"A", key.ModAlt, "linux", "alt+a"},
		{key.NameReturn, 0, "darwin", "enter"},
		{key.NameTab, key.ModShift, "darwin", "shift+tab"},
		{key.NameLeftArrow, key.ModShift, "darwin", "shift+left"},
		{key.NameDeleteBackward, 0, "darwin", "backspace"},
		{key.NamePageUp, key.ModShift, "darwin", "shift+pgup"},
		{key.NameSpace, 0, "darwin", ""},
		{key.NameSpace, key.ModCtrl, "darwin", "ctrl+space"},
		{"T", key.ModCommand, "darwin", ""},
		{key.NameShift, key.ModShift, "darwin", ""},
	} {
		msg, ok := teaKey(key.Event{Name: c.name, Modifiers: c.mods}, c.goos)
		got := ""
		if ok {
			got = msg.String()
		}
		if got != c.want {
			t.Errorf("%s %v on %s: %q, want %q", c.name, c.mods, c.goos, got, c.want)
		}
	}
}

func click(r *input.Router, at image.Point, b pointer.Buttons, when time.Duration) {
	pos := f32.Pt(float32(at.X), float32(at.Y))
	r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: b, Position: pos, Time: when},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos, Time: when},
	)
}

func centre(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }

func TestTabStripByMouse(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	// + opens a tab.
	click(r, centre(g.strip.plus), pointer.ButtonPrimary, time.Second)
	g.draw(t, r, 900, 500)
	tabs := g.tabs()
	if len(tabs) != 2 || !tabs[1].Active {
		t.Fatalf("+ should open a tab and go to it: %+v", tabs)
	}
	g.draw(t, r, 900, 500)
	// A click goes to a tab.
	click(r, centre(g.strip.boxes[0].r), pointer.ButtonPrimary, 2*time.Second)
	g.draw(t, r, 900, 500)
	if !g.tabs()[0].Active {
		t.Errorf("click on the first tab")
	}
	// A double-click renames it.
	click(r, centre(g.strip.boxes[0].r), pointer.ButtonPrimary, 2*time.Second+100*time.Millisecond)
	g.draw(t, r, 900, 500)
	if !g.tabs()[0].Editing {
		t.Errorf("double-click should edit the name")
	}
	r.Queue(key.EditEvent{Text: "web"})
	g.draw(t, r, 900, 500)
	r.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	g.draw(t, r, 900, 500)
	if tb := g.tabs()[0]; tb.Label != "web" || tb.Editing {
		t.Errorf("renamed: %+v", tb)
	}
	// Right-click shows the tab's menu; pin pins.
	click(r, centre(g.strip.boxes[1].r), pointer.ButtonSecondary, 5*time.Second)
	g.draw(t, r, 900, 500)
	if g.menu == nil || g.menu.tab != 1 {
		t.Fatalf("right-click should open the tab's menu")
	}
	g.draw(t, r, 900, 500)
	click(r, centre(g.menu.rows[1]), pointer.ButtonPrimary, 6*time.Second)
	g.draw(t, r, 900, 500)
	settle()
	tabs = g.tabs()
	if g.menu != nil || !tabs[0].Pinned || tabs[0].Label == "web" {
		t.Errorf("pin from the menu: the pinned tab moves first: %+v", tabs)
	}
	// The middle button closes an unpinned tab; a pinned one stays.
	g.draw(t, r, 900, 500)
	click(r, centre(g.strip.boxes[0].r), pointer.ButtonTertiary, 8*time.Second)
	g.draw(t, r, 900, 500)
	if len(g.tabs()) != 2 {
		t.Errorf("middle-click closed a pinned tab")
	}
	click(r, centre(g.strip.boxes[1].r), pointer.ButtonTertiary, 9*time.Second)
	g.draw(t, r, 900, 500)
	if tabs := g.tabs(); len(tabs) != 1 || !tabs[0].Pinned {
		t.Errorf("middle-click should close the other: %+v", tabs)
	}
}

func TestClicksInTheGridGoToKc(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	g.eng.TabTerm(0).Feed([]byte("hello world"))
	g.draw(t, r, 900, 500)
	// A double-click on a word selects it (kc's own selection).
	at := image.Pt(g.grid.Min.X+8*g.m.w+2, g.grid.Min.Y+2)
	click(r, at, pointer.ButtonPrimary, time.Second)
	click(r, at, pointer.ButtonPrimary, time.Second+50*time.Millisecond)
	g.draw(t, r, 900, 500)
	if !strings.Contains(g.content(), "world") {
		t.Fatal("no text")
	}
	g.mu.Lock()
	got := g.eng.Selected()
	g.mu.Unlock()
	if got != "world" {
		t.Errorf("double-click selected %q", got)
	}
}

func TestThemesFromTheStrip(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	// Right-click on the empty strip: the themes.
	click(r, image.Pt(800, g.tabH/2), pointer.ButtonSecondary, time.Second)
	g.draw(t, r, 900, 500)
	if g.menu == nil || g.menu.tab != -1 {
		t.Fatal("right-click on the strip should list the themes")
	}
	g.mu.Lock()
	items := g.menuItems()
	g.mu.Unlock()
	if len(items) != len(ui.ThemeOrder) || !strings.HasSuffix(items[0].label, "✓") {
		t.Errorf("themes menu: %+v", items)
	}
	g.draw(t, r, 900, 500)
	click(r, centre(g.menu.rows[2]), pointer.ButtonPrimary, 2*time.Second) // bw
	img := g.draw(t, r, 900, 500)
	g.mu.Lock()
	name := g.eng.ThemeName()
	g.mu.Unlock()
	if name != "bw" {
		t.Fatalf("theme: %s", name)
	}
	// Black and white in the window: black on white.
	white := color.NRGBA{0xff, 0xff, 0xff, 0xff}
	if !near(img.At(450, g.grid.Min.Y+5*g.m.h), white) {
		t.Errorf("bw pane: %v", img.At(450, g.grid.Min.Y+5*g.m.h))
	}
	// And wb, its inverse: white on black, with a white strip.
	g.mu.Lock()
	g.eng.SetTheme("wb")
	g.mu.Unlock()
	img = g.draw(t, r, 900, 500)
	black := color.NRGBA{0, 0, 0, 0xff}
	if !near(img.At(450, g.grid.Min.Y+5*g.m.h), black) || !near(img.At(800, 3), white) {
		t.Errorf("wb: pane %v, strip %v", img.At(450, g.grid.Min.Y+5*g.m.h), img.At(800, 3))
	}
}

func TestPlaceInCells(t *testing.T) {
	// "a->b" shaped by a font with a ligature: a, one glyph for "->"
	// (a cluster of two characters), b. Advances that don't match the cell
	// must not move b off its cell.
	gs := []text.Glyph{
		{X: fixed.I(100), Runes: 1, Flags: text.FlagClusterBreak},
		{X: fixed.I(107), Runes: 2, Flags: text.FlagClusterBreak},
		{X: fixed.I(122), Runes: 1, Flags: text.FlagClusterBreak},
	}
	placeInCells(gs, 8)
	for i, want := range []int{100, 108, 124} {
		if gs[i].X != fixed.I(want) {
			t.Errorf("glyph %d at %v, want %d", i, gs[i].X.Round(), want)
		}
	}
	// One character drawn as two glyphs (a letter and its accent) keeps
	// the accent's offset from its letter.
	gs = []text.Glyph{
		{X: fixed.I(0)},
		{X: fixed.I(3), Runes: 1, Flags: text.FlagClusterBreak},
		{X: fixed.I(9), Runes: 1, Flags: text.FlagClusterBreak},
	}
	placeInCells(gs, 10)
	for i, want := range []int{0, 3, 10} {
		if gs[i].X != fixed.I(want) {
			t.Errorf("combining: glyph %d at %v, want %d", i, gs[i].X.Round(), want)
		}
	}
}

func TestFontList(t *testing.T) {
	e := emojiFont()
	if got := fontList("Fira Code"); got != "Fira Code, "+e+", "+symbolFont()+", Go Mono" {
		t.Errorf("fontList(Fira Code) = %q", got)
	}
	if got := fontList("go mono, Fira Code"); got != "Fira Code, "+e+", "+symbolFont()+", go mono" {
		t.Errorf("Go Mono goes last: %q", got)
	}
	if got := fontList(""); !strings.HasPrefix(got, strings.Split(DefaultFont(), ",")[0]) || !strings.Contains(got, e) {
		t.Errorf("default: %q", got)
	}
	for s, want := range map[string]bool{"😀": true, "❤️": true, "🇬🇧": true, "☕": true, "日": false, "a": false, "─": false} {
		if isEmoji(s) != want {
			t.Errorf("isEmoji(%q) = %v", s, !want)
		}
	}
}

func TestColourEmoji(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs Apple Color Emoji")
	}
	g, r := testWin(t, "blue")
	g.shaper = text.NewShaper(text.WithCollection(gofont.Collection())) // with the system's fonts
	g.mono = font.Font{Typeface: font.Typeface(fontList("Go Mono"))}
	g.draw(t, r, 600, 200)
	g.eng.TabTerm(0).Feed([]byte("😀"))
	img := g.draw(t, r, 600, 200)
	cell := image.Rect(g.grid.Min.X, g.grid.Min.Y, g.grid.Min.X+2*g.m.w, g.grid.Min.Y+g.m.h)
	yellow := 0
	for y := cell.Min.Y; y < cell.Max.Y; y++ {
		for x := cell.Min.X; x < cell.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.R > 180 && c.G > 120 && c.B < 90 {
				yellow++
			}
		}
	}
	if yellow < 10 {
		t.Errorf("the emoji isn't in colour in its cells (%d yellow pixels)", yellow)
	}
}

func TestNativeWindows(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 1000, 560)
	// The theme window is the window's own panel, not text in the grid.
	g.do(func(e *ui.Engine) tea.Cmd { return e.Run("c") })
	g.draw(t, r, 1000, 560)
	if g.panel == nil || !g.panel.list || len(g.panel.hits) != len(ui.ThemeOrder) {
		t.Fatalf("no theme panel: %+v", g.panel)
	}
	if c := g.content(); strings.Contains(c, "┌") || strings.Contains(c, "kooper") {
		t.Errorf("the theme window is drawn as text too:\n%s", c)
	}
	// The wheel moves through it, and the theme shows as it goes.
	pos := f32.Pt(float32(centre(g.panel.r).X), float32(centre(g.panel.r).Y))
	r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: pos, Scroll: f32.Pt(0, float32(g.panel.rowH)), Time: time.Second})
	g.draw(t, r, 1000, 560)
	if g.eng.ThemeName() != ui.ThemeOrder[1] {
		t.Errorf("the wheel: theme %s", g.eng.ThemeName())
	}
	// A click chooses.
	last := g.panel.hits[len(g.panel.hits)-1]
	click(r, centre(last.r), pointer.ButtonPrimary, 2*time.Second)
	g.draw(t, r, 1000, 560)
	g.draw(t, r, 1000, 560)
	if name := g.eng.ThemeName(); name != ui.ThemeOrder[len(ui.ThemeOrder)-1] || g.panel != nil {
		t.Errorf("click: theme %s, panel %v", name, g.panel)
	}

	// The menu: a click on an action runs it.
	r.Queue(key.Event{Name: "]", Modifiers: key.ModCtrl, State: key.Press})
	g.draw(t, r, 1000, 560)
	if g.panel == nil || g.panel.list {
		t.Fatalf("no menu panel")
	}
	var newTab image.Rectangle
	for _, h := range g.panel.hits {
		if h.key == "t" {
			newTab = h.r
		}
	}
	click(r, centre(newTab), pointer.ButtonPrimary, 3*time.Second)
	g.draw(t, r, 1000, 560)
	settle()
	if n := len(g.tabs()); n != 2 || g.panel != nil {
		t.Errorf("new tab from the menu: %d tabs, panel %v", n, g.panel)
	}

	// A click outside a window closes it.
	g.do(func(e *ui.Engine) tea.Cmd { return e.Run("h") })
	g.draw(t, r, 1000, 560)
	if g.panel == nil {
		t.Fatalf("no history panel")
	}
	click(r, image.Pt(5, 540), pointer.ButtonPrimary, 4*time.Second)
	g.draw(t, r, 1000, 560)
	g.mu.Lock()
	open := g.eng.List(5) != nil
	g.mu.Unlock()
	if open || g.panel != nil {
		t.Errorf("a click outside should close the window")
	}
}

func TestColouredTabsStandOut(t *testing.T) {
	for _, theme := range ui.ThemeOrder {
		t.Run(theme, func(t *testing.T) {
			g, r := testWin(t, theme)
			g.mu.Lock()
			g.eng.Run("t")
			g.eng.Run("t")
			g.eng.SetTabColour(0, "red") // the current tab
			g.eng.SetTabColour(1, "orange")
			g.eng.SelectTab(0)
			g.mu.Unlock()
			img := g.draw(t, r, 900, 300)
			g.mu.Lock()
			boxes := append([]tabBox(nil), g.strip.boxes...)
			g.mu.Unlock()
			if len(boxes) < 3 {
				t.Fatalf("%d tabs drawn", len(boxes))
			}
			// A coloured tab is filled with its colour: in full when it's
			// current, a little quieter when not. The plain one isn't.
			red, _ := nrgba(lipgloss.Color("160"))
			orange, _ := nrgba(lipgloss.Color("166"))
			th, _ := ui.LookupTheme(theme)
			quiet := mix(orange, paletteFor(th).stripBG, 0.3)
			mostly := func(b tabBox, c color.NRGBA) bool {
				r := b.r.Inset(8)
				n, all := 0, 0
				for y := r.Min.Y; y < r.Max.Y; y++ {
					for x := r.Min.X; x < r.Max.X; x++ {
						all++
						if near(img.At(x, y), c) {
							n++
						}
					}
				}
				return n*2 > all
			}
			if !mostly(boxes[0], red) {
				t.Errorf("the current tab should be filled with red")
			}
			if !mostly(boxes[1], quiet) {
				t.Errorf("the other tab should be filled with a quieter orange")
			}
			has := func(b tabBox, c color.NRGBA, _ bool) bool { return mostly(b, c) }
			if has(boxes[2], red, false) || has(boxes[2], orange, false) || has(boxes[2], red, true) || has(boxes[2], orange, true) {
				t.Errorf("the plain tab has a colour")
			}
		})
	}
}

func TestTabColourMenu(t *testing.T) {
	g, _ := testWin(t, "blue")
	g.mu.Lock()
	defer g.mu.Unlock()
	g.eng.SetTabColour(0, "blue")
	g.menu = &tabMenu{tab: 0, sel: -1}
	found := false
	for _, it := range g.menuItems() {
		if it.key == "k" && it.label == "tab colour…" {
			found = true
		}
	}
	if !found {
		t.Errorf("the tab menu has tab colour…: %+v", g.menuItems())
	}
	// Choosing it shows the colours, the one in use ticked.
	g.menu = &tabMenu{tab: 0, sel: -1, colours: true}
	items := g.menuItems()
	if len(items) != len(ui.TabColourNames())+1 || items[0].key != "colour:" {
		t.Fatalf("no colour and each colour: %+v", items)
	}
	for _, it := range items {
		if strings.HasSuffix(it.label, "✓") != (it.key == "colour:blue") {
			t.Errorf("only blue is ticked: %+v", it)
		}
	}
}

func TestPlainTabsHaveEdges(t *testing.T) {
	for _, theme := range ui.ThemeOrder {
		t.Run(theme, func(t *testing.T) {
			g, r := testWin(t, theme)
			g.mu.Lock()
			g.eng.Run("t")
			g.eng.Run("t")
			g.eng.Run("t")
			g.eng.SelectTab(1)
			p := paletteFor(g.eng.Theme())
			g.mu.Unlock()
			img := g.draw(t, r, 900, 300)
			g.mu.Lock()
			boxes := append([]tabBox(nil), g.strip.boxes...)
			g.mu.Unlock()
			if len(boxes) < 4 {
				t.Fatalf("%d tabs drawn", len(boxes))
			}
			// Each tab that isn't current is a shape of its own, not text
			// on the bare strip; the strip shows between tabs.
			for _, i := range []int{0, 2, 3} {
				b := boxes[i].r
				in := image.Pt(b.Min.X+4, b.Min.Y+b.Dy()/2)
				if near(img.At(in.X, in.Y), p.stripBG) {
					t.Errorf("tab %d: %v is the strip's colour", i, img.At(in.X, in.Y))
				}
				gap := image.Pt(b.Max.X+1, b.Min.Y+b.Dy()/2)
				if i < 3 && !near(img.At(gap.X, gap.Y), p.stripBG) {
					t.Errorf("between tabs %d and %d: %v, want the strip", i, i+1, img.At(gap.X, gap.Y))
				}
			}
		})
	}
}

// A working tab's spinner turns: its braille frames are drawn as dots, so
// two frames differ. (From the font, they were the same empty box.)
func TestSpinnerTurns(t *testing.T) {
	now := clock
	var ids []string
	g, r := testWinWith(t, "blue", func(c *ui.Config) {
		c.Now = func() time.Time { return now }
		c.Start = func(o term.Options) (*term.Term, error) {
			ids = append(ids, o.ID)
			return term.New(o), nil
		}
	})
	g.draw(t, r, 600, 200)
	g.update(ui.EventMsg(term.Event{Kind: term.EvStatus, Tab: ids[0], Status: term.Status{State: "working", Progress: -1}}))
	tabAt := func() *image.RGBA {
		img := g.draw(t, r, 600, 200)
		g.mu.Lock()
		box := g.strip.boxes[0].r
		g.mu.Unlock()
		out := image.NewRGBA(box)
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				out.Set(x, y, img.At(x, y))
			}
		}
		return out
	}
	icon := func() string {
		g.mu.Lock()
		defer g.mu.Unlock()
		return g.eng.Tabs()[0].Icon
	}
	first, a := icon(), tabAt()
	now = now.Add(100 * time.Millisecond)
	g.update(ui.RedrawMsg{})
	second, b := icon(), tabAt()
	if first == second || !isBraille([]rune(first)[0]) || !isBraille([]rune(second)[0]) {
		t.Fatalf("icons %q then %q: want two spinner frames", first, second)
	}
	if bytes.Equal(a.Pix, b.Pix) {
		t.Errorf("the tab looks the same with %q and %q: the spinner isn't drawn", first, second)
	}
}

func TestBrailleDots(t *testing.T) {
	for _, tc := range []struct {
		ch   rune
		dots int
	}{{'⠀', 0}, {'⠁', 1}, {'⠋', 3}, {'⣿', 8}} {
		n := 0
		for col := range 2 {
			for row := range 4 {
				if (tc.ch-0x2800)&brailleDots[col][row] != 0 {
					n++
				}
			}
		}
		if n != tc.dots {
			t.Errorf("%q: %d dots, want %d", tc.ch, n, tc.dots)
		}
	}
}
