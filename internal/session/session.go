// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package session saves kc's tabs (names, pins, order, folders) so they
// come back the next time kc starts, and says where kc keeps its files.
package session

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Tab is what's kept of a tab between runs.
type Tab struct {
	Name   string `json:"name,omitempty"` // set by you; "" means automatic
	Pinned bool   `json:"pinned,omitempty"`
	Folder string `json:"folder,omitempty"`
	Colour string `json:"colour,omitempty"`
	// Screen names the file in the screens folder (ScreensDir) that holds
	// what the tab showed when kc closed, or last saved it.
	Screen string `json:"screen,omitempty"`
	// Panes are the tab's panes, when it's split.
	Panes *Pane `json:"panes,omitempty"`
}

// Pane is a split tab's panes: one pane (its Folder and Screen, as a
// Tab's), or a split in two, B below A (Down) or beside it, A taking
// Ratio of the room. The first pane is the tab's own, whose folder and
// screen are the Tab's.
type Pane struct {
	Folder string  `json:"folder,omitempty"`
	Screen string  `json:"screen,omitempty"`
	Focus  bool    `json:"focus,omitempty"` // the pane with the keyboard
	Down   bool    `json:"down,omitempty"`
	Ratio  float64 `json:"ratio,omitempty"`
	A      *Pane   `json:"a,omitempty"`
	B      *Pane   `json:"b,omitempty"`
}

// Split reports whether p is a split, not a pane.
func (p *Pane) Split() bool { return p != nil && p.A != nil && p.B != nil }

// File is session.json.
type File struct {
	Tabs   []Tab  `json:"tabs"`
	Active int    `json:"active"`
	Theme  string `json:"theme,omitempty"` // chosen in the theme window
	Log    bool   `json:"log,omitempty"`   // every tab is logged to a file
}

// Load reads a session file. A missing file is an empty session.
func Load(path string) (File, error) {
	var f File
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	err = json.Unmarshal(b, &f)
	return f, err
}

// Save writes a session file, to a temporary file first so a crash can't
// leave half of one.
func Save(path string, f File) error {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return WriteAtomic(path, append(b, '\n'))
}

// WriteAtomic writes data to path through a temporary file and a rename,
// creating the folder (private to the user) if needed.
func WriteAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ScreensDir is where the tabs' screens are kept between runs.
func ScreensDir(state string) string { return filepath.Join(state, "screens") }

// Restore picks the tabs to reopen: "all" (the default), "pinned" or
// "none". Tabs whose folder no longer exists open in home.
func Restore(f File, what, home string) []Tab {
	var out []Tab
	for _, t := range f.Tabs {
		if what == "none" || what != "all" && !t.Pinned {
			continue
		}
		t.Folder = folderOr(t.Folder, home)
		fixPanes(t.Panes, home)
		out = append(out, t)
	}
	return out
}

// folderOr is dir if it's a folder there still is, or else home.
func folderOr(dir, home string) string {
	if dir == "" {
		return home
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return home
	}
	return dir
}

// fixPanes gives each pane under p whose folder has gone home instead.
func fixPanes(p *Pane, home string) {
	if p == nil {
		return
	}
	if p.Split() {
		fixPanes(p.A, home)
		fixPanes(p.B, home)
		return
	}
	p.Folder = folderOr(p.Folder, home)
}

// Dirs are where kc keeps its files.
type Dirs struct {
	Config string // config: ~/.config/kc
	State  string // session, history, places: ~/.local/state/kc
	Cache  string // the shell integration scripts, per-tab folders
}

// DefaultDirs follows the XDG variables on every system (as Ghostty does,
// also on macOS), falling back to ~/.config and ~/.local/state.
func DefaultDirs() (Dirs, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Dirs{}, err
	}
	pick := func(env, def string) string {
		if v := os.Getenv(env); v != "" && filepath.IsAbs(v) {
			return filepath.Join(v, "kc")
		}
		return filepath.Join(home, def, "kc")
	}
	d := Dirs{Config: pick("XDG_CONFIG_HOME", ".config"), State: pick("XDG_STATE_HOME", filepath.Join(".local", "state"))}
	if c, err := os.UserCacheDir(); err == nil {
		d.Cache = filepath.Join(c, "kc")
	} else {
		d.Cache = filepath.Join(d.State, "cache")
	}
	return d, nil
}
