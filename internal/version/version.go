// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package version holds the release number, the release notes shown under
// "What's new", and the build information printed by `kc --version`.
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

// Version is the Kooper Console release number (semantic versioning).
// Bump it, and add an entry at the top of Releases, for every release. The
// Makefile reads it from this file.
const Version = "1.2.0"

// AppName is the program's name as shown to people.
const AppName = "Kooper Console"

// Tagline says what the program is, under its name.
const Tagline = "A terminal with tabs, history and folders."

// RepoURL is the project's home on GitHub.
const RepoURL = "https://github.com/colboycolinmeeks/kooperconsole"

// BuildDate is set at build time by the Makefile
// (-ldflags "-X github.com/colboycolinmeeks/kooperconsole/internal/version.BuildDate=...").
var BuildDate = ""

// Release describes one version for the "What's new" screen.
type Release struct {
	Version string
	Name    string
	Date    string
	Notes   []string // {braces} highlight text in the viewer, `code` in Markdown
}

// Releases lists every release, newest first. Releases[0] must be Version.
var Releases = []Release{
	{
		Version: "1.2.0",
		Name:    "Starlight",
		Date:    "2026-12-22",
		Notes: []string{
			"kc no longer freezes, loses history or misplaces its marks, however much a program prints.",
			"",
			"── The window ──",
			"  • The scrollbar at the right of a tab is wider, and always there once there's something to scroll back to, so you can go straight to an earlier part of a long conversation: drag it, or click anywhere on its track.",
			"",
			"── New ──",
			"  • Open what's on screen: {ctrl+] space}, then {space} and a label, opens a URL in your browser, or a file such as {src/app.ts:42} in your editor at that line. The new {editor} setting says which editor, if it isn't {$EDITOR}.",
			"  • Marks beside commands, jumping between prompts and copying the last output now work over ssh, and in any shell that marks its prompts itself (OSC 133), as fish and Starship can.",
			"  • PowerShell has kc's shell integration, on Windows and elsewhere: history, folders, script suggestions, marks and the rest. Set {shell = pwsh}, or {powershell} for the one Windows comes with.",
			"  • On macOS, kc can be installed and updated with Homebrew: see the README.",
			"",
			"── Fixed ──",
			"  • Output full of bells, title changes or random bytes (such as {cat} on a binary file) no longer freezes kc. Nor does a big paste into a program that isn't reading.",
			"  • Once a tab's scrollback is full, the marks beside commands ({✓ 19s}, {✗ 2}), jumping between prompts, copying the last output, selections and search matches all stay on the right lines.",
			"  • Two kcs open at once no longer erase each other's history or jump folders. Close any older kc first: it doesn't know to take turns.",
			"  • A very long command no longer hides the history after it. Commands longer than 256 KB aren't saved.",
			"  • If kc crashes or is force quit, your tabs come back with what they were showing: it's now kept every 30 seconds, not only when kc closes.",
			"  • A command typed with a space before it, which kc leaves out of the history, no longer gets the time of the command before it, which could mark or notify a quick one as a long one.",
			"  • In the window, the {⎇} before the git branch, and other symbols the terminal's font lacks, no longer show as an empty box.",
			"  • Answering yes to {Close the tab?} closes the tab it asked about, even if another closed meanwhile. In the window, a tab's menu and dragging stay with their tab too.",
			"",
			"── Faster ──",
			"  • Search runs in the background in a long scrollback, so typing in it stays quick.",
			"",
			"── Safety ──",
			"  • Programs in a tab can show at most five notifications in ten seconds; after that they only mark the tab. kc's own always show.",
			"  • If a program prints the tab's secret, as {env} does, logs, recordings and saved screens have {[KC_NONCE]} in its place.",
			"  • Built with Go 1.27.5 and newer libraries, which fix known vulnerabilities.",
		},
	},
	{
		Version: "1.1.0",
		Name:    "Moonlight",
		Date:    "2026-12-21",
		Notes: []string{
			"Script suggestions as you type, now in bash too.",
			"",
			"── Scripts ──",
			"  • In bash, type {npm run}, {make} or any other command kc knows, and the scripts you can run appear as you type, as they already did in zsh: {↑↓} choose, {tab} completes, {enter} runs and {esc} hides the list. Your dotfiles aren't changed. In fish, {ctrl+] s} shows them.",
			"",
			"── Fixed ──",
			"  • In bash, what your {PROMPT_COMMAND} runs before each prompt is no longer taken for a command you typed.",
			"  • Clearing the screen, with {clear} or {ctrl+L}, no longer leaves the marks of earlier commands ({✓ 19s}, {✗ 2}) beside the new lines.",
		},
	},
	{
		Version: "1.0.0",
		Name:    "Skylight",
		Date:    "2026-12-14",
		Notes: []string{
			"The first public release. Kooper Console gets its own window, on macOS, Linux and Windows, with downloads for each.",
			"",
			"── The window ──",
			"  • {kc} now opens a window: the tabs are a real tab strip at the top, and each tab's terminal is drawn as text below it, with the location line and the footer at the bottom. From a terminal, the window opens on its own and you get your prompt back.",
			"  • Click a tab to go to it, drag it to move it, double-click to rename it, middle-click or {×} to close it, and {+} for a new one. Right-click a tab for its menu: rename, pin, colour, notify, record, close.",
			"  • Every tab looks like a tab: the others are a shade lighter than the strip, and only the current one joins the terminal below it.",
			"  • Shortcuts as in any Mac app: {⌘T} new tab, {⌘W} close, {⌘1}–{⌘9} go to a tab, {⌘⇧[} {⌘⇧]} previous and next, {⌘C} {⌘X} {⌘V} copy, cut and paste, {⌘F} search, {⌘P} the menu, {⌘+} {⌘-} {⌘0} text size. On Linux and Windows, {ctrl+shift} with the same keys. {ctrl+tab} goes to the next tab everywhere.",
			"  • The location line (the tab's folder, git branch and what's running) is now at the bottom, just above the footer, on a band of its own colour, so it stands apart from your terminal's text. In the window, the current tab takes the terminal's colour.",
			"  • A tab you give a colour ({ctrl+] k}, or the {tab-colours} setting) is filled with it, so you can tell your production tab from the rest at a glance. {ctrl+] k} opens a window to choose the colour, trying each as you move; in the window, right-click a tab and choose Tab colour… to pick from swatches.",
			"  • Everything else is as before: {ctrl+]} opens kc's menu, and history, folders, scripts, search, hints and layouts all work in the window.",
			"  • kc's menu and its windows (history, folders, jump, scripts, layouts, themes) are the window's own panels: a text field to filter, rows to click, the wheel to scroll, and a click outside to close.",
			"  • Lines and blocks (┌─┐ █ ▄) are drawn to meet across rows, as in Ghostty and kitty, and braille (⠋⠙⠹, the dots spinners are made of) is drawn too, whatever the font. Emoji are in colour, and fonts with ligatures (Fira Code, JetBrains Mono) can join {->} and {!=}.",
			"  • New settings: {ui} (auto, gui or tui), {font}, {font-size} and {font-ligatures}.",
			"  • Opened from the Dock or an app menu, new tabs still run your own login shell.",
			"  • On Linux, {make install-desktop} adds Kooper Console to your app menu; the release archives carry its {.desktop} file and icon.",
			"  • Hold {⌘} ({ctrl} on Linux and Windows) over a web address to underline it and see where it goes, and click to open it in your browser. Links that programs write (OSC 8) work too. Only web and mail links open.",
			"  • The window opens the size it was when you last closed it, and on macOS in the same place, always fitted to the screen. On a Mac with two screens of different sizes, it no longer opens wider than the screen.",
			"  • The window draws only the rows that changed: a full screen of output costs about a fifth of what it did, with far less memory churned. Copy and paste use the system clipboard directly, with no {pbcopy} or {powershell} run each time, so the window never waits on them, and no console flashes up on Windows.",
			"  • Programs can set the clipboard (OSC 52) only from the tab you're looking at while kc has focus, at most four times a second ({clipboard-write} = {allow} or {deny} changes that). Pasting what a program put there into a shell asks first, with a look at it, and a single pasted line never runs by itself: its trailing newline is dropped.",
			"  • On macOS the window has a full menu bar (Shell, Edit, View, Go, Window, Help) with every shortcut and kc's menu's actions; {⌘Q} from it asks first and keeps your tabs, as kc's own quit does. VoiceOver reads the window's text and announces kc's messages.",
			"  • {⌘K} ({ctrl+shift+K}) clears the scrollback, as in Terminal and iTerm; {⌘P} opens kc's menu. {^] K} clears it in a terminal.",
			"  • A scrollbar shows where you are in the scrollback while you scroll, and can be dragged. Holding {⌘} over a link underlines it even if the mouse doesn't move.",
			"",
			"── Themes ──",
			"  • {blue}, the default, is now a soft navy with gold titles, easier on the eyes in a window. The bright original is {kooper}.",
			"  • {bw} is black on white in the window (and your terminal's own colours in {kc --tui}), and the new {wb} is its inverse: white on black.",
			"  • {ctrl+] c} opens a theme window: each theme shows as you move to it, {enter} keeps it, and kc remembers it next time. In the window, right-click the tab strip to pick one.",
			"",
			"── Logs ──",
			"  • {ctrl+] l} logs every tab's output to a text file in {~/kc-logs}, named after the tab if you named it, and the date and time. Colours and full-screen programs are left out. It's off until you turn it on, then kc remembers it next time. The {log-folder} setting puts the logs elsewhere.",
			"",
			"── Picking up where you left off ──",
			"  • Close kc and open it again, and every tab comes back: its name, folder and colour, and what it showed, above a dim {Restored from} line and a new prompt. So when Claude Code prints its {claude --resume} command as you quit it, the command is still there to copy next time. Programs that were running aren't started again.",
			"  • {restore} now defaults to {all} (it was {pinned}); {restore = pinned} brings back only pinned tabs. {restore-content = false} brings back the tabs without what they showed.",
			"  • Opened from the Dock or the Finder, kc opens just your tabs from last time, not an extra one in your home folder. From a terminal, it goes to a tab already in that folder rather than opening another.",
			"  • Open a second kc while one is already running and it starts afresh, with one new tab, as if kc had never run; the first one keeps last time's tabs. Each still saves its tabs when it closes, so the one you close last is the one that comes back.",
			"",
			"── The command line ──",
			"  • {esc} at a shell prompt clears what you've typed, in zsh and bash 4 or later. In zsh, with nothing typed, {esc} still goes to the shell. {esc-clears = false} turns it off, for vi mode or {esc} as Meta.",
			"",
			"── Scripts ──",
			"  • Rust: type {cargo} and kc offers your cargo aliases, the common commands ({build}, {check}, {test}, {clippy}, {run --release} and so on), and {run --bin} and {run --example} for each binary and example. {cargo run --bin} lists just the binaries.",
			"  • Also new: {deno task} (deno.json), {composer run} (composer.json) and {mise run} (mise.toml) show their tasks as you type, and all of them are in {ctrl+] s}.",
			"  • Python: type {uv run}, {poetry run} or {pdm run} and kc offers the scripts in {pyproject.toml} (and Hatch's and poethepoet's), {pytest}, and the tool's common commands; kc picks the tool from the lock file.",
			"  • Java and Kotlin: {./gradlew} and {mvn} (or {./mvnw}) offer the build's tasks and phases, using the wrapper when there is one. Ruby: {rake} offers the Rakefile's tasks, with their {desc}.",
			"",
			"── Notifications ──",
			"  • {ctrl+] n} in a tab running Claude Code (or another agent) notifies you each time Claude finishes, or stops to ask you something, while you're in another tab or app, until Claude exits. Before, it waited for Claude itself to exit. A turn that ends while you're elsewhere marks the tab {✓}, and {notify-after} counts Claude's turns as well as commands.",
			"",
			"── Actions ──",
			"  • {ctrl+] a} runs your own actions: a few commands kept under a name in {~/.config/kc/actions}, such as {git add .}, {git commit -m \"$1\"} and {git push origin $2}. {ctrl+o} in the actions window opens the file, with an example to start from.",
			"  • Add, change, clone and delete actions right in the window: {ctrl+a} adds one, {ctrl+e} changes the one chosen, {ctrl+y} clones it and {ctrl+d} deletes it. An action is shown a row at a time (its name, description, commands and what each {$1} asks for); {enter} changes a row and {ctrl+s} saves. The rest of the file is kept as you wrote it.",
			"  • Give an action a code of one or two letters or digits ({# code: gu}, or the code row in the window) and {ctrl+] a gu} runs it. The window shows each action's code on the left.",
			"  • kc asks for each {$1}, {$2}… the action uses (once each, however often it's used) in a small popup, by what it's for; {↑} goes back to change one. Then it shows the commands filled in, to run or cancel. {action-review = false} skips that and runs the action as soon as its values are in.",
			"  • The lines run one at a time, each once the one before has finished, and a line that fails stops the rest: a commit with nothing to commit doesn't go on to push. {ctrl+] a} while one runs offers to stop it.",
			"",
			"── Split panes ──",
			"  • Split a tab into panes, each a shell of its own: {⌘D} ({^] |}) beside, {⌘⇧D} ({^] -}) below. Click a pane to type in it, or {⌘⌥} and an arrow ({^] shift+arrow}) to move between them; the dividers beside the pane you're in are lit.",
			"  • Drag a divider (or {^] ctrl+arrow}) to resize, {^] =} for equal sizes, and {⌘⇧↩} ({^] Z}) to let one pane fill the tab for a moment. {⌘W} closes the pane; the tab bar's close closes the whole tab.",
			"  • Split tabs come back split next time, with each pane's folder, what it showed, the sizes and the pane you were in.",
			"",
			"── Settings ──",
			"  • {⌘,} ({^] S}) opens a settings window: every setting with its value and what it does. Change one and it applies at once where it can, and is saved to your config file, which keeps its comments.",
			"",
			"── Downloads ──",
			"  • Each release carries {Kooper Console.app} for macOS (one app for Apple silicon and Intel), {kc.exe} for Windows on x64 and ARM, and {kc} for Linux on x86-64 and ARM64, all with the window, and a terminal-only {kc} for FreeBSD. {SHA256SUMS} checks them.",
			"  • The macOS app isn't notarised by Apple yet: the first time, open it, then choose Open Anyway in System Settings → Privacy & Security (the README has the steps).",
			"  • From a checkout, {make app} builds {Kooper Console.app} for your Mac, signed with a certificate of your own if you have one so macOS keeps its permissions across builds, and {make macos-app} builds the universal app, notarised when there are Apple credentials.",
			"",
			"── Still in your terminal ──",
			"  • {kc --tui} runs in the terminal as before, and kc does that by itself over ssh or where there's no screen.",
			"",
			"── Windows ──",
			"  • kc runs on Windows, x64 and ARM, with its window, its icon, and ConPTY terminals running the Command Prompt (or PowerShell, with the {shell} setting). Windows support is a preview: its tests pass there, but it hasn't yet been tried by hand on a Windows machine, and both shells run without kc's shell integration, so history and script suggestions don't see their commands. Please report what you find. Opened from Explorer, no console window shows behind the app.",
			"",
			"── Fixed ──",
			"  • A program's title with some symbols in it (Claude Code's ✳ and its other spinners) no longer shows as a square, and the rest of the title no longer appears as stray text on the screen, as it did in Claude Code's input box.",
		},
	},
	{
		Version: "0.2.0",
		Name:    "Lamplight",
		Date:    "2026-12-07",
		Notes: []string{
			"Find things in your output, and set up your whole workday in one command.",
			"",
			"── The menu ──",
			"  • {ctrl+]} now opens a menu of everything kc does, with the key for each beside it: press the key, or click. No more remembering what comes after {ctrl+]}.",
			"  • Kooper Console has an icon: the Kooper paw, with KC on it.",
			"",
			"── Find ──",
			"  • {ctrl+] /} searches the tab's output as you type, highlighting every match; {↑↓} go between them, {enter} selects one.",
			"  • {ctrl+] space}: hints. Every URL, path, {file:line}, git hash and IP address on screen gets a label; type it to copy, or with {shift} to paste it at the cursor.",
			"  • Commands that failed or took a second or more get a mark at the right of their line, {✓ 2.1s} or {✗ 1}. Click it to select that command's output.",
			"",
			"── Layouts ──",
			"  • {ctrl+] L} saves your tabs as a layout, with their names, folders, colours and the commands running in them. {kc --layout NAME} opens them all, and types each tab's command for you.",
			"  • A {.kc} file in a project lists its own commands, {name: command}; {ctrl+] s} shows them first.",
			"",
			"── Tabs ──",
			"  • {ctrl+] k} gives a tab a colour. The {tab-colours} setting colours them by rule: {ssh*prod*=red} turns a tab red while it's connected to production.",
			"  • {ctrl+] n} on a running command: a desktop notification when it finishes. {notify-after = 30} does it for every long command in a tab you aren't looking at.",
			"  • {ctrl+] B}: broadcast, typing into every tab at once.",
			"  • {ctrl+] R} records a tab for asciinema.",
			"",
			"── Also ──",
			"  • Two new themes, {amber} and {green}: phosphor screens, where every program glows the same colour. {ctrl+] c} goes round them all.",
			"  • Dragging a selection past the top or bottom keeps scrolling while you hold it there; {shift}+click extends a selection.",
			"  • With no clipboard tool installed (on Linux), copies go through your terminal instead.",
		},
	},
	{
		Version: "0.1.0",
		Name:    "First Light",
		Date:    "2026-12-07",
		Notes: []string{
			"The first release of Kooper Console ({kc}): a terminal with tabs that runs inside your terminal.",
			"",
			"── Tabs ──",
			"  • {ctrl+] t} opens a tab in the current tab's folder; {ctrl+] x} closes it; {ctrl+] 1}–{9} or a click goes to one.",
			"  • {ctrl+] r} or a double-click names a tab. An empty name goes back to the automatic one: the program running, or the folder.",
			"  • {ctrl+] p} pins a tab. Pinned tabs sit on the left, can't be closed until unpinned, and come back with their names and folders the next time you start kc.",
			"  • {ctrl+] <} and {>}, or dragging with the mouse, move a tab. {ctrl+] u} reopens the last tab you closed.",
			"",
			"── Tab icons ──",
			"  • A spinner while a command or an agent such as Claude Code is working; {●} when a tab you're not looking at needs you; {✓} or {✗} when a long command finishes there.",
			"  • {kc status working} (or {attention}, {idle}) lets any program set its tab's icon, and {kc hook claude} prints the Claude Code hooks that do it.",
			"  • Programs that report their state with the Program Status Protocol (OSC 7501) or progress reports (OSC 9;4) are understood too.",
			"",
			"── Your shell, understood ──",
			"  • zsh, bash and fish report each command, its folder and result to kc, without changing your dotfiles.",
			"  • {ctrl+] h}: every command you've run, newest first, with its result and folder. Filter by typing; {enter} puts it on the command line.",
			"  • {ctrl+] f}: browse folders and {enter} to go there. {ctrl+] j}: jump to the folders you use most.",
			"  • Type {npm run} (or {make}, {just}, {pnpm}, {yarn}, {bun run}) and the scripts you can run appear, filtered as you type. {ctrl+] s} shows them anytime.",
			"",
			"── Cut, copy and paste ──",
			"  • Paste works as everywhere else. Drag to select (double-click a word, triple-click a line): it's copied when you let go.",
			"  • {ctrl+shift+c} / {ctrl+shift+v}, and Cmd+C / Cmd+X in Ghostty with one line of its config ({kc --setup-ghostty}).",
			"  • Cut works on the command you're typing.",
			"",
			"── Also ──",
			"  • The date and time on the right of the footer.",
			"  • Two themes: {blue}, the Kooper look, and {bw}, your terminal's own colours. {ctrl+] c} switches.",
			"  • {ctrl+] m} is a menu of every action; {ctrl+] ?} help; {ctrl+] w} these notes.",
		},
	},
}

