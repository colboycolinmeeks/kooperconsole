// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package history

import (
	"os"
	"path/filepath"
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
	s := &Store{path: filepath.Join(t.TempDir(), "h.jsonl")}
	for i := 0; i < Max+1; i++ {
		s.entries = append(s.entries, Entry{Cmd: "x"})
	}
	if err := s.Add(Entry{Cmd: "last"}); err != nil {
		t.Fatal(err)
	}
	if s.Len() != Keep {
		t.Errorf("trimmed to %d, want %d", s.Len(), Keep)
	}
}
