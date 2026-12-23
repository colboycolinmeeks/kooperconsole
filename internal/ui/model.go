// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package ui is kc's screen: a Bubble Tea program that draws the tab bar,
// the current tab's terminal, the location line and the footer, and routes
// keys and the mouse to kc or to the program in the tab.
package ui

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/colboycolinmeeks/kooperconsole/internal/clipboard"
	"github.com/colboycolinmeeks/kooperconsole/internal/history"
	"github.com/colboycolinmeeks/kooperconsole/internal/layout"
	"github.com/colboycolinmeeks/kooperconsole/internal/places"
	"github.com/colboycolinmeeks/kooperconsole/internal/session"
	"github.com/colboycolinmeeks/kooperconsole/internal/shellint"
	"github.com/colboycolinmeeks/kooperconsole/internal/tasks"
	"github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/textutil"
	"github.com/colboycolinmeeks/kooperconsole/internal/useraction"
	"github.com/colboycolinmeeks/kooperconsole/internal/version"
	"github.com/colboycolinmeeks/kooperconsole/internal/weblink"
)

// Config is everything the UI needs from the command line and the config
// file.
type Config struct {
	Theme       Theme
	ThemeFixed  bool // the theme was given (--theme): a remembered choice doesn't apply
	Shell       string
	Prefix      string // the prefix key, as Bubble Tea names it ("ctrl+]")
	Integration bool
	ScriptsDir  string // where the shell integration scripts are installed
	Dirs        session.Dirs
	Restore     string // pinned, all, none
	// Fresh means another kc is already open: none of the last session's
	// tabs come back (that kc has them), though the theme and logging
	// chosen then still apply. What closes last is what's kept.
	Fresh bool
	// RestoreContent keeps what restored tabs showed: their scrollback
	// comes back above the new shell's prompt.
	RestoreContent bool
	StartDir       string // the folder of the first new tab ("" restores only)
	// StartReuse means StartDir wasn't asked for (it's the folder kc was
	// started in): a restored tab already there is chosen instead.
	StartReuse   bool
	Layout       *layout.Layout // tabs to open at start, after those restored
	Scrollback   int
	CopyOnSelect bool
	// PasteConfirm asks before a paste at a shell prompt that could run
	// something you didn't mean: several lines, or text a program put on
	// the clipboard; and keeps a single pasted line from running by
	// itself (its trailing newline is dropped).
	PasteConfirm bool
	// ClipboardWrite says which programs may set the clipboard (OSC 52):
	// "current" (or ""), only the tab you're looking at while kc has
	// focus; "allow", any tab; "deny", none.
	ClipboardWrite string
	ClockFormat    string // a Go time layout
	HistoryOnUp    bool
	// EscClears means esc at a shell prompt empties the command line.
	EscClears bool
	// ActionReview shows an action's commands, filled in, to run or
	// cancel before it runs.
	ActionReview bool
	NotifyAfter  time.Duration // notify when a command this long finishes unseen; 0 never
	ColourRules  []ColourRule  // colours for tabs by what they run or where they are
	RecordFolder string        // where ctrl+] R puts recordings ("" ~/kc-recordings)
	LogFolder    string        // where tabs are logged when logging is on ("" ~/kc-logs)
	HideMarks    bool          // no ✓/✗ marks beside finished commands
	TermProgram  string
	Env          []string // the environment shells start from

	// Chrome means a window draws the tabs (the GUI): kc's own screen
	// starts with the tab's terminal, and Notify shows desktop
	// notifications instead of passing them to a host terminal.
	Chrome bool
	// NativeWindows means the window draws the menu and the list windows
	// itself (Engine.Menu, Engine.List): View leaves them out.
	NativeWindows bool
	Notify        func(title, text string)
	Home          string

	// Events and Dirty connect each tab's terminal to the program; the app
	// forwards them as messages.
	Events chan term.Event
	Dirty  func()

	// Copy and Paste reach the clipboard; nil means the system's tools
	// (pbcopy, xclip, clip.exe…). The window uses its own clipboard: its
	// Copy returns at once, and its Paste returns ErrPasteLater and gives
	// the text to Engine.Paste once it has it.
	Copy  func(string) error
	Paste func() (string, error)

	// OpenURL opens a web address; nil means with the system's browser.
	OpenURL func(string) error
	// Editor is the command that edits a file; "" means $EDITOR, or else
	// vi (notepad on Windows).
	Editor string

	// ConfigFile is where the settings window saves what's changed;
	// Settings is what that file said at start, as written.
	ConfigFile string
	Settings   map[string]string
	// WindowSettings are the window's own settings now (font, font-size,
	// font-ligatures), shown in the settings window, which changes them
	// through WindowSetting.
	WindowSettings map[string]string
	WindowSetting  func(key, value string)

	// Hooks for tests; nil means the real thing.
	Now     func() time.Time
	Start   func(term.Options) (*term.Term, error)
	History *history.Store
	Places  *places.Store
}