// ReleaseName is the name of the current release, e.g. "First Light".
func ReleaseName() string {
	for _, r := range Releases {
		if r.Version == Version {
			return r.Name
		}
	}
	return ""
}

// ReleaseDate is the date of the current release (YYYY-MM-DD).
func ReleaseDate() string {
	for _, r := range Releases {
		if r.Version == Version {
			return r.Date
		}
	}
	return ""
}

// String is the one-line version, e.g. `1.0.0 "Skylight"`.
func String() string {
	if n := ReleaseName(); n != "" {
		return fmt.Sprintf("%s %q", Version, n)
	}
	return Version
}

// BuildInfo describes the binary: the git commit it was built from (when
// Go recorded it), the build date, the Go version and the platform.
type BuildInfo struct {
	Commit    string // short commit hash, "" if unknown
	Dirty     bool   // built from a working tree with uncommitted changes
	BuildDate string
	GoVersion string
	Platform  string
}

// GetBuildInfo collects the build information for this binary.
func GetBuildInfo() BuildInfo {
	bi := BuildInfo{BuildDate: BuildDate, GoVersion: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			bi.Commit = v + " (go install)"
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				bi.Commit = s.Value
				if len(bi.Commit) > 12 {
					bi.Commit = bi.Commit[:12]
				}
			case "vcs.modified":
				bi.Dirty = s.Value == "true"
			case "vcs.time":
				if bi.BuildDate == "" {
					bi.BuildDate = s.Value + " (commit time)"
				}
			}
		}
	}
	return bi
}

