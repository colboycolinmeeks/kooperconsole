// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// seg is a piece of a line drawn in one style.
type seg struct {
	text  string
	style lipgloss.Style
}

// render draws segs on base, cut or padded to exactly width cells, so the
// base background fills the whole space. Every piece of text kc draws
// itself passes through here, and so through textutil.Clean.
func render(base lipgloss.Style, width int, segs ...seg) string {
	var b strings.Builder
	used := 0
	for _, sg := range segs {
		t := textutil.Clean(sg.text)
		if t == "" || used >= width {
			continue
		}
		if used+textutil.Width(t) > width {
			t = textutil.Truncate(t, width-used)
		}
		b.WriteString(sg.style.Inherit(base).Render(t))
		used += textutil.Width(t)
	}
	if used < width {
		b.WriteString(base.Render(strings.Repeat(" ", width-used)))
	}
	return b.String()
}

// segsWidth is the width of segs' text.
func segsWidth(segs []seg) int {
	w := 0
	for _, s := range segs {
		w += textutil.Width(textutil.Clean(s.text))
	}
	return w
}

// overlay draws box (lines of equal width) over lines, with its top left
// corner at x, y. The lines keep their colours either side of the box.
func overlay(lines []string, box []string, x, y int) {
	for i, b := range box {
		row := y + i
		if row < 0 || row >= len(lines) {
			continue
		}
		bw := ansi.StringWidth(b)
		left := ansi.Truncate(lines[row], x, "")
		if w := ansi.StringWidth(left); w < x {
			left += strings.Repeat(" ", x-w)
		}
		right := ansi.TruncateLeft(lines[row], x+bw, "")
		lines[row] = left + ansi.ResetStyle + b + ansi.ResetStyle + right
	}
}
