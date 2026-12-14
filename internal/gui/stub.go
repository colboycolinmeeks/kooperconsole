// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build !((cgo && (darwin || linux || freebsd)) || windows)

package gui

import (
	"errors"

	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
)

// Available reports whether this kc was built with its window: this one
// wasn't (it was built without cgo, which the window needs here).
const Available = false

// Options are the window's own settings.
type Options struct {
	Font      string
	FontSize  float32
	Ligatures bool
}

// DefaultFont is the terminal's typeface.
func DefaultFont() string { return "" }

// Run says there's no window in this build.
func Run(ui.Config, Options) error {
	return errors.New("this kc was built without its window (no cgo): run kc --tui")
}