// Report is the multi-line text printed by `kc --version` and shown (with
// {braces} for highlighting) on the help screen.
func Report(braces bool) []string {
	hl := func(s string) string {
		if braces {
			return "{" + s + "}"
		}
		return s
	}
	unknown := func(s string) string {
		if s == "" {
			return "unknown"
		}
		return s
	}
	bi := GetBuildInfo()
	commit := unknown(bi.Commit)
	if bi.Dirty {
		commit += " (modified)"
	}
	return []string{
		AppName + " " + hl(String()),
		Tagline,
		"",
		"  Version:     " + hl(Version),
		"  Release:     " + unknown(ReleaseName()),
		"  Released:    " + unknown(ReleaseDate()),
		"  Commit:      " + commit,
		"  Built:       " + unknown(bi.BuildDate),
		"  Go:          " + bi.GoVersion,
		"  Platform:    " + bi.Platform,
		"",
		"Copyright 2026 Colin Meeks. Licensed under the Apache License 2.0.",
		"Source, releases and issues: " + RepoURL,
	}
}

// ReleaseNotesMarkdown renders the notes for version (the current Version
// if empty) as Markdown, for the GitHub release page.
func ReleaseNotesMarkdown(version string) (string, error) {
	if version == "" {
		version = Version
	}
	version = strings.TrimPrefix(version, "v")
	for _, r := range Releases {
		if r.Version == version {
			return fmt.Sprintf("**%s %s — %s** (%s)\n\n", AppName, r.Version, r.Name, r.Date) +
				notesMarkdown(r.Notes, "###"), nil
		}
	}
	return "", fmt.Errorf("no release notes for version %q in internal/version/version.go", version)
}

