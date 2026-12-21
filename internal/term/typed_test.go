// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"strings"
	"testing"
)

const (
	promptSeq = "\x1b]7766;n;prompt;\a"
	inputSeq  = "\x1b]7766;n;input;\a"
)

// typedNow is the last line reported as being typed.
func typedNow(ev chan Event, last Event) Event {
	for _, e := range drain(ev) {
		if e.Kind == EvTyped {
			last = e
		}
	}
	return last
}

func TestTypedLine(t *testing.T) {
	long := strings.Repeat("x", 100)
	for _, c := range []struct {
		name, out, text string
		cur             int
	}{
		{"typing", "npm run ", "npm run ", 8},
		{"erased", "npm run\b\x1b[K", "npm ru", 6},
		{"cursor inside", "npm run\b\b\b", "npm run", 4},
		{"wide characters", "echo 日本", "echo 日本", 7},
		{"wrapped", long, long, 100},
		{"entered", "npm run\r\n", "", 0},
		{"second line", "echo '\r\n> npm run", "", 0},
		{"search", "\r(reverse-i-search)`npm': npm run", "", 0},
		{"full-screen program", "npm\x1b[?1049h\x1b[Hnpm run", "", 0},
		{"cleared", "npm\x1b[H\x1b[2Jtop\r\n$ " + inputSeq + "npm r", "npm r", 5},
		{"running", "npm\r\n\x1b]7766;n;cmd;" + b64("npm") + "\a$ " + inputSeq + "npm r", "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			tm, ev := collect(t, "n")
			tm.Feed([]byte("old\r\n" + promptSeq + "top\r\n$ " + inputSeq))
			// Something typed first, so going back to nothing is an event.
			last := typedNow(ev, Event{})
			for _, r := range c.out {
				tm.Feed([]byte(string(r)))
				last = typedNow(ev, last)
			}
			if last.Text != c.text || last.Value != c.cur {
				t.Errorf("got %q at %d, want %q at %d", last.Text, last.Value, c.text, c.cur)
			}
		})
	}
}

func TestTypedLineAfterClearScrollback(t *testing.T) {
	tm, ev := collect(t, "n")
	tm.Feed([]byte(strings.Repeat("line\r\n", 60) + promptSeq + "$ " + inputSeq + "make"))
	tm.ClearScrollback()
	tm.Feed([]byte(" b"))
	if got := typedNow(ev, Event{}); got.Text != "make b" || got.Value != 6 {
		t.Errorf("got %q at %d", got.Text, got.Value)
	}
}