// tab is one tab: its terminal and what kc knows about it.
type tab struct {
	id     string
	name   string // set by you; "" means automatic
	pinned bool
	folder string
	branch string // the git branch of folder
	term   *term.Term
	nonce  string
	dir    string // the tab's private folder ($KC_DIR) for requests

	screenKey string    // the tab's file in the screens folder; "" none yet
	restore   []byte    // text for the shell's Term to show first (term.Options.Restore)
	saved     savedMark // what that file holds

	// From the shell integration.
	shell    string
	caps     string
	atPrompt bool
	buffer   string
	bufCur   int
	scripts  *tasks.Line // what the line being typed could run
	matches  []tasks.Task
	scrSel   int
	scrHide  string // the line for which esc hid the scripts

	// The command running, and the last one to finish.
	cmd      string
	cmdDir   string
	startCmd string // typed at the first prompt (a layout's run)
	notify   bool   // notify when the running command finishes, or each agent turn
	// An agent's turn (Claude Code and the like): whether one is under
	// way, and since when.
	agentBusy  bool
	agentSince time.Time
	// An action running in the tab (ctrl+] a): its lines still to type,
	// and whether one is running now.
	actName  string
	actLines []string
	actTotal int
	actWait  bool
	colour   string    // the colour you gave the tab; "" none
	opened   time.Time // when the shell started
	cmdStart time.Time
	running  bool
	lastCmd  string
	lastExit int
	lastDur  time.Duration

	// Activity, for the tab's icon.
	fg        term.Process
	fgName    string
	status    term.Status
	statusAt  time.Time
	progress  int // -1 none
	attention bool
	badge     int         // 0 none, 1 done, 2 failed
	titles    []time.Time // when the title changed, the last few times
	notes     []time.Time // when its programs' last few notifications were passed on

	scroll    int
	sel       term.Selection
	selecting bool

	exited   bool
	exitCode int

	// group is the tab's panes, when it's split; nil for a tab of one.
	group *paneGroup
}

// closedTab is a tab that can be reopened with ctrl+] u.
type closedTab struct {
	name   string
	pinned bool
	folder string
}

type model struct {
	cfg    Config
	theme  Theme
	width  int
	height int

	tabs   []*tab
	active int
	closed []closedTab
	nextID int

	prefix      bool // the prefix key was pressed; the next key is kc's
	zen         bool
	kitty       bool // the host reports keys unambiguously (kitty protocol)
	list        *listWin
	userActions []useraction.Action // as the actions window last read them
	search      *searchState
	hints       *hintState
	viewer      *textView
	rename      *renameState
	confirm     *confirmState
	drag        *dragState
	broadcast   bool      // keys and pastes go to every tab
	themeOrig   string    // the theme before the theme window opened, while it's open
	colourOrig  *string   // the colour of the tab the tab colour window is on, while it's open
	colourWas   string    // and what it was before
	chosenTheme string    // the theme chosen in the theme window, kept in the session
	logging     bool      // every tab is logged to a file; kept in the session
	menuMiss    string    // a key pressed in the menu that isn't in it
	menuHits    []menuHit // the menu's actions on screen
	marks       []markHit // command marks on screen
	selEdge     int       // -1 or 1 while a selection is dragged above or below the pane
	selX        int       // the mouse column then
	click       clickState

	msg      string
	msgErr   bool
	msgUntil time.Time

	// What a program last put on the clipboard (OSC 52), and from which
	// tab: pasting it at a prompt asks first. A write that comes too soon
	// after the last waits (clipWait) for the next tick, so a program
	// can't run the clipboard tool hundreds of times a second.
	progClip     string
	progClipFrom string
	clipAt       time.Time
	clipWait     *string

	pane     PaneInfo // where the tab's terminal was last drawn
	dragging *divider // the divider between panes being dragged

	// The config file's settings as written, kept up to date by the
	// settings window.
	rawSettings map[string]string

	screens screenSaver // keeps what tabs show, in case kc crashes

	homeReal  string // the home folder with symlinks resolved
	now       time.Time
	animating bool
	focused   bool
	quitting  bool

	// Commands to run after the current update, from code that has no
	// other way to return one (copying over ssh).
	pendingCmds []tea.Cmd
}

