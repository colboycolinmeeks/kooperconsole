// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// logger writes a tab's output to a plain text file: escape sequences are
// removed, carriage returns, backspaces and simple cursor moves are applied
// to the line being written, and nothing is logged while a program uses the
// alternate screen (vim, less), whose redraws would only be noise.
type logger struct {
	path    string
	f       *os.File
	secret  string // the tab's, left out
	line    []rune
	col     int
	alt     bool
	state   int    // where the parser is in an escape sequence
	params  []byte // a CSI sequence's parameters, so far
	partial []byte // a UTF-8 character cut in two by a read
	err     error
}

const (
	lgGround = iota
	lgEsc
	lgEscInter // ESC followed by an intermediate byte: one more byte ends it
	lgCSI
	lgString // OSC, DCS, APC, PM, SOS: up to BEL or ESC \
	lgStringEsc
)

// StartLog starts logging the tab's output as text to path, which must not
// exist yet.
func (t *Term) StartLog(path string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.log != nil {
		return errors.New("already logging")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	t.log = &logger{path: path, f: f, secret: t.nonce}
	return nil
}

// StopLog writes the line in progress, closes the log and returns its file.
func (t *Term) StopLog() (string, error) {
	t.mu.Lock()
	l := t.log
	t.log = nil
	t.mu.Unlock()
	if l == nil {
		return "", errors.New("not logging")
	}
	if len(l.line) > 0 {
		l.write(strings.TrimRight(string(l.line), " ") + "\n")
	}
	if err := l.f.Close(); err != nil && l.err == nil {
		l.err = err
	}
	return l.path, l.err
}

// Logging is the file the tab is being logged to, or "".
func (t *Term) Logging() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.log == nil {
		return ""
	}
	return t.log.path
}

// write writes whole lines, so a secret on one is never cut in two.
func (l *logger) write(s string) {
	s = hideSecret(s, l.secret)
	if _, err := l.f.WriteString(s); err != nil && l.err == nil {
		l.err = err
	}
}

// output logs b. t.mu is held.
func (l *logger) output(b []byte) {
	var done strings.Builder
	if len(l.partial) > 0 {
		b = append(l.partial, b...)
		l.partial = nil
	}
	for i := 0; i < len(b); {
		c := b[i]
		switch l.state {
		case lgEsc:
			switch {
			case c == '[':
				l.state, l.params = lgCSI, l.params[:0]
			case c == ']' || c == 'P' || c == '_' || c == '^' || c == 'X':
				l.state = lgString
			case c >= 0x20 && c <= 0x2f:
				l.state = lgEscInter
			default:
				l.state = lgGround
			}
			i++
			continue
		case lgEscInter:
			l.state = lgGround
			i++
			continue
		case lgCSI:
			if c >= 0x40 && c <= 0x7e {
				l.csi(c)
				l.state = lgGround
			} else {
				l.params = append(l.params, c)
			}
			i++
			continue
		case lgString:
			if c == 0x07 {
				l.state = lgGround
			} else if c == 0x1b {
				l.state = lgStringEsc
			}
			i++
			continue
		case lgStringEsc:
			l.state = lgGround
			if c != '\\' {
				l.state = lgString
			}
			i++
			continue
		}
		switch c {
		case 0x1b:
			l.state = lgEsc
		case '\n':
			if !l.alt {
				done.WriteString(strings.TrimRight(string(l.line), " "))
				done.WriteByte('\n')
			}
			l.line, l.col = l.line[:0], 0
		case '\r':
			l.col = 0
		case '\b':
			l.col = max(0, l.col-1)
		case '\t':
			l.put(' ')
			for l.col%8 != 0 {
				l.put(' ')
			}
		default:
			if c < 0x20 || c == 0x7f {
				break
			}
			if !utf8.FullRune(b[i:]) {
				l.partial = append([]byte(nil), b[i:]...)
				i = len(b)
				continue
			}
			r, n := utf8.DecodeRune(b[i:])
			if !l.alt {
				l.put(r)
			}
			i += n
			continue
		}
		i++
	}
	if done.Len() > 0 {
		l.write(done.String())
	}
}

// put writes r at the column, overwriting what's there.
func (l *logger) put(r rune) {
	for len(l.line) < l.col {
		l.line = append(l.line, ' ')
	}
	if l.col < len(l.line) {
		l.line[l.col] = r
	} else {
		l.line = append(l.line, r)
	}
	l.col++
}

// csi applies the CSI sequences that matter to a line of text.
func (l *logger) csi(final byte) {
	p := string(l.params)
	if strings.HasPrefix(p, "?") && (final == 'h' || final == 'l') {
		for _, m := range strings.Split(p[1:], ";") {
			if m == "1049" || m == "1047" || m == "47" {
				l.alt = final == 'h'
				l.line, l.col = l.line[:0], 0
			}
		}
		return
	}
	n, err := strconv.Atoi(p)
	if err != nil || n < 1 {
		n = 1
	}
	switch final {
	case 'C': // forward
		l.col += n
	case 'D': // back
		l.col = max(0, l.col-n)
	case 'G': // to a column
		l.col = n - 1
	case 'K': // erase in line: to the end (0), to the start (1), all (2)
		switch p {
		case "", "0":
			if l.col < len(l.line) {
				l.line = l.line[:l.col]
			}
		case "2":
			l.line = l.line[:0]
		}
	case 'P': // delete characters
		if l.col < len(l.line) {
			l.line = append(l.line[:l.col], l.line[min(len(l.line), l.col+n):]...)
		}
	}
}
