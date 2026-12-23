// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/config"
)

// settingKind says how a setting is changed in the settings window.
type settingKind int

const (
	kindBool   settingKind = iota // enter switches it
	kindChoice                    // enter, ← and → go through the choices
	kindNumber                    // ← and → step it; enter types it
	kindText                      // enter types it
	kindAction                    // enter opens a window of its own (the theme)
)

// When a setting takes effect.
const (
	applyNow       = ""
	applyNewTabs   = "new tabs"
	applyNextStart = "next start"
)

// setting is a row of the settings window: a line of the config file.
type setting struct {
	key     string
	kind    settingKind
	choices []string
	min     int
	max     int
	desc    string
	when    string
	window  bool // the window's own: not in a terminal
	get     func(m *model) string
	// set checks v and applies it; the window saves it after.
	set func(m *model, v string) error
}

func boolText(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func parseBool(v string) (bool, error) {
	switch strings.ToLower(v) {
	case "true", "yes", "on", "1":
		return true, nil
	case "false", "no", "off", "0":
		return false, nil
	}
	return false, fmt.Errorf("%q isn't true or false", v)
}

// boolSetting is a true/false setting kept in *field.
func boolSetting(key, desc string, field func(m *model) *bool) setting {
	return setting{key: key, kind: kindBool, desc: desc,
		get: func(m *model) string { return boolText(*field(m)) },
		set: func(m *model, v string) error {
			b, err := parseBool(v)
			*field(m) = b
			return err
		}}
}

// windowSetting is one of the window's own settings (fonts), which the
// window applies through Config.WindowSetting.
func windowSetting(key string, kind settingKind, desc string, check func(string) error) setting {
	return setting{key: key, kind: kind, desc: desc, window: true, min: 6, max: 72,
		get: func(m *model) string { return m.cfg.WindowSettings[key] },
		set: func(m *model, v string) error {
			if check != nil {
				if err := check(v); err != nil {
					return err
				}
			}
			if m.cfg.WindowSetting != nil {
				m.cfg.WindowSetting(key, v)
			}
			if m.cfg.WindowSettings == nil {
				m.cfg.WindowSettings = map[string]string{}
			}
			m.cfg.WindowSettings[key] = v
			return nil
		}}
}

// settings is the settings window's rows, in its order.
var settings = []setting{
	{key: "theme", kind: kindAction, desc: "kc's colours: enter shows each as you choose",
		get: func(m *model) string { return m.theme.Name }},
	windowSetting("font", kindText, "typefaces, comma-separated; empty: the system's", nil),
	windowSetting("font-size", kindNumber, "points, 6 to 72", func(v string) error {
		if n, err := strconv.ParseFloat(v, 32); err != nil || n < 6 || n > 72 {
			return fmt.Errorf("font-size must be 6 to 72 points, not %q", v)
		}
		return nil
	}),
	windowSetting("font-ligatures", kindBool, "let the font join -> != ===", func(v string) error {
		_, err := parseBool(v)
		return err
	}),
	{key: "restore", kind: kindChoice, choices: []string{"all", "pinned", "none"}, desc: "the tabs that come back next time",
		get: func(m *model) string { return m.cfg.Restore },
		set: func(m *model, v string) error { m.cfg.Restore = v; return nil }},
	boolSetting("restore-content", "they come back showing what they showed", func(m *model) *bool { return &m.cfg.RestoreContent }),
	{key: "logging", kind: kindBool, desc: "log every tab to a text file (kept with the tabs)",
		get: func(m *model) string { return boolText(m.logging) }},
	boolSetting("copy-on-select", "copy the selection when you let go", func(m *model) *bool { return &m.cfg.CopyOnSelect }),
	boolSetting("paste-confirm", "ask before a paste at a prompt could run", func(m *model) *bool { return &m.cfg.PasteConfirm }),
	{key: "clipboard-write", kind: kindChoice, choices: ClipboardWriteModes, desc: "which programs may set the clipboard",
		get: func(m *model) string { return cmp.Or(m.cfg.ClipboardWrite, "current") },
		set: func(m *model, v string) error { m.cfg.ClipboardWrite = v; return nil }},
	boolSetting("history-on-up", "↑ at an empty prompt opens the history", func(m *model) *bool { return &m.cfg.HistoryOnUp }),
	boolSetting("esc-clears", "esc at a prompt clears what's typed", func(m *model) *bool { return &m.cfg.EscClears }),
	boolSetting("action-review", "show an action's commands, filled in, before it runs", func(m *model) *bool { return &m.cfg.ActionReview }),
	{key: "command-marks", kind: kindBool, desc: "✓ ✗ and the time beside commands",
		get: func(m *model) string { return boolText(!m.cfg.HideMarks) },
		set: func(m *model, v string) error {
			b, err := parseBool(v)
			m.cfg.HideMarks = !b
			return err
		}},
	{key: "notify-after", kind: kindNumber, max: 3600, desc: "seconds: notify when a command this long ends unseen (0 never)",
		get: func(m *model) string { return strconv.Itoa(int(m.cfg.NotifyAfter / time.Second)) },
		set: func(m *model, v string) error {
			n, err := strconv.Atoi(strings.TrimSuffix(v, "s"))
			if err != nil || n < 0 {
				return fmt.Errorf("notify-after must be a number of seconds, not %q", v)
			}
			m.cfg.NotifyAfter = time.Duration(n) * time.Second
			return nil
		}},
	{key: "clock-format", kind: kindText, desc: "the footer clock: strftime (%H:%M) or a Go layout",
		get: func(m *model) string { return m.rawSettings["clock-format"] },
		set: func(m *model, v string) error {
			m.cfg.ClockFormat = config.ClockLayout(v)
			return nil
		}},
	{key: "tab-colours", kind: kindText, desc: "pattern=colour, comma-separated: ssh*prod*=red",
		get: func(m *model) string { return cmp.Or(m.rawSettings["tab-colours"], m.rawSettings["tab-colors"]) },
		set: func(m *model, v string) error {
			rules, err := ParseColourRules(v)
			if err != nil {
				return err
			}
			m.cfg.ColourRules = rules
			return nil
		}},
	{key: "record-folder", kind: kindText, desc: "where recordings go; empty: ~/kc-recordings",
		get: func(m *model) string { return m.cfg.RecordFolder },
		set: func(m *model, v string) error { m.cfg.RecordFolder = v; return nil }},
	{key: "log-folder", kind: kindText, desc: "where logs go; empty: ~/kc-logs",
		get: func(m *model) string { return m.cfg.LogFolder },
		set: func(m *model, v string) error { m.cfg.LogFolder = v; return nil }},
	{key: "editor", kind: kindText, desc: "opens files; empty: $EDITOR, or vi",
		get: func(m *model) string { return m.cfg.Editor },
		set: func(m *model, v string) error { m.cfg.Editor = v; return nil }},
	{key: "scrollback", kind: kindNumber, max: 1 << 30, when: applyNewTabs, desc: "lines kept per tab",
		get: func(m *model) string { return strconv.Itoa(m.cfg.Scrollback) },
		set: func(m *model, v string) error {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return fmt.Errorf("scrollback must be a number of lines, not %q", v)
			}
			m.cfg.Scrollback = n
			return nil
		}},
	{key: "shell", kind: kindText, when: applyNewTabs, desc: "the shell new tabs run",
		get: func(m *model) string { return m.cfg.Shell },
		set: func(m *model, v string) error {
			if st, err := os.Stat(v); err != nil || st.IsDir() {
				return fmt.Errorf("no shell at %s (give its whole path)", v)
			}
			m.cfg.Shell = v
			return nil
		}},
	{key: "term-program", kind: kindText, when: applyNewTabs, desc: "what TERM_PROGRAM says in new tabs",
		get: func(m *model) string { return m.cfg.TermProgram },
		set: func(m *model, v string) error { m.cfg.TermProgram = cmp.Or(v, "kc"); return nil }},
	{key: "prefix", kind: kindText, when: applyNextStart, desc: "the key that opens kc's menu",
		get: func(m *model) string { return cmp.Or(m.rawSettings["prefix"], m.cfg.Prefix) },
		set: func(m *model, v string) error {
			if _, ok := ParseKey(v); !ok {
				return fmt.Errorf("%q isn't a key kc knows (try ctrl+], ctrl+a, ctrl+space)", v)
			}
			return nil
		}},
	{key: "integration", kind: kindBool, when: applyNextStart, desc: "load kc's shell integration",
		get: func(m *model) string { return cmp.Or(m.rawSettings["integration"], boolText(m.cfg.Integration)) },
		set: func(m *model, v string) error { _, err := parseBool(v); return err }},
	{key: "layout", kind: kindText, when: applyNextStart, desc: "a layout to open every time",
		get: func(m *model) string { return m.rawSettings["layout"] }},
	{key: "ui", kind: kindChoice, choices: []string{"auto", "gui", "tui"}, when: applyNextStart, desc: "the window, or the terminal kc is started in",
		get: func(m *model) string { return cmp.Or(m.rawSettings["ui"], "auto") }},
}