// maxClosed is how many closed tabs ctrl+] u can bring back.
const maxClosed = 10

// New makes the UI with the tabs to restore and, if start is set, a new tab
// there.
func New(cfg Config) (tea.Model, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Start == nil {
		cfg.Start = term.Start
	}
	if cfg.Copy == nil {
		cfg.Copy = clipboard.Copy
	}
	if cfg.Paste == nil {
		cfg.Paste = clipboard.Paste
	}
	if cfg.OpenURL == nil {
		cfg.OpenURL = weblink.Open
	}
	if cfg.ClockFormat == "" {
		cfg.ClockFormat = "Mon 2 Jan 15:04"
	}
	m := &model{cfg: cfg, theme: cfg.Theme, width: 80, height: 24, now: cfg.Now(), focused: true}
	m.homeReal = cfg.Home
	m.rawSettings = map[string]string{}
	for k, v := range cfg.Settings {
		m.rawSettings[k] = v
	}
	if r, err := filepath.EvalSymlinks(cfg.Home); err == nil {
		m.homeReal = r
	}
	sess, _ := session.Load(m.sessionPath())
	m.logging = sess.Log
	if th, err := LookupTheme(sess.Theme); err == nil && sess.Theme != "" && !cfg.ThemeFixed {
		m.theme, m.chosenTheme = th, sess.Theme
	}
	var restored []session.Tab
	if !cfg.Fresh {
		restored = session.Restore(sess, cfg.Restore, cfg.Home)
	}
	for _, t := range restored {
		nt, err := m.openRestored(t)
		if err != nil {
			return nil, err
		}
		if ValidTabColour(t.Colour) {
			nt.colour = t.Colour
		}
	}
	if !cfg.RestoreContent && !cfg.Fresh && m.cfg.Dirs.State != "" {
		os.RemoveAll(session.ScreensDir(m.cfg.Dirs.State))
	}
	if cfg.Layout != nil {
		opened, err := m.openLayout(*cfg.Layout)
		if err != nil {
			return nil, err
		}
		if len(opened) > 0 {
			m.active = m.indexOf(opened[0])
		}
	}
	reuse := -1
	if cfg.StartReuse && cfg.Layout == nil {
		for i, t := range m.tabs {
			if t.folder == cfg.StartDir {
				reuse = i
				break
			}
		}
	}
	if reuse >= 0 {
		m.active = reuse
	} else if cfg.StartDir != "" || len(m.tabs) == 0 {
		dir := cfg.StartDir
		if dir == "" {
			dir = cfg.Home
		}
		if _, err := m.openTab(dir, "", false, len(m.tabs)); err != nil {
			return nil, err
		}
	} else if !cfg.Fresh && sess.Active >= 0 && sess.Active < len(m.tabs) {
		m.active = sess.Active
	}
	m.save()
	return m, nil
}

func (m *model) sessionPath() string {
	if m.cfg.Dirs.State == "" {
		return ""
	}
	return filepath.Join(m.cfg.Dirs.State, "session.json")
}

func newSecret() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// paneTop is the screen row where the tab's terminal starts: below the tab
// bar, which zen mode hides and the window draws itself (Chrome).
func (m *model) paneTop() int {
	if m.zen || m.cfg.Chrome {
		return 0
	}
	return 1
}

