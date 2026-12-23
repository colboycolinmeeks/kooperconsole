// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package app is the kc command: its flags, the config file, the
// subcommands, and starting the UI.
package app

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"

	"github.com/colboycolinmeeks/kooperconsole/internal/clipboard"
	"github.com/colboycolinmeeks/kooperconsole/internal/config"
	"github.com/colboycolinmeeks/kooperconsole/internal/gui"
	"github.com/colboycolinmeeks/kooperconsole/internal/history"
	"github.com/colboycolinmeeks/kooperconsole/internal/layout"
	"github.com/colboycolinmeeks/kooperconsole/internal/places"
	"github.com/colboycolinmeeks/kooperconsole/internal/session"
	"github.com/colboycolinmeeks/kooperconsole/internal/shellint"
	kterm "github.com/colboycolinmeeks/kooperconsole/internal/term"
	"github.com/colboycolinmeeks/kooperconsole/internal/ui"
	"github.com/colboycolinmeeks/kooperconsole/internal/version"
)

// Exit codes.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

// Run is the whole program apart from the process exit, so tests can call
// it with their own arguments and output. It returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "--release-notes", "-release-notes": // used by the Makefile
			v := ""
			if len(args) > 1 {
				v = args[1]
			}
			notes, err := version.ReleaseNotesMarkdown(v)
			if err != nil {
				fmt.Fprintln(stderr, "kc:", err)
				return exitError
			}
			fmt.Fprint(stdout, notes)
			return exitOK
		case "--changelog", "-changelog":
			fmt.Fprint(stdout, version.ChangelogMarkdown())
			return exitOK
		case "status":
			return runStatus(args[1:], os.Stdin, stderr)
		case "hook":
			if len(args) != 2 || args[1] != "claude" {
				fmt.Fprintln(stderr, "kc: usage: kc hook claude")
				return exitUsage
			}
			fmt.Fprint(stdout, claudeHooks)
			return exitOK
		case "integration":
			if len(args) != 2 {
				fmt.Fprintln(stderr, "kc: usage: kc integration zsh|bash|fish|pwsh")
				return exitUsage
			}
			s, err := shellint.Script(args[1])
			if err != nil {
				fmt.Fprintln(stderr, "kc:", err)
				return exitUsage
			}
			fmt.Fprint(stdout, s)
			return exitOK
		}
	}

	dirs, err := session.DefaultDirs()
	if err != nil {
		fmt.Fprintln(stderr, "kc:", err)
		return exitError
	}
	configPath := filepath.Join(dirs.Config, "config")

	fs, o := newFlagSet(stderr)
	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(stderr, "Run 'kc --help' for usage.")
		return exitUsage
	}
	switch {
	case *o.showHelp:
		printHelp(stdout, configPath)
		return exitOK
	case *o.showVersion:
		fmt.Fprintln(stdout, strings.Join(version.Report(false), "\n"))
		return exitOK
	case *o.ghostty:
		fmt.Fprint(stdout, ghosttyText)
		return exitOK
	}
	if fs.NArg() > 1 {
		fmt.Fprintf(stderr, "kc: give one folder, not %d (run 'kc --help' for usage)\n", fs.NArg())
		return exitUsage
	}

	conf, err := config.Read(configPath)
	if err != nil {
		fmt.Fprintln(stderr, "kc:", err)
		return exitUsage
	}
	pick := func(flagVal, key, env, def string) string {
		switch {
		case flagVal != "":
			return flagVal
		case conf[key] != "":
			return conf[key]
		case env != "" && os.Getenv(env) != "":
			return os.Getenv(env)
		}
		return def
	}
	cfg := ui.Config{
		Prefix:         pick(*o.prefix, "prefix", "", "ctrl+]"),
		Restore:        pick(*o.restore, "restore", "", "all"),
		Integration:    !*o.noIntegration && config.Bool(conf, "integration", true),
		CopyOnSelect:   config.Bool(conf, "copy-on-select", true),
		PasteConfirm:   config.Bool(conf, "paste-confirm", true),
		ClipboardWrite: pick("", "clipboard-write", "", "current"),
		RestoreContent: config.Bool(conf, "restore-content", true),
		HistoryOnUp:    config.Bool(conf, "history-on-up", false),
		EscClears:      config.Bool(conf, "esc-clears", true),
		ActionReview:   config.Bool(conf, "action-review", true),
		ClockFormat:    config.ClockLayout(conf["clock-format"]),
		RecordFolder:   conf["record-folder"],
		LogFolder:      conf["log-folder"],
		Editor:         conf["editor"],
		HideMarks:      !config.Bool(conf, "command-marks", true),
		TermProgram:    pick("", "term-program", "", "kc"),
		Dirs:           dirs,
		Env:            os.Environ(),
		ConfigFile:     configPath,
		Settings:       conf,
	}
	cfg.Theme, err = ui.LookupTheme(pick(*o.theme, "theme", "KC_THEME", ui.DefaultTheme))
	cfg.ThemeFixed = *o.theme != ""
	if err != nil {
		fmt.Fprintln(stderr, "kc:", err)
		return exitUsage
	}
	if _, ok := ui.ParseKey(cfg.Prefix); !ok {
		fmt.Fprintf(stderr, "kc: --prefix %q isn't a key kc knows (try ctrl+], ctrl+a, ctrl+space)\n", cfg.Prefix)
		return exitUsage
	}
	switch cfg.Restore {
	case "pinned", "all", "none":
	default:
		fmt.Fprintf(stderr, "kc: --restore must be pinned, all or none, not %q\n", cfg.Restore)
		return exitUsage
	}
	if !slices.Contains(ui.ClipboardWriteModes, cfg.ClipboardWrite) {
		fmt.Fprintf(stderr, "kc: clipboard-write must be current, allow or deny, not %q\n", cfg.ClipboardWrite)
		return exitUsage
	}
	if v := conf["scrollback"]; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			fmt.Fprintf(stderr, "kc: scrollback must be a number of lines, not %q\n", v)
			return exitUsage
		}
		cfg.Scrollback = n
	}
	rules := conf["tab-colours"]
	if rules == "" {
		rules = conf["tab-colors"]
	}
	if cfg.ColourRules, err = ui.ParseColourRules(rules); err != nil {
		fmt.Fprintln(stderr, "kc:", err)
		return exitUsage
	}
	if v := conf["notify-after"]; v != "" {
		n, err := strconv.Atoi(strings.TrimSuffix(v, "s"))
		if err != nil || n < 0 {
			fmt.Fprintf(stderr, "kc: notify-after must be a number of seconds, not %q\n", v)
			return exitUsage
		}
		cfg.NotifyAfter = time.Duration(n) * time.Second
	}
	cfg.Shell = pick(*o.shell, "shell", "SHELL", defaultShell())
	if !filepath.IsAbs(cfg.Shell) {
		if p, err := lookPath(cfg.Shell); err == nil {
			cfg.Shell = p
		}
	}
	if st, err := os.Stat(cfg.Shell); err != nil || st.IsDir() {
		fmt.Fprintf(stderr, "kc: no shell at %s\n", cfg.Shell)
		return exitError
	}
	cfg.Home, _ = os.UserHomeDir()
	if name := pick(*o.layout, "layout", "", ""); name != "" {
		l, err := layout.Load(layout.Dir(dirs), name)
		if err != nil {
			fmt.Fprintln(stderr, "kc:", err)
			return exitUsage
		}
		for _, t := range l.Tabs {
			if !ui.ValidTabColour(t.Colour) {
				fmt.Fprintf(stderr, "kc: layout %s: %q isn't a tab colour (have: %s)\n", name, t.Colour, strings.Join(ui.TabColourNames(), ", "))
				return exitUsage
			}
		}
		cfg.Layout = &l
	}
	if fs.NArg() == 1 {
		dir, err := filepath.Abs(places.Expand(fs.Arg(0), cfg.Home))
		if err == nil {
			if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
				err = fmt.Errorf("%s is not a folder", fs.Arg(0))
			}
		}
		if err != nil {
			fmt.Fprintln(stderr, "kc:", err)
			return exitError
		}
		cfg.StartDir = dir
	} else if wd, err := os.Getwd(); err == nil && cfg.Layout == nil {
		// With a layout, its tabs are the new ones.
		cfg.StartDir = wd
		cfg.StartReuse = true
	}
	window, err := chooseWindow(*o.tui, *o.gui, pick("", "ui", "KC_UI", "auto"))
	if err != nil {
		fmt.Fprintln(stderr, "kc:", err)
		return exitUsage
	}
	var gopt gui.Options
	if window {
		gopt.Font = conf["font"]
		gopt.Ligatures = config.Bool(conf, "font-ligatures", true)
		cfg.WindowSettings = map[string]string{"font": conf["font"], "font-size": cmp.Or(conf["font-size"], "13"),
			"font-ligatures": strconv.FormatBool(gopt.Ligatures)}
		if v := conf["font-size"]; v != "" {
			n, err := strconv.ParseFloat(v, 32)
			if err != nil || n < 6 || n > 72 {
				fmt.Fprintf(stderr, "kc: font-size must be a size in points, 6 to 72, not %q\n", v)
				return exitUsage
			}
			gopt.FontSize = float32(n)
		}
		if cfg.StartDir == "/" && fs.NArg() == 0 {
			// Opened from the Finder or a launcher: just the tabs from
			// last time, or one in home if there are none.
			cfg.StartDir = ""
		}
		if os.Getenv("LANG") == "" && os.Getenv("LC_ALL") == "" && os.Getenv("LC_CTYPE") == "" {
			// Apps opened from the Finder get no locale: shells then
			// mangle anything that isn't ASCII.
			cfg.Env = append(cfg.Env, "LANG=en_US.UTF-8")
		}
		// Started from a terminal: the window goes its own way, and the
		// terminal gets its prompt back.
		if term.IsTerminal(os.Stdin.Fd()) && os.Getenv("KC_FOREGROUND") == "" {
			if err := detach(filepath.Join(dirs.State, "window.log")); err != nil {
				fmt.Fprintln(stderr, "kc: opening the window:", err)
				return exitError
			}
			return exitOK
		}
	} else if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		fmt.Fprintln(stderr, "kc: kc --tui runs in a terminal (stdin and stdout must be one)")
		return exitError
	}

	// Another kc already open has the last session's tabs: this one
	// starts afresh. Taken here, after detaching, so it's the window's
	// process that holds it.
	cfg.Fresh = !session.MarkRunning(dirs.State)

	if cfg.Integration {
		dir, err := shellint.Install(filepath.Join(dirs.Cache, "integration-"+version.Version))
		if err != nil {
			fmt.Fprintln(stderr, "kc: shell integration is off:", err)
			cfg.Integration = false
		}
		cfg.ScriptsDir = dir
	}
	histPath := filepath.Join(dirs.State, "history.jsonl")
	_, statErr := os.Stat(histPath)
	cfg.History, err = history.Open(histPath)
	if err != nil {
		fmt.Fprintln(stderr, "kc: history:", err)
	}
	if errors.Is(statErr, os.ErrNotExist) {
		importShellHistory(cfg.History, cfg.Shell, cfg.Home)
	}
	cfg.Places, err = places.Open(filepath.Join(dirs.State, "places.json"))
	if err != nil {
		fmt.Fprintln(stderr, "kc: places:", err)
	}

	if window {
		releaseConsole()
		if err := gui.Run(cfg, gopt); err != nil {
			fmt.Fprintln(stderr, "kc:", err)
			return exitError
		}
		return exitOK
	}

	events := make(chan kterm.Event, 1024)
	dirty := make(chan struct{}, 1)
	cfg.Events = events
	cfg.Dirty = func() {
		select {
		case dirty <- struct{}{}:
		default:
		}
	}
	model, err := ui.New(cfg)
	if err != nil {
		fmt.Fprintln(stderr, "kc:", err)
		return exitError
	}
	p := tea.NewProgram(model)
	go func() {
		for ev := range events {
			p.Send(ui.EventMsg(ev))
		}
	}()
	go func() {
		for range dirty {
			p.Send(ui.RedrawMsg{})
			time.Sleep(time.Second / 60)
		}
	}()
	final, err := p.Run()
	ui.Shutdown(final)
	if err != nil {
		fmt.Fprintln(stderr, "kc:", err)
		return exitError
	}
	return exitOK
}

