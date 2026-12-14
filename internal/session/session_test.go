// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadRestore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state", "session.json")
	if f, err := Load(path); err != nil || len(f.Tabs) != 0 {
		t.Fatalf("missing file: %+v %v", f, err)
	}
	f := File{Active: 1, Tabs: []Tab{
		{Name: "server", Pinned: true, Folder: dir},
		{Folder: dir},
		{Name: "gone", Pinned: true, Folder: filepath.Join(dir, "nope")},
	}}
	if err := Save(path, f); err != nil {
		t.Fatal(err)
	}
	g, err := Load(path)
	if err != nil || len(g.Tabs) != 3 || g.Active != 1 || g.Tabs[0].Name != "server" {
		t.Fatalf("round trip: %+v %v", g, err)
	}
	pinned := Restore(g, "pinned", "/home")
	if len(pinned) != 2 || pinned[1].Folder != "/home" {
		t.Errorf("pinned only, a missing folder becomes home: %+v", pinned)
	}
	if all := Restore(g, "all", "/home"); len(all) != 3 {
		t.Errorf("all: %+v", all)
	}
	if none := Restore(g, "none", "/home"); len(none) != 0 {
		t.Errorf("none: %+v", none)
	}
}