// locationRow is the screen row of the location line: at the bottom, just
// above the footer. It is -1 in zen mode, which hides it.
func (m *model) locationRow() int {
	if m.zen {
		return -1
	}
	return m.height - 2
}

// paneSize is the size of the tab's terminal: the screen less the tab bar,
// the location line and the footer.
func (m *model) paneSize() (int, int) {
	h := m.height - m.paneTop() - 1
	if !m.zen {
		h-- // the location line
	}
	return max(1, m.width), max(1, h)
}

// openTab starts a shell in dir and puts its tab at index at (moved to keep
// pinned tabs first).
func (m *model) openTab(dir, name string, pinned bool, at int) (*tab, error) {
	return m.openTabRestoring(dir, name, pinned, at, nil)
}

// openTabRestoring is openTab, with text (from an earlier run) for the
// tab's terminal to show above the shell's first prompt.
func (m *model) openTabRestoring(dir, name string, pinned bool, at int, restore []byte) (*tab, error) {
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		dir = m.cfg.Home
	}
	m.nextID++
	t := &tab{
		id:       fmt.Sprintf("%d-%s", m.nextID, newSecret()[:6]),
		name:     name,
		pinned:   pinned,
		folder:   dir,
		nonce:    newSecret(),
		progress: -1,
		restore:  restore,
	}
	if err := m.startShell(t); err != nil {
		return nil, err
	}
	at = max(0, min(at, len(m.tabs)))
	if pinned {
		at = min(at, m.pinnedCount())
	} else {
		at = max(at, m.pinnedCount())
	}
	m.tabs = append(m.tabs[:at], append([]*tab{t}, m.tabs[at:]...)...)
	m.active = at
	return t, nil
}

// startShell starts (or restarts) the tab's shell.
func (m *model) startShell(t *tab) error {
	if m.cfg.Dirs.Cache != "" && t.dir == "" {
		d := filepath.Join(m.cfg.Dirs.Cache, "tabs", t.id)
		if err := os.MkdirAll(d, 0o700); err == nil {
			t.dir = d
		}
	}
	env := append([]string(nil), m.cfg.Env...)
	for _, k := range []string{"TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TERM_SESSION_ID", "ITERM_SESSION_ID",
		"GHOSTTY_RESOURCES_DIR", "GHOSTTY_SHELL_FEATURES", "GHOSTTY_BIN_DIR", "OSC7577_TOKEN", "KC_NONCE", "KC_TAB", "KC_DIR"} {
		env = shellint.Unset(env, k)
	}
	set := func(k, v string) { env = shellint.SetEnv(env, k, v) }
	set("TERM", "xterm-256color")
	set("COLORTERM", "truecolor")
	set("TERM_PROGRAM", m.cfg.TermProgram)
	set("TERM_PROGRAM_VERSION", version.Version)
	set("KC_TAB", t.id)
	set("KC_NONCE", t.nonce)
	if t.dir != "" {
		set("KC_DIR", t.dir)
	}
	set("PWD", t.folder)
	l := shellint.Prepare(m.cfg.Shell, m.cfg.ScriptsDir, m.cfg.Integration, env)
	w, h := m.paneSize()
	tm, err := m.cfg.Start(term.Options{
		ID: t.id, Argv: l.Argv, Arg0: l.Arg0, Dir: t.folder, Env: l.Env,
		Cols: w, Rows: h, Nonce: t.nonce, Scrollback: m.cfg.Scrollback,
		Events: m.cfg.Events, Dirty: m.cfg.Dirty, Restore: t.restore,
	})
	t.restore = nil
	if err != nil {
		return fmt.Errorf("starting %s: %w", m.cfg.Shell, err)
	}
	t.opened = m.now
	t.term = tm
	t.exited = false
	t.shell, t.caps, t.atPrompt, t.running = "", "", false, false
	if m.logging {
		if err := m.startLog(t); err != nil {
			m.flash("Couldn't log this tab: "+err.Error(), true)
		}
	}
	return nil
}

