// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"image/color"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// Theme holds every style used on screen, as in the other Kooper tools.
// Styles applied to a piece of a line only need a foreground: the
// background comes from the line's base style (Body, Bar or Selected).
type Theme struct {
	Name string

	Body      lipgloss.Style // windows drawn over the pane
	Bar       lipgloss.Style // tab bar and footer
	BarAccent lipgloss.Style // "kc" in the tab bar, keys in the footer
	BarDim    lipgloss.Style // secondary text in the bars
	Header    lipgloss.Style // window titles, column headings
	Label     lipgloss.Style // highlighted text in help
	Selected  lipgloss.Style // the chosen row in a window
	TabActive lipgloss.Style // the current tab
	Folder    lipgloss.Style // folder names
	Dim       lipgloss.Style // sizes, dates, hints
	Location  lipgloss.Style // the location line above the footer: a band of its own colour
	Message   lipgloss.Style // flash messages
	Warn      lipgloss.Style // needs you
	Good      lipgloss.Style // done
	Error     lipgloss.Style // errors, failed
	Border    lipgloss.Style // the frame of windows
	Hint      lipgloss.Style // hint labels over the pane

	// The pane: the tab's own terminal.
	Pane term.Look
}

// DefaultTheme is the theme used unless another is chosen.
const DefaultTheme = "blue"

var themes = map[string]func() Theme{
	"blue":   blueTheme,
	"kooper": kooperTheme,
	"bw":     bwTheme,
	"wb":     wbTheme,
	"amber":  func() Theme { return phosphorTheme("amber", [4]int{94, 172, 214, 223}) },
	"green":  func() Theme { return phosphorTheme("green", [4]int{22, 34, 46, 157}) },
}

// ThemeOrder is the order themes are offered in: the default first.
var ThemeOrder = []string{"blue", "kooper", "bw", "wb", "amber", "green"}

// ThemeAbout says what a theme looks like, for the theme window.
func ThemeAbout(name string) string {
	switch name {
	case "blue":
		return "soft blue, gold titles: easy on the eyes"
	case "kooper":
		return "the classic Kooper look: white on bright blue, cyan bars"
	case "bw":
		return "black on white (in a terminal, its own colours)"
	case "wb":
		return "white on black: black and white, inverted"
	case "amber":
		return "an amber monitor"
	case "green":
		return "a green monitor"
	}
	return ""
}

