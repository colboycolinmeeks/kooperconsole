// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// busyOutput has colours, attributes, a link, a web address, wide
// characters and emoji.
const busyOutput = "\x1b[1;31mbold red\x1b[m plain \x1b[4munder\x1b[24m \x1b[7mreverse\x1b[m\r\n" +
	"\x1b]8;;https://example.com\x1b\\a link\x1b]8;;\x1b\\ and https://example.org/page\r\n" +
	"wide 日本語 and 🎉 emoji ✳ star\r\n" +
	"\x1b[38;2;10;200;90mtrue colour\x1b[48;5;236m on grey\x1b[m\r\n" +
	"box ─│┌┐ -> != === re re re\r\n"

// checkScreen checks that Screen's cells are what parsing View's text
// gives: the window shows what it did when it read the text.
func checkScreen(t *testing.T, m *model, what string) {
	t.Helper()
	v := m.View()
	whole := uv.NewScreenBuffer(m.width, m.height)
	uv.NewStyledString(v.Content).Draw(whole, whole.Bounds())
	scr := (&Engine{m: m}).Screen()
	if len(scr.Lines) != m.height {
		t.Fatalf("%s: %d lines, want %d", what, len(scr.Lines), m.height)
	}
	for y := 0; y < m.height; y++ {
		got, want := scr.Lines[y], whole.Lines[y]
		if len(got) != len(want) {
			t.Errorf("%s: row %d is %d cells, want %d", what, y, len(got), len(want))
			continue
		}
		for x := range want {
			if !got[x].Equal(&want[x]) {
				t.Errorf("%s: row %d column %d is %+v, want %+v\n got: %s\nwant: %s", what, y, x, got[x], want[x], got.String(), want.String())
				break
			}
		}
	}
	switch {
	case (scr.Cursor == nil) != (v.Cursor == nil):
		t.Errorf("%s: cursor %+v, want %+v", what, scr.Cursor, v.Cursor)
	case scr.Cursor != nil && (scr.Cursor.Position != v.Cursor.Position || scr.Cursor.Shape != v.Cursor.Shape):
		t.Errorf("%s: cursor %+v, want %+v", what, *scr.Cursor, *v.Cursor)
	}
	if scr.Title != v.WindowTitle {
		t.Errorf("%s: title %q, want %q", what, scr.Title, v.WindowTitle)
	}
}

func kcOSC(tb *tab, kind, payload string) []byte {
	return []byte(fmt.Sprintf("\x1b]%d;%s;%s;%s\a", term.KcOSC, tb.nonce, kind, payload))
}

func TestScreenMatchesView(t *testing.T) {
	for _, theme := range []string{"blue", "bw", "kooper", "green"} {
		for _, window := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/window=%v", theme, window), func(t *testing.T) {
				m := testModel(t)
				m.chooseTheme(theme)
				if window {
					m.cfg.Chrome, m.cfg.NativeWindows = true, true
					m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
				}
				tb := m.cur()
				checkScreen(t, m, "empty")

				tb.term.Feed([]byte(busyOutput))
				checkScreen(t, m, "output")

				// A command that failed gets a mark at the right.
				tb.term.Feed(kcOSC(tb, "cmd", base64.StdEncoding.EncodeToString([]byte("false"))))
				tb.term.Feed([]byte("failing\r\n"))
				tb.term.Feed(kcOSC(tb, "done", "1"))
				tb.term.Feed([]byte("% "))
				checkScreen(t, m, "a mark")

				press(m, "ctrl+]", "/")
				typeText(m, "re")
				checkScreen(t, m, "searching")
				press(m, "esc")

				press(m, "ctrl+]", "space")
				checkScreen(t, m, "hints")
				press(m, "esc")

				for i := 0; i < 60; i++ {
					tb.term.Feed([]byte(fmt.Sprintf("\x1b[3%dmline %d\x1b[m\r\n", i%8, i)))
				}
				tb.scroll = 7
				checkScreen(t, m, "scrolled back")
				tb.scroll = 0

				press(m, "ctrl+]")
				checkScreen(t, m, "the menu")
				press(m, "esc")

				press(m, "ctrl+]", "h")
				checkScreen(t, m, "a list window")
				press(m, "esc")

				press(m, "ctrl+]", "r")
				checkScreen(t, m, "renaming")
				press(m, "esc")

				m.confirm = &confirmState{question: "Paste 2 lines?"}
				checkScreen(t, m, "a question")
				m.confirm = nil

				dir := t.TempDir()
				os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts":{"dev":"vite","build":"vite build"}}`), 0o644)
				tb.folder = dir
				ev(m, tb, term.Event{Kind: term.EvPrompt})
				ev(m, tb, term.Event{Kind: term.EvBuffer, Text: "npm run ", Value: 8})
				checkScreen(t, m, "the scripts box")
				press(m, "esc")

				press(m, "ctrl+]", "?")
				checkScreen(t, m, "help")
			})
		}
	}
}