// shownSettings are the settings for this kc: the window's own only in
// the window.
func (m *model) shownSettings() []setting {
	var out []setting
	for _, s := range settings {
		if !s.window || m.cfg.NativeWindows {
			out = append(out, s)
		}
	}
	return out
}

func settingByKey(k string) (setting, bool) {
	for _, s := range settings {
		if s.key == k {
			return s, true
		}
	}
	return setting{}, false
}

var settingsKeys = []menuItem{{"enter", "change"}, {"← →", "step"}, {"type", "to find"}, {"esc", "close"}}

// actSettings opens the settings window: every setting, with its value
// now; what's changed is saved to the config file.
func (m *model) actSettings() tea.Cmd {
	w := &listWin{kind: listSettings, keys: settingsKeys}
	m.openList(w)
	m.settingsTitle()
	return nil
}

func (m *model) settingsTitle() {
	if w := m.list; w != nil && w.kind == listSettings && w.editing == "" {
		w.title = "Settings · " + m.tilde(m.cfg.ConfigFile)
	}
}

// settingItems are the settings window's rows: "key = value", with what
// it does (and when it takes effect) on the right.
func (m *model) settingItems() []listItem {
	var items []listItem
	for _, s := range m.shownSettings() {
		v := s.get(m)
		if v == "" {
			v = "(default)"
		}
		right := s.desc
		if s.when != applyNow {
			right += " · " + s.when
		}
		items = append(items, listItem{text: s.key + " = " + v, right: right, value: s.key})
	}
	return items
}

