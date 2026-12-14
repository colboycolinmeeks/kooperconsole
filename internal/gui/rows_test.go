// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"strings"
	"testing"
	"time"

	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// busyScreen is output with colours, attributes, a link, wide characters
// and emoji: what a row cache must keep exactly.
const busyScreen = "\x1b[1;31mbold red\x1b[m plain \x1b[4munder\x1b[24m \x1b[7mreverse\x1b[m\r\n" +
	"\x1b]8;;https://example.com\x1b\\a link\x1b]8;;\x1b\\ after it\r\n" +
	"wide 日本語 and 🎉 emoji ✳ star\r\n" +
	"\x1b[38;2;10;200;90mtrue colour\x1b[48;5;236m on grey\x1b[m\r\n" +
	"box ─│┌┐ -> != === ligatures\r\n"

// sameCells reports the first row where a and b differ.
func sameCells(a, b *uv.Buffer) (int, bool) {
	for y := 0; y < max(len(a.Lines), len(b.Lines)); y++ {
		if y >= len(a.Lines) || y >= len(b.Lines) || len(a.Lines[y]) != len(b.Lines[y]) {
			return y, false
		}
		for x := range a.Lines[y] {
			if !a.Lines[y][x].Equal(&b.Lines[y][x]) {
				return y, false
			}
		}
	}
	return 0, true
}

// The window shows the cells the engine's text would have given: it
// draws Engine.Screen, not the text, but they're the same screen.
func TestWindowShowsWhatTheTextShows(t *testing.T) {
	for _, theme := range []string{"blue", "bw"} {
		t.Run(theme, func(t *testing.T) {
			g, r := testWin(t, theme)
			g.draw(t, r, 900, 500)
			g.eng.TabTerm(0).Feed([]byte(busyScreen))
			g.draw(t, r, 900, 500)
			g.mu.Lock()
			view := g.eng.View()
			g.mu.Unlock()
			whole := uv.NewScreenBuffer(g.cols, g.rows)
			uv.NewStyledString(view.Content).Draw(whole, whole.Bounds())
			if y, ok := sameCells(g.buf, whole.Buffer); !ok {
				t.Errorf("row %d differs from the engine's text", y)
			}
		})
	}
}

// Rows have the same key exactly when they look the same.
func TestRowKey(t *testing.T) {
	key := func(l uv.Line, h int) string { return string(rowKey(nil, l, h)) }
	a := uv.NewLine(4)
	a[0].Content, a[0].Style.Fg = "a", color.RGBA{1, 2, 3, 255}
	same := uv.NewLine(4)
	same[0].Content, same[0].Style.Fg = "a", color.NRGBA{1, 2, 3, 255} // another type, the same colour
	if key(a, 10) != key(same, 10) {
		t.Errorf("one look, two keys")
	}
	for what, change := range map[string]func(l uv.Line){
		"text":      func(l uv.Line) { l[0].Content = "b" },
		"text runs": func(l uv.Line) { l[0].Content, l[1].Content = "ab", "" },
		"colour":    func(l uv.Line) { l[0].Style.Fg = color.RGBA{1, 2, 4, 255} },
		"no colour": func(l uv.Line) { l[0].Style.Fg = nil },
		"bold":      func(l uv.Line) { l[0].Style.Attrs |= uv.AttrBold },
		"underline": func(l uv.Line) { l[0].Style.Underline = uv.UnderlineCurly },
		"link":      func(l uv.Line) { l[0].Link.URL = "https://example.com" },
		"width":     func(l uv.Line) { l[0].Width = 2 },
	} {
		b := append(uv.Line(nil), a...)
		change(b)
		if key(a, 10) == key(b, 10) {
			t.Errorf("a different %s, the same key", what)
		}
	}
	if key(a, 10) == key(a, 11) {
		t.Errorf("a different height, the same key")
	}
}