// cur is the pane with the keyboard: the current tab, or the pane of it
// that has the keyboard when it's split.
func (m *model) cur() *tab {
	h := m.host()
	if h != nil && h.group != nil {
		return h.group.focus
	}
	return h
}

// tabByID is the pane with id, and the index of its tab.
func (m *model) tabByID(id string) (*tab, int) {
	for i, h := range m.tabs {
		for _, t := range panesOf(h) {
			if t.id == id {
				return t, i
			}
		}
	}
	return nil, -1
}

func (m *model) pinnedCount() int {
	n := 0
	for _, t := range m.tabs {
		if t.pinned {
			n++
		}
	}
	return n
}

// save writes the session: every tab's name, pin and folder.
func (m *model) save() {
	p := m.sessionPath()
	if p == "" {
		return
	}
	f := session.File{Active: m.active, Theme: m.chosenTheme, Log: m.logging}
	for _, t := range m.tabs {
		f.Tabs = append(f.Tabs, session.Tab{Name: t.name, Pinned: t.pinned, Folder: t.folder, Colour: t.colour, Screen: t.screenKey,
			Panes: savedPanes(t)})
	}
	_ = session.Save(p, f)
}

// selectTab makes tab i current, clearing its badges.
func (m *model) selectTab(i int) {
	if i < 0 || i >= len(m.tabs) {
		return
	}
	if i != m.active {
		if t := m.cur(); t != nil {
			t.term.Focus(false)
		}
	}
	m.active = i
	m.search, m.hints = nil, nil
	t := m.cur()
	t.attention, t.badge = false, 0
	m.tabs[i].attention, m.tabs[i].badge = false, 0
	t.term.Focus(true)
	m.prefix = false
	m.save()
}

// closeTab closes tab i. Pinned tabs are refused unless force.
func (m *model) closeTab(i int, force bool) tea.Cmd {
	if i < 0 || i >= len(m.tabs) {
		return nil
	}
	t := m.tabs[i]
	if t.pinned && !force {
		m.flash("This tab is pinned: ctrl+] p unpins it first", true)
		return nil
	}
	for _, p := range panesOf(t) {
		m.endPane(p)
	}
	m.closed = append(m.closed, closedTab{name: t.name, pinned: t.pinned, folder: t.folder})
	if len(m.closed) > maxClosed {
		m.closed = m.closed[len(m.closed)-maxClosed:]
	}
	m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
	if len(m.tabs) == 0 {
		m.quitting = true
		m.save()
		return tea.Quit
	}
	if m.active > i || m.active >= len(m.tabs) {
		m.active--
	}
	m.selectTab(max(0, m.active))
	return nil
}

// reopen brings back the last closed tab.
func (m *model) reopen() {
	if len(m.closed) == 0 {
		m.flash("No closed tabs to reopen", true)
		return
	}
	c := m.closed[len(m.closed)-1]
	m.closed = m.closed[:len(m.closed)-1]
	if _, err := m.openTab(c.folder, c.name, c.pinned, m.active+1); err != nil {
		m.flash(err.Error(), true)
		return
	}
	m.save()
}

// moveTab moves the current tab by d places, within its group: pinned tabs
// stay before the others.
func (m *model) moveTab(d int) {
	i := m.active
	j := i + d
	if j < 0 || j >= len(m.tabs) || m.tabs[j].pinned != m.tabs[i].pinned {
		return
	}
	m.tabs[i], m.tabs[j] = m.tabs[j], m.tabs[i]
	m.active = j
	m.save()
}

// moveTabTo moves tab i to index j (mouse drag), within its group.
func (m *model) moveTabTo(i, j int) {
	if i == j || i < 0 || j < 0 || i >= len(m.tabs) || j >= len(m.tabs) || m.tabs[j].pinned != m.tabs[i].pinned {
		return
	}
	t := m.tabs[i]
	m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
	m.tabs = append(m.tabs[:j], append([]*tab{t}, m.tabs[j:]...)...)
	if m.active == i {
		m.active = j
	}
	m.save()
}

