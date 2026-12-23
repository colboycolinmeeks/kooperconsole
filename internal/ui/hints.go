// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"regexp"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// hintPattern finds what's worth copying on screen: URLs, paths (with a
// line and column after them, as compilers print), IP addresses and git
// hashes. Earlier alternatives win, so a URL isn't also a path.
var hintPattern = regexp.MustCompile(strings.Join([]string{
	`(?:https?|ftp|file|ssh)://[^\s<>"'` + "`" + `]+`,
	`\b\d{1,3}(?:\.\d{1,3}){3}(?::\d+)?\b`,
	`(?:~|\.\.?)?(?:/[\w.\-@+%~]+)+/?(?::\d+(?::\d+)?)?`,
	`[\w\-.@]+(?:/[\w.\-@+%~]+)+/?(?::\d+(?::\d+)?)?`,
	`[\w\-.]+\.[A-Za-z]\w*:\d+(?::\d+)?`,
	`\b[0-9a-f]{7,40}\b`,
}, "|"))

// hintAlphabet gives the labels, easiest keys first.
const hintAlphabet = "asdfjklghqweruiotyzxcvbnmp"

type hint struct {
	sel   term.Selection
	text  string
	label string
}

// hintState labels what's on screen. Typing a label copies that text;
// typing it with shift pastes it into the tab, at the cursor; and after
// space, typing it opens what it names.
type hintState struct {
	tab   *tab
	hints []hint
	typed string
	paste bool // the label was started with shift
	open  bool // space was pressed: open, don't copy
}

func (m *model) actHints() tea.Cmd {
	t := m.cur()
	if t == nil {
		return nil
	}
	hs := m.findHints(t)
	if len(hs) == 0 {
		m.flash("Nothing on screen to pick: no URLs, paths, hashes or addresses", false)
		return nil
	}
	m.hints = &hintState{tab: t, hints: hs}
	return nil
}

// findHints finds and labels what's on the visible part of t, giving the
// shortest labels to what's lowest on screen (the newest output) and one
// label to each distinct text.
func (m *model) findHints(t *tab) []hint {
	_, ph := m.focusSize()
	top := t.term.TopLine(t.scroll)
	found := t.term.Find(top, top+ph-1, func(s string) [][]int {
		var out [][]int
		for _, r := range hintPattern.FindAllStringIndex(s, -1) {
			r[1] = r[0] + len(trimHint(s[r[0]:r[1]]))
			if keepHint(s[r[0]:r[1]]) {
				out = append(out, r)
			}
		}
		return out
	})
	var hs []hint
	label := map[string]int{} // text → index in distinct
	var distinct []string
	for i := len(found) - 1; i >= 0; i-- {
		text := t.term.Text(found[i])
		if _, ok := label[text]; !ok {
			label[text] = len(distinct)
			distinct = append(distinct, text)
		}
		hs = append(hs, hint{sel: found[i], text: text})
	}
	labels := hintLabels(len(distinct))
	for i := range hs {
		hs[i].label = labels[label[hs[i].text]]
	}
	return hs
}

// trimHint drops punctuation that ends a sentence rather than the URL or
// path: a full stop, a comma, a closing bracket with no opening one.
func trimHint(s string) string {
	for len(s) > 1 {
		last := s[len(s)-1]
		switch {
		case strings.ContainsRune(".,;:!?'\"", rune(last)):
		case last == ')' && strings.Count(s, "(") < strings.Count(s, ")"):
		case last == ']' && strings.Count(s, "[") < strings.Count(s, "]"):
		default:
			return s
		}
		s = s[:len(s)-1]
	}
	return s
}

// keepHint leaves out matches that are hardly ever wanted: a bare "/" or
// "..", and hex that's all letters (a word) or all digits (a number).
func keepHint(s string) bool {
	if len(s) < 3 {
		return false
	}
	hex := true
	letters, digits := false, false
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits = true
		case r >= 'a' && r <= 'f':
			letters = true
		default:
			hex = false
		}
	}
	return !hex || letters && digits
}

