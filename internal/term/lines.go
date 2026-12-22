// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"math"

	"charm.land/cvt"
)

// Lines are numbered from the first one the tab ever showed, and keep
// their number for good: it doesn't change when older lines are dropped
// from a full scrollback, or cleared. So a mark, a selection or a match
// (a Point) stays on its text, or is on a line that's gone.
//
// The emulator numbers its scrollback from the oldest line it has, and
// doesn't say when it drops one. So it's told to keep every line, and trim
// drops the oldest instead, counting them.

// trimSlack is how many lines past the limit are kept before the oldest
// are dropped, all at once: dropping copies the list of lines. Those past
// the limit are out of reach until then, as if they'd gone already.
const trimSlack = 1024

// setScrollback sets how many lines of scrollback to keep; 0 is cvt's
// default.
func (t *Term) setScrollback(lines int) {
	if lines <= 0 {
		lines = cvt.DefaultScrollbackSize
	}
	t.limit = lines
	t.emu.SetScrollbackSize(math.MaxInt32)
}

// trim drops the oldest lines past the limit. It's called with t.mu held,
// after anything that may have added lines.
func (t *Term) trim() {
	if n := t.emu.ScrollbackLen() - t.limit; n >= trimSlack {
		t.emu.SetScrollbackSize(t.limit)
		t.emu.SetScrollbackSize(math.MaxInt32)
		t.gone += n
	}
}

// screenTop is the number of the screen's first line; t.mu must be held.
func (t *Term) screenTop() int { return t.gone + t.emu.ScrollbackLen() }

// top is the number of the oldest line in view; t.mu must be held.
func (t *Term) top() int { return t.screenTop() - t.sbLen() }

// sbLen is the number of scrollback lines in view: none on the alternate
// screen, where full-screen programs draw.
func (t *Term) sbLen() int {
	if t.emu.IsAltScreen() {
		return 0
	}
	return min(t.emu.ScrollbackLen(), t.limit)
}