// ThemeNames lists the themes, in name order.
func ThemeNames() []string {
	var names []string
	for n := range themes {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// LookupTheme returns the theme called name ("" for the default).
func LookupTheme(name string) (Theme, error) {
	if name == "" {
		name = DefaultTheme
	}
	f, ok := themes[strings.ToLower(name)]
	if !ok {
		return Theme{}, fmt.Errorf("unknown theme %q (have: %s)", name, strings.Join(ThemeNames(), ", "))
	}
	return f(), nil
}

// blueTheme is the default: the Kooper look softened, a muted navy with
// light steel-blue bars, green selection and the paw's gold for titles. It
// uses true colours; Bubble Tea brings them to the nearest of the 256 in
// terminals without them.
func blueTheme() Theme {
	c := func(hex string) color.Color { return lipgloss.Color(hex) }
	var (
		ink     = c("#0b1d3a") // text on the bars
		paper   = c("#e6ecf5") // text on the blue
		navy    = c("#1e3a8a")
		steel   = c("#7fb0d0")
		green   = c("#2f855a")
		gold    = c("#e5ad52")
		silver  = c("#a3b3cc")
		sky     = c("#a5d8ff")
		night   = c("#0f2350") // the location line: darker than the pane
		orange  = c("#f6ad55")
		mint    = c("#9ae6b4")
		rose    = c("#feb2b2")
		frame   = c("#90cdf4")
		hintRed = c("#c53030")
	)
	fg := func(col color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(col) }
	return Theme{
		Name:      "blue",
		Body:      lipgloss.NewStyle().Foreground(paper).Background(navy),
		Bar:       lipgloss.NewStyle().Foreground(ink).Background(steel),
		BarAccent: fg(ink).Bold(true),
		BarDim:    fg(c("#1f3a5c")),
		Header:    fg(gold).Bold(true),
		Label:     fg(gold).Bold(true),
		Selected:  lipgloss.NewStyle().Foreground(c("#ffffff")).Background(green).Bold(true),
		TabActive: lipgloss.NewStyle().Foreground(c("#ffffff")).Background(green).Bold(true),
		Folder:    fg(gold),
		Dim:       fg(silver),
		Location:  lipgloss.NewStyle().Foreground(sky).Background(night),
		Message:   fg(c("#ffffff")).Bold(true),
		Warn:      fg(orange).Bold(true),
		Good:      fg(mint).Bold(true),
		Error:     fg(rose).Bold(true),
		Border:    fg(frame),
		Hint:      lipgloss.NewStyle().Foreground(c("#ffffff")).Background(hintRed).Bold(true),
		Pane: term.Look{
			FG:      paper,
			BG:      navy,
			Match:   term.Mark{FG: c("#111111"), BG: c("#f6e05e")},
			Current: term.Mark{FG: c("#111111"), BG: c("#ed8936"), Attrs: uv.AttrBold},
			Remap: map[int]color.Color{
				0:  c("#a0aec0"), // black text: grey
				1:  c("#fc8181"), // red: lighter, to read on navy
				4:  c("#90cdf4"), // blue text: light blue
				8:  c("#a0aec0"), // grey (suggestions, comments)
				12: c("#bee3f8"), // bright blue: paler still
			},
		},
	}
}

// kooperTheme is the classic DOS editor look shared by the Kooper tools: white
// on blue, black-on-cyan bars, white-on-green selection, yellow titles.
// Colours come from the fixed part of the 256-colour palette (16-255),
// which terminal colour schemes don't remap. The pane is white on blue too;
// programs' own colours still show, and the basic colours that would be
// hard to read on blue are lightened.
func kooperTheme() Theme {
	c := func(n int) color.Color { return lipgloss.Color(fmt.Sprint(n)) }
	var (
		black     = c(16)
		white     = c(231)
		blue      = c(21)
		green     = c(28)
		cyan      = c(30)
		lightcyan = c(123)
		darkblue  = c(18) // the location line: darker than the pane
		yellow    = c(227)
		silver    = c(250)
		orange    = c(215)
		lime      = c(120)
		pink      = c(210)
	)
	fg := func(col color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(col) }
	return Theme{
		Name:      "kooper",
		Body:      lipgloss.NewStyle().Foreground(white).Background(blue),
		Bar:       lipgloss.NewStyle().Foreground(black).Background(cyan),
		BarAccent: fg(black).Bold(true),
		BarDim:    fg(black),
		Header:    fg(yellow).Bold(true),
		Label:     fg(yellow).Bold(true),
		Selected:  lipgloss.NewStyle().Foreground(white).Background(green).Bold(true),
		TabActive: lipgloss.NewStyle().Foreground(white).Background(green).Bold(true),
		Folder:    fg(yellow),
		Dim:       fg(silver),
		Location:  lipgloss.NewStyle().Foreground(lightcyan).Background(darkblue),
		Message:   fg(white).Bold(true),
		Warn:      fg(orange).Bold(true),
		Good:      fg(lime).Bold(true),
		Error:     fg(pink).Bold(true),
		Border:    fg(lightcyan),
		Hint:      lipgloss.NewStyle().Foreground(ansi.IndexedColor(231)).Background(ansi.IndexedColor(160)).Bold(true),
		Pane: term.Look{
			FG:      ansi.IndexedColor(231),
			BG:      ansi.IndexedColor(21),
			Match:   term.Mark{FG: ansi.IndexedColor(16), BG: ansi.IndexedColor(226)},
			Current: term.Mark{FG: ansi.IndexedColor(16), BG: ansi.IndexedColor(208), Attrs: uv.AttrBold},
			Remap: map[int]color.Color{
				0:  ansi.IndexedColor(250), // black text: grey
				4:  ansi.IndexedColor(117), // blue text: light blue
				8:  ansi.IndexedColor(249), // grey (suggestions, comments): lighter
				12: ansi.IndexedColor(159), // bright blue: paler still
			},
		},
	}
}

// bwTheme sets almost no colours: everything is drawn in the terminal's own
// text colour on its own background, told apart with bold, underline and
// reverse video, and the pane shows programs exactly as your terminal
// would. The one exception is the location line, black on light grey, so
// that it stands apart from the terminal and from the reversed footer.
func bwTheme() Theme {
	plain := lipgloss.NewStyle()
	bold := plain.Bold(true)
	bar := plain.Reverse(true)
	return Theme{
		Name:      "bw",
		Body:      plain,
		Bar:       bar,
		BarAccent: bold,
		BarDim:    plain,
		Header:    bold.Underline(true),
		Label:     bold,
		Selected:  bar.Bold(true),
		TabActive: bold.Reverse(false),
		Folder:    bold,
		Dim:       plain,
		Location:  plain.Foreground(ansi.IndexedColor(16)).Background(ansi.IndexedColor(252)), // its one colour: a grey band
		Message:   bold,
		Warn:      bold.Underline(true),
		Good:      bold,
		Error:     bold.Underline(true),
		Border:    plain,
		Hint:      bold.Reverse(true),
		Pane: term.Look{
			Match:   term.Mark{Underline: true},
			Current: term.Mark{Attrs: uv.AttrReverse | uv.AttrBold},
		},
	}
}

// wbTheme is bw inverted, with its colours set: white on black, with
// white bars, in a window and in a terminal alike.
func wbTheme() Theme {
	white, black := lipgloss.Color("#ffffff"), lipgloss.Color("#000000")
	on := func(f, b color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(f).Background(b) }
	fg := func(col color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(col) }
	return Theme{
		Name:      "wb",
		Body:      on(white, black),
		Bar:       on(black, white),
		BarAccent: fg(black).Bold(true),
		BarDim:    fg(black),
		Header:    fg(white).Bold(true).Underline(true),
		Label:     fg(white).Bold(true),
		Selected:  on(black, white).Bold(true),
		TabActive: on(white, black).Bold(true),
		Folder:    fg(white).Bold(true),
		Dim:       fg(lipgloss.Color("#b0b0b0")),
		Location:  on(white, lipgloss.Color("#383838")),
		Message:   fg(white).Bold(true),
		Warn:      fg(white).Bold(true).Underline(true),
		Good:      fg(white).Bold(true),
		Error:     fg(white).Bold(true).Underline(true),
		Border:    fg(white),
		Hint:      on(black, white).Bold(true),
		Pane: term.Look{
			FG:      white,
			BG:      black,
			Match:   term.Mark{Underline: true},
			Current: term.Mark{Attrs: uv.AttrReverse | uv.AttrBold},
		},
	}
}

// phosphorTheme is an old monochrome monitor: one colour, in four shades
// from dim to brightest, on black. Programs' basic colours become shades
// of it too, so everything glows the same; their 256 and true colours are
// left alone.
func phosphorTheme(name string, shade [4]int) Theme {
	c := func(n int) color.Color { return ansi.IndexedColor(n) }
	black := c(16)
	dim, normal, bright, brightest := c(shade[0]), c(shade[1]), c(shade[2]), c(shade[3])
	fg := func(col color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(col) }
	on := func(f, b color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(f).Background(b) }
	remap := map[int]color.Color{0: dim, 7: normal, 8: dim, 15: brightest}
	for i := 1; i <= 6; i++ {
		remap[i], remap[i+8] = normal, bright
	}
	return Theme{
		Name:      name,
		Body:      on(normal, c(233)),
		Bar:       on(black, normal),
		BarAccent: fg(black).Bold(true),
		BarDim:    fg(c(234)),
		Header:    fg(brightest).Bold(true),
		Label:     fg(brightest).Bold(true),
		Selected:  on(black, brightest).Bold(true),
		TabActive: on(black, brightest).Bold(true),
		Folder:    fg(bright),
		Dim:       fg(dim),
		Location:  on(brightest, dim),
		Message:   fg(brightest).Bold(true),
		Warn:      fg(brightest).Bold(true).Underline(true),
		Good:      fg(bright).Bold(true),
		Error:     fg(brightest).Bold(true).Underline(true),
		Border:    fg(normal),
		Hint:      on(black, brightest).Bold(true),
		Pane: term.Look{
			FG:      normal,
			BG:      black,
			Match:   term.Mark{FG: black, BG: bright},
			Current: term.Mark{FG: black, BG: brightest, Attrs: uv.AttrBold},
			Remap:   remap,
		},
	}
}
