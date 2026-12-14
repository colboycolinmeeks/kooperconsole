// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import "github.com/charmbracelet/x/ansi/parser"

// The parser cvt uses (x/ansi) ends an OSC, DCS or APC string at a 0x9C
// byte, the 8-bit string terminator, even in the middle of a UTF-8
// character. Every character from U+2700 to U+273F is e2 9c xx in UTF-8,
// so a title such as "✳ Claude Code" ended after its first byte: the title
// became one broken byte (drawn as a square) and " Claude Code" was
// printed on the screen, where the program, thinking those cells blank,
// never cleared it.
//
// kc's output is UTF-8, where 8-bit controls aren't used (as in xterm with
// UTF-8 on), so inside those strings every byte from 0x80 up is text, and
// they end only at BEL or ESC \.
func init() {
	for _, s := range []parser.State{parser.OscStringState, parser.DcsStringState,
		parser.SosStringState, parser.PmStringState, parser.ApcStringState} {
		parser.Table.AddRange(0x80, 0xFF, s, parser.PutAction, s)
	}
}
