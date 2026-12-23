// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"io"

	"github.com/colboycolinmeeks/kooperconsole/internal/version"
)

// helpText is what --help prints. TestHelpDocumentsEveryFlag checks that
// every flag is in it, so add new flags here too.
const helpText = `%[2]s %[1]s — a terminal with tabs, history and folders

Usage:
  kc [options] [folder]          open Kooper Console's window, with your tabs
                                 from last time and a tab in folder (or the
                                 one already there); from a terminal, the
                                 window opens on its own and you get your
                                 prompt back
  kc --tui [options] [folder]    run in this terminal instead (also what kc
                                 does over ssh, or with no screen); use
                                 this with a screen reader on Linux and
                                 Windows, where the window can't be read
  kc status STATE [MESSAGE]      set this tab's icon: working, attention,
                                 idle, done, failed or clear (from any
                                 program running in kc; does nothing
                                 outside kc)
  kc hook claude                 print Claude Code hooks that call kc status,
                                 to add to ~/.claude/settings.json
  kc integration SHELL           print the shell integration for zsh, bash,
                                 fish or pwsh, for shells kc didn't start (ssh)

Every key goes to the program in the tab, except one: ctrl+] (shown as ^])
opens kc's menu, where one key (or a click) runs each action: ^] t opens a
tab, ^] h the history. ^] ? shows the help. In the window, the tabs are a
tab strip (click, drag, double-click to rename, right-click for a tab's
menu), and Cmd (on macOS) or ctrl+shift (elsewhere) with T, W, 1-9, C, X,
V, F, P, + and - open, close, pick, copy, cut, paste, search, the menu and
zoom.

Options:
      --theme NAME     colour theme: blue, kooper, bw, wb, amber or green
                       (default: the one last chosen with ctrl+] c, else
                       blue, or $KC_THEME)
      --shell PATH     the shell for new tabs (default $SHELL)
      --prefix KEY     the prefix key (default ctrl+])
      --restore WHAT   tabs to reopen from last time: all, pinned or none
                       (default all: every tab's name, folder and colour,
                       and what it showed; programs aren't restarted)
      --layout NAME    also open the tabs of a layout (saved with ctrl+] L,
                       kept in layouts/NAME next to the config file); with
                       no folder given, no other new tab is opened
      --no-integration don't load kc's shell integration (history, folders,
                       scripts and prompt jumps then don't work)
      --gui            open the window (the default where there's a screen)
      --tui            run in this terminal, not a window
      --setup-ghostty  print the Ghostty setting that lets Cmd+C copy kc's
                       selection, and exit
  -v, --version        print the version, release and build information and exit
  -h, --help           show this help and exit

Config file:
  %[3]s
  One setting per line, "name = value"; # starts a comment. Options given
  on the command line win. Settings: theme, shell, prefix, restore,
  integration (true/false), scrollback (lines, default 10000),
  copy-on-select (true), paste-confirm (true: ask before pasting several
  lines, or what a program put on the clipboard, at a prompt; a pasted
  line never runs by itself), clipboard-write (which programs may set the
  clipboard: current, the tab you're looking at while kc has focus, the
  default; allow, any; deny, none), clock-format (a Go layout or strftime, default
  "%%a %%-d %%b %%H:%%M"), history-on-up (false: ↑ at an empty prompt opens the
  history window), esc-clears (true: esc at a shell prompt empties the
  command line; false sends it to the shell, for vi mode or esc as meta),
  action-review (true: show an action's commands, filled in, to run or
  cancel; false runs it once its values are in), term-program (what TERM_PROGRAM says, default kc),
  layout (a layout to open every time), notify-after (seconds: a desktop
  notification when a command that took this long finishes in a tab you
  aren't looking at; default 0, never), tab-colours (pattern=colour pairs,
  comma-separated, matched against what a tab runs and its folder, with *
  for anything: "ssh*prod*=red, ~/git/work/*=blue"; colours are red,
  orange, yellow, green, blue, purple, pink and grey), record-folder
  (where ctrl+] R saves recordings, default ~/kc-recordings), log-folder
  (where ctrl+] l logs tabs, default ~/kc-logs), editor (the command that
  opens files, from hints too; default $EDITOR, or vi),
  command-marks (true: ✓ or ✗ and the time beside commands that failed or
  took a second or more; click one to select the command's output), ui
  (auto, gui or tui: the window, or this terminal; default auto), font (the
  window's terminal typefaces, comma-separated, default Menlo on macOS,
  Cascadia Mono or Consolas on Windows, DejaVu Sans Mono on Linux), font-size
  (points, default 13; the system's colour emoji font is used for emoji),
  font-ligatures (true: fonts that join characters, such as Fira Code's
  -> and !=, may do so), restore-content (true: reopened tabs show what
  they showed when kc closed or crashed, up to 5000 lines, kept in the
  state folder's screens/; false keeps only the tabs).

Environment:
  KC_THEME       default for --theme
  KC_UI          default for ui = (auto, gui or tui)
  KC_FOREGROUND  set: from a terminal, the window stays attached to it
  SHELL          the shell, unless --shell or shell = is given

Exit status:
  0  success
  1  kc couldn't start
  2  bad options or arguments
`

func printHelp(w io.Writer, configPath string) {
	fmt.Fprintf(w, helpText, version.String(), version.AppName, configPath)
}

// ghosttyText is what --setup-ghostty prints.
const ghosttyText = `# Cmd+C in Ghostty copies Ghostty's own selection. In kc you select with
# kc (it has the mouse), so Ghostty has nothing selected. This line makes
# Ghostty pass Cmd+C on to kc whenever it has nothing to copy itself, and
# kc then copies its selection. Cmd+X (cut) and Cmd+V (paste) already work.
#
# Add it to Ghostty's config file:
#   macOS: ~/Library/Application Support/com.mitchellh.ghostty/config
#          or ~/.config/ghostty/config
#   Linux: ~/.config/ghostty/config
# then reload the config (Cmd+Shift+, on macOS) or restart Ghostty.

keybind = performable:super+c=copy_to_clipboard
`

// claudeHooks is what `kc hook claude` prints: Claude Code hooks that keep
// the tab's icon exact.
const claudeHooks = `{
  "hooks": {
    "UserPromptSubmit": [
      { "hooks": [ { "type": "command", "command": "kc status working" } ] }
    ],
    "PreToolUse": [
      { "matcher": "*", "hooks": [ { "type": "command", "command": "kc status working" } ] }
    ],
    "Notification": [
      { "hooks": [ { "type": "command", "command": "kc status attention" } ] }
    ],
    "Stop": [
      { "hooks": [ { "type": "command", "command": "kc status done" } ] }
    ],
    "SessionEnd": [
      { "hooks": [ { "type": "command", "command": "kc status clear" } ] }
    ]
  }
}
`
