// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build cgo && darwin

package gui

import (
	"strings"
	"testing"
	"unicode"

	tea "charm.land/bubbletea/v2"
)

// Every item in the menu bar does something: a shortcut the window has,
// an action in kc's menu, or AppKit's own.
func TestMenuBar(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	seen := map[string]bool{}
	for _, it := range macMenu {
		if it.title == "" {
			continue
		}
		if seen[it.menu+"/"+it.title] {
			t.Errorf("%s twice in %s", it.title, it.menu)
		}
		seen[it.menu+"/"+it.title] = true
		if it.key != "" {
			k := it.key
			if it.mods&macShift != 0 {
				k = "⇧" + k
			}
			if it.mods&macAlt != 0 {
				k = "⌥" + k
			}
			if it.mods&macCtrl != 0 {
				k = "⌃" + k
			}
			if seen[k] {
				t.Errorf("%s: ⌘%s is on two items", it.title, k)
			}
			seen[k] = true
			if menuKey(it.key) != strings.ToLower(it.key) || len(menuKey(it.key)) != len(it.key) {
				t.Errorf("%s: AppKit key %q for %q", it.title, menuKey(it.key), it.key)
			}
		}
		switch {
		case it.sel != "":
			if it.choice != (menuChoice{}) {
				t.Errorf("%s: AppKit's, and kc's too", it.title)
			}
		case it.choice.run != "":
			if g.eng.Label(it.choice.run) == "" && it.choice.run != "up" && it.choice.run != "down" {
				t.Errorf("%s: %q isn't in kc's menu", it.title, it.choice.run)
			}
		default:
			e := it.choice.key
			if e.Name == "Q" || e.Name == "W" {
				continue // would close the test's window
			}
			if !g.shortcut(e) {
				t.Errorf("%s: ⌘%s isn't one of the window's shortcuts", it.title, e.Name)
			}
			if r := []rune(string(e.Name)); unicode.IsLetter(r[0]) && !unicode.IsUpper(r[0]) {
				t.Errorf("%s: key %q: Gio names letter keys in upper case", it.title, e.Name)
			}
			g.update(tea.KeyPressMsg{Code: tea.KeyEscape})
		}
	}
	for _, m := range []string{"Shell", "Edit", "View", "Go", "Window", "Help"} {
		found := false
		for _, it := range macMenu {
			found = found || it.menu == m
		}
		if !found {
			t.Errorf("no %s menu", m)
		}
	}
}

// A choice from the menu bar, which comes on AppKit's thread, waits for
// the window's next frame, and runs as its key would.
func TestMenuBarChoiceRunsOnTheNextFrame(t *testing.T) {
	g, r := testWin(t, "blue")
	g.draw(t, r, 900, 500)
	chooser.Store(g)
	t.Cleanup(func() { chooser.Store(nil) })
	for i, it := range macMenu {
		if it.title == "New Tab" {
			menuChose(i)
		}
	}
	if n := len(g.tabs()); n != 1 {
		t.Fatalf("ran before the frame: %d tabs", n)
	}
	g.draw(t, r, 900, 500)
	if n := len(g.tabs()); n != 2 {
		t.Errorf("after the frame: %d tabs, want 2", n)
	}
}
