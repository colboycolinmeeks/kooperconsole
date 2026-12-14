// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	l, err := Parse("dev", `# web
tab server
  folder ~/git/site
  run    npm run dev
  pinned

tab tests
	folder ~/git/site
	run npm test -- --watch
tab claude
`)
	if err != nil {
		t.Fatal(err)
	}
	want := []Tab{
		{Name: "server", Folder: "~/git/site", Run: "npm run dev", Pinned: true},
		{Name: "tests", Folder: "~/git/site", Run: "npm test -- --watch"},
		{Name: "claude"},
	}
	if len(l.Tabs) != len(want) {
		t.Fatalf("tabs: %+v", l.Tabs)
	}
	for i := range want {
		if l.Tabs[i] != want[i] {
			t.Errorf("tab %d = %+v, want %+v", i, l.Tabs[i], want[i])
		}
	}
	if l.Summary() != "server, tests, claude" {
		t.Errorf("summary %q", l.Summary())
	}
	for _, bad := range []string{"", "folder ~\n", "tab a\n  size big\n", "tab a\n pinned maybe\n"} {
		if _, err := Parse("x", bad); err == nil {
			t.Errorf("%q should be an error", bad)
		}
	}
}

func TestSaveLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "layouts")
	if _, err := Load(dir, "dev"); err == nil || !strings.Contains(err.Error(), "none yet") {
		t.Errorf("no layouts: %v", err)
	}
	l := Layout{Name: "dev", Tabs: []Tab{{Name: "api server", Folder: "~/x y", Run: "make run", Pinned: true}, {Folder: "/tmp"}}}
	if err := Save(dir, l); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir, "dev")
	if err != nil || len(got.Tabs) != 2 || got.Tabs[0] != l.Tabs[0] || got.Tabs[1] != l.Tabs[1] {
		t.Errorf("round trip: %+v %v", got, err)
	}
	if _, err := Load(dir, "nope"); err == nil || !strings.Contains(err.Error(), "have: dev") {
		t.Errorf("missing layout should list those there are: %v", err)
	}
	for _, bad := range []string{"../evil", "a/b", ".hidden", ""} {
		if err := Save(dir, Layout{Name: bad}); err == nil {
			t.Errorf("name %q should be refused", bad)
		}
	}
	os.WriteFile(filepath.Join(dir, ".DS_Store"), nil, 0o600)
	if n := Names(dir); len(n) != 1 || n[0] != "dev" {
		t.Errorf("Names: %v", n)
	}
}
