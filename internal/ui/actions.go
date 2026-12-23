// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/colboycolinmeeks/kooperconsole/internal/shellint"
	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
	"github.com/colboycolinmeeks/kooperconsole/internal/version"
)

type keyPress = uv.KeyPressEvent

// parseKey turns a key name as Bubble Tea writes it ("ctrl+]", "alt+x",
// "f1") into a key press. ok is false for a name it doesn't know.
func parseKey(name string) keyPress {
	k, _ := ParseKey(name)
	return k
}

// ParseKey is parseKey for the app, which checks --prefix with it.
func ParseKey(name string) (keyPress, bool) {
	var k uv.Key
	parts := strings.Split(name, "+")
	last := parts[len(parts)-1]
	if last == "" && len(parts) > 1 { // "ctrl++"
		last = "+"
		parts = parts[:len(parts)-1]
	}
	for _, p := range parts[:len(parts)-1] {
		switch p {
		case "ctrl":
			k.Mod |= uv.ModCtrl
		case "alt":
			k.Mod |= uv.ModAlt
		case "shift":
			k.Mod |= uv.ModShift
		case "super":
			k.Mod |= uv.ModSuper
		default:
			return keyPress{}, false
		}
	}
	named := map[string]rune{"space": uv.KeySpace, "tab": uv.KeyTab, "enter": uv.KeyEnter, "esc": uv.KeyEscape,
		"backspace": uv.KeyBackspace, "f1": uv.KeyF1, "f2": uv.KeyF2, "f12": uv.KeyF12}
	if r, ok := named[last]; ok {
		k.Code = r
	} else if utf8.RuneCountInString(last) == 1 {
		k.Code, _ = utf8.DecodeRuneInString(last)
		if k.Mod == 0 {
			k.Text = last
		}
	} else {
		return keyPress{}, false
	}
	return keyPress(k), true
}

func (m *model) actNewTab() tea.Cmd {
	dir := m.cfg.Home
	if t := m.cur(); t != nil {
		dir = t.folder
	}
	if _, err := m.openTab(dir, "", false, m.active+1); err != nil {
		m.flash(err.Error(), true)
	}
	m.save()
	return nil
}

func (m *model) actClose() tea.Cmd {
	t := m.cur()
	if t == nil {
		return nil
	}
	if t.group != nil {
		// A split tab: close the pane with the keyboard.
		if t.running || (t.fgName != "" && !m.isShellName(t.fgName)) {
			what := cmp.Or(t.fgName, t.cmd)
			m.confirm = &confirmState{
				question: fmt.Sprintf("Close the pane? %s is still running in it.", what),
				yes:      func(m *model) tea.Cmd { return m.closePane(t, true) },
			}
			return nil
		}
		return m.closePane(t, true)
	}
	if t.pinned {
		m.flash("This tab is pinned: ctrl+] p unpins it first", true)
		return nil
	}
	if t.running || (t.fgName != "" && !m.isShellName(t.fgName)) {
		what := t.fgName
		if what == "" {
			what = t.cmd
		}
		m.confirm = &confirmState{
			question: fmt.Sprintf("Close the tab? %s is still running in it.", what),
			yes:      func(m *model) tea.Cmd { return m.closeTabOf(t) },
		}
		return nil
	}
	return m.closeTab(m.active, false)
}

func (m *model) actRename() tea.Cmd {
	t := m.host()
	if t == nil {
		return nil
	}
	r := []rune(t.name)
	m.rename = &renameState{id: t.id, text: r, cur: len(r)}
	return nil
}

func (m *model) actPin() tea.Cmd {
	m.togglePin()
	return nil
}

func (m *model) actReopen() tea.Cmd {
	m.reopen()
	return nil
}

func (m *model) actZen() tea.Cmd {
	m.zen = !m.zen
	m.resizeAll()
	return nil
}

