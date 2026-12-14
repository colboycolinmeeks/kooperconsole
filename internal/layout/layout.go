// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package layout reads and writes layouts: named sets of tabs, each with a
// folder and, if wanted, a command to start, that `kc --layout NAME` or
// ctrl+] L opens together.
//
// A layout is a text file in kc's config folder, layouts/NAME:
//
//	# My web project
//	tab server
//	  folder ~/git/site
//	  run    npm run dev
//	  colour green
//	  pinned
//	tab tests
//	  folder ~/git/site
//	  run    npm test -- --watch
//	tab claude
//	  folder ~/git/site
//
// Each `tab NAME` line starts a tab; the lines after it, indented or not,
// describe it until the next. Blank lines and lines starting with # are
// ignored.
package layout

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/colboycolinmeeks/kooperconsole/internal/session"
)

// Tab is one tab of a layout.
type Tab struct {
	Name   string
	Folder string // as written: ~ is expanded when the layout is opened
	Run    string // a command to type at the first prompt
	Pinned bool
	Colour string // a tab colour: red, orange, yellow, green, blue, purple, pink, grey
}

// Layout is a named set of tabs.
type Layout struct {
	Name string
	Tabs []Tab
}

// validName is what a layout may be called: it becomes a file name.
var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// ValidName reports whether name can name a layout.
func ValidName(name string) bool { return validName.MatchString(name) }

// Dir is the folder layouts are kept in.
func Dir(d session.Dirs) string { return filepath.Join(d.Config, "layouts") }

// Parse reads a layout from its text.
func Parse(name, text string) (Layout, error) {
	l := Layout{Name: name}
	sc := bufio.NewScanner(strings.NewReader(text))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, _ := strings.Cut(line, " ")
		key, val = strings.ToLower(key), strings.TrimSpace(val)
		if key == "tab" {
			l.Tabs = append(l.Tabs, Tab{Name: val})
			continue
		}
		if len(l.Tabs) == 0 {
			return l, fmt.Errorf("line %d: %q before the first \"tab NAME\" line", n, key)
		}
		t := &l.Tabs[len(l.Tabs)-1]
		switch key {
		case "folder", "dir":
			t.Folder = val
		case "run":
			t.Run = val
		case "colour", "color":
			t.Colour = strings.ToLower(val)
		case "pinned", "pin":
			switch strings.ToLower(val) {
			case "", "yes", "true", "on":
				t.Pinned = true
			case "no", "false", "off":
				t.Pinned = false
			default:
				return l, fmt.Errorf("line %d: pinned is yes or no, not %q", n, val)
			}
		default:
			return l, fmt.Errorf("line %d: unknown setting %q (have: tab, folder, run, colour, pinned)", n, key)
		}
	}
	if len(l.Tabs) == 0 {
		return l, errors.New("no tabs: start each with a \"tab NAME\" line")
	}
	return l, nil
}

// Load reads the layout called name from dir.
func Load(dir, name string) (Layout, error) {
	if !ValidName(name) {
		return Layout{}, fmt.Errorf("%q isn't a layout name: use letters, digits, '.', '-' and '_'", name)
	}
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		have := Names(dir)
		if len(have) == 0 {
			return Layout{}, fmt.Errorf("no layout called %q: there are none yet in %s (ctrl+] L in kc saves your tabs as one)", name, dir)
		}
		return Layout{}, fmt.Errorf("no layout called %q (have: %s)", name, strings.Join(have, ", "))
	}
	if err != nil {
		return Layout{}, err
	}
	l, err := Parse(name, string(b))
	if err != nil {
		return l, fmt.Errorf("layout %s: %w", name, err)
	}
	return l, nil
}

// Names lists the layouts in dir, by name.
func Names(dir string) []string {
	des, _ := os.ReadDir(dir)
	var out []string
	for _, d := range des {
		if !d.IsDir() && ValidName(d.Name()) {
			out = append(out, d.Name())
		}
	}
	sort.Strings(out)
	return out
}

// Text writes l in the layout file format.
func (l Layout) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# kc layout %q: kc --layout %s, or ctrl+] L, opens these tabs.\n", l.Name, l.Name)
	for _, t := range l.Tabs {
		fmt.Fprintf(&b, "tab %s\n", t.Name)
		if t.Folder != "" {
			fmt.Fprintf(&b, "  folder %s\n", t.Folder)
		}
		if t.Run != "" {
			fmt.Fprintf(&b, "  run    %s\n", t.Run)
		}
		if t.Colour != "" {
			fmt.Fprintf(&b, "  colour %s\n", t.Colour)
		}
		if t.Pinned {
			b.WriteString("  pinned\n")
		}
	}
	return b.String()
}

// Save writes l to dir, replacing a layout of the same name.
func Save(dir string, l Layout) error {
	if !ValidName(l.Name) {
		return fmt.Errorf("%q isn't a layout name: use letters, digits, '.', '-' and '_'", l.Name)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return session.WriteAtomic(filepath.Join(dir, l.Name), []byte(l.Text()))
}

// Summary describes l in a few words, for lists.
func (l Layout) Summary() string {
	var names []string
	for _, t := range l.Tabs {
		n := t.Name
		if n == "" {
			n = filepath.Base(t.Folder)
		}
		names = append(names, n)
	}
	return strings.Join(names, ", ")
}
