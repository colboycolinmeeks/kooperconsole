// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build (cgo && (darwin || linux || freebsd)) || windows

package gui

import (
	"bytes"
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// TestFloodKeepsDrawing: a tab pouring out more events than the window
// can take doesn't stop it drawing.
func TestFloodKeepsDrawing(t *testing.T) {
	events := make(chan term.Event, 1024)
	var tm *term.Term
	g, r := testWinWith(t, "blue", func(c *ui.Config) {
		c.Events = events
		c.Start = func(o term.Options) (*term.Term, error) { tm = term.New(o); return tm, nil }
	})
	go func() { // as Run does
		for ev := range events {
			g.update(ui.EventMsg(ev))
		}
	}()
	fed := make(chan struct{})
	go func() {
		defer close(fed)
		for i := 0; i < 10; i++ {
			tm.Feed(bytes.Repeat([]byte("\a"), 32<<10))
		}
	}()
	drawn := make(chan struct{})
	go func() {
		defer close(drawn)
		for i, done := 0, false; i < 5 || !done; i++ {
			var ops op.Ops
			g.frame(layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
				Constraints: layout.Exact(image.Pt(800, 500)), Now: time.Now(), Source: r.Source()})
			r.Frame(&ops)
			select {
			case <-fed:
				done = true
			default:
			}
		}
	}()
	select {
	case <-drawn:
	case <-time.After(20 * time.Second):
		panic("the window stopped drawing") // not Fatal: closing the tabs would wait too
	}
}
