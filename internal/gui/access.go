// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	tea "charm.land/bubbletea/v2"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// accessState is what screen readers were last told.
type accessState struct {
	next    time.Time // when they may be told again
	waiting bool      // something may have changed since
	label   string
	text    string
	caret   int
	message string
}

// accessEvery is how often screen readers hear of a change: often enough
// to follow typing, seldom enough not to cost while a program pours out
// text.
const accessEvery = 400 * time.Millisecond

// tellScreenReader passes the screen's text, caret and message to screen
// readers, where the system has them, at most every accessEvery.
func (g *win) tellScreenReader(gtx layout.Context, scr ui.Screen, tabs []ui.TabInfo) {
	if !accessible {
		return
	}
	a := &g.access
	if msg := scr.Message; msg != a.message {
		a.message = msg
		if msg != "" {
			g.native.announce(msg)
		}
	}
	if gtx.Now.Before(a.next) {
		if !a.waiting {
			a.waiting = true
			gtx.Execute(op.InvalidateCmd{At: a.next})
		}
		return
	}
	a.next, a.waiting = gtx.Now.Add(accessEvery), false
	label := accessLabel(tabs)
	text, caret, line := screenText(scr)
	if label == a.label && text == a.text && caret == a.caret {
		return
	}
	a.label, a.text, a.caret = label, text, caret
	g.native.access(label, text, caret, line)
}

// accessLabel names the window for a screen reader: the tab and where it
// is among the others.
func accessLabel(tabs []ui.TabInfo) string {
	for i, t := range tabs {
		if t.Active {
			return fmt.Sprintf("Terminal, tab %d of %d: %s", i+1, len(tabs), t.Label)
		}
	}
	return "Terminal"
}

// screenText is the screen as text, a line per row without trailing
// spaces, with the caret's offset in it (in UTF-16 units, as AppKit
// counts) and its row; the caret is at the end when the cursor is hidden.
func screenText(scr ui.Screen) (string, int, int) {
	var b strings.Builder
	caret, line := -1, len(scr.Lines)-1
	var cur *tea.Cursor = scr.Cursor
	n16 := 0
	for y, l := range scr.Lines {
		if y > 0 {
			b.WriteByte('\n')
			n16++
		}
		var row strings.Builder
		for _, c := range l {
			row.WriteString(c.Content)
		}
		s := strings.TrimRight(row.String(), " ")
		if cur != nil && y == cur.Y {
			// The caret's offset: the cells before it.
			var pre strings.Builder
			for x := 0; x < len(l) && x < cur.X; x++ {
				pre.WriteString(l[x].Content)
			}
			p := pre.String()
			if len(p) > len(s) {
				p = s + strings.Repeat(" ", len([]rune(p))-len([]rune(s)))
				s = p
			}
			caret, line = n16+utf16Len(p), y
		}
		b.WriteString(s)
		n16 += utf16Len(s)
	}
	if caret < 0 {
		caret = n16
	}
	return b.String(), caret, line
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
