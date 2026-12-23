// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"strings"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// restoreWait is how long a Term with text to restore waits for its real
// size before putting the text in anyway.
const restoreWait = 3 * time.Second

// snapshotChunk is how many lines Snapshot reads at a time.
const snapshotChunk = 500

// Snapshot returns up to maxLines of the scrollback and the screen, oldest
// first, with their colours, as text to give a later Term's
// Options.Restore. Blank lines at either end are left out. With cutPrompt,
// everything from the last prompt the shell integration marked on is left
// out too, so an idle shell's prompt isn't kept: the new shell draws its own.
// On the alternate screen (a full-screen program), only the scrollback is
// kept: the screen is the program's, and the main screen under it can't
// be read.
//
// It lets go of the terminal every snapshotChunk lines, so a long one
// doesn't hold up the screen. If output comes meanwhile, the text may be a
// mix of before and after: Changes says whether it did.
func (t *Term) Snapshot(maxLines int, cutPrompt bool) string {
	first, end := t.snapshotRange(maxLines, cutPrompt)
	var lines []string
	for y := first; y < end; y += snapshotChunk {
		lines = t.snapshotLines(lines, y, min(end, y+snapshotChunk))
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	return hideSecret(strings.Join(lines, "\r\n"), t.nonce)
}

// Changes goes up whenever what the Term shows may have changed.
func (t *Term) Changes() uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.changes
}

// snapshotRange is the lines a Snapshot takes, by their lasting numbers
// (lines.go): from first up to end.
func (t *Term) snapshotRange(maxLines int, cutPrompt bool) (first, end int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	sb := t.emu.Scrollback()
	n := 0
	if sb != nil {
		n = sb.Len()
	}
	end = n
	if !t.emu.IsAltScreen() {
		end = n + t.emu.CursorPosition().Y + 1
		if p := len(t.prompts); cutPrompt && p > 0 && t.prompts[p-1] >= t.gone && t.prompts[p-1]-t.gone < end {
			end = t.prompts[p-1] - t.gone
		}
	}
	return t.gone + max(0, n-t.limit, end-max(0, maxLines)), t.gone + end
}

// snapshotLines adds the lines numbered first up to end to lines, but for
// any that have gone since the range was worked out.
func (t *Term) snapshotLines(lines []string, first, end int) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	sb := t.emu.Scrollback()
	n := 0
	if sb != nil {
		n = sb.Len()
	}
	last := n
	if !t.emu.IsAltScreen() {
		last += t.emu.Height()
	}
	for y := max(0, first-t.gone); y < min(last, end-t.gone); y++ {
		var line uv.Line
		if y < n {
			line = sb.Line(y)
		} else {
			w := t.emu.Width()
			line = make(uv.Line, w)
			for x := 0; x < w; x++ {
				if c := t.emu.CellAt(x, y-n); c != nil {
					line[x] = *c
				}
			}
		}
		lines = append(lines, renderTrimmed(line))
	}
	return lines
}

// renderTrimmed renders a line with its colours, without the blank cells at
// its end, which would wrap onto a line of their own in a narrower window.
func renderTrimmed(l uv.Line) string {
	end := len(l)
	for end > 0 && (l[end-1].IsZero() || l[end-1].Equal(&uv.EmptyCell)) {
		end--
	}
	if end == 0 {
		return ""
	}
	return l[:end].Render()
}

// holdForRestore makes the Term hold back the program's output until text
// is restored: placeRestore puts the text in, then the output after it.
func (t *Term) holdForRestore(text []byte) {
	t.mu.Lock()
	t.restore, t.holding = text, true
	t.mu.Unlock()
	time.AfterFunc(restoreWait, t.placeRestore)
}

// placeRestore puts the restored text on the screen, at the screen's size
// now, then the output the program wrote meanwhile. It does nothing the
// second time.
func (t *Term) placeRestore() {
	t.mu.Lock()
	if !t.holding || t.closing.Load() {
		t.mu.Unlock()
		return
	}
	t.holding = false
	t.emu.Write(t.restore)
	t.trim()
	t.changes++
	held := t.held
	t.restore, t.held = nil, nil
	t.mu.Unlock()
	if len(held) > 0 {
		t.Feed(held)
	} else if t.dirty != nil {
		t.dirty()
	}
}
