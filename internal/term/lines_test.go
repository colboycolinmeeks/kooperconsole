// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Marks, selections and matches stay on their text once the scrollback is
// full and old lines are dropped, however the output is split up.
func TestLinesKeepTheirNumbers(t *testing.T) {
	const keep = 50
	lines := func(what string, n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "%s %d\r\n", what, i)
		}
		return b.String()
	}
	command := "\x1b]7766;n;prompt\a$ ls\r\n\x1b]7766;n;cmd;" + b64("ls") + "\a" +
		"file one\r\nfile two\r\n\x1b]7766;n;done;0\a"
	for _, piece := range []int{1 << 20, 100} {
		for _, old := range []int{0, 70, keep + trimSlack, 3 * trimSlack} {
			t.Run(fmt.Sprintf("%d old lines, %d at a time", old, piece), func(t *testing.T) {
				tm := New(Options{Cols: 40, Rows: 5, Nonce: "n", Scrollback: keep})
				defer tm.Close()
				feed := func(s string) {
					for len(s) > 0 {
						n := min(piece, len(s))
						tm.Feed([]byte(s[:n]))
						s = s[n:]
					}
				}
				check := func(when string) {
					t.Helper()
					sel, ok := tm.LastCommandOutput()
					if got := tm.Text(sel); !ok || got != "file one\nfile two" {
						t.Errorf("%s: last output = %q, %v", when, got, ok)
					}
					marks := tm.CommandMarks(0, 1<<30)
					if len(marks) != 1 || tm.LineText(marks[0].Line) != "$ ls" {
						t.Errorf("%s: marks = %+v", when, marks)
					}
					ps := tm.Prompts()
					if len(ps) != 1 || tm.LineText(ps[0]) != "$ ls" {
						t.Errorf("%s: prompts = %v", when, ps)
					}
				}
				feed(lines("old", old) + command)
				check("at once")
				found := tm.Search("file two")
				if len(found) != 1 {
					t.Fatalf("found %+v", found)
				}
				feed(lines("more", keep-10))
				check("scrolled up")
				if got := tm.Text(found[0]); got != "file two" {
					t.Errorf("the match is now on %q", got)
				}

				// Then its lines are dropped: nothing's left of it, rather
				// than being on other lines.
				for _, n := range []int{30, trimSlack} {
					feed(lines("later", n))
					if got := tm.ScrollbackLines(); got != keep {
						t.Errorf("%d lines of scrollback, want %d", got, keep)
					}
					if got := tm.Text(found[0]); got != "" {
						t.Errorf("the match, gone, is on %q", got)
					}
					if sel, ok := tm.LastCommandOutput(); ok {
						t.Errorf("last output, gone, is %q", tm.Text(sel))
					}
					if m, p, f := tm.CommandMarks(0, 1<<30), tm.Prompts(), tm.Search("file"); len(m)+len(p)+len(f) != 0 {
						t.Errorf("left of what's gone: marks %v, prompts %v, matches %v", m, p, f)
					}
				}
			})
		}
	}
}

// The tab's secret stays out of what kc saves, when a program prints it.
func TestSecretIsNotSaved(t *testing.T) {
	const secret = "0123456789abcdef0123456789abcdef"
	out := "KC_NONCE=" + secret + "\r\ncoloured 01234567\x1b[1m89abcdef0123456789abcdef\x1b[m\r\n" +
		"not it: 0123456789abcdee\r\n0123"
	for _, piece := range []int{1, 7, 20, 1000} {
		dir := t.TempDir()
		tm := New(Options{Cols: 80, Rows: 10, Nonce: secret})
		log, rec := filepath.Join(dir, "t.log"), filepath.Join(dir, "t.cast")
		if err := tm.StartLog(log); err != nil {
			t.Fatal(err)
		}
		if err := tm.StartRecording(rec, "t", nil); err != nil {
			t.Fatal(err)
		}
		for s := out; s != ""; {
			n := min(piece, len(s))
			tm.Feed([]byte(s[:n]))
			s = s[n:]
		}
		saved := tm.Snapshot(100, false)
		tm.StopLog()
		tm.StopRecording()
		tm.Close()
		l, _ := os.ReadFile(log)
		if want := "KC_NONCE=[KC_NONCE]\ncoloured [KC_NONCE]\nnot it: 0123456789abcdee\n0123\n"; string(l) != want {
			t.Errorf("%d at a time: log %q, want %q", piece, l, want)
		}
		r, _ := os.ReadFile(rec)
		if strings.Contains(string(r), secret) || !strings.Contains(strings.Join(recorded(t, r), ""), "KC_NONCE=[KC_NONCE]\r\n") {
			t.Errorf("%d at a time: recording %s", piece, r)
		}
		if got := strings.Join(recorded(t, r), ""); !strings.HasSuffix(got, "not it: 0123456789abcdee\r\n0123") {
			t.Errorf("%d at a time: the recording lost output: %q", piece, got)
		}
		if strings.Contains(saved, secret) || !strings.Contains(saved, "KC_NONCE=[KC_NONCE]") {
			t.Errorf("%d at a time: saved screen %q", piece, saved)
		}
	}
}

// recorded is the output in an asciinema recording.
func recorded(t *testing.T, file []byte) []string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(strings.TrimSpace(string(file)), "\n")[1:] {
		var ev []any
		if err := json.Unmarshal([]byte(l), &ev); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if ev[1] == "o" {
			out = append(out, ev[2].(string))
		}
	}
	return out
}
