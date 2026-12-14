// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLog(t *testing.T) {
	tm := New(Options{ID: "1", Nonce: "n"})
	defer tm.Close()
	path := filepath.Join(t.TempDir(), "logs", "a.log")
	if err := tm.StartLog(path); err != nil {
		t.Fatal(err)
	}
	tm.Feed([]byte("\x1b]7766;n;cwd;eA==\x07\x1b[1;32mhello\x1b[m wor"))
	tm.Feed([]byte("ld\r\nprogress 10%\rprogress 99%\r\n\xe2\x9c"))
	tm.Feed([]byte("\x93 done\r\n% ls -x\b\b\x1b[K\r\n\x1b[?1049hVIM NOISE\r\n\x1b[?1049l"))
	tm.Feed([]byte("tail"))
	if got := tm.Logging(); got != path {
		t.Errorf("Logging() = %q", got)
	}
	if _, err := tm.StopLog(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	want := "hello world\nprogress 99%\n✓ done\n% ls\ntail\n"
	if string(b) != want {
		t.Errorf("log:\n%q\nwant\n%q", b, want)
	}
	if err := tm.StartLog(path); err == nil {
		t.Errorf("an existing file is overwritten")
	}
}