// handleSettingsKey handles the keys the settings window has of its own,
// and reports whether k was one.
func (m *model) handleSettingsKey(msg tea.KeyPressMsg, k string, cur *listItem) bool {
	w := m.list
	if w.editing != "" {
		switch k {
		case "enter":
			key := w.editing
			w.editing, w.title = "", ""
			v := strings.TrimSpace(string(w.filter))
			w.filter = nil
			m.changeSetting(key, v)
			m.settingsTitle()
			return true
		case "esc", "ctrl+c", "ctrl+g":
			w.editing, w.filter = "", nil
			m.settingsTitle()
			m.refilter()
			return true
		}
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 {
			w.filter = append(w.filter, []rune(msg.Text)...)
			return true
		}
		return false // backspace, ctrl+u: as in the filter
	}
	if cur == nil {
		return false
	}
	s, ok := settingByKey(cur.value)
	if !ok {
		return false
	}
	switch k {
	case "enter":
		switch s.kind {
		case kindAction:
			m.list = nil
			m.actTheme()
		case kindBool:
			b, _ := parseBool(s.get(m))
			m.changeSetting(s.key, boolText(!b))
		case kindChoice:
			m.changeSetting(s.key, step(s.choices, s.get(m), 1))
		case kindNumber, kindText:
			w.editing, w.filter = s.key, []rune(s.get(m))
			w.title = "Change " + s.key + ": enter saves, esc keeps it"
		}
		return true
	case "left", "right":
		d := 1
		if k == "left" {
			d = -1
		}
		switch s.kind {
		case kindChoice:
			m.changeSetting(s.key, step(s.choices, s.get(m), d))
		case kindBool:
			m.changeSetting(s.key, boolText(d > 0))
		case kindNumber:
			n, _ := strconv.Atoi(s.get(m))
			if s.key == "notify-after" {
				d *= 5
			}
			if s.key == "scrollback" {
				d *= 1000
			}
			m.changeSetting(s.key, strconv.Itoa(max(s.min, min(s.max, n+d))))
		}
		return true
	}
	return false
}

// step is the choice d away from v, round the end.
func step(choices []string, v string, d int) string {
	i := slices.Index(choices, v)
	if i < 0 {
		return choices[0]
	}
	return choices[(i+d+len(choices))%len(choices)]
}

// changeSetting checks and applies key = v, saves it to the config
// file, and says so.
func (m *model) changeSetting(key, v string) {
	s, ok := settingByKey(key)
	if !ok {
		return
	}
	if s.kind == kindNumber && v == "" {
		v = "0"
	}
	if s.kind == kindChoice && !slices.Contains(s.choices, v) {
		m.flash(fmt.Sprintf("%s must be %s, not %q", key, strings.Join(s.choices, ", "), v), true)
		return
	}
	if key == "logging" {
		// Not a line of the config file: it's kept with the tabs.
		if b, err := parseBool(v); err == nil && b != m.logging {
			m.actLog()
		}
		m.refilter()
		return
	}
	if s.set != nil {
		if err := s.set(m, v); err != nil {
			m.flash(err.Error(), true)
			return
		}
	}
	if key == "tab-colours" {
		delete(m.rawSettings, "tab-colors")
	}
	m.rawSettings[key] = v
	if err := m.saveSetting(key, v); err != nil {
		m.flash("Couldn't save "+key+": "+err.Error(), true)
	} else {
		msg := "Saved " + key + " = " + v
		switch s.when {
		case applyNewTabs:
			msg += " (for new tabs)"
		case applyNextStart:
			msg += " (from the next start)"
		}
		m.flash(msg, false)
	}
	m.refilter()
}

// saveSetting writes key = v to the config file.
func (m *model) saveSetting(key, v string) error {
	if m.cfg.ConfigFile == "" {
		return errors.New("no config file")
	}
	return config.Set(m.cfg.ConfigFile, key, v)
}