// options are where the flags' values go.
type options struct {
	theme, shell, prefix, restore *string
	layout                        *string
	noIntegration, ghostty        *bool
	tui, gui                      *bool
	showVersion, showHelp         *bool
}

// newFlagSet defines kc's flags. Every one must be in helpText;
// TestHelpDocumentsEveryFlag checks.
func newFlagSet(stderr io.Writer) (*flag.FlagSet, options) {
	fs := flag.NewFlagSet("kc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {}
	o := options{
		theme:         fs.String("theme", "", "colour theme"),
		shell:         fs.String("shell", "", "shell for new tabs"),
		prefix:        fs.String("prefix", "", "the prefix key"),
		restore:       fs.String("restore", "", "tabs to reopen"),
		layout:        fs.String("layout", "", "a layout's tabs to open"),
		noIntegration: fs.Bool("no-integration", false, "don't load shell integration"),
		tui:           fs.Bool("tui", false, "run in this terminal"),
		gui:           fs.Bool("gui", false, "open a window"),
		ghostty:       fs.Bool("setup-ghostty", false, "print the Ghostty setting"),
		showVersion:   fs.Bool("version", false, "print the version"),
		showHelp:      fs.Bool("help", false, "show the help"),
	}
	fs.BoolVar(o.showVersion, "v", false, "short for --version")
	fs.BoolVar(o.showHelp, "h", false, "short for --help")
	return fs, o
}

func lookPath(name string) (string, error) {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", os.ErrNotExist
}

// importShellHistory fills a new kc history from the shell's own, the
// first time kc runs.
func importShellHistory(h *history.Store, shell, home string) {
	kind := shellint.Kind(shell)
	histFile := os.Getenv("HISTFILE")
	if kind == "pwsh" {
		histFile = "" // it's another shell's
	}
	path := history.ShellHistoryFile(kind, home, histFile)
	if path == "" {
		return
	}
	entries, err := history.ReadShellHistory(path, kind)
	if err != nil || len(entries) == 0 {
		return
	}
	if len(entries) > history.Keep {
		entries = entries[len(entries)-history.Keep:]
	}
	_ = h.Import(entries)
}

// runStatus is `kc status STATE [MESSAGE]`: it tells kc the state of the
// tab it runs in, through the tab's terminal, or through the tab's folder
// when there is no terminal (a hook started without one).
func runStatus(args []string, stdin io.Reader, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "kc: usage: kc status working|attention|idle|done|failed|clear [MESSAGE]")
		return exitUsage
	}
	state := map[string]string{"working": "working", "busy": "working", "attention": "blocked", "blocked": "blocked",
		"waiting": "blocked", "idle": "idle", "done": "done", "failed": "error", "error": "error", "clear": "clear"}[args[0]]
	if state == "" {
		fmt.Fprintf(stderr, "kc: unknown state %q: use working, attention, idle, done, failed or clear\n", args[0])
		return exitUsage
	}
	nonce := os.Getenv("KC_NONCE")
	if nonce == "" {
		return exitOK // not in kc: nothing to do, and no error for hooks
	}
	msg := strings.Join(args[1:], " ")
	if msg == "" {
		msg = messageFromHookInput(stdin)
	}
	seq := fmt.Sprintf("\x1b]%d;%s;status;%s;%s\a", kterm.KcOSC, nonce, state,
		base64.StdEncoding.EncodeToString([]byte(msg)))
	if tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil {
		_, werr := tty.WriteString(seq)
		tty.Close()
		if werr == nil {
			return exitOK
		}
	}
	if dir := os.Getenv("KC_DIR"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, "status"), []byte(state+"\n"+msg), 0o600)
	}
	return exitOK
}

