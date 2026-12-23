// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"strings"

	uv "github.com/charmbracelet/ultraviolet"
)

// typedLine follows the line being typed in a shell that can't report it
// (bash): the shell marks where its prompt ends, and what's on the screen
// from there is the line.
type typedLine struct {
	armed  bool   // a prompt is showing: no command has started since
	marked bool   // the prompt's end is known
	at     Point  // where it ends
	prompt string // the text before it on that line
	text   string // what was last reported
	cur    int
}

// markTyped notes that the prompt ends at the cursor; t.mu must be held.
// The shell sends it each time it draws the prompt, so it stays right when
// the screen is cleared or resized.
func (t *Term) markTyped() {
	if !t.typed.armed || t.emu.IsAltScreen() {
		return
	}
	p := t.emu.CursorPosition()
	t.typed.marked = true
	t.typed.at = Point{t.cursorLine(), p.X}
	t.typed.prompt = t.lineText(t.typed.at.Line, 0, p.X-1)
}

// reportTyped emits the line being typed if it has changed; t.mu must be
// held.
func (t *Term) reportTyped() {
	if !t.typed.marked {
		return
	}
	text, cur := t.readTyped()
	if text == t.typed.text && cur == t.typed.cur {
		return
	}
	t.typed.text, t.typed.cur = text, cur
	t.emit(Event{Kind: EvTyped, Text: text, Value: cur})
}

// readTyped reads the line being typed off the screen, and the cursor's
// place in it in characters. It's empty whenever the screen doesn't plainly
// show one: a search (ctrl+r) in place of the prompt, a line already
// entered, a second line of input, a full-screen program.
func (t *Term) readTyped() (string, int) {
	if t.emu.IsAltScreen() {
		return "", 0
	}
	start, w := t.typed.at, t.emu.Width()
	p := t.emu.CursorPosition()
	end := Point{t.cursorLine(), p.X}
	if end.Before(start) || t.lineText(start.Line, 0, start.Col-1) != t.typed.prompt {
		return "", 0
	}
	var b strings.Builder
	from := start.Col
	for y := start.Line; y < end.Line; y++ {
		// Only a line typed to the edge goes on to the next row.
		row := t.lineCells(y, from, w-1)
		if row == "" || strings.HasSuffix(row, " ") {
			return "", 0
		}
		b.WriteString(row)
		from = 0
	}
	// Spaces before the cursor were typed; those at the end are only blank.
	b.WriteString(t.lineCells(end.Line, from, end.Col-1))
	cur := len([]rune(b.String()))
	// Nor is a suggestion of the shell's (PowerShell's, from its history),
	// drawn faint after the cursor, typed yet.
	last := end.Col
	for last < w {
		if c := t.cell(last, end.Line); c != nil && c.Style.Attrs&uv.AttrFaint != 0 {
			break
		}
		last++
	}
	b.WriteString(t.lineText(end.Line, end.Col, last-1))
	return b.String(), cur
}