// hintLabels makes n labels, none the start of another: one letter each
// when there are few enough, otherwise two.
func hintLabels(n int) []string {
	a := hintAlphabet
	var out []string
	if n <= len(a) {
		for i := 0; i < n; i++ {
			out = append(out, a[i:i+1])
		}
		return out
	}
	for i := 0; i < len(a) && len(out) < n; i++ {
		for j := 0; j < len(a) && len(out) < n; j++ {
			out = append(out, a[i:i+1]+a[j:j+1])
		}
	}
	for len(out) < n {
		out = append(out, "") // more than 676: the rest go without
	}
	return out
}

// handleHintKey takes a label, letter by letter.
func (m *model) handleHintKey(msg tea.KeyPressMsg) tea.Cmd {
	h := m.hints
	switch msg.String() {
	case "esc", "ctrl+c", "ctrl+g":
		m.hints = nil
		return nil
	case "space":
		h.open = !h.open
		return nil
	case "backspace":
		if h.typed != "" {
			h.typed = h.typed[:len(h.typed)-1]
		}
		return nil
	}
	r := []rune(msg.Text)
	if len(r) != 1 || !unicode.IsLetter(r[0]) {
		return nil
	}
	if h.typed == "" {
		h.paste = unicode.IsUpper(r[0])
	}
	h.typed += strings.ToLower(string(r))
	var match *hint
	possible := false
	for i := range h.hints {
		if h.hints[i].label == h.typed {
			match = &h.hints[i]
		}
		possible = possible || strings.HasPrefix(h.hints[i].label, h.typed)
	}
	switch {
	case match != nil:
		m.hints = nil
		return m.useHint(h, *match)
	case !possible:
		m.hints = nil
		m.flash("No hint is labelled "+h.typed, true)
	}
	return nil
}

// useHint copies the hint's text, pastes it into the tab or opens it.
func (m *model) useHint(h *hintState, ht hint) tea.Cmd {
	if h.open {
		return m.openHint(h.tab, ht.text)
	}
	if h.paste {
		h.tab.scroll = 0
		h.tab.term.Paste(ht.text)
		return nil
	}
	if err := m.copyText(ht.text); err != nil {
		m.flash("Couldn't copy: "+err.Error(), true)
		return nil
	}
	m.flash("Copied "+textutil.Truncate(ht.text, 60), false)
	return nil
}

// hintHighlights are the hints still possible after what's been typed.
func (m *model) hintHighlights(t *tab) term.Highlights {
	if m.hints == nil || m.hints.tab != t {
		return term.Highlights{Current: -1}
	}
	var hl term.Highlights
	hl.Current = -1
	for _, h := range m.hints.hints {
		if strings.HasPrefix(h.label, m.hints.typed) {
			hl.Matches = append(hl.Matches, h.sel)
		}
	}
	return hl
}

// drawHints puts each possible hint's label over the start of its text.
func (m *model) drawHints(s screenBuilder, at int, r rect, t *tab) {
	if m.hints == nil || m.hints.tab != t {
		return
	}
	rows := r.h
	top := t.term.TopLine(t.scroll)
	for _, h := range m.hints.hints {
		if h.label == "" || !strings.HasPrefix(h.label, m.hints.typed) {
			continue
		}
		y := h.sel.Start.Line - top
		if y < 0 || y >= rows {
			continue
		}
		rest := h.label[len(m.hints.typed):]
		s.overlay([]string{m.theme.Hint.Render(rest)}, r.x+h.sel.Start.Col, at+r.y+y)
	}
}

// hintFooter is the footer while picking a hint.
func (m *model) hintFooter() []seg {
	th := m.theme
	segs := []seg{{" Hints: ", th.BarAccent}}
	if m.hints.typed != "" {
		segs = append(segs, seg{m.hints.typed + "  ", th.Bar})
	}
	if m.hints.open {
		return append(segs, keySegs(th, []menuItem{{"label", "open"}, {"space", "copy or paste instead"}, {"esc", "cancel"}})...)
	}
	return append(segs, keySegs(th, []menuItem{{"label", "copy"}, {"Shift+label", "paste"}, {"space", "open"}, {"esc", "cancel"}})...)
}