// messageFromHookInput reads the JSON a Claude Code hook gets on stdin and
// returns its "message", if stdin is a pipe that has one.
func messageFromHookInput(stdin io.Reader) string {
	f, ok := stdin.(*os.File)
	if !ok || f == nil {
		return ""
	}
	if st, err := f.Stat(); err != nil || st.Mode()&os.ModeCharDevice != 0 {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, 1<<20))
	if err != nil {
		return ""
	}
	var in struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(b, &in) != nil {
		return ""
	}
	return in.Message
}

// chooseWindow decides between the window and the terminal: the flags,
// then the ui setting (auto, gui or tui). auto opens a window when this
// kc has one and there's a screen to put it on (not over ssh).
func chooseWindow(tui, wantGUI bool, setting string) (bool, error) {
	switch {
	case tui && wantGUI:
		return false, errors.New("--tui and --gui: pick one")
	case tui:
		return false, nil
	case wantGUI:
		setting = "gui"
	}
	switch strings.ToLower(setting) {
	case "tui", "terminal":
		return false, nil
	case "gui", "window":
		if !gui.Available {
			return false, errors.New("this kc was built without its window: run kc --tui")
		}
		return true, nil
	case "auto", "":
		return gui.Available && !clipboard.Remote() && hasScreen(), nil
	}
	return false, fmt.Errorf("ui must be auto, gui or tui, not %q", setting)
}

