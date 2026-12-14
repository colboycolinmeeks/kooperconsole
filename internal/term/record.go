// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
	"unicode/utf8"
)

// recorder writes a tab's output as an asciinema recording (asciicast
// version 2): a JSON header line, then one [seconds, "o", text] line per
// piece of output and [seconds, "r", "COLSxROWS"] per resize.
type recorder struct {
	path  string
	f     *os.File
	w     *bufio.Writer
	start time.Time
	carry []byte // the end of the last output, held back: a partial character or sequence
	err   error
}

// kcSequence is kc's own escape sequence. It carries the tab's nonce, so
// it never goes into a recording: replayed in a tab, it could otherwise
// act as that tab's shell.
var kcSequence = regexp.MustCompile(fmt.Sprintf("\x1b\\]%d;[^\x07\x1b]*(?:\x07|\x1b\\\\)", KcOSC))

// StartRecording starts recording the tab's output to path, which must
// not exist yet.
func (t *Term) StartRecording(path, title string, env map[string]string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.rec != nil {
		return errors.New("already recording")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	r := &recorder{path: path, f: f, w: bufio.NewWriter(f), start: time.Now()}
	header, _ := json.Marshal(map[string]any{
		"version": 2, "width": t.emu.Width(), "height": t.emu.Height(),
		"timestamp": r.start.Unix(), "title": title, "env": env,
	})
	r.w.Write(append(header, '\n'))
	t.rec = r
	return nil
}

// StopRecording finishes the recording and returns its file.
func (t *Term) StopRecording() (string, error) {
	t.mu.Lock()
	r := t.rec
	t.rec = nil
	t.mu.Unlock()
	if r == nil {
		return "", errors.New("not recording")
	}
	if len(r.carry) > 0 {
		r.event("o", r.carry)
	}
	if err := r.w.Flush(); err != nil && r.err == nil {
		r.err = err
	}
	if err := r.f.Close(); err != nil && r.err == nil {
		r.err = err
	}
	return r.path, r.err
}

// Recording is the file the tab is being recorded to, or "".
func (t *Term) Recording() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.rec == nil {
		return ""
	}
	return t.rec.path
}

// output records b. t.mu is held.
func (r *recorder) output(b []byte) {
	buf := append(r.carry, b...)
	r.carry = nil
	// Hold back an escape sequence that hasn't ended yet, in case it's
	// kc's (up to a limit: a sequence that never ends is let through).
	if i := bytes.LastIndex(buf, []byte("\x1b]")); i >= 0 && len(buf)-i < 4096 &&
		!bytes.ContainsAny(buf[i:], "\x07") && !bytes.Contains(buf[i+2:], []byte("\x1b\\")) {
		r.carry = append([]byte(nil), buf[i:]...)
		buf = buf[:i]
	}
	buf = kcSequence.ReplaceAll(buf, nil)
	// And a character cut in two.
	if n := partialRune(buf); n > 0 {
		r.carry = append(append([]byte(nil), buf[len(buf)-n:]...), r.carry...)
		buf = buf[:len(buf)-n]
	}
	if len(buf) > 0 {
		r.event("o", buf)
	}
}

// partialRune is how many bytes at the end of b start a UTF-8 character
// that isn't complete.
func partialRune(b []byte) int {
	for n := 1; n <= 3 && n <= len(b); n++ {
		c := b[len(b)-n]
		if utf8.RuneStart(c) {
			if c >= 0xC0 && !utf8.FullRune(b[len(b)-n:]) {
				return n
			}
			return 0
		}
	}
	return 0
}

func (r *recorder) event(kind string, data []byte) {
	line, _ := json.Marshal([]any{
		float64(time.Since(r.start).Microseconds()) / 1e6, kind, string(data),
	})
	if _, err := r.w.Write(append(line, '\n')); err != nil && r.err == nil {
		r.err = err
	}
}

// resized records a new size. t.mu is held.
func (r *recorder) resized(cols, rows int) {
	r.event("r", []byte(fmt.Sprintf("%dx%d", cols, rows)))
}
