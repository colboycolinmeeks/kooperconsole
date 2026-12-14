// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"image/color"
	"path/filepath"
	"regexp"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// tabColours are the colours a tab can be given, in the order the tab
// colour window (ctrl+] k) lists them. They come from the fixed part of the 256-colour
// palette, so terminal colour schemes don't change them.
var tabColours = []struct {
	name   string
	bg, fg int
}{
	{"red", 160, 231},
	{"orange", 166, 231},
	{"yellow", 178, 16},
	{"green", 34, 231},
	{"blue", 27, 231},
	{"purple", 92, 231},
	{"pink", 169, 231},
	{"grey", 244, 16},
}

// TabColourNames lists the colours a tab can have.
func TabColourNames() []string {
	var out []string
	for _, c := range tabColours {
		out = append(out, c.name)
	}
	return out
}

// ValidTabColour reports whether name is a tab colour ("" is none).
func ValidTabColour(name string) bool {
	if name == "" {
		return true
	}
	for _, c := range tabColours {
		if c.name == name {
			return true
		}
	}
	return false
}

// tabColourStyle is the chip drawn for a tab's colour, with its number.
func tabColourStyle(name string) (lipgloss.Style, bool) {
	for _, c := range tabColours {
		if c.name == name {
			col := func(n int) color.Color { return lipgloss.Color(fmt.Sprint(n)) }
			return lipgloss.NewStyle().Background(col(c.bg)).Foreground(col(c.fg)).Bold(true), true
		}
	}
	return lipgloss.Style{}, false
}

// ColourRule colours a tab whose running command, program or folder
// matches a pattern.
type ColourRule struct {
	Pattern string
	Colour  string
	re      *regexp.Regexp
}

// ParseColourRules reads the tab-colours setting: pattern=colour pairs,
// separated by commas, where * matches anything and ? one character, and
// case doesn't matter. "ssh*prod*=red, ~/git/work/*=blue" turns a tab red
// while it's ssh'd to a production host, and blue in work folders.
func ParseColourRules(s string) ([]ColourRule, error) {
	var out []ColourRule
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		i := strings.LastIndex(part, "=")
		if i <= 0 {
			return nil, fmt.Errorf("tab-colours: %q should be pattern=colour", part)
		}
		r := ColourRule{Pattern: strings.TrimSpace(part[:i]), Colour: strings.ToLower(strings.TrimSpace(part[i+1:]))}
		if r.Colour == "" || !ValidTabColour(r.Colour) {
			return nil, fmt.Errorf("tab-colours: %q isn't a colour (have: %s)", r.Colour, strings.Join(TabColourNames(), ", "))
		}
		glob := regexp.QuoteMeta(r.Pattern)
		glob = strings.NewReplacer(`\*`, `.*`, `\?`, `.`).Replace(glob)
		r.re = regexp.MustCompile(`(?i)^` + glob + `$`)
		out = append(out, r)
	}
	return out, nil
}

// tabColour is the colour a tab is drawn with: its own, or the first rule
// that matches what it's running or where it is.
func (m *model) tabColour(t *tab) string {
	if t.colour != "" {
		return t.colour
	}
	var subjects []string
	if t.running && t.cmd != "" {
		subjects = append(subjects, textutil.OneLine(t.cmd))
	}
	if t.fgName != "" {
		subjects = append(subjects, t.fgName)
	}
	subjects = append(subjects, m.tilde(t.folder), t.folder)
	if filepath.Separator != '/' {
		// So ~/work/* matches on Windows too.
		subjects = append(subjects, filepath.ToSlash(m.tilde(t.folder)), filepath.ToSlash(t.folder))
	}
	for _, r := range m.cfg.ColourRules {
		for _, s := range subjects {
			if r.re.MatchString(s) {
				return r.Colour
			}
		}
	}
	return ""
}

// actTabColour opens the tab colour window: the tab takes each colour as
// you move to it; enter keeps it, esc puts the old one back.
func (m *model) actTabColour() tea.Cmd {
	t := m.cur()
	if t == nil {
		return nil
	}
	w := &listWin{kind: listTabColours, title: "Tab colour",
		keys: []menuItem{{"↑↓", "try"}, {"enter", "keep"}, {"esc", "go back"}, {"ctrl+] c", "kc's own colours"}}}
	w.all = append(w.all, listItem{text: "none", value: "", icon: "○", right: "the tab's usual colours"})
	for _, c := range tabColours {
		w.all = append(w.all, listItem{text: c.name, value: c.name, icon: "●", swatch: c.name})
	}
	for i := range w.all {
		if w.all[i].value == t.colour {
			w.all[i].right = "now"
		}
	}
	m.openList(w)
	for i, it := range w.items {
		if it.value == t.colour {
			w.sel = i
		}
	}
	m.colourOrig = &t.colour
	m.colourWas = t.colour
	return nil
}

// previewTabColour gives the tab the colour chosen in the tab colour
// window, and puts the old one back when it closes without enter.
func (m *model) previewTabColour() {
	if m.colourOrig == nil {
		return
	}
	w := m.list
	if w == nil || w.kind != listTabColours {
		*m.colourOrig = m.colourWas
		m.colourOrig = nil
		return
	}
	if w.sel >= 0 && w.sel < len(w.items) {
		*m.colourOrig = w.items[w.sel].value
	}
}

// chooseTabColour keeps the colour chosen in the tab colour window.
func (m *model) chooseTabColour(t *tab, name string) {
	m.colourOrig = nil
	m.setTabColour(t, name)
}

// setTabColour gives t the colour name ("" none) and says so.
func (m *model) setTabColour(t *tab, name string) {
	if h, _ := m.hostOf(t); h != nil {
		t = h // a tab's colour is kept by its first pane
	}
	if t == nil || !ValidTabColour(name) {
		return
	}
	t.colour = name
	m.save()
	if name == "" {
		m.flash("Tab colour: none", false)
	} else {
		m.flash("Tab colour: "+name+" · ctrl+] k changes it · ctrl+] c changes kc's own colours", false)
	}
}

// TabColour is the colour a tab of colour name is filled with, and the
// text drawn on it.
func TabColour(name string) (bg, fg color.Color, ok bool) {
	st, ok := tabColourStyle(name)
	if !ok {
		return nil, nil, false
	}
	return st.GetBackground(), st.GetForeground(), true
}
