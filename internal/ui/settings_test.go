// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/colboycolinmeeks/kooperconsole/internal/config"
)

// settingsModel is a model whose settings save to a config file of its
// own, with the settings window open.
func settingsModel(t *testing.T, file string) *model {
	t.Helper()
	m := testModel(t)
	m.cfg.ConfigFile = filepath.Join(t.TempDir(), "config")
	if file != "" {
		os.WriteFile(m.cfg.ConfigFile, []byte(file), 0o600)
		conf, err := config.Read(m.cfg.ConfigFile)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range conf {
			m.rawSettings[k] = v
		}
	}
	press(m, "ctrl+]", "S")
	if m.list == nil || m.list.kind != listSettings {
		t.Fatal("^] S didn't open the settings")
	}
	return m
}

// find selects the setting key in the open window, by typing to filter.
func find(t *testing.T, m *model, key string) {
	t.Helper()
	press(m, "ctrl+u")
	typeText(m, key+" =")
	if len(m.list.items) == 0 || m.list.items[m.list.sel].value != key {
		t.Fatalf("%s isn't in the settings: %v", key, m.list.items)
	}
}

func saved(t *testing.T, m *model) map[string]string {
	t.Helper()
	conf, err := config.Read(m.cfg.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	return conf
}

func TestSettingsWindow(t *testing.T) {
	m := settingsModel(t, "# mine\ntheme = blue\n")
	// In a terminal, the window's font settings aren't offered.
	for _, it := range m.list.items {
		if strings.HasPrefix(it.value, "font") {
			t.Errorf("%s offered in a terminal", it.value)
		}
	}
	if !strings.Contains(m.list.title, "config") {
		t.Errorf("title %q doesn't say where they're saved", m.list.title)
	}

	// A switch: enter.
	find(t, m, "copy-on-select")
	press(m, "enter")
	if m.cfg.CopyOnSelect || saved(t, m)["copy-on-select"] != "false" {
		t.Errorf("copy-on-select: %v, saved %q", m.cfg.CopyOnSelect, saved(t, m)["copy-on-select"])
	}
	if !strings.Contains(m.list.items[m.list.sel].text, "= false") {
		t.Errorf("the row still says %q", m.list.items[m.list.sel].text)
	}

	// A choice: → and ←.
	find(t, m, "clipboard-write")
	press(m, "right")
	if m.cfg.ClipboardWrite != "allow" {
		t.Errorf("clipboard-write → %q", m.cfg.ClipboardWrite)
	}
	press(m, "left", "left")
	if m.cfg.ClipboardWrite != "deny" || saved(t, m)["clipboard-write"] != "deny" {
		t.Errorf("clipboard-write ← ← %q", m.cfg.ClipboardWrite)
	}

	// A number, typed: enter, the value, enter.
	find(t, m, "notify-after")
	press(m, "enter")
	if m.list.editing != "notify-after" || string(m.list.filter) != "0" {
		t.Fatalf("editing %q with %q", m.list.editing, string(m.list.filter))
	}
	press(m, "backspace")
	typeText(m, "45")
	press(m, "enter")
	if m.cfg.NotifyAfter != 45*time.Second || saved(t, m)["notify-after"] != "45" {
		t.Errorf("notify-after: %v, saved %q", m.cfg.NotifyAfter, saved(t, m)["notify-after"])
	}

	// A wrong value is refused, and not saved.
	find(t, m, "scrollback")
	press(m, "enter", "ctrl+u")
	typeText(m, "lots")
	press(m, "enter")
	if !m.msgErr || !strings.Contains(m.msg, "scrollback must be") || saved(t, m)["scrollback"] != "" {
		t.Errorf("scrollback = lots: %q, saved %q", m.msg, saved(t, m)["scrollback"])
	}

	// esc while typing keeps the value, and leaves the window open.
	find(t, m, "clock-format")
	press(m, "enter")
	typeText(m, "%H")
	press(m, "esc")
	if m.list == nil || m.list.editing != "" || saved(t, m)["clock-format"] != "" {
		t.Errorf("esc: list %v, saved %q", m.list != nil, saved(t, m)["clock-format"])
	}

	// For the next start: saved, shown, said.
	find(t, m, "ui")
	press(m, "enter")
	if saved(t, m)["ui"] != "gui" || !strings.Contains(m.msg, "next start") || !strings.Contains(m.list.items[m.list.sel].text, "ui = gui") {
		t.Errorf("ui: saved %q, %q, row %q", saved(t, m)["ui"], m.msg, m.list.items[m.list.sel].text)
	}

	// The file kept its comment and order.
	b, _ := os.ReadFile(m.cfg.ConfigFile)
	if !strings.HasPrefix(string(b), "# mine\ntheme = blue\ncopy-on-select = false\n") {
		t.Errorf("the file:\n%s", b)
	}

	// The theme row opens the theme window.
	find(t, m, "theme")
	press(m, "enter")
	if m.list == nil || m.list.kind != listThemes {
		t.Error("enter on theme didn't open the themes")
	}
}

func TestWindowSettings(t *testing.T) {
	m := testModel(t)
	m.cfg.NativeWindows = true
	m.cfg.ConfigFile = filepath.Join(t.TempDir(), "config")
	m.cfg.WindowSettings = map[string]string{"font": "", "font-size": "13", "font-ligatures": "true"}
	var got []string
	m.cfg.WindowSetting = func(k, v string) { got = append(got, k+"="+v) }
	press(m, "ctrl+]", "S")
	find(t, m, "font-size")
	press(m, "right", "right")
	find(t, m, "font-ligatures")
	press(m, "enter")
	find(t, m, "font-size")
	press(m, "enter", "ctrl+u")
	typeText(m, "200")
	press(m, "enter")
	if strings.Join(got, " ") != "font-size=14 font-size=15 font-ligatures=false" {
		t.Errorf("the window was told %q", got)
	}
	if c := saved(t, m); c["font-size"] != "15" || c["font-ligatures"] != "false" {
		t.Errorf("saved %v", c)
	}
}
