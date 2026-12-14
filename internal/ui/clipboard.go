// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strings"
	"time"

	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
)

// clipEvery is how often a program may set the clipboard. Writes in
// between are held, and the newest is made at the next tick.
const clipEvery = 250 * time.Millisecond

// ClipboardWriteModes are the values of the clipboard-write setting.
var ClipboardWriteModes = []string{"current", "allow", "deny"}

// programCopy is a program in tab t setting the clipboard (OSC 52), which
// clipboard-write may refuse. Any program can write OSC 52: `cat`-ing a
// file, a web page through curl, a server over ssh. By default only the
// tab you're looking at, while kc has focus, may: not a tab in the
// background, nor anything while you're in another app.
func (m *model) programCopy(t *tab, text string, isCur bool) {
	who := m.tabLabel(t)
	switch m.cfg.ClipboardWrite {
	case "deny":
		m.flash("Kept the clipboard: "+who+" tried to set it (clipboard-write = deny)", true)
		return
	case "allow":
	default:
		if !isCur || !m.focused {
			m.flash("Kept the clipboard: "+who+" tried to set it from the background (clipboard-write = allow lets it)", true)
			return
		}
	}
	m.progClip, m.progClipFrom = text, who
	if !m.clipAt.IsZero() && m.now.Sub(m.clipAt) < clipEvery {
		m.clipWait = &text
		return
	}
	m.clipWait = nil
	m.flushProgramCopy(text)
}

// flushProgramCopy puts what a program asked for on the clipboard.
func (m *model) flushProgramCopy(text string) {
	m.clipAt = m.now
	if err := m.copyText(text); err == nil {
		m.flash("Copied to the clipboard by "+m.progClipFrom, false)
	}
}

// fromProgram reports whether s is what a program last put on the
// clipboard, line endings aside.
func (m *model) fromProgram(s string) bool {
	norm := func(s string) string { return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\r\n") }
	return m.progClip != "" && norm(s) == norm(m.progClip)
}

// pastePreview is s shortened to one line, to show in a question.
func pastePreview(s string) string {
	return textutil.Truncate(textutil.OneLine(strings.ReplaceAll(strings.TrimRight(s, "\r\n"), "\n", " ⏎ ")), 40)
}
