// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"strings"
	"testing"
)

func TestSnapshotAndRestore(t *testing.T) {
	tm, _ := collect(t, "n")
	tm.Feed([]byte("\r\n"))
	for i := 1; i <= 6; i++ {
		tm.Feed([]byte("line " + string(rune('0'+i)) + "\r\n"))
	}
	tm.Feed([]byte("\x1b[31mclaude --resume abc\x1b[m\r\n"))
	tm.Feed([]byte("\x1b]7766;n;prompt;\a% "))

	snap := tm.Snapshot(100, true)
	lines := strings.Split(snap, "\r\n")
	if len(lines) != 7 || lines[0] != "line 1" || !strings.Contains(lines[6], "\x1b[31m") {
		t.Fatalf("snapshot = %q", snap)
	}
	if strings.Contains(snap, "%") {
		t.Errorf("the idle prompt should be left out: %q", snap)
	}
	if got := tm.Snapshot(100, false); !strings.HasSuffix(got, "\r\n%") {
		t.Errorf("without cutPrompt the prompt stays: %q", got)
	}
	if got := tm.Snapshot(2, true); strings.Count(got, "\r\n") != 1 || !strings.HasPrefix(got, "line 6") {
		t.Errorf("the last 2 lines: %q", got)
	}

	// A new Term holds the program's output until it has its size, then
	// shows the restored text first.
	nt := New(Options{ID: "t2", Cols: 20, Rows: 5, Restore: []byte(snap + "\r\n")})
	t.Cleanup(nt.Close)
	nt.Feed([]byte("$ "))
	if s := strings.TrimSpace(nt.Screen()); s != "" {
		t.Errorf("before its size, nothing shows: %q", s)
	}
	nt.Resize(40, 5)
	scr := strings.Split(nt.Screen(), "\n")
	if scr[len(scr)-1] != "$" || scr[len(scr)-2] != "claude --resume abc" {
		t.Errorf("after the resize: %q", scr)
	}
	if nt.ScrollbackLines() != 3 {
		t.Errorf("scrollback = %d, want 3", nt.ScrollbackLines())
	}
	nt.Resize(30, 5) // the second time, nothing more
	if got := nt.LineText(0); got != "line 1" {
		t.Errorf("first line = %q", got)
	}
}

func TestSnapshotAltScreen(t *testing.T) {
	tm, _ := collect(t, "n")
	for i := 1; i <= 7; i++ {
		tm.Feed([]byte("line " + string(rune('0'+i)) + "\r\n"))
	}
	tm.Feed([]byte("\x1b[?1049hFULL SCREEN"))
	got := tm.Snapshot(100, false)
	if strings.Contains(got, "FULL") || !strings.HasPrefix(got, "line 1") || !strings.HasSuffix(got, "line 3") {
		t.Errorf("alt screen: only the scrollback: %q", got)
	}
}

func TestSnapshotTrimsBlankCells(t *testing.T) {
	tm, _ := collect(t, "n")
	tm.Feed([]byte("hi   \x1b[44m  \x1b[m   "))
	got := tm.Snapshot(10, false)
	if !strings.HasPrefix(got, "hi   \x1b[") || strings.HasSuffix(got, " ") {
		t.Errorf("snapshot = %q", got)
	}
}

// `clear` (which sends ESC [ 3 J, erase the scrollback, as xterm-256color's
// E3 says) leaves nothing to keep for next time: the way to keep a
// secret a tab showed out of its saved screen.
func TestSnapshotAfterClear(t *testing.T) {
	tm, _ := collect(t, "n")
	for i := 1; i <= 30; i++ {
		tm.Feed([]byte("secret line\r\n"))
	}
	tm.Feed([]byte("\x1b[H\x1b[2J\x1b[3J"))
	if got := tm.Snapshot(100, false); got != "" {
		t.Errorf("after clear, the snapshot keeps %q", got)
	}
}
