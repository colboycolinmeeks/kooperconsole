// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config")
	os.WriteFile(p, []byte("# kc\ntheme = bw   # comment\nclock-format = \"%H:%M\"\ncopy-on-select = no\n"), 0o600)
	conf, err := Read(p)
	if err != nil || conf["theme"] != "bw" || conf["clock-format"] != "%H:%M" || Bool(conf, "copy-on-select", true) {
		t.Errorf("config: %v %v", conf, err)
	}
	os.WriteFile(p, []byte("colour = red\n"), 0o600)
	if _, err := Read(p); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Errorf("an unknown setting should name its line: %v", err)
	}
	if conf, err := Read(filepath.Join(t.TempDir(), "none")); err != nil || len(conf) != 0 {
		t.Errorf("a missing file is no settings")
	}
}

func TestSet(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "kc", "config")
	// A new file, private.
	if err := Set(p, "theme", "wb"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "theme = wb\n" {
		t.Errorf("new file: %q", b)
	}
	// Windows has no Unix modes: the file is kept private by the profile folder's ACL.
	if st, _ := os.Stat(p); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode().Perm())
	}

	// In place, comments and order kept; the alias tab-colors counts.
	os.WriteFile(p, []byte("# My kc\ntheme = blue   # the default\n\nfont-size = 13\ntab-colors = ssh*=red\nfont-size = 14"), 0o600)
	for _, c := range [][2]string{{"theme", "kooper"}, {"font-size", "16"}, {"tab-colours", "ssh*=orange"}, {"esc-clears", "false"}} {
		if err := Set(p, c[0], c[1]); err != nil {
			t.Fatal(err)
		}
	}
	want := "# My kc\ntheme = kooper # the default\n\nfont-size = 16\ntab-colours = ssh*=orange\nesc-clears = false\n"
	if b, _ := os.ReadFile(p); string(b) != want {
		t.Errorf("edited:\n%s\nwant\n%s", b, want)
	}
	conf, err := Read(p)
	if err != nil || conf["theme"] != "kooper" || conf["font-size"] != "16" || conf["tab-colours"] != "ssh*=orange" {
		t.Errorf("read back: %v %v", conf, err)
	}

	// "" removes it; bad names and values are refused.
	Set(p, "theme", "")
	if b, _ := os.ReadFile(p); strings.Contains(string(b), "theme") {
		t.Errorf("removed: %q", b)
	}
	if err := Set(p, "colour", "red"); err == nil {
		t.Error("an unknown setting was saved")
	}
	if err := Set(p, "clock-format", "%H #1"); err == nil {
		t.Error("a value with a comment in it was saved")
	}
}

func TestClockLayout(t *testing.T) {
	at := time.Date(2026, 12, 7, 9, 5, 0, 0, time.UTC)
	cases := map[string]string{
		"":                 "Mon 7 Dec 09:05",
		"%a %-d %b %H:%M":  "Mon 7 Dec 09:05",
		"%H:%M":            "09:05",
		"%I:%M %p":         "09:05 AM",
		"2006-01-02 15:04": "2026-12-07 09:05",
	}
	for in, want := range cases {
		if got := at.Format(ClockLayout(in)); got != want {
			t.Errorf("ClockLayout(%q) gives %q, want %q", in, got, want)
		}
	}
}
