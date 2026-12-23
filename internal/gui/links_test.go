// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/colboycolinmeeks/kooperconsole/internal/weblink"
)

// screenOf is text drawn on a cols by rows screen, as kc draws its view.
func screenOf(cols, rows int, text string) *uv.Buffer {
	buf := uv.NewScreenBuffer(cols, rows)
	uv.NewStyledString(text).Draw(buf, buf.Bounds())
	return buf.Buffer
}

func TestLinkAt(t *testing.T) {
	cases := []struct {
		name   string
		cols   int
		text   string
		at     image.Point
		want   string
		start  image.Point
		end    image.Point
		noLink bool
	}{
		{name: "in a sentence", cols: 60, text: "see https://example.com/a?b=1. ok", at: image.Pt(10, 0),
			want: "https://example.com/a?b=1", start: image.Pt(4, 0), end: image.Pt(28, 0)},
		{name: "its first cell", cols: 60, text: "see https://example.com/x", at: image.Pt(4, 0), want: "https://example.com/x"},
		{name: "its last cell", cols: 60, text: "see https://example.com/x", at: image.Pt(24, 0), want: "https://example.com/x"},
		{name: "beside it", cols: 60, text: "see https://example.com/x", at: image.Pt(2, 0), noLink: true},
		{name: "after its full stop", cols: 60, text: "go to https://example.com.", at: image.Pt(25, 0), noLink: true},
		{name: "in brackets", cols: 60, text: "(https://example.com/x)", at: image.Pt(5, 0), want: "https://example.com/x"},
		{name: "with its own brackets", cols: 60, text: "https://en.wikipedia.org/wiki/Go_(game) is", at: image.Pt(3, 0),
			want: "https://en.wikipedia.org/wiki/Go_(game)"},
		{name: "wrapped onto the next row", cols: 20, text: "xx https://example.c\r\nom/long/path end", at: image.Pt(2, 1),
			want: "https://example.com/long/path", start: image.Pt(3, 0), end: image.Pt(11, 1)},
		{name: "mail", cols: 60, text: "write to mailto:me@example.com", at: image.Pt(12, 0), want: "mailto:me@example.com"},
		{name: "not a web link", cols: 60, text: "run ssh://example.com now", at: image.Pt(8, 0), noLink: true},
		{name: "a file, which would run", cols: 60, text: "x file:///Applications/Calculator.app y", at: image.Pt(8, 0), noLink: true},
		{name: "a hyperlink to a file", cols: 60, text: "\x1b]8;;file:///tmp/x.command\x1b\\https://example.com\x1b]8;;\x1b\\", at: image.Pt(3, 0), noLink: true},
		{name: "a scheme with no host", cols: 60, text: "x https:// y", at: image.Pt(4, 0), noLink: true},
		{name: "a hyperlink a program wrote", cols: 60, text: "ab \x1b]8;;https://example.com/docs\x1b\\the docs\x1b]8;;\x1b\\ cd", at: image.Pt(5, 0),
			want: "https://example.com/docs", start: image.Pt(3, 0), end: image.Pt(10, 0)},
		{name: "a hyperlink to a program", cols: 60, text: "\x1b]8;;x-man-page://ls\x1b\\ls\x1b]8;;\x1b\\", at: image.Pt(0, 0), noLink: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf := screenOf(tc.cols, 4, tc.text)
			l := linkAt(buf, tc.at)
			if tc.noLink {
				if l != nil {
					t.Fatalf("link %q, want none", l.url)
				}
				return
			}
			if l == nil {
				t.Fatalf("no link, want %q", tc.want)
			}
			if l.url != tc.want {
				t.Errorf("link %q, want %q", l.url, tc.want)
			}
			if tc.start != tc.end && (l.start != tc.start || l.end != tc.end) {
				t.Errorf("cells %v–%v, want %v–%v", l.start, l.end, tc.start, tc.end)
			}
		})
	}
}

func TestLinkRows(t *testing.T) {
	l := &link{start: image.Pt(3, 0), end: image.Pt(12, 1)}
	got := l.rows(20)
	want := []image.Rectangle{image.Rect(3, 0, 20, 1), image.Rect(0, 1, 13, 2)}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("rows %v, want %v", got, want)
	}
}

// TestLinkClick: with ⌘ (ctrl) held, the mouse over a link shows it, and
// a click opens it and isn't a click for kc.
func TestLinkClick(t *testing.T) {
	g, r := testWin(t, "blue")
	var opened []string
	g.openLink = func(u string) error { opened = append(opened, u); return nil }
	g.draw(t, r, 900, 500)
	g.eng.TabTerm(0).Feed([]byte("docs at https://example.com/kc here"))
	g.draw(t, r, 900, 500)
	if !strings.Contains(g.content(), "example.com") {
		t.Fatal("no text")
	}
	row := g.grid.Min.Y
	for y := 0; y < g.rows; y++ {
		if c := g.buf.CellAt(8, y); c != nil && c.Content == "h" {
			row = g.grid.Min.Y + y*g.m.h
			break
		}
	}
	at := image.Pt(g.grid.Min.X+12*g.m.w+2, row+2)
	pos := pointPos(at)

	// Without the key, no link.
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos, Time: time.Second})
	g.draw(t, r, 900, 500)
	if g.hover != nil {
		t.Fatal("a link shown without the key held")
	}
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: pos.Add(pointPos(image.Pt(1, 0))), Modifiers: linkMod(), Time: 2 * time.Second})
	g.draw(t, r, 900, 500)
	if g.hover == nil || g.hover.url != "https://example.com/kc" {
		t.Fatalf("hover %+v, want the link", g.hover)
	}

	r.Queue(
		pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: pos, Modifiers: linkMod(), Time: 3 * time.Second},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: pos, Modifiers: linkMod(), Time: 3 * time.Second},
	)
	g.draw(t, r, 900, 500)
	settle()
	if len(opened) != 1 || opened[0] != "https://example.com/kc" {
		t.Fatalf("opened %q", opened)
	}
	g.mu.Lock()
	sel := g.eng.Selected()
	g.mu.Unlock()
	if sel != "" {
		t.Errorf("the click also selected %q", sel)
	}

	// A plain click is kc's: nothing opens.
	click(r, at, pointer.ButtonPrimary, 5*time.Second)
	g.draw(t, r, 900, 500)
	if len(opened) != 1 {
		t.Errorf("a plain click opened %q", opened[1:])
	}
}

func pointPos(p image.Point) f32.Point { return f32.Pt(float32(p.X), float32(p.Y)) }

func TestOpenURLRefusesWhatWouldRun(t *testing.T) {
	for _, u := range []string{"file:///Applications/Calculator.app", "x-man-page://ls", "ftp://example.com", "-a Calculator"} {
		if err := weblink.Open(u); err == nil {
			t.Errorf("weblink.Open(%q) opened it", u)
		}
	}
}
