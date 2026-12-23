// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/colboycolinmeeks/kooperconsole/internal/term"
)

// EventMsg is something that happened in a tab; the app sends one for each
// term.Event.
type EventMsg term.Event

// RedrawMsg says a tab has new output to draw; the app sends at most 60 a
// second.
type RedrawMsg struct{}

// tickMsg comes every second: the clock, the foreground programs, flash
// messages that have had their time.
type tickMsg time.Time

// animMsg moves the spinners on.
type animMsg struct{}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func anim() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return animMsg{} })
}

func (m *model) Init() tea.Cmd {
	if t := m.cur(); t != nil {
		t.term.Focus(true)
	}
	return tick()
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.now = m.cfg.Now()
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resizeAll()
	case tea.KeyboardEnhancementsMsg:
		m.kitty = msg.Flags != 0
	case tea.FocusMsg:
		m.focused = true
		if t := m.cur(); t != nil {
			t.attention, t.badge = false, 0
		}
	case tea.BlurMsg:
		m.focused = false
	case EventMsg:
		cmds = append(cmds, m.handleEvent(term.Event(msg)))
	case RedrawMsg:
	case tickMsg:
		m.pollForeground()
		for _, t := range m.allPanes() {
			// No prompt reported (no integration, or a slow start):
			// type the layout's command anyway; the shell reads it
			// when it's ready.
			if t.startCmd != "" && m.now.Sub(t.opened) > 3*time.Second {
				m.typeStartCmd(t)
			}
		}
		m.readStatusFiles()
		cmds = append(cmds, m.watchAgents(), m.autosaveScreens())
		if m.clipWait != nil && m.now.Sub(m.clipAt) >= clipEvery {
			text := *m.clipWait
			m.clipWait = nil
			m.flushProgramCopy(text)
		}
		if m.msg != "" && m.now.After(m.msgUntil) {
			m.msg = ""
		}
		cmds = append(cmds, tick())
	case animMsg:
		m.animating = false
		m.scrollSelection()
	case screensMsg:
		m.screensSaved(msg)
	case searchMsg:
		m.searchFound(msg)
	case folderMsg:
		m.folderLoaded(msg)
	case tea.KeyPressMsg:
		cmds = append(cmds, m.handleKey(msg))
	case tea.PasteMsg:
		cmds = append(cmds, m.handlePaste(msg.Content))
	case tea.MouseMsg:
		cmds = append(cmds, m.handleMouse(msg))
	}
	if !m.animating && m.needsAnimation() {
		m.animating = true
		cmds = append(cmds, anim())
	}
	m.previewTheme()
	cmds = append(cmds, m.pendingCmds...)
	m.pendingCmds = nil
	return m, tea.Batch(cmds...)
}

// handleKey routes a key: to the open window, to kc after the prefix or
// as a direct key, to the scripts popup, or else to the program in the tab.
func (m *model) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	switch {
	case m.viewer != nil:
		m.handleViewerKey(msg)
		return nil
	case m.rename != nil:
		m.handleRenameKey(msg)
		return nil
	case m.confirm != nil:
		return m.handleConfirmKey(msg)
	case m.list != nil:
		return m.handleListKey(msg)
	case m.search != nil:
		return m.handleSearchKey(msg)
	case m.hints != nil:
		return m.handleHintKey(msg)
	case m.prefix:
		return m.runPrefixed(k)
	case k == m.cfg.Prefix:
		m.prefix = true
		return nil
	}
	if cmd, ok := m.runDirect(k); ok {
		return cmd
	}
	t := m.cur()
	if t == nil {
		return nil
	}
	if t.exited {
		if k == "enter" {
			m.restart(t)
		}
		return nil
	}
	if t.scripts != nil && len(t.matches) > 0 && !m.broadcast {
		switch k {
		case "up":
			t.scrSel = (t.scrSel - 1 + len(t.matches)) % len(t.matches)
			return nil
		case "down":
			t.scrSel = (t.scrSel + 1) % len(t.matches)
			return nil
		case "tab":
			m.completeScript(t, false)
			return nil
		case "enter":
			m.completeScript(t, true)
			return nil
		case "esc":
			t.scrHide, t.scripts, t.matches = t.buffer, nil, nil
			return nil
		}
	}
	if k == "esc" && m.cfg.EscClears && m.clearLines(t) {
		return nil
	}
	if m.cfg.HistoryOnUp && k == "up" && t.atPrompt && t.buffer == "" && strings.Contains(t.caps, "buf") {
		m.actHistory()
		if m.list != nil {
			m.list.scope = 1
			m.refilter()
		}
		return nil
	}
	_, ph := m.focusSize()
	switch k {
	case "shift+pgup":
		t.scroll += max(1, ph/2)
		return nil
	case "shift+pgdown":
		t.scroll = max(0, t.scroll-max(1, ph/2))
		return nil
	case "shift+home":
		t.scroll = t.term.ScrollbackLines()
		return nil
	case "shift+end":
		t.scroll = 0
		return nil
	}
	t.scroll = 0
	if !t.selecting {
		t.sel = term.Selection{}
	}
	for _, bt := range m.keyTargets(t) {
		bt.term.SendKey(uv.KeyPressEvent(uv.Key(msg)))
	}
	return nil
}

