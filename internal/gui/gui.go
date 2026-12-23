// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

// Package gui is Kooper Console as a desktop app: a window drawn with Gio,
// with the tabs in a real tab strip and each tab's terminal below it,
// drawn as text on a grid. Everything else, the shells, keys, menus and
// windows, is kc's own engine (ui.Engine), the same as in a terminal.
package gui

import (
	"image"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
	"github.com/colboycolinmeeks/kooperconsole/internal/weblink"
)

// Available reports whether this kc was built with its window.
const Available = true

// Options are the window's own settings.
type Options struct {
	Font      string  // typefaces for the terminal, comma separated; "" the system's monospace
	FontSize  float32 // in points; 0 is 13
	Ligatures bool    // let the font join characters (-> != ===), where it can
}

// DefaultFont is the terminal's typeface on this system, with Go Mono
// (built in) for anything it lacks.
func DefaultFont() string {
	switch runtime.GOOS {
	case "darwin":
		return "Menlo, Go Mono"
	case "windows":
		return "Cascadia Mono, Consolas, Go Mono"
	}
	return "DejaVu Sans Mono, Liberation Mono, Go Mono"
}

// emojiFont is the system's colour emoji typeface.
func emojiFont() string {
	switch runtime.GOOS {
	case "darwin":
		return "Apple Color Emoji"
	case "windows":
		return "Segoe UI Emoji"
	}
	return "Noto Color Emoji"
}

// symbolFont is a typeface the system has with the symbols that typefaces
// for code often lack, such as the ⎇ before kc's git branch.
func symbolFont() string {
	switch runtime.GOOS {
	case "darwin":
		return "Apple Symbols"
	case "windows":
		return "Segoe UI Symbol"
	}
	return "DejaVu Sans"
}

// fontList is the terminal's typefaces: the ones asked for, then the
// system's emoji and symbols, then Go Mono, built in, for anything else.
func fontList(want string) string {
	if strings.TrimSpace(want) == "" {
		want = DefaultFont()
	}
	var out []string
	seen := map[string]bool{}
	for _, f := range append(strings.Split(want, ","), emojiFont(), symbolFont(), "Go Mono") {
		f = strings.TrimSpace(f)
		if f != "" && !seen[strings.ToLower(f)] {
			seen[strings.ToLower(f)] = true
			out = append(out, f)
		}
	}
	// Go Mono last: it has a glyph for nearly everything, so nothing after
	// it would ever be asked.
	for i, f := range out {
		if strings.EqualFold(f, "Go Mono") {
			out = append(append(out[:i:i], out[i+1:]...), f)
			break
		}
	}
	return strings.Join(out, ", ")
}

// win is the window and everything drawn in it.
type win struct {
	w     *app.Window
	ready atomic.Bool

	// mu guards eng: the window's goroutine and the goroutines that
	// deliver the engine's messages both use it.
	mu  sync.Mutex
	eng *ui.Engine

	shaper    *text.Shaper
	mono      font.Font
	fontSize  float32 // points, changed by zooming
	ligatures bool
	baseSize  float32

	m       metrics // the grid's cell size, for the font and scale now
	cols    int     // the grid's size, as last told to the engine
	rows    int
	grid    image.Rectangle // where the text grid is drawn
	tabH    int             // the tab strip's height
	focused bool
	title   string
	metric  unit.Metric // the window's scale, from its last frame

	strip  strip     // the tab strip's layout and mouse state
	mouse  mouseGrid // the mouse over the grid
	menu   *tabMenu  // a tab's right-click menu, when open
	panel  *panel    // kc's menu or a list window, when open
	keys   int       // a tag for keyboard focus
	prefix string    // kc's prefix key, which opens its menu

	buf      *uv.Buffer         // kc's screen, as last drawn
	cache    rowCache           // the screen's rows, kept drawn between frames
	clip     clipState          // copies and pastes waiting for a frame
	sbar     scrollbar          // the scrollbar at the right edge
	menuQ    menuQueue          // the menu bar's choices, waiting for a frame
	access   accessState        // what screen readers were last told
	fonts    fontQueue          // font settings changed, waiting for a frame
	hover    *link              // the link under the mouse, while ⌘ (ctrl) is held
	openLink func(string) error // opens a link: weblink.Open, but not in tests

	native   nativeWin // the system's window: its title, size and place
	stateDir string    // where the window's size is kept, where the system doesn't
}