// togglePin pins or unpins the current tab, moving it to the end of the
// pinned tabs or the start of the others.
func (m *model) togglePin() {
	t := m.host()
	if t == nil {
		return
	}
	i := m.active
	m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
	t.pinned = !t.pinned
	at := m.pinnedCount()
	m.tabs = append(m.tabs[:at], append([]*tab{t}, m.tabs[at:]...)...)
	m.active = at
	if t.pinned {
		m.flash("Pinned: it can't be closed until unpinned, and comes back when kc starts", false)
	} else {
		m.flash("Unpinned", false)
	}
	m.save()
}

func (m *model) flash(s string, isErr bool) {
	m.msg, m.msgErr = s, isErr
	m.msgUntil = m.now.Add(4 * time.Second)
	if isErr {
		m.msgUntil = m.now.Add(6 * time.Second)
	}
}

// tabLabel is the tab's name as shown: yours, else the program's title,
// else the program running, else the folder.
func (m *model) tabLabel(t *tab) string {
	if t.name != "" {
		return t.name
	}
	if title := strings.TrimSpace(textutil.OneLine(t.term.Title())); title != "" && !looksLikeShellTitle(title) {
		return stripSpinner(title)
	}
	if t.fgName != "" && !t.atPrompt && !m.isShellName(t.fgName) {
		return t.fgName
	}
	return m.folderLabel(t.folder)
}

// tilde writes a path with the home folder as ~, whether the path reached
// home through a symlink or not.
func (m *model) tilde(path string) string {
	if s := places.Tilde(path, m.cfg.Home); s != path || m.homeReal == m.cfg.Home {
		return s
	}
	return places.Tilde(path, m.homeReal)
}

func (m *model) folderLabel(dir string) string {
	if dir == m.cfg.Home || dir == m.homeReal {
		return "~"
	}
	if b := filepath.Base(dir); b != "" && b != "." {
		return b
	}
	return dir
}

func (m *model) isShellName(name string) bool {
	return name == filepath.Base(m.cfg.Shell) || shellint.Kind(name) != "" || name == "sh" || name == "login"
}

// looksLikeShellTitle reports whether a title is the kind shells set
// (user@host:~/dir), which says less than the folder name.
func looksLikeShellTitle(s string) bool {
	return strings.Contains(s, "@") && strings.Contains(s, ":") || strings.HasPrefix(s, "~") || strings.HasPrefix(s, "/")
}

// spinnerRunes are the characters programs animate in their title while
// they work; kc shows its own spinner instead.
const spinnerRunes = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏⣾⣽⣻⢿⡿⣟⣯⣷·✢✳✶✻✽*◐◓◑◒|/-\\"

func stripSpinner(s string) string {
	r := []rune(s)
	if len(r) > 2 && strings.ContainsRune(spinnerRunes, r[0]) && r[1] == ' ' {
		return string(r[2:])
	}
	return s
}