// ChangelogMarkdown renders every release as CHANGELOG.md (`make docs`).
func ChangelogMarkdown() string {
	var sb strings.Builder
	sb.WriteString("# Changelog\n\n")
	sb.WriteString("<!-- Generated by `make docs` (kc --changelog) from Releases in internal/version/version.go. Do not edit by hand. -->\n\n")
	sb.WriteString("All notable changes to " + AppName + " are listed here, newest first. The\n")
	sb.WriteString("same notes are shown in the program when you press **ctrl+] w** (What's new).\n")
	sb.WriteString("Versions follow [semantic versioning](https://semver.org); downloads are on\n")
	sb.WriteString("the [releases page](" + RepoURL + "/releases).\n")
	early := false
	for _, r := range Releases {
		if strings.HasPrefix(r.Version, "0.") {
			// Versions before 1.0.0 were development builds, never published.
			if !early {
				sb.WriteString("\nThe versions below were development builds, before the first public release.\n")
				early = true
			}
			fmt.Fprintf(&sb, "\n## %s — %s (%s)\n\n", r.Version, r.Name, r.Date)
		} else {
			fmt.Fprintf(&sb, "\n## [%s](%s/releases/tag/v%s) — %s (%s)\n\n", r.Version, RepoURL, r.Version, r.Name, r.Date)
		}
		sb.WriteString(notesMarkdown(r.Notes, "###"))
	}
	return sb.String()
}

