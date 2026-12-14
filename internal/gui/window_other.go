// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (linux || freebsd)) || windows

package gui

import (
	"encoding/json"
	"image"
	"os"
	"path/filepath"

	"gioui.org/app"
	"gioui.org/unit"

	"github.com/colboycolinmeeks/kooperconsole/internal/session"
)

// nativeWin keeps the window's size between runs, in window.json in the
// state folder. Gio can't tell where the window is, so only its size is
// kept.
type nativeWin struct {
	size image.Point // in pixels, as last seen windowed; 0 until then
}

// start ties the system's window to g: nothing to do here.
func (n *nativeWin) start(*win) {}

// accessible says the window can tell screen readers what it shows: Gio
// has no accessibility on Windows or Linux yet.
const accessible = false

func (n *nativeWin) access(label, text string, caret, line int) {}
func (n *nativeWin) announce(msg string)                        {}

type savedWindow struct {
	Width  float32 `json:"width"`
	Height float32 `json:"height"`
}

func windowFile(stateDir string) string {
	if stateDir == "" {
		return ""
	}
	return filepath.Join(stateDir, "window.json")
}

// initialSize is the size the window opens at: as it was last closed, or
// def the first time.
func (n *nativeWin) initialSize(stateDir string, def [2]unit.Dp) [2]unit.Dp {
	f := windowFile(stateDir)
	if f == "" {
		return def
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return def
	}
	var s savedWindow
	if json.Unmarshal(b, &s) != nil || s.Width < 100 || s.Height < 100 {
		return def
	}
	return [2]unit.Dp{unit.Dp(s.Width), unit.Dp(s.Height)}
}

func (n *nativeWin) viewEvent(app.ViewEvent) {}

func (n *nativeWin) setTitle(w *app.Window, title string) {
	w.Option(app.Title(title))
}

// configured notes the window's size, for saving. A maximised or full
// screen window keeps the size it had before.
func (n *nativeWin) configured(c app.Config) {
	if c.Mode == app.Windowed && c.Size.X > 0 && c.Size.Y > 0 {
		n.size = c.Size
	}
}

// save keeps the window's size for next time, in Dp at the window's
// scale m, so it opens the same size on a screen of another scale.
func (n *nativeWin) save(stateDir string, m unit.Metric) {
	f := windowFile(stateDir)
	if f == "" || n.size.X <= 0 || m.PxPerDp <= 0 {
		return
	}
	b, err := json.Marshal(savedWindow{Width: float32(n.size.X) / m.PxPerDp, Height: float32(n.size.Y) / m.PxPerDp})
	if err != nil {
		return
	}
	// Private, as everything kc keeps, and written whole or not at all.
	_ = session.WriteAtomic(f, b)
}