// handleEvent applies something that happened in a tab.
func (m *model) handleEvent(ev term.Event) tea.Cmd {
	t, _ := m.tabByID(ev.Tab)
	if t == nil {
		return nil
	}
	isCur := t == m.cur()
	switch ev.Kind {
	case term.EvTitle:
		t.titles = append(t.titles, ev.At)
		if len(t.titles) > 8 {
			t.titles = t.titles[len(t.titles)-8:]
		}
	case term.EvBell:
		if !isCur || !m.focused {
			t.attention = true
		}
	case term.EvNotify:
		if !isCur || !m.focused {
			t.attention = true
		}
		if !t.mayNotify(ev.At) {
			return nil
		}
		return m.passNotification(t, ev)
	case term.EvProgress:
		if ev.Code == 0 {
			t.progress = -1
		} else {
			t.progress = ev.Value
			if ev.Code == 3 {
				t.progress = 0
			}
		}
	case term.EvStatus:
		prev := t.status.State
		t.status, t.statusAt = ev.Status, ev.At
		if ev.Status.State == "clear" {
			t.status = term.Status{}
		}
		if !isCur || !m.focused {
			switch ev.Status.State {
			case "blocked":
				t.attention = true
			case "done", "idle":
				if prev == "working" {
					t.badge = 1
				}
			case "error":
				t.badge = 2
			}
		}
	case term.EvHello:
		t.shell, t.caps = ev.Text, ev.Title
		m.typeStartCmdAtPrompt(t)
	case term.EvCwd:
		if ev.Text != t.folder {
			t.folder = ev.Text
			t.branch = places.GitBranch(t.folder)
			if m.cfg.Places != nil {
				m.cfg.Places.Visit(ev.Text, ev.At)
				_ = m.cfg.Places.Save()
			}
			m.save()
		}
	case term.EvPrompt:
		// Where the shell reports the line being edited, that report
		// says its line editor is ready; before then, typing would echo.
		t.atPrompt = true
		m.typeStartCmdAtPrompt(t)
		t.buffer, t.scripts, t.matches = "", nil, nil
		if !strings.Contains(t.caps, "buf") {
			m.nextActionLine(t)
		}
	case term.EvCommand:
		t.atPrompt, t.running = false, true
		t.cmd, t.cmdStart, t.cmdDir = ev.Text, ev.At, t.folder
		t.buffer, t.scripts, t.matches = "", nil, nil
	case term.EvDone:
		if !t.running {
			break
		}
		t.running = false
		m.actionLineDone(t, ev.Code)
		// Every command has its own time; "last:" shows only those that go
		// into history.
		dur := ev.At.Sub(t.cmdStart)
		if history.Recordable(t.cmd) {
			t.lastCmd, t.lastExit, t.lastDur = t.cmd, ev.Code, dur
		}
		if m.cfg.History != nil {
			_ = m.cfg.History.Add(history.Entry{Cmd: t.cmd, Dir: t.cmdDir, Exit: ev.Code,
				Start: t.cmdStart, Ms: dur.Milliseconds(), Tab: t.id})
		}
		failed := ev.Code != 0 && ev.Code != 130
		unseen := !isCur || !m.focused
		if unseen && dur >= 10*time.Second || t.notify {
			t.badge = 1
			if failed {
				t.badge = 2
			}
		}
		// An agent's turns were notified as they ended: its exit only
		// matters if you're elsewhere.
		agent := t.agentSince != time.Time{}
		t.agentBusy, t.agentSince = false, time.Time{}
		if t.notify && agent && !unseen {
			t.notify = false
		}
		if t.notify || unseen && m.cfg.NotifyAfter > 0 && dur >= m.cfg.NotifyAfter {
			t.notify = false
			return m.finishedNotification(t, ev.Code, failed, dur)
		}
	case term.EvBuffer:
		if t.atPrompt {
			m.typeStartCmd(t)
		}
		t.buffer, t.bufCur = ev.Text, ev.Value
		if t.atPrompt {
			m.nextActionLine(t)
		}
		m.updateScripts(t)
	case term.EvTyped:
		// Only what's typed: unlike EvBuffer, it doesn't say that the
		// shell's line editor is ready.
		if t.atPrompt {
			t.buffer, t.bufCur = ev.Text, ev.Value
			m.updateScripts(t)
		}
	case term.EvClipboard:
		m.programCopy(t, ev.Text, isCur)
	case term.EvExit:
		return m.tabExited(t, ev.Code)
	}
	return nil
}

// tabExited handles a shell that exited: a pinned tab stays, ready to
// restart; any other closes.
func (m *model) tabExited(t *tab, code int) tea.Cmd {
	t.exited, t.exitCode = true, code
	t.running, t.atPrompt = false, false
	m.endAction(t)
	m.stopRecording(t)
	m.stopLog(t)
	if t.group != nil {
		return m.closePane(t, true) // a pane of a split tab: what's beside it takes its place
	}
	if !t.pinned {
		_, i := m.tabByID(t.id)
		return m.closeTab(i, true)
	}
	t.term.Feed([]byte(fmt.Sprintf("\r\n\x1b[7m[ exited %d — enter starts a new shell in %s, ctrl+] p then x closes ]\x1b[m",
		code, m.tilde(t.folder))))
	return nil
}

// restart starts a new shell in a pinned tab whose shell exited.
func (m *model) restart(t *tab) {
	old := t.term
	if err := m.startShell(t); err != nil {
		m.flash(err.Error(), true)
		return
	}
	old.Close()
}