// AppID names the app to the desktop: assets/kooper-console.desktop must
// have the same name.
const AppID = "kooper-console"

// Run opens the window and runs kc in it until it closes. It must be
// called on the main goroutine, and doesn't return: the process exits
// when the window closes.
func Run(cfg ui.Config, opt Options) error {
	// The name Linux desktops match the window to its .desktop file by
	// (Wayland's app_id, X11's WM_CLASS).
	app.ID = AppID
	g := &win{w: new(app.Window), focused: true, prefix: cfg.Prefix, stateDir: cfg.Dirs.State, openLink: weblink.Open}
	g.strip.hover, g.strip.drag = -1, -1
	g.baseSize = opt.FontSize
	if g.baseSize <= 0 {
		g.baseSize = 13
	}
	g.fontSize = g.baseSize
	g.mono = font.Font{Typeface: font.Typeface(fontList(opt.Font))}
	g.ligatures = opt.Ligatures
	g.shaper = text.NewShaper(text.WithCollection(gofont.Collection()))

	events := make(chan term.Event, 1024)
	cfg.Events = events
	cfg.Dirty = g.invalidate
	cfg.Notify = newNotifier(showNotification).notify
	cfg.NativeWindows = true
	cfg.WindowSetting = g.windowSetting
	if cfg.Copy == nil {
		cfg.Copy = g.copyText
	}
	if cfg.Paste == nil {
		cfg.Paste = g.pasteText
	}
	eng, err := ui.NewEngine(cfg)
	if err != nil {
		return err
	}
	g.eng = eng
	g.native.start(g)
	size := g.native.initialSize(g.stateDir, [2]unit.Dp{1100, 700})
	g.w.Option(app.Title("Kooper Console"), app.Size(size[0], size[1]), app.MinSize(unit.Dp(360), unit.Dp(200)))
	go func() {
		for ev := range events {
			g.update(ui.EventMsg(ev))
		}
	}()
	go func() {
		g.run(eng.Init())
		os.Exit(g.loop())
	}()
	app.Main()
	return nil
}