// Rows replayed from the cache draw the same pixels as rows drawn afresh,
// after output has scrolled them to other places on the screen.
func TestRowCacheDrawsTheSamePixels(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	tm := g.eng.TabTerm(0)
	tm.Feed([]byte(busyScreen))
	for i := 0; i < 30; i++ {
		tm.Feed([]byte(fmt.Sprintf("\x1b[3%dmline %d\x1b[m -> scrolled\r\n", i%8, i)))
	}
	g.draw(t, r, 900, 500)
	tm.Feed([]byte("one more line, so the rest move up\r\n"))
	cached := g.draw(t, r, 900, 500)
	g.cache = rowCache{}
	fresh := g.draw(t, r, 900, 500)
	if n := differing(cached, fresh); n > 0 {
		t.Errorf("%d pixels differ between rows from the cache and rows drawn afresh", n)
	}
}

func differing(a, b *image.RGBA) int {
	n := 0
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			n++
		}
	}
	return n
}

// The cache keeps only the rows on the screen.
func TestRowCacheDropsRowsNoLongerShown(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	for i := 0; i < 200; i++ {
		g.eng.TabTerm(0).Feed([]byte(fmt.Sprintf("line %d\r\n", i)))
		g.draw(t, r, 900, 500)
	}
	if n := len(g.cache.rows); n > g.rows {
		t.Errorf("the cache holds %d rows for a screen of %d", n, g.rows)
	}
}

// A copy goes to the window's clipboard at the next frame; copies before
// it replace each other.
func TestWindowCopiesWithItsOwnClipboard(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 600, 300)
	_ = g.copyText("first")
	_ = g.copyText("second")
	g.draw(t, r, 600, 300)
	if _, b, ok := r.WriteClipboard(); !ok || string(b) != "second" {
		t.Errorf("the clipboard has %q (%v), want second", b, ok)
	}
	g.draw(t, r, 600, 300)
	if _, _, ok := r.WriteClipboard(); ok {
		t.Errorf("a copy was made again")
	}
}

// A paste asks the window's clipboard, and pastes what comes into the tab
// as the paste action would: several lines at a prompt are asked about.
func TestWindowPastesWithItsOwnClipboard(t *testing.T) {
	var g *win
	var ids []string
	g, r := testWinWith(t, "blue", func(c *ui.Config) {
		c.Paste = func() (string, error) { return g.pasteText() }
		c.PasteConfirm = true
		c.Start = func(o term.Options) (*term.Term, error) {
			ids = append(ids, o.ID)
			return term.New(o), nil
		}
	})
	g.draw(t, r, 900, 400)
	g.update(ui.EventMsg(term.Event{Kind: term.EvPrompt, Tab: ids[0]}))
	if _, err := g.pasteText(); !errors.Is(err, ui.ErrPasteLater) {
		t.Fatalf("pasteText: %v, want ErrPasteLater", err)
	}
	g.draw(t, r, 900, 400)
	if !r.ClipboardRequested() {
		t.Fatalf("the clipboard wasn't asked for")
	}
	r.Queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser {
		return io.NopCloser(strings.NewReader("echo one\necho two"))
	}})
	g.draw(t, r, 900, 400)
	g.mu.Lock()
	content := g.eng.View().Content
	g.mu.Unlock()
	if !strings.Contains(content, "Paste 2 lines?") {
		t.Errorf("the paste didn't reach the tab: no question about 2 lines: %q", content[max(0, len(content)-600):])
	}
}

// BenchmarkFrame is a full screen of text, drawn as it stays the same and
// as output scrolls it a line at a time.
func BenchmarkFrame(b *testing.B) {
	for _, scroll := range []bool{false, true} {
		b.Run(map[bool]string{false: "still", true: "scrolling"}[scroll], func(b *testing.B) {
			g, r := testWinWith(b, "blue", nil)
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 2, PxPerSp: 2},
				Constraints: layout.Exact(image.Pt(2200, 1400)), Now: time.Now(), Source: r.Source()}
			g.frame(gtx)
			tm := g.eng.TabTerm(0)
			line := func(i int) []byte {
				return fmt.Appendf(nil, "\x1b[3%dm%04d the quick brown fox -> jumps over != the lazy dog === %s\x1b[m\r\n",
					i%8, i, strings.Repeat("x", 40))
			}
			for i := 0; i < 60; i++ {
				tm.Feed(line(i))
			}
			ops.Reset()
			g.frame(gtx)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if scroll {
					tm.Feed(line(60 + i))
				}
				ops.Reset()
				g.frame(gtx)
			}
		})
	}
}