// updateScripts works out the scripts the line being typed could run.
func (m *model) updateScripts(t *tab) {
	t.scripts, t.matches = nil, nil
	if t.buffer == "" || t.buffer == t.scrHide || t.bufCur != len([]rune(t.buffer)) {
		return
	}
	if l, ok := tasks.ForLine(t.buffer, t.folder); ok {
		if ms := l.Matching(); len(ms) > 0 {
			t.scripts, t.matches = &l, ms
			if t.scrSel >= len(ms) {
				t.scrSel = 0
			}
			return
		}
	}
	t.scrSel = 0
}

// finishedNotification tells you a command finished, after dur: a desktop
// notification through the host terminal, and a message if the tab isn't
// the one you're looking at.
func (m *model) finishedNotification(t *tab, code int, failed bool, dur time.Duration) tea.Cmd {
	what := "Finished"
	if failed {
		what = fmt.Sprintf("Failed (exit status %d)", code)
	}
	text := textutil.OneLine(t.cmd) + " · " + shortDuration(dur)
	if t != m.cur() {
		m.flash(what+" in "+m.tabLabel(t)+": "+text, failed)
	}
	if m.cfg.Notify != nil {
		return m.passNotification(t, term.Event{Title: what, Text: text})
	}
	return tea.Batch(tea.Raw("\a"), m.passNotification(t, term.Event{Title: what, Text: text}))
}

// The programs in a tab may show maxNotes notifications in any notesFor.
const (
	maxNotes = 5
	notesFor = 10 * time.Second
)

// mayNotify reports whether a notification a program in the tab sent at
// now may be passed on, and counts it if so. The rest only mark the tab:
// output alone (a file you cat) can ask for any number of them. kc's own
// notifications don't count, so a program can't use up their room.
func (t *tab) mayNotify(now time.Time) bool {
	if len(t.notes) >= maxNotes {
		if now.Sub(t.notes[0]) < notesFor {
			return false
		}
		t.notes = t.notes[1:]
	}
	t.notes = append(t.notes, now)
	return true
}

// passNotification sends a desktop notification, a program's or kc's own,
// on to the host terminal, naming the tab, so Ghostty still shows it.
func (m *model) passNotification(t *tab, ev term.Event) tea.Cmd {
	title := "kc · " + m.tabLabel(t)
	if ev.Title != "" {
		title += ": " + ev.Title
	}
	if m.cfg.Notify != nil {
		m.cfg.Notify(title, textutil.OneLine(ev.Text))
		return nil
	}
	clean := func(s string) string {
		return strings.NewReplacer(";", ",", "\a", "", "\x1b", "").Replace(textutil.OneLine(s))
	}
	return tea.Raw("\x1b]777;notify;" + clean(title) + ";" + clean(ev.Text) + "\a")
}

// copyText puts text on the clipboard, through the terminal (OSC 52) when
// kc runs over ssh or there's no clipboard tool.
func (m *model) copyText(s string) error {
	err := m.cfg.Copy(s)
	if errors.Is(err, clipboard.ErrRemote) || errors.Is(err, clipboard.ErrUnavailable) {
		m.pendingCmds = append(m.pendingCmds, tea.SetClipboard(s))
		return nil
	}
	return err
}

// Shutdown closes every tab's shell (SIGHUP, as when a terminal window
// closes) and removes the tabs' private folders. The app calls it after the
// program ends.
func Shutdown(mod tea.Model) {
	m, ok := mod.(*model)
	if !ok {
		return
	}
	m.screens.stop()
	m.saveScreens()
	m.save()
	for _, t := range m.allPanes() {
		m.endPane(t)
	}
}

// readStatusFiles picks up `kc status` reports left in a tab's folder by a
// program that had no terminal to write to.
func (m *model) readStatusFiles() {
	for _, t := range m.allPanes() {
		if t.dir == "" {
			continue
		}
		p := filepath.Join(t.dir, "status")
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		os.Remove(p)
		state, msg, _ := strings.Cut(string(b), "\n")
		m.handleEvent(term.Event{Tab: t.id, Kind: term.EvStatus, At: m.now,
			Status: term.Status{State: state, Message: msg, Progress: -1}})
	}
}