// actTheme opens the theme window: each theme shows as you move to it;
// enter keeps it (and kc remembers it), esc goes back.
func (m *model) actTheme() tea.Cmd {
	w := &listWin{kind: listThemes, title: "Theme",
		keys: []menuItem{{"↑↓", "try"}, {"enter", "keep"}, {"esc", "go back"}}}
	for _, name := range ThemeOrder {
		it := listItem{text: name, value: name, right: ThemeAbout(name)}
		if name == m.theme.Name {
			it.icon, it.iconSt = "●", 1
		}
		w.all = append(w.all, it)
	}
	m.openList(w)
	for i, it := range w.items {
		if it.value == m.theme.Name {
			w.sel = i
		}
	}
	m.themeOrig = m.theme.Name
	return nil
}

// previewTheme shows the theme chosen in the theme window, and puts the
// old one back when the window closes without enter.
func (m *model) previewTheme() {
	m.previewTabColour()
	if m.themeOrig == "" {
		return
	}
	w := m.list
	if w == nil || w.kind != listThemes {
		m.theme, _ = LookupTheme(m.themeOrig)
		m.themeOrig = ""
		return
	}
	if w.sel >= 0 && w.sel < len(w.items) && w.items[w.sel].value != m.theme.Name {
		m.theme, _ = LookupTheme(w.items[w.sel].value)
	}
}

// chooseTheme makes name the theme, now and next time.
func (m *model) chooseTheme(name string) {
	th, err := LookupTheme(name)
	if err != nil {
		return
	}
	m.theme, m.chosenTheme, m.themeOrig = th, name, ""
	m.save()
	m.flash("Theme: "+name+" · kept for next time", false)
}

func (m *model) actWhatsNew() tea.Cmd {
	m.viewer = &textView{title: "What's new in " + version.AppName, lines: version.WhatsNew()}
	return nil
}

func (m *model) actHelp() tea.Cmd {
	m.viewer = &textView{title: version.AppName + " help", lines: m.helpLines()}
	return nil
}

func (m *model) actQuit() tea.Cmd {
	m.confirm = &confirmState{
		question: m.quitQuestion(),
		yes: func(m *model) tea.Cmd {
			m.quitting = true
			m.save()
			return tea.Quit
		},
	}
	return nil
}

func (m *model) quitQuestion() string {
	running := 0
	for _, t := range m.allPanes() {
		if t.running {
			running++
		}
	}
	q := "Quit kc and close every tab?"
	if running > 0 {
		q = fmt.Sprintf("Quit kc? %s still running.", textutil.Plural(running, "tab has a command", "tabs have commands"))
	}
	switch {
	case m.cfg.Restore == "all":
		q += " The tabs come back next time."
	case m.cfg.Restore == "pinned" && m.pinnedCount() > 0:
		q += " Pinned tabs come back next time."
	}
	return q
}

// actCopy copies the selection.
func (m *model) actCopy() tea.Cmd {
	t := m.cur()
	if t == nil || !t.sel.Active {
		m.flash("Nothing selected: drag over text to select it", true)
		return nil
	}
	m.copySelection(t)
	return nil
}

func (m *model) copySelection(t *tab) {
	text := t.term.Text(t.sel)
	if text == "" {
		return
	}
	if err := m.copyText(text); err != nil {
		m.flash("Can't copy: "+err.Error(), true)
		return
	}
	m.flash("Copied "+describeText(text), false)
}

func describeText(s string) string {
	if n := strings.Count(s, "\n") + 1; n > 1 {
		return fmt.Sprintf("%d lines", n)
	}
	return textutil.Plural(utf8.RuneCountInString(s), "character", "characters")
}

// actCut cuts the selection from the command line being typed: copies it,
// then asks the shell to remove those characters. Elsewhere it copies.
func (m *model) actCut() tea.Cmd {
	t := m.cur()
	if t == nil || !t.sel.Active {
		m.flash("Nothing selected", true)
		return nil
	}
	m.copySelection(t)
	start, end, ok := m.selectionInBuffer(t)
	if !ok {
		return nil
	}
	if m.request(t, "cut", fmt.Sprintf("%d %d", start, end)) {
		t.sel = term.Selection{}
	}
	return nil
}

