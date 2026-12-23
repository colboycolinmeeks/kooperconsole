// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package textutil makes text safe to write to a terminal and fits it to
// columns.
package textutil

import (
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// Clean makes s safe to write to a terminal by replacing control
// characters (C0, DEL, C1) and invalid UTF-8 with '?'. Titles, file names
// and commands can hold escape sequences that would otherwise rewrite the
// screen.
func Clean(s string) string {
	unsafe := func(r rune, size int) bool {
		return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) ||
			(r == utf8.RuneError && size == 1)
	}
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unsafe(r, size) {
			break
		}
		i += size
	}
	if i == len(s) {
		return s // the usual case: nothing to replace
	}
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:i])
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unsafe(r, size) {
			b.WriteByte('?')
		} else {
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}

// OneLine is Clean for text that may hold line breaks, such as a command
// typed over several lines: tabs and line breaks become a space first.
func OneLine(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s)
	return Clean(s)
}

// Width is s's width in terminal cells.
func Width(s string) int { return runewidth.StringWidth(s) }

// Truncate cuts s to at most w cells, marking a cut with "…".
func Truncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if runewidth.StringWidth(s) <= w {
		return s
	}
	return runewidth.Truncate(s, w, "…")
}

// Pad cleans s, then truncates or right-pads it to exactly w display cells.
func Pad(s string, w int) string {
	s = Truncate(Clean(s), w)
	return runewidth.FillRight(s, w)
}

// PadLeft is Pad, aligned right.
func PadLeft(s string, w int) string {
	s = Truncate(Clean(s), w)
	return runewidth.FillLeft(s, w)
}

// TruncLeft cleans s and, if it is wider than w cells, cuts it from the
// left, marking the cut with "…".
func TruncLeft(s string, w int) string {
	s = Clean(s)
	if runewidth.StringWidth(s) <= w || w < 2 {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && runewidth.StringWidth(string(r))+1 > w {
		r = r[1:]
	}
	return "…" + string(r)
}

// Plural returns "1 thing" or "n things".
func Plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return itoa(n) + " " + many
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// ShellQuote quotes s for a POSIX shell (zsh, bash) and fish alike: inside
// single quotes, where each single quote in s ends the quoting, is written
// escaped, and starts it again. fish reads that the same way.
func ShellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("/._-+,:@%=", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// PowerShellQuote quotes s for PowerShell, in single quotes, inside which
// only a single quote is special: it's doubled. PowerShell takes the curly
// ones for the same thing.
func PowerShellQuote(s string) string {
	return "'" + strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛").Replace(s) + "'"
}

// CmdQuote quotes s for the Windows Command Prompt (cmd.exe): in double
// quotes, unless it's only letters, digits and \ : / . _ -. Inside them
// & | < > ^ ( ) , ; = and spaces are plain text. cmd can't escape a "
// (Windows file names can't have one), and a %NAME% that's set is still
// expanded.
func CmdQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune(`\:/._-`, r))
	}) < 0 {
		return s
	}
	return `"` + s + `"`
}
