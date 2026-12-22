// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package places

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFrecency(t *testing.T) {
	root := t.TempDir()
	mk := func(p string) string {
		d := filepath.Join(root, p)
		os.MkdirAll(d, 0o755)
		return d
	}
	kc, ks, docs := mk("git/kooperconsole"), mk("git/kooperserver"), mk("Documents")
	path := filepath.Join(root, "state", "places.json")
	s, _ := Open(path)
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		s.Visit(kc, now)
	}
	s.Visit(ks, now)
	s.Visit(docs, now.Add(-30*24*time.Hour))
	s.Visit(docs, now.Add(-30*24*time.Hour))
	if got := s.Query("", now); len(got) != 3 || got[0] != kc {
		t.Errorf("most used first: %v", got)
	}
	if got := s.Query("koop serv", now); len(got) != 1 || got[0] != ks {
		t.Errorf("words in order: %v", got)
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(docs)
	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := s2.Query("", now); len(got) != 2 {
		t.Errorf("a folder that's gone is left out: %v", got)
	}
	s2.Forget(kc)
	if got := s2.Query("", now); len(got) != 1 || got[0] != ks {
		t.Errorf("Forget: %v", got)
	}
}

func TestListAndGit(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "b-folder"), 0o755)
	os.MkdirAll(filepath.Join(dir, ".git", "refs"), 0o755)
	os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "A.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, ".env"), []byte("x"), 0o644)
	es, err := List(dir, false)
	if err != nil || len(es) != 2 || es[0].Name != "b-folder" || !es[0].Dir || es[1].Name != "A.txt" {
		t.Errorf("folders first, hidden left out: %+v %v", es, err)
	}
	if es, _ := List(dir, true); len(es) != 4 {
		t.Errorf("hidden shown: %+v", es)
	}
	if b := GitBranch(filepath.Join(dir, "b-folder")); b != "main" {
		t.Errorf("GitBranch from a subfolder = %q", b)
	}
	os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("0123456789abcdef\n"), 0o644)
	if b := GitBranch(dir); b != "0123456" {
		t.Errorf("detached HEAD = %q", b)
	}
	if GitBranch(t.TempDir()) != "" {
		t.Error("no repository should be no branch")
	}
}

func TestTilde(t *testing.T) {
	p := filepath.FromSlash // \ on Windows
	if got := Tilde(p("/home/me/git"), p("/home/me")); got != p("~/git") {
		t.Error(got)
	}
	if got := Tilde(p("/home/mel"), p("/home/me")); got != p("/home/mel") {
		t.Error(got)
	}
	// Expand takes ~/ everywhere, and what Tilde writes.
	for _, in := range []string{"~/x", p("~/x")} {
		if got := Expand(in, p("/home/me")); got != p("/home/me/x") {
			t.Errorf("Expand(%q) = %q", in, got)
		}
	}
}

// Two kcs open at once: each adds its visits to the other's.
func TestTwoStores(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(root, "places.json")
	a, _ := Open(path)
	b, _ := Open(path)
	save := func(s *Store) {
		t.Helper()
		if err := s.Save(); err != nil {
			t.Fatal(err)
		}
	}
	a.Visit("/both", now)
	a.Visit("/a", now)
	save(a)
	b.Visit("/both", now.Add(time.Hour))
	b.Visit("/b", now)
	save(b)
	save(b)        // the same visits aren't added again
	a.Forget("/b") // a hasn't seen it
	save(a)
	s, _ := Open(path)
	if len(s.dirs) != 2 || s.dirs["/a"] == nil || s.dirs["/both"] == nil {
		t.Fatalf("folders: %v", s.dirs)
	}
	if v := s.dirs["/both"]; v.Count != 2 || v.Last != now.Add(time.Hour).Unix() {
		t.Errorf("/both: %+v, want 2 visits, the last an hour later", *v)
	}
	save(b)
	if s, _ := Open(path); s.dirs["/b"] != nil {
		t.Error("a folder forgotten in one kc came back from the other")
	}
}