// notesMarkdown converts release notes written for the viewer to Markdown:
// "── Title ──" lines become headings, "•" bullets become list items, and
// {braces} become code.
func notesMarkdown(notes []string, heading string) string {
	var sb strings.Builder
	para := false // the last line written was a paragraph
	for _, n := range notes {
		n = strings.NewReplacer("{", "`", "}", "`").Replace(n)
		t := strings.TrimSpace(n)
		switch {
		case strings.HasPrefix(t, "──"):
			fmt.Fprintf(&sb, "\n%s %s\n\n", heading, strings.TrimSpace(strings.Trim(t, "─ ")))
			para = false
		case strings.HasPrefix(t, "•"):
			if para {
				sb.WriteString("\n")
			}
			fmt.Fprintf(&sb, "- %s\n", strings.TrimSpace(strings.TrimPrefix(t, "•")))
			para = false
		case t == "":
		default:
			fmt.Fprintf(&sb, "%s\n", t)
			para = true
		}
	}
	return sb.String()
}

// WhatsNew renders Releases for the in-program viewer, with {braces} for
// highlighting.
func WhatsNew() []string {
	var out []string
	for i, r := range Releases {
		if i > 0 {
			out = append(out, "")
		}
		title := fmt.Sprintf("Version %s — %s (%s)", r.Version, r.Name, r.Date)
		out = append(out, "{"+title+"}", strings.Repeat("═", len([]rune(title))), "")
		out = append(out, r.Notes...)
	}
	return out
}