// selectionInBuffer maps the selection to characters of the line being
// typed, when it lies within it: on the cursor's line, at a prompt, in a
// shell that can cut.
func (m *model) selectionInBuffer(t *tab) (int, int, bool) {
	if !t.atPrompt || !strings.Contains(t.caps, "cut") {
		return 0, 0, false
	}
	s := t.sel.Norm()
	c := t.term.CursorLine()
	if s.Start.Line != c.Line || s.End.Line != c.Line {
		return 0, 0, false
	}
	n := len([]rune(t.buffer))
	start := t.bufCur + (s.Start.Col - c.Col)
	end := t.bufCur + (s.End.Col - c.Col) + 1
	if start < 0 || end > n || start >= end {
		return 0, 0, false
	}
	return start, end, true
}

// actPaste pastes the system clipboard into the tab.
func (m *model) actPaste() tea.Cmd {
	s, err := m.cfg.Paste()
	if errors.Is(err, ErrPasteLater) {
		return nil // the window reads it, then calls Engine.Paste
	}
	if err != nil {
		m.flash("Can't read the clipboard: "+err.Error(), true)
		return nil
	}
	return m.paste(s)
}

// actNotify asks for a notification when the running command finishes,
// or cancels it.
func (m *model) actNotify() tea.Cmd {
	t := m.cur()
	switch {
	case t == nil:
	case t.notify:
		t.notify = false
		m.flash("No notification, then", false)
	case hasAgent(t):
		t.notify = true
		who := t.fgName
		if who == "" {
			who = "it"
		}
		m.flash("kc will notify you each time "+who+" finishes or needs you, while you're elsewhere, until it exits", false)
	case !t.running:
		m.flash("Nothing is running in this tab to wait for", true)
	default:
		t.notify = true
		m.flash("kc will notify you when "+textutil.Truncate(textutil.OneLine(t.cmd), 40)+" finishes", false)
	}
	return nil
}

// paste sends text to the current tab as a paste, asking first at a shell
// prompt when pastePlan says to.
func (m *model) paste(s string) tea.Cmd {
	t := m.cur()
	if t == nil || s == "" {
		return nil
	}
	s, question := m.pastePlan(t, s)
	if s == "" {
		return nil
	}
	if question != "" {
		m.confirm = &confirmState{
			question: question,
			yes: func(m *model) tea.Cmd {
				t.scroll = 0
				t.term.Paste(s)
				return nil
			},
		}
		return nil
	}
	t.scroll = 0
	t.term.Paste(s)
	return nil
}

// actCopyOutput copies the output of the last command that finished.
func (m *model) actCopyOutput() tea.Cmd {
	t := m.cur()
	if t == nil {
		return nil
	}
	sel, ok := t.term.LastCommandOutput()
	if !ok {
		m.flash("No command output to copy: kc needs its shell integration, or a shell that marks its prompts (OSC 133)", true)
		return nil
	}
	text := strings.TrimRight(t.term.Text(sel), "\n")
	if text == "" {
		m.flash("The last command printed nothing", true)
		return nil
	}
	if err := m.copyText(text); err != nil {
		m.flash("Can't copy: "+err.Error(), true)
		return nil
	}
	of := t.lastCmd
	if of == "" || t.running {
		of = "the last command" // one inside this, such as ssh: kc doesn't know its name
	}
	m.flash("Copied the output of "+of+": "+describeText(text), false)
	return nil
}

// jumpPrompt scrolls to the previous (-1) or next (1) prompt.
func (m *model) jumpPrompt(d int) {
	t := m.cur()
	if t == nil {
		return
	}
	marks := t.term.Prompts()
	if len(marks) == 0 {
		m.flash("No prompts to jump to: kc needs its shell integration, or a shell that marks its prompts (OSC 133)", true)
		return
	}
	top := t.term.TopLine(t.scroll)
	target := -1
	if d < 0 {
		for i := len(marks) - 1; i >= 0; i-- {
			if marks[i] < top {
				target = marks[i]
				break
			}
		}
	} else {
		for _, l := range marks {
			if l > top {
				target = l
				break
			}
		}
	}
	if target < 0 {
		if d > 0 {
			t.scroll = 0
		}
		return
	}
	t.scroll = max(0, min(t.term.ScrollbackLines(), t.term.TopLine(0)-target))
}

