// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata/screens")

// TestRecordedScreens feeds output recorded from real programs at 80×24
// (testdata/screens/*.out, made with script(1); vim and less up to the
// moment before they leave the alternate screen) and compares what kc
// draws, colours included, and what it logs, with the .golden files.
// go test ./internal/term -run TestRecordedScreens -update rewrites them
// after a change that's meant to alter them.
func TestRecordedScreens(t *testing.T) {
	outs, _ := filepath.Glob(filepath.Join("testdata", "screens", "*.out"))
	if len(outs) == 0 {
		t.Fatal("no recordings")
	}
	for _, out := range outs {
		name := strings.TrimSuffix(filepath.Base(out), ".out")
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			tm := New(Options{ID: name, Cols: 80, Rows: 24})
			defer tm.Close()
			logPath := filepath.Join(t.TempDir(), "log")
			if err := tm.StartLog(logPath); err != nil {
				t.Fatal(err)
			}
			// In small reads, as a PTY delivers it, to cross every
			// boundary a sequence or character can be split at.
			for i := 0; i < len(data); i += 7 {
				tm.Feed(data[i:min(len(data), i+7)])
			}
			tm.StopLog()
			logged, _ := os.ReadFile(logPath)
			var got strings.Builder
			got.WriteString("── screen ──\n")
			got.WriteString(tm.Screen())
			got.WriteString("\n── drawn ──\n")
			for _, l := range tm.Render(Look{}, 0, Selection{}).Lines {
				got.WriteString(strings.ReplaceAll(l, "\x1b", "␛") + "\n")
			}
			got.WriteString("── log ──\n")
			got.Write(logged)
			golden := strings.TrimSuffix(out, ".out") + ".golden"
			if *update {
				if err := os.WriteFile(golden, []byte(got.String()), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (run with -update to make it)", err)
			}
			if got.String() != string(want) {
				t.Errorf("%s differs from %s (-update rewrites it):\n%s", name, golden, got.String())
			}
		})
	}
}
