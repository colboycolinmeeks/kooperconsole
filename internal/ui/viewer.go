// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
	"github.com/colboycolinmeeks/kooperconsole/internal/version"
)

// textView is a scrollable page of text shown over everything: help and
// What's new. Text in {braces} is highlighted.
type textView struct {
	title string
	lines []string
	top   int
}

func (m *model) viewerRows() int { return max(1, m.height-2) }

func (m *model) viewerLines() []string {
	var out []string
	for _, l := range m.viewer.lines {
		out = append(out, wrapLine(l, m.width-1)...)
	}
	return out
}

// wrapLine wraps s at spaces to lines of at most width cells, not counting
// {braces}. Continuation lines are indented as far as the text of s, past
// a bullet ("  • ") if it has one. A highlight that runs over a break is
// closed at the end of the line and opened again on the next.
func wrapLine(s string, width int) []string {
	visible := func(s string) int {
		return textutil.Width(strings.NewReplacer("{", "", "}", "").Replace(s))
	}
	if visible(s) <= width {
		return []string{s}
	}
	body := strings.TrimLeft(s, " ")
	indent := strings.Repeat(" ", len(s)-len(body))
	hang := indent
	if strings.HasPrefix(body, "• ") {
		hang += "  "
	}
	var out []string
	line, open := indent, false
	empty := true
	for _, word := range strings.Fields(body) {
		if !empty && visible(line)+1+visible(word) > width {
			if open {
				line += "}"
			}
			out = append(out, line)
			line, empty = hang, true
			if open {
				line += "{"
			}
		}
		if !empty {
			line += " "
		}
		line += word
		empty = false
		open = strings.Count(line, "{") > strings.Count(line, "}")
	}
	return append(out, line)
}

func (m *model) handleViewerKey(msg tea.KeyPressMsg) {
	v := m.viewer
	page := m.viewerRows()
	total := len(m.viewerLines())
	switch msg.String() {
	case "esc", "q", "enter", "?", "w", "ctrl+c":
		m.viewer = nil
		return
	case "up", "k":
		v.top--
	case "down", "j":
		v.top++
	case "pgup", "b":
		v.top -= page
	case "pgdown", "space", " ":
		v.top += page
	case "home", "g":
		v.top = 0
	case "end", "G":
		v.top = total
	}
	v.top = max(0, min(v.top, total-page))
}

func (m *model) viewerView() []string {
	t := m.theme
	v := m.viewer
	rows := m.viewerRows()
	text := m.viewerLines()
	top := max(0, min(v.top, len(text)-rows))
	lines := []string{render(t.Bar, m.width, seg{" " + v.title + " ", t.BarAccent})}
	for i := top; i < top+rows; i++ {
		if i < len(text) {
			lines = append(lines, render(t.Body, m.width, highlight(" "+text[i], t.Label)...))
		} else {
			lines = append(lines, render(t.Body, m.width))
		}
	}
	keys := []seg{{" ", lipgloss.NewStyle()}, {"↑↓", t.BarAccent}, {" scroll  ", t.BarDim}, {"esc", t.BarAccent}, {" close", t.BarDim}}
	if len(text) > rows {
		end := min(len(text), top+rows)
		keys = append(keys, seg{"  " + strconv.Itoa(top+1) + "–" + strconv.Itoa(end) + " of " + strconv.Itoa(len(text)), t.BarDim})
	}
	return append(lines, render(t.Bar, m.width, keys...))
}

// highlight splits s at {braces}: the text inside is drawn in hl.
func highlight(s string, hl lipgloss.Style) []seg {
	var out []seg
	plain := lipgloss.NewStyle()
	for s != "" {
		i := strings.IndexByte(s, '{')
		j := strings.IndexByte(s[max(i, 0):], '}')
		if i < 0 || j < 0 {
			out = append(out, seg{s, plain})
			break
		}
		j += i
		out = append(out, seg{s[:i], plain}, seg{s[i+1 : j], hl})
		s = s[j+1:]
	}
	return out
}