// request asks the tab's shell, through the integration, to change its
// command line. It reports false if the shell can't take requests.
func (m *model) request(t *tab, action, text string) bool {
	if t.dir == "" || !strings.Contains(t.caps, "request") || !t.atPrompt {
		return false
	}
	if err := os.WriteFile(filepath.Join(t.dir, "request"), []byte(action+"\n"+text), 0o600); err != nil {
		return false
	}
	t.scroll = 0
	if strings.Contains(t.caps, "f12") {
		t.term.SendText(term.RequestKeyF12)
	} else {
		t.term.SendText(term.RequestKey)
	}
	return true
}

// insert puts text on the tab's command line (replacing what's typed) and,
// if run, runs it. Without the integration it's pasted instead.
func (m *model) insert(t *tab, text string, run bool) {
	if !m.request(t, "insert", text) {
		t.term.Paste(text)
	}
	if run {
		t.term.SendText("\r")
	}
	m.selectTab(m.indexOf(t))
}

// cd sends the tab to dir, typing a short cd command (with ~ for home)
// that starts with a space, so shells that ignore such commands keep it
// out of their history, as kc's own history does.
func (m *model) cd(t *tab, dir string) {
	if m.cmdShell() {
		t.term.SendText(cmdClearLine + cmdCd(dir) + "\r")
		return
	}
	m.runLine(t, " cd "+m.cdArg(dir))
}

// runLine runs line in the shell at the tab's prompt, in place of what's
// typed there.
func (m *model) runLine(t *tab, line string) {
	switch {
	case m.request(t, "line", line):
	case m.cmdShell(), m.powerShell() && runtime.GOOS == "windows":
		t.term.SendText(cmdClearLine + line)
	default:
		// \x15 clears the line in bash and zsh, and in PowerShell except
		// on Windows.
		t.term.SendText("\x15" + line)
	}
	t.term.SendText("\r")
}

// cmdClearLine clears what's typed at a Command Prompt: End, then
// ctrl+Home, which deletes back to the start of the line. (A lone Esc
// would also clear it, but ConPTY can read Esc and the key after it as
// alt plus that key.)
const cmdClearLine = "\x1b[F\x1b[1;5H"

// cmdCd is the Command Prompt's cd to dir: /d to change drive too, and
// no ~, which cmd doesn't know.
func cmdCd(dir string) string { return "cd /d " + textutil.CmdQuote(dir) }

// cmdShell reports whether tabs run the Windows Command Prompt.
func (m *model) cmdShell() bool { return shellint.IsCmd(m.cfg.Shell) }

// powerShell reports whether tabs run PowerShell.
func (m *model) powerShell() bool { return shellint.Kind(m.cfg.Shell) == "pwsh" }

// quote quotes s for the tabs' shell.
func (m *model) quote(s string) string {
	if m.cmdShell() {
		return textutil.CmdQuote(s)
	}
	if m.powerShell() {
		return textutil.PowerShellQuote(s)
	}
	return textutil.ShellQuote(s)
}

// cdArg quotes dir for cd, writing the home folder as ~.
func (m *model) cdArg(dir string) string {
	if m.powerShell() {
		// Without -LiteralPath, [ ] in a folder's name are a pattern.
		return "-LiteralPath " + textutil.PowerShellQuote(dir)
	}
	for _, home := range []string{m.cfg.Home, m.homeReal} {
		if home == "" {
			continue
		}
		if dir == home {
			return "~"
		}
		if rest, ok := strings.CutPrefix(dir, home+"/"); ok {
			return "~/" + textutil.ShellQuote(rest)
		}
	}
	return textutil.ShellQuote(dir)
}

func (m *model) indexOf(t *tab) int {
	if _, i := m.hostOf(t); i >= 0 {
		return i
	}
	return m.active
}