// hasScreen reports whether a window can be opened here.
func hasScreen() bool {
	switch runtime.GOOS {
	case "darwin", "windows":
		return true
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

// defaultShell is the shell when $SHELL isn't set (as for an app opened
// from the Finder or a desktop launcher): your login shell, as the system
// has it, else the system's usual one.
func defaultShell() string {
	switch runtime.GOOS {
	case "windows":
		// The Command Prompt, as Windows itself has it.
		if c := os.Getenv("COMSPEC"); c != "" {
			return c
		}
		if p, err := exec.LookPath("cmd.exe"); err == nil {
			return p
		}
		if p, err := exec.LookPath("pwsh.exe"); err == nil {
			return p
		}
		if p, err := exec.LookPath("powershell.exe"); err == nil {
			return p
		}
		return "cmd.exe"
	}
	if sh := loginShell(); sh != "" {
		return sh
	}
	if runtime.GOOS == "darwin" {
		return "/bin/zsh"
	}
	return "/bin/sh"
}

// loginShell is the current user's login shell from the user database:
// dscl on macOS, /etc/passwd (or getent, for network accounts) elsewhere.
func loginShell() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	var line string
	switch runtime.GOOS {
	case "windows":
		return ""
	case "darwin":
		out, err := exec.Command("dscl", ".", "-read", "/Users/"+u.Username, "UserShell").Output()
		if err != nil {
			return ""
		}
		_, line, _ = strings.Cut(strings.TrimSpace(string(out)), ":")
		line = strings.TrimSpace(line)
	default:
		out, err := exec.Command("getent", "passwd", u.Username).Output()
		if err != nil {
			out, _ = os.ReadFile("/etc/passwd")
		}
		line = passwdShell(string(out), u.Username)
	}
	if st, err := os.Stat(line); err != nil || st.IsDir() || !filepath.IsAbs(line) {
		return ""
	}
	return line
}

// passwdShell finds name's shell (the seventh field) in passwd lines.
func passwdShell(passwd, name string) string {
	for _, l := range strings.Split(passwd, "\n") {
		f := strings.Split(strings.TrimSpace(l), ":")
		if len(f) >= 7 && f[0] == name {
			return f[6]
		}
	}
	return ""
}