// helpLines is the help screen: the version, then every key.
func (m *model) helpLines() []string {
	p := m.cfg.Prefix
	lines := version.Report(true)
	lines = append(lines, "",
		"{How it works}",
		"Every key goes to the program in the tab, except one: {"+p+"} opens kc's menu. Press the key beside an action, or click it; {esc} closes the menu. Pressing {"+p+"} twice sends it to the program.",
		"Where your terminal tells kc exactly which keys you press (Ghostty, kitty, WezTerm, iTerm2…), the direct keys work too.",
		"",
		"{Keys}  in the menu      direct",
	)
	for _, a := range actions {
		direct := strings.Join(a.direct, ", ")
		lines = append(lines, "  {"+textutil.Pad(a.key, 7)+"} "+textutil.Pad(a.desc, 42)+" "+direct)
	}
	lines = append(lines, "",
		"{Mouse}",
		"  • Click a tab to go to it; drag it to move it; double-click to rename; middle-click to close.",
		"  • Drag in the pane to select text: it's copied when you let go. Double-click selects a word, triple-click a line, {shift}+click extends.",
		"  • Click a {✓} or {✗} mark beside a command to select what it printed.",
		"  • Hold {shift} (or {option} in iTerm2) to select with your terminal instead.",
		"  • The wheel scrolls back through the tab's output.",
		"  • Click a folder in the location line to go there.",
		"",
		"{Typing a command}",
		"  • Type {npm run}, {pnpm}, {yarn}, {bun run}, {make}, {just} or {task} and the scripts you can run appear. {↑↓} choose, {tab} completes, {enter} runs, {esc} hides them.",
		"",
		"{Search and hints}",
		"  • {"+p+" /} searches the tab's output as you type; a capital letter makes case matter. {↑↓} older and newer matches, {enter} selects (and copies) the match, {esc} goes back.",
		"  • {"+p+" space} labels every URL, path, {file:line}, git hash and IP address on screen. Type a label to copy it, or with {shift} to paste it at the cursor.",
		"",
		"{Layouts and project commands}",
		"  • {"+p+" L} saves your tabs as a layout; {kc --layout NAME} opens it, typing each tab's command. Layouts are files in ~/.config/kc/layouts.",
		"  • A {.kc} file in a project lists its commands, one per line, {name: command}; {"+p+" s} shows them first.",
		"",
		"{Cmd+C in Ghostty}",
		"  • Ghostty keeps Cmd+C for itself. Run {kc --setup-ghostty} for the line that lets it reach kc when Ghostty has nothing selected.",
		"",
		"{Tab icons}",
		"  • a spinner: working · {●} needs you · {✓} finished · {✗} failed · {◌} the shell exited (a pinned tab)",
		"  • {kc status working|attention|idle} sets the icon from any program; {kc hook claude} prints Claude Code hooks for it.",
		"",
		"Run {kc --help} for the command-line options. Press {esc} to close.",
	)
	return lines
}

// renameState is a tab's name being edited in place.
type renameState struct {
	id   string
	text []rune
	cur  int
}

func (m *model) handleRenameKey(msg tea.KeyPressMsg) {
	r := m.rename
	switch msg.String() {
	case "enter":
		if t, _ := m.tabByID(r.id); t != nil {
			t.name = strings.TrimSpace(textutil.OneLine(string(r.text)))
			m.save()
		}
		m.rename = nil
	case "esc", "ctrl+c":
		m.rename = nil
	case "backspace":
		if r.cur > 0 {
			r.text = append(r.text[:r.cur-1], r.text[r.cur:]...)
			r.cur--
		}
	case "delete", "ctrl+d":
		if r.cur < len(r.text) {
			r.text = append(r.text[:r.cur], r.text[r.cur+1:]...)
		}
	case "left", "ctrl+b":
		r.cur = max(0, r.cur-1)
	case "right", "ctrl+f":
		r.cur = min(len(r.text), r.cur+1)
	case "home", "ctrl+a":
		r.cur = 0
	case "end", "ctrl+e":
		r.cur = len(r.text)
	case "ctrl+u":
		r.text, r.cur = nil, 0
	default:
		if msg.Text != "" && msg.Mod&^tea.ModShift == 0 && len(r.text) < 40 {
			in := []rune(textutil.OneLine(msg.Text))
			r.text = append(r.text[:r.cur], append(in, r.text[r.cur:]...)...)
			r.cur += len(in)
		}
	}
}

// confirmState is a yes/no question on the footer line.
type confirmState struct {
	question string
	yes      func(m *model) tea.Cmd
}

func (m *model) handleConfirmKey(msg tea.KeyPressMsg) tea.Cmd {
	c := m.confirm
	m.confirm = nil
	switch msg.String() {
	case "y", "Y", "enter":
		return c.yes(m)
	}
	return nil
}