// resizeAll gives every pane's terminal its size: the pane area, or its
// part of it in a split tab.
func (m *model) resizeAll() {
	for _, h := range m.tabs {
		panes, _ := m.paneLayout(h)
		for _, p := range panes {
			p.t.term.Resize(p.r.w, p.r.h)
		}
	}
}

// actBroadcast turns broadcasting on or off: while it's on, what you type
// and paste goes to every tab with a running shell.
func (m *model) actBroadcast() tea.Cmd {
	m.broadcast = !m.broadcast
	if !m.broadcast {
		m.flash("Broadcast off: typing goes to this tab only", false)
	}
	return nil
}

// clearLines empties the command line of the tab, or of every tab when
// typing goes to all of them, where a shell is at its prompt and can be
// asked to. It reports false, to send esc on as usual, if none could.
// zsh says what's typed: with nothing typed, esc goes to the shell.
func (m *model) clearLines(cur *tab) bool {
	targets := m.keyTargets(cur)
	can := func(t *tab) bool {
		if !t.atPrompt || !strings.Contains(t.caps, "request") {
			return false
		}
		return t.buffer != "" || !strings.Contains(t.caps, "buf")
	}
	any := false
	for _, t := range targets {
		any = any || can(t)
	}
	if !any {
		return false
	}
	for _, t := range targets {
		if !can(t) || !m.request(t, "insert", "") {
			t.term.SendKey(uv.KeyPressEvent(uv.Key{Code: uv.KeyEscape}))
		}
	}
	cur.scroll = 0
	return true
}

// keyTargets are the tabs a key goes to: the current one, or while
// broadcasting, every tab whose shell is running.
func (m *model) keyTargets(cur *tab) []*tab {
	if !m.broadcast {
		return []*tab{cur}
	}
	var out []*tab
	for _, t := range m.allPanes() {
		if !t.exited && t.term != nil {
			out = append(out, t)
		}
	}
	return out
}

// pastePlan is what pasting s into tab t does: the text to paste, and a
// question to ask first ("" for none). With paste-confirm, at a shell
// prompt, a single line loses its trailing newline, so it never runs by
// itself (in a shell without bracketed paste, such as bash 3.2 or cmd,
// the newline is Enter); and several lines, or text a program put on the
// clipboard (OSC 52, perhaps from a file you only looked at), are asked
// about first.
func (m *model) pastePlan(t *tab, s string) (string, string) {
	if !m.cfg.PasteConfirm || !t.atPrompt {
		return s, ""
	}
	trimmed := strings.TrimRight(s, "\r\n")
	lines := strings.Count(trimmed, "\n") + 1
	if lines == 1 {
		s = trimmed
	}
	switch {
	case s == "":
		return "", ""
	case m.fromProgram(s) && lines > 1:
		return s, fmt.Sprintf("Paste the %d lines %s put on the clipboard? %s", lines, m.progClipFrom, pastePreview(s))
	case m.fromProgram(s):
		return s, fmt.Sprintf("Paste what %s put on the clipboard? %s", m.progClipFrom, pastePreview(s))
	case lines > 1:
		return s, fmt.Sprintf("Paste %d lines? Each may run as a command.", lines)
	}
	return s, ""
}

// actClearScrollback forgets the tab's scrollback, as ⌘K does in other
// terminals. At the prompt of a shell that redraws its line on ctrl+L
// (kc's integration says which), the screen is cleared too, and what's
// typed stays; a program that's running keeps its screen.
func (m *model) actClearScrollback() tea.Cmd {
	t := m.cur()
	if t == nil {
		return nil
	}
	t.term.ClearScrollback()
	t.scroll, t.sel, t.selecting = 0, term.Selection{}, false
	if m.search != nil && m.search.tab == t {
		m.search = nil
	}
	switch t.shell {
	case "zsh", "bash", "fish", "pwsh", "powershell":
		if t.atPrompt && !t.running && !t.exited && !t.term.Modes().AltScreen {
			t.term.SendText("\x0c")
		}
	}
	return nil
}
