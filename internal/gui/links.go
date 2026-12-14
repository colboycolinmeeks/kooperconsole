// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"errors"
	"image"
	"net/url"
	"os/exec"
	"regexp"
	"runtime"
	"strings"

	"gioui.org/io/key"
	uv "github.com/charmbracelet/ultraviolet"
)

// A link on kc's screen: a web address in the text, or a hyperlink a
// program wrote (OSC 8). Hold ⌘ (ctrl elsewhere) over one to see it,
// and click to open it.
type link struct {
	url        string
	start, end image.Point // its first and last cells, in reading order
}

// linkMod is the key held to open a link with a click: ⌘ on macOS,
// ctrl elsewhere, as in other terminals.
func linkMod() key.Modifiers {
	if runtime.GOOS == "darwin" {
		return key.ModCommand
	}
	return key.ModCtrl
}

// urlRe finds web addresses in text. What ends one is decided after,
// by trimURL.
var urlRe = regexp.MustCompile(`(?i)\b(?:https?://|mailto:)[^\s<>"'` + "`" + `{}|\\^]+`)

// openable reports whether u is a link kc will hand to the system: web
// and mail links only. Never file: (the system would run what it names:
// an app, a script) nor any other scheme that would start a program, as
// anything shown in a tab can write a link.
func openable(u string) bool {
	p, err := url.Parse(u)
	if err != nil {
		return false
	}
	switch strings.ToLower(p.Scheme) {
	case "http", "https":
		return p.Host != ""
	case "mailto":
		return p.Opaque != ""
	}
	return false
}

// trimURL drops what follows a link in a sentence: a full stop, a comma,
// a closing bracket the link didn't open.
func trimURL(s string) string {
	for s != "" {
		last := s[len(s)-1]
		switch last {
		case '.', ',', ';', ':', '!', '?', '*', '\'':
			s = s[:len(s)-1]
			continue
		case ')', ']':
			open := byte('(')
			if last == ']' {
				open = '['
			}
			if strings.Count(s, string(open)) < strings.Count(s, string(last)) {
				s = s[:len(s)-1]
				continue
			}
		}
		return s
	}
	return s
}

// linkAt is the link at cell at of buf, or nil.
func linkAt(buf *uv.Buffer, at image.Point) *link {
	if buf == nil {
		return nil
	}
	w, h := buf.Width(), buf.Height()
	if at.X < 0 || at.Y < 0 || at.X >= w || at.Y >= h {
		return nil
	}
	// A wide character's second cell is part of the first.
	for at.X > 0 && buf.CellAt(at.X, at.Y) != nil && buf.CellAt(at.X, at.Y).Content == "" {
		if c := buf.CellAt(at.X-1, at.Y); c == nil || c.Width < 2 {
			break
		}
		at.X--
	}
	if c := buf.CellAt(at.X, at.Y); c != nil && c.Link.URL != "" {
		return hyperlinkAt(buf, at, c.Link.URL)
	}
	return textLinkAt(buf, at)
}

// hyperlinkAt is the hyperlink url around at: the cells next to it, on
// its row and the rows it runs on to, that carry the same link.
func hyperlinkAt(buf *uv.Buffer, at image.Point, u string) *link {
	if !openable(u) {
		return nil
	}
	w := buf.Width()
	same := func(p image.Point) bool {
		c := buf.CellAt(p.X, p.Y)
		return c != nil && (c.Link.URL == u || c.Content == "")
	}
	prev := func(p image.Point) image.Point {
		if p.X > 0 {
			return image.Pt(p.X-1, p.Y)
		}
		return image.Pt(w-1, p.Y-1)
	}
	next := func(p image.Point) image.Point {
		if p.X < w-1 {
			return image.Pt(p.X+1, p.Y)
		}
		return image.Pt(0, p.Y+1)
	}
	start, end := at, at
	for p := prev(start); p.Y >= 0 && same(p); p = prev(p) {
		start = p
	}
	for p := next(end); p.Y < buf.Height() && same(p); p = next(p) {
		end = p
	}
	// Trailing blank cells (a wide character's second half aside) aren't
	// part of the link.
	for end != start && buf.CellAt(end.X, end.Y).Link.URL != u {
		end = prev(end)
	}
	return &link{url: u, start: start, end: end}
}

// maxWrapRows is how many rows a link in the text may run over.
const maxWrapRows = 8

// textLinkAt is the web address written in the text at at. A long one
// wraps onto the rows below, so a row that's full to its last column is
// read together with the next.
func textLinkAt(buf *uv.Buffer, at image.Point) *link {
	w, h := buf.Width(), buf.Height()
	full := func(y int) bool {
		c := buf.CellAt(w-1, y)
		return c != nil && c.Content != "" && c.Content != " "
	}
	top, bottom := at.Y, at.Y
	for top > 0 && at.Y-top < maxWrapRows && full(top-1) {
		top--
	}
	for bottom < h-1 && bottom-at.Y < maxWrapRows && full(bottom) {
		bottom++
	}
	// The rows' text, and the cell each byte of it came from.
	var sb strings.Builder
	var cells []image.Point
	for y := top; y <= bottom; y++ {
		for x := 0; x < w; x++ {
			c := buf.CellAt(x, y)
			s := " "
			if c != nil {
				if c.Content == "" {
					continue // the second half of a wide character
				}
				s = c.Content
			}
			sb.WriteString(s)
			for range len(s) {
				cells = append(cells, image.Pt(x, y))
			}
		}
	}
	text := sb.String()
	for _, m := range urlRe.FindAllStringIndex(text, -1) {
		u := trimURL(text[m[0]:m[1]])
		if u == "" {
			continue
		}
		start, end := cells[m[0]], cells[m[0]+len(u)-1]
		if before(at, start) || before(end, at) {
			continue
		}
		if !openable(u) {
			return nil
		}
		return &link{url: u, start: start, end: end}
	}
	return nil
}

// before reports whether cell a comes before cell b, in reading order.
func before(a, b image.Point) bool {
	return a.Y < b.Y || a.Y == b.Y && a.X < b.X
}

// rows is the link's cells, a span for each row it's on.
func (l *link) rows(cols int) []image.Rectangle {
	var out []image.Rectangle
	for y := l.start.Y; y <= l.end.Y; y++ {
		x0, x1 := 0, cols-1
		if y == l.start.Y {
			x0 = l.start.X
		}
		if y == l.end.Y {
			x1 = l.end.X
		}
		out = append(out, image.Rect(x0, y, x1+1, y+1))
	}
	return out
}

// openURL opens u with the system's own handler for it: the browser,
// the mail app. Only links that pass openable get here: the check is
// made again, so nothing else can be.
func openURL(u string) error {
	if !openable(u) {
		return errors.New("not a web or mail link: " + u)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		// rundll32 is a windowed program, so no console flashes up.
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