// loop handles the window's events until it closes.
func (g *win) loop() int {
	var ops op.Ops
	for {
		switch e := g.w.Event().(type) {
		case app.DestroyEvent:
			g.native.save(g.stateDir, g.metric)
			g.mu.Lock()
			g.eng.Shutdown()
			g.mu.Unlock()
			if e.Err != nil {
				return 1
			}
			return 0
		case app.ViewEvent:
			g.native.viewEvent(e)
		case app.ConfigEvent:
			g.native.configured(e.Config)
			if e.Config.Focused != g.focused {
				g.focused = e.Config.Focused
				if g.focused {
					g.update(tea.FocusMsg{})
				} else {
					// Keys let go in another app (⌘-tab) never come here.
					g.mouse.mods = 0
					g.update(tea.BlurMsg{})
				}
			}
		case app.FrameEvent:
			g.ready.Store(true)
			g.metric = e.Metric
			gtx := app.NewContext(&ops, e)
			g.frame(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (g *win) invalidate() {
	if g.ready.Load() {
		g.w.Invalidate()
	}
}

// update gives the engine a message and runs the command it returns.
func (g *win) update(msg tea.Msg) {
	g.mu.Lock()
	cmd := g.eng.Update(msg)
	quit := g.eng.Quitting()
	g.mu.Unlock()
	g.run(cmd)
	if quit {
		g.close()
	}
	g.invalidate()
}

// do runs f on the engine, then the command it returns.
func (g *win) do(f func(e *ui.Engine) tea.Cmd) {
	g.mu.Lock()
	cmd := f(g.eng)
	quit := g.eng.Quitting()
	g.mu.Unlock()
	g.run(cmd)
	if quit {
		g.close()
	}
	g.invalidate()
}

// run runs a command in the background and delivers its message, as
// Bubble Tea would.
func (g *win) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		switch msg := cmd().(type) {
		case nil:
		case tea.BatchMsg:
			for _, c := range msg {
				g.run(c)
			}
		case tea.QuitMsg:
			g.close()
		default:
			g.update(msg)
		}
	}()
}

func (g *win) close() {
	if g.ready.Load() {
		g.w.Perform(system.ActionClose)
	}
}

// frame draws the window and handles the input since the last one.
func (g *win) frame(gtx layout.Context) {
	g.applyFonts()
	g.measure(gtx)
	size := gtx.Constraints.Max
	g.tabH = gtx.Dp(38)
	g.handleKeys(gtx)
	g.handleMenuBar()
	g.followTabs()
	g.handleStrip(gtx)
	g.handleGrid(gtx)
	g.handleScrollbar(gtx)
	g.handleMenu(gtx)
	g.handlePanel(gtx)
	g.handleClipboard(gtx)
	before := g.panel

	pad := gtx.Dp(6)
	cols := max(10, (size.X-pad-gtx.Dp(scrollMargin))/g.m.w)
	rows := max(3, (size.Y-g.tabH)/g.m.h)
	g.grid = image.Rect(pad, g.tabH, pad+cols*g.m.w, g.tabH+rows*g.m.h)
	if cols != g.cols || rows != g.rows {
		g.cols, g.rows = cols, rows
		g.update(tea.WindowSizeMsg{Width: cols, Height: rows})
	}

	g.mu.Lock()
	scr := g.eng.Screen()
	tabs := g.eng.Tabs()
	th := g.eng.Theme()
	animating := g.eng.Animating()
	var menu []menuItem
	if g.menu != nil {
		menu = g.menuItems()
	}
	list := g.eng.List(g.listRowsFit(gtx, size))
	kcMenu := g.eng.Menu()
	g.mu.Unlock()

	if title := scr.Title; title != "" && title != g.title && g.w != nil {
		g.title = title
		g.native.setTitle(g.w, title)
	}
	pal := paletteFor(th)
	fill(gtx.Ops, image.Rectangle{Max: size}, pal.paneBG)
	g.drawGrid(gtx, scr, pal, size)
	g.layoutScrollbar(gtx, scr.Pane, size)
	g.drawScrollbar(gtx, pal)
	g.tellScreenReader(gtx, scr, tabs)
	g.drawStrip(gtx, tabs, pal, size.X)
	switch {
	case list != nil:
		g.drawList(gtx, list, pal, size)
	case kcMenu != nil:
		g.drawKcMenu(gtx, kcMenu, pal, size)
	default:
		g.panel = nil
	}
	if g.menu != nil {
		g.drawMenu(gtx, menu, pal)
	}
	g.listen(gtx, size)
	g.listenScrollbar(gtx)
	g.listenPanel(gtx, size)
	if g.panel != nil && g.panel != before {
		// A panel that's just opened: say now which events it wants, so
		// the first click on it isn't lost.
		g.handlePanel(gtx)
	}
	g.flushClipboard(gtx)
	if animating {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(100 * time.Millisecond)})
	}
}

// fontQueue holds font settings changed in the settings window, which the
// engine reports while the window may be drawing, until the next frame.
type fontQueue struct {
	mu      sync.Mutex
	changes [][2]string
}

// windowSetting takes a change to one of the window's own settings.
func (g *win) windowSetting(key, value string) {
	g.fonts.mu.Lock()
	g.fonts.changes = append(g.fonts.changes, [2]string{key, value})
	g.fonts.mu.Unlock()
	g.invalidate()
}

// applyFonts applies the font settings changed since the last frame. The
// rows drawn before are drawn again: the cache knows the font.
func (g *win) applyFonts() {
	g.fonts.mu.Lock()
	changes := g.fonts.changes
	g.fonts.changes = nil
	g.fonts.mu.Unlock()
	for _, c := range changes {
		switch c[0] {
		case "font":
			g.mono = font.Font{Typeface: font.Typeface(fontList(c[1]))}
			g.m.px = 0 // measure the new font
		case "font-size":
			if n, err := strconv.ParseFloat(c[1], 32); err == nil {
				g.baseSize, g.fontSize = float32(n), float32(n)
			}
		case "font-ligatures":
			g.ligatures = c[1] == "true"
		}
	}
}