// RenderCells gives the cells parsing RenderHighlights' text gives.
func TestRenderCellsMatchesRenderHighlights(t *testing.T) {
	tm := term.New(term.Options{Cols: 40, Rows: 6})
	defer tm.Close()
	tm.Feed([]byte(busyOutput))
	th, _ := LookupTheme("blue")
	sel := term.Selection{Start: term.Point{Line: 1, Col: 2}, End: term.Point{Line: 2, Col: 5}, Active: true}
	hl := term.Highlights{Matches: []term.Selection{{Start: term.Point{Line: 4, Col: 21}, End: term.Point{Line: 4, Col: 22}}}, Current: 0}
	text := tm.RenderHighlights(th.Pane, 0, sel, hl)
	cells := tm.RenderCells(th.Pane, 0, sel, hl, nil)
	if len(cells.Cells) != len(text.Lines) {
		t.Fatalf("%d rows of cells, %d of text", len(cells.Cells), len(text.Lines))
	}
	for y, l := range text.Lines {
		want := textCells(l, 40)
		for x := range want {
			if !cells.Cells[y][x].Equal(&want[x]) {
				t.Errorf("row %d column %d: %+v, want %+v", y, x, cells.Cells[y][x], want[x])
				break
			}
		}
	}
}

// Rows written over an earlier frame's are what new rows would be.
func TestRenderCellsReusesRows(t *testing.T) {
	tm := term.New(term.Options{Cols: 30, Rows: 4})
	defer tm.Close()
	th, _ := LookupTheme("blue")
	tm.Feed([]byte("日本語 wide 🎉\r\n\x1b[31mred\x1b[m and more text\r\nthird"))
	first := tm.RenderCells(th.Pane, 0, term.Selection{}, term.Highlights{Current: -1}, nil)
	tm.Feed([]byte("\x1b[2J\x1b[Hab\r\n  x"))
	again := tm.RenderCells(th.Pane, 0, term.Selection{}, term.Highlights{Current: -1}, first.Cells)
	fresh := tm.RenderCells(th.Pane, 0, term.Selection{}, term.Highlights{Current: -1}, nil)
	if &again.Cells[0][0] != &first.Cells[0][0] {
		t.Errorf("the rows weren't reused")
	}
	for y := range fresh.Cells {
		for x := range fresh.Cells[y] {
			if again.Cells[y][x] != fresh.Cells[y][x] {
				t.Fatalf("row %d column %d: %+v reused, %+v new", y, x, again.Cells[y][x], fresh.Cells[y][x])
			}
		}
	}
}

func TestScreenPane(t *testing.T) {
	m := testModel(t)
	e := &Engine{m: m}
	tb := m.cur()
	for i := 0; i < 100; i++ {
		tb.term.Feed([]byte("line\r\n"))
	}
	p := e.Screen().Pane
	if p.Rows <= 0 || p.Back != 0 || p.Lines != tb.term.ScrollbackLines()+p.Rows {
		t.Fatalf("pane %+v, %d lines back", p, tb.term.ScrollbackLines())
	}
	e.ScrollTo(30)
	if p := e.Screen().Pane; p.Back != 30 {
		t.Errorf("scrolled to 30: %+v", p)
	}
	e.ScrollTo(1 << 20)
	if p := e.Screen().Pane; p.Back != tb.term.ScrollbackLines() {
		t.Errorf("scrolled past the top: %+v", p)
	}
	e.ScrollTo(-5)
	if p := e.Screen().Pane; p.Back != 0 {
		t.Errorf("scrolled past the bottom: %+v", p)
	}
	m.flash("hello", false)
	if got := e.Screen().Message; got != "hello" {
		t.Errorf("message %q", got)
	}
}
