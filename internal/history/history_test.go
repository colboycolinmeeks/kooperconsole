// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStoreQueryAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "history.jsonl")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	add := func(cmd, dir, tab string, exit int) {
		at = at.Add(time.Minute)
		if err := s.Add(Entry{Cmd: cmd, Dir: dir, Tab: tab, Exit: exit, Start: at}); err != nil {
			t.Fatal(err)
		}
	}
	add("make test", "/a", "t1", 1)
	add("git status", "/a", "t1", 0)
	add("make test", "/b", "t2", 0)
	add(" secret --token", "/a", "t1", 0) // leading space: not recorded
	add("   ", "/a", "t1", 0)

	got := s.Query("", Scope{})
	if len(got) != 2 || got[0].Cmd != "make test" || got[0].Dir != "/b" || got[1].Cmd != "git status" {
		t.Fatalf("newest first, one per command: %+v", got)
	}
	if got := s.Query("MAKE", Scope{}); len(got) != 1 {
		t.Errorf("filter ignores case: %+v", got)
	}
	if got := s.Query("", Scope{Tab: "t1"}); len(got) != 2 || got[0].Exit != 0 || got[0].Cmd != "git status" {
		t.Errorf("tab scope: %+v", got)
	}
	if got := s.Query("make", Scope{Dir: "/a"}); len(got) != 1 || got[0].Exit != 1 {
		t.Errorf("folder scope keeps that folder's run: %+v", got)
	}

	s2, err := Open(path)
	if err != nil || s2.Len() != 3 {
		t.Fatalf("reopened: %d entries, %v", s2.Len(), err)
	}
	if err := s2.Remove("make test"); err != nil {
		t.Fatal(err)
	}
	s3, _ := Open(path)
	if got := s3.Query("", Scope{}); len(got) != 1 || got[0].Cmd != "git status" {
		t.Errorf("after Remove: %+v", got)
	}
}

func TestReadShellHistory(t *testing.T) {
	dir := t.TempDir()
	zsh := filepath.Join(dir, "zsh")
	os.WriteFile(zsh, []byte(": 1700000000:0;ls -la\n: 1700000100:2;echo one \\\ntwo\nplain line\n"), 0o600)
	es, err := ReadShellHistory(zsh, "zsh")
	if err != nil || len(es) != 3 || es[0].Cmd != "ls -la" || es[1].Cmd != "echo one \ntwo" || es[0].Start.Unix() != 1700000000 || !es[0].Imported {
		t.Errorf("zsh: %+v %v", es, err)
	}
	bash := filepath.Join(dir, "bash")
	os.WriteFile(bash, []byte("#1700000000\ngit pull\nmake\n"), 0o600)
	es, _ = ReadShellHistory(bash, "bash")
	if len(es) != 2 || es[0].Cmd != "git pull" || es[0].Start.Unix() != 1700000000 || !es[1].Start.IsZero() {
		t.Errorf("bash: %+v", es)
	}
	fish := filepath.Join(dir, "fish")
	os.WriteFile(fish, []byte("- cmd: echo a\\nb\n  when: 1700000000\n- cmd: ls\n  when: 1700000001\n  paths:\n    - x\n"), 0o600)
	es, _ = ReadShellHistory(fish, "fish")
	if len(es) != 2 || es[0].Cmd != "echo a\nb" || es[1].Start.Unix() != 1700000001 {
		t.Errorf("fish: %+v", es)
	}
}

func TestTrim(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.jsonl")
	if err := os.WriteFile(path, []byte(strings.Repeat(`{"cmd":"x"}`+"\n", Max)), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := Open(path)
	if err := s.Add(Entry{Cmd: "last"}); err != nil {
		t.Fatal(err)
	}
	if s.Len() != Keep {
		t.Errorf("trimmed to %d, want %d", s.Len(), Keep)
	}
}

// Two kcs open at once: neither loses what the other has recorded.
func TestTwoStores(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.jsonl")
	a, _ := Open(path)
	b, _ := Open(path)
	for _, err := range []error{
		a.Add(Entry{Cmd: "from a"}), b.Add(Entry{Cmd: "from b"}), b.Add(Entry{Cmd: "typo"}),
		a.Remove("typo"), // a hasn't seen it
		b.Add(Entry{Cmd: "b again"}),
		a.Import([]Entry{{Cmd: "shell", Imported: true}}),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	s, _ := Open(path)
	var got []string
	for _, e := range s.entries {
		got = append(got, e.Cmd)
	}
	if want := "shell, from a, from b, b again"; strings.Join(got, ", ") != want {
		t.Errorf("history = %q, want %q", got, want)
	}
	if a.Len() != 4 {
		t.Errorf("the one that wrote it has %d entries, want 4", a.Len())
	}

	// All at once, with one rewriting the file throughout.
	var wg sync.WaitGroup
	for i, s := range []*Store{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 50; n++ {
				if err := s.Add(Entry{Cmd: fmt.Sprint("run ", i, n)}); err != nil {
					t.Error(err)
				}
				if i == 0 {
					if err := s.Remove("nothing"); err != nil {
						t.Error(err)
					}
				}
			}
		}()
	}
	wg.Wait()
	if s, _ := Open(path); s.Len() != 104 {
		t.Errorf("%d entries, want 104", s.Len())
	}
}

// A line too long to read is skipped, not the end of the history; and one
// isn't written.
func TestLongLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.jsonl")
	long := strings.Repeat("x", maxLine+1)
	last := `{"cmd":"last"}` // cut off before its newline
	if err := os.WriteFile(path, []byte(`{"cmd":"first"}`+"\n"+`{"cmd":"`+long+`"}`+"\nnot json\n\n"+last), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil || s.Len() != 2 || s.entries[0].Cmd != "first" || s.entries[1].Cmd != "last" {
		t.Fatalf("%d entries, %v", s.Len(), err)
	}
	if err := s.Add(Entry{Cmd: long[:maxCmd+1]}); err != nil || s.Len() != 2 {
		t.Errorf("a command too long to record: %d entries, %v", s.Len(), err)
	}
	// The longest recorded is read back, however JSON writes it.
	most := strings.Repeat("\x01", maxCmd)
	if err := s.Remove("first"); err != nil { // and ends the last line
		t.Fatal(err)
	}
	if err := s.Add(Entry{Cmd: most}); err != nil {
		t.Fatal(err)
	}
	if s, _ := Open(path); s.Len() != 2 || s.entries[1].Cmd != most {
		t.Errorf("reopened: %d entries", s.Len())
	}
}
