// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"io"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
	"gioui.org/io/clipboard"
	"gioui.org/io/transfer"
	"gioui.org/layout"

	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// clipState is the window's way to the system clipboard: the window's own
// (Gio's), not a program such as pbcopy or powershell run for each copy.
// kc asks from inside the engine, where the window can't draw; the
// clipboard can only be reached while it draws a frame. So a copy is
// kept here and done at the next frame, and a paste is asked for then and
// arrives in a frame after, when the window gives it to the engine.
type clipState struct {
	mu    sync.Mutex
	text  *string // the newest text to copy, not yet copied
	paste bool    // a paste is wanted
	tag   int     // the tag the clipboard's text is delivered to
}

// copyText is the engine's Config.Copy: it keeps the text for the next
// frame and returns at once. Copies before that frame replace each other:
// only the last one matters.
func (g *win) copyText(s string) error {
	g.clip.mu.Lock()
	g.clip.text = &s
	g.clip.mu.Unlock()
	g.invalidate()
	return nil
}

// pasteText is the engine's Config.Paste: it asks the next frame to read
// the clipboard, which handleClipboard then pastes.
func (g *win) pasteText() (string, error) {
	g.clip.mu.Lock()
	g.clip.paste = true
	g.clip.mu.Unlock()
	g.invalidate()
	return "", ui.ErrPasteLater
}

// handleClipboard pastes the clipboard's text, if it has come.
func (g *win) handleClipboard(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(transfer.TargetFilter{Target: &g.clip.tag, Type: "application/text"})
		if !ok {
			return
		}
		de, ok := ev.(transfer.DataEvent)
		if !ok {
			continue
		}
		r := de.Open()
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil || len(b) == 0 {
			continue
		}
		g.do(func(e *ui.Engine) tea.Cmd { return e.Paste(string(b)) })
	}
}

// flushClipboard does what was asked of the clipboard since the last
// frame.
func (g *win) flushClipboard(gtx layout.Context) {
	g.clip.mu.Lock()
	text, paste := g.clip.text, g.clip.paste
	g.clip.text, g.clip.paste = nil, false
	g.clip.mu.Unlock()
	if text != nil {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(*text))})
	}
	if paste {
		gtx.Execute(clipboard.ReadCmd{Tag: &g.clip.tag})
	}
}