// completeScript types the rest of the chosen script's name, and enter if
// run, as if typed: it works in any shell.
func (m *model) completeScript(t *tab, run bool) {
	tk := t.matches[t.scrSel]
	prefix := t.scripts.Prefix
	var keys string
	switch {
	case prefix == "" && !strings.HasSuffix(t.buffer, " "):
		keys = " " + tk.Name
	case strings.HasPrefix(tk.Name, prefix):
		keys = tk.Name[len(prefix):]
	default:
		keys = strings.Repeat("\x7f", len([]rune(prefix))) + tk.Name
	}
	newBuf := strings.TrimSuffix(t.buffer, prefix)
	if prefix == "" && !strings.HasSuffix(newBuf, " ") {
		newBuf += " "
	}
	newBuf += tk.Name
	t.scrHide = newBuf
	t.scripts, t.matches = nil, nil
	if run {
		keys += "\r"
	}
	t.scroll = 0
	t.term.SendText(keys)
}

func (m *model) handlePaste(s string) tea.Cmd {
	switch {
	case m.list != nil:
		m.handleListPaste(s)
		return nil
	case m.rename != nil:
		r := m.rename
		in := []rune(strings.TrimSpace(strings.ReplaceAll(s, "\n", " ")))
		r.text = append(r.text[:r.cur], append(in, r.text[r.cur:]...)...)
		r.cur += len(in)
		return nil
	case m.viewer != nil, m.confirm != nil:
		return nil
	case m.broadcast:
		for _, t := range m.keyTargets(m.cur()) {
			t.scroll = 0
			t.term.Paste(s)
		}
		return nil
	}
	return m.paste(s)
}

// crumb is a clickable folder in the location line.
type crumb struct {
	x, w int
	path string
}

// crumbs lays out the folder at the start of the location line: each part
// of the path is a link to that folder.
func (m *model) crumbs(t *tab) []crumb {
	shown := m.tilde(t.folder)
	var out []crumb
	x := 1
	// Split at the system's separator (\ on Windows), keeping a drive or
	// share (C:, \\server\share) as the first part.
	sep := string(filepath.Separator)
	var parts []string
	if vol := filepath.VolumeName(shown); vol != "" {
		parts = append([]string{vol}, strings.Split(strings.TrimPrefix(shown[len(vol):], sep), sep)...)
	} else {
		parts = strings.Split(shown, sep)
	}
	path := ""
	for i, p := range parts {
		switch {
		case i == 0 && p == "~":
			path = m.cfg.Home
		case i == 0 && p == "":
			path = sep
		case i == 0:
			path = p + sep // a drive or share
		default:
			path = filepath.Join(path, p)
		}
		w := len([]rune(p))
		if i < len(parts)-1 {
			w++ // the slash after it
		}
		if i == 0 && p == "" {
			w = 1
		}
		out = append(out, crumb{x: x, w: w, path: path})
		x += w
	}
	return out
}
