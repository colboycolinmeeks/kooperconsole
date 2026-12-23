// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"strconv"
	"strings"
	"time"
)

// semantic follows the prompt marks (OSC 133) that many shells send, or
// their prompts do: over ssh, in a container, or in a shell kc has no
// integration for.
//
// Anything that prints can send these, so they only say where prompts and
// output are on screen: they never tell the UI that a command ran or that
// a shell is at its prompt, as kc's own messages do.
//
// The tab's own shell may send them as well as kc's messages (fish does by
// itself). kc's are better, so at that shell's prompt these are ignored:
// they count only while a command runs, once a prompt has shown in it.
type semantic struct {
	kc      bool // the shell has kc's integration
	running bool // and is running a command
	start   int  // where that command's output began
	inner   bool // a prompt was marked with OSC 133 since
	open    bool // a command marked with OSC 133 is running
}

// handleSemantic takes the data of an OSC 133:
//
//	A  the prompt starts (N and P too; k= says if it's another kind)
//	B  the prompt ends, and what's typed starts
//	C  the command runs: its output starts
//	D  it ended; D;CODE says how
//
// Options (key=value) may follow. t.mu must be held.
func (t *Term) handleSemantic(data string) {
	if t.emu.IsAltScreen() || t.sem.kc && !t.sem.running {
		return
	}
	f := strings.Split(data, ";")
	switch f[0] {
	case "A", "N", "P":
		for _, o := range f[1:] {
			if k, ok := strings.CutPrefix(o, "k="); ok && k != "i" {
				return // a continuation line's prompt, or one on the right
			}
		}
		t.endInner(0, false) // from a shell that doesn't send D
		t.sem.inner = true
		t.addPrompt(t.cursorLine())
	case "C":
		// The tab's own shell sends its C after kc's message.
		if t.sem.open || t.sem.kc && !t.sem.inner {
			return
		}
		t.sem.open = true
		t.outStart, t.outStarted, t.outEnd2 = t.cursorLine(), true, false
		t.addMark(CommandMark{OutStart: t.outStart, Started: time.Now(), inner: true})
	case "D":
		code, err := 0, strconv.ErrSyntax
		if len(f) > 1 {
			code, err = strconv.Atoi(f[1])
		}
		t.endInner(code, err == nil)
	}
}

// endInner ends the command OSC 133 said was running, if there is one;
// known says whether code is how it ended.
func (t *Term) endInner(code int, known bool) {
	if !t.sem.open {
		return
	}
	t.sem.open = false
	mk := t.openMark(true)
	if mk == nil {
		return // cleared away
	}
	end := t.cursorLine()
	if t.emu.CursorPosition().X > 0 {
		end++ // its last line had no newline
	}
	mk.Done, mk.Exit, mk.NoExit, mk.OutEnd, mk.Ended = true, code, !known, end, time.Now()
	t.outEnd, t.outEnd2 = end, true
}

// addPrompt notes a prompt on line.
func (t *Term) addPrompt(line int) {
	if n := len(t.prompts); n > 0 && t.prompts[n-1] == line {
		return
	}
	t.prompts = append(t.prompts, line)
	if len(t.prompts) > 2000 {
		t.prompts = t.prompts[len(t.prompts)-1000:]
	}
}

// addMark notes a command that has started, typed on the line before its
// output.
func (t *Term) addMark(mk CommandMark) {
	mk.Line = max(0, mk.OutStart-1)
	t.marks = append(t.marks, mk)
	if len(t.marks) > 2000 {
		t.marks = t.marks[len(t.marks)-1000:]
	}
}

// openMark is the last command marked by OSC 133 (inner) or by kc's
// integration, if it's still running; else nil.
func (t *Term) openMark(inner bool) *CommandMark {
	for i := len(t.marks) - 1; i >= 0; i-- {
		if mk := &t.marks[i]; mk.inner == inner {
			if mk.Done {
				return nil
			}
			return mk
		}
	}
	return nil
}
