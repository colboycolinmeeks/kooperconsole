# Kooper Console documentation

This is the full guide to Kooper Console (`kc`) 1.2.0 "Starlight": every
feature, the keys and mouse actions for each, the settings that change it,
and where kc keeps its files. For a short introduction, and how to install
kc on each system, see the [README](README.md#install). For building kc
and how its code is laid out, see [docs/development.md](docs/development.md).

In this guide, `^]` means `ctrl+]`, kc's prefix key. `^] h` means "press
`ctrl+]`, then `h`". On macOS, `⌘` is Cmd. Where the window's shortcuts
differ by system, macOS comes first and Linux and Windows second.

## Contents

- [Starting kc](#starting-kc)
- [The window](#the-window)
- [The menu and keys](#the-menu-and-keys)
- [Tabs](#tabs)
- [Split panes](#split-panes)
- [Tab icons, agents and `kc status`](#tab-icons-agents-and-kc-status)
- [The location line and footer](#the-location-line-and-footer)
- [Shell integration](#shell-integration)
- [History](#history)
- [Folders and jump](#folders-and-jump)
- [Scripts and project commands](#scripts-and-project-commands)
- [Actions](#actions)
- [Selecting, copying, cutting and pasting](#selecting-copying-cutting-and-pasting)
- [Scrolling](#scrolling)
- [Search](#search)
- [Hints](#hints)
- [Command marks and prompt jumps](#command-marks-and-prompt-jumps)
- [Layouts](#layouts)
- [Picking up where you left off](#picking-up-where-you-left-off)
- [Notifications](#notifications)
- [Broadcast](#broadcast)
- [Recording](#recording)
- [Logging tabs to files](#logging-tabs-to-files)
- [Themes](#themes)
- [Zen](#zen)
- [Help, what's new and the version](#help-whats-new-and-the-version)
- [Configuration reference](#configuration-reference)
- [Files and folders](#files-and-folders)
- [Platform notes](#platform-notes)
- [Safety](#safety)

---

## Starting kc

```
kc [options] [folder]          the window, or this terminal if there's no screen
kc --tui [options] [folder]    always in this terminal
kc status STATE [MESSAGE]      set this tab's icon (from a program inside kc)
kc hook claude                 print Claude Code hooks that call kc status
kc integration SHELL           print the shell integration for zsh, bash, fish or pwsh
```

### Window or terminal

kc runs in one of two ways:

- **The window** (the GUI): kc opens its own window with a real tab
  strip, and draws each tab's terminal as text below it.
- **In your terminal** (the TUI, `kc --tui`): kc takes over the terminal
  you started it from and draws its tab bar as text on the top line.

Both have the same tabs, menu, windows and keys. kc picks one like this:

1. `--tui` or `--gui` on the command line wins. Giving both is an error.
2. Otherwise the `ui` setting (or `$KC_UI`) decides: `gui` (or `window`),
   `tui` (or `terminal`), or `auto`.
3. `auto`, the default, opens the window when this build of kc has one,
   you aren't connected over ssh, and there's a screen: always on macOS
   and Windows, and on Linux and FreeBSD when `$DISPLAY` or
   `$WAYLAND_DISPLAY` is set.

`ui = gui` on a kc built without its window is an error that says to use
`kc --tui`.

### Starting from a terminal

When you start the window from a terminal, it detaches: the window opens
and you get your prompt back. Anything the window prints goes to
`window.log` in kc's [state folder](#files-and-folders). Set
`KC_FOREGROUND=1` to keep the window attached to the terminal, so that you
see its output and closing the terminal closes kc.

### Which tabs open

- `kc` with no folder brings back [last time's tabs](#picking-up-where-you-left-off).
  Started from a terminal, it also opens a tab in the terminal's folder,
  unless a restored tab is already there, in which case kc goes to that tab
  instead.
- `kc FOLDER` does the same with `FOLDER` (`~` is expanded).
- Opened from the Dock, Finder, Launchpad or an app menu, kc opens only
  last time's tabs. With none to restore, it opens one tab in your home
  folder.
- `--layout NAME` (or `layout = NAME` in the config file) also opens a
  [layout's](#layouts) tabs. With a layout and no folder given, kc
  doesn't open the extra tab.
- If another kc is already open, the new one starts afresh: no tabs from
  last time (the kc already open has those), just one new tab, in the
  folder you gave or the terminal's folder, or else your home folder. The
  theme you chose and whether logging is on still apply.

### The shell

New tabs run your login shell, found in this order:

1. `--shell PATH`, or `shell =` in the config file.
2. `$SHELL`.
3. The shell your account has. On macOS kc asks `dscl` (apps started from
   the Dock get no `$SHELL`). On Linux and FreeBSD it reads the password
   database.
4. On Windows: `%COMSPEC%` (the Command Prompt, `cmd.exe`). For
   PowerShell, set `shell = pwsh.exe` (or `powershell.exe`).

Shells start as login shells. When kc is started without a locale (as
apps from the Finder are), it sets `LANG=en_US.UTF-8` so that non-ASCII
text isn't mangled.

### Exit status

| Code | Means |
|---|---|
| 0 | success |
| 1 | kc couldn't start |
| 2 | bad options or arguments |

---

## The window

```
╭──────────╮╭────────╮╭──────────╮
│◆ server  ││ site ⠋ ││ claude ● │  +              ← the tab strip
┘          └┘        └┘          └──────────────
% _                                                 ← the terminal
                                                    
 ~/site  ⎇ main · zsh · last: npm run build ✓ 4.2s  ← the location line
 ^] menu  tabs, history, folders, search…   Mon 7 Dec 14:32  ← the footer
```

### The tab strip

| Mouse | Does |
|---|---|
| Click a tab | go to it |
| Drag a tab | move it |
| Double-click a tab | rename it |
| Middle-click a tab, or its `×` | close it |
| `+` | new tab, in the current tab's folder |
| Right-click a tab | the tab's menu: rename, pin, colour, notify when done, record, log, close |
| Right-click the empty strip | choose a [theme](#themes) |

### Window shortcuts

| macOS | Linux and Windows | Does |
|---|---|---|
| `⌘T`, `⌘N` | `ctrl+shift+T`, `ctrl+shift+N` | new tab |
| `⌘W` | `ctrl+shift+W` | close the tab, or the pane in a split tab (asks if something is running; never a pinned tab) |
| `⌘D` | `ctrl+shift+D` | split: a new shell beside this one |
| `⌘⇧D` | `ctrl+shift+E` | split: a new shell below this one |
| `⌘⌥` and an arrow | `ctrl+shift+alt` and an arrow | go to the pane that way |
| `⌘⇧↩` | `ctrl+shift+enter` | zoom the pane: fill the tab with it, or put it back |
| `⌘⇧T` | | reopen the last closed tab |
| `⌘1`–`⌘8` | `ctrl+shift+1`–`8` | go to tab 1–8 |
| `⌘9` | `ctrl+shift+9` | go to the last tab |
| `⌘[` `⌘]` (with or without shift) | `ctrl+shift+[` `]` | previous, next tab |
| `ctrl+tab`, `ctrl+shift+tab` | same | next, previous tab |
| `ctrl+pgdn`, `ctrl+pgup` | same | next, previous tab |
| `⌘C` `⌘X` `⌘V` | `ctrl+shift+C` `X` `V` | copy, cut, paste |
| `⌘F` | `ctrl+shift+F` | search the tab's output |
| `⌘R` | `ctrl+shift+R` | rename the tab |
| `⌘P`, `ctrl+]` | `ctrl+shift+P`, `ctrl+]` | kc's menu |
| `⌘K` | `ctrl+shift+K` | clear the scrollback (at a shell prompt, the screen too) |
| `⌘Q` | `ctrl+shift+Q` | quit (asks first) |
| `⌘,` | `ctrl+shift+,` | settings |
| `⌘M`, `⌃⌘F` | | minimise, full screen |
| `⌘+` `⌘-` `⌘0` | `ctrl+shift++` `-` `0` | text bigger, smaller, back to the usual size |

Text size goes from 7 to 40 points. Every other key goes to the program in
the tab, as in any terminal.

- **⌘K clears the scrollback**, as in Terminal and iTerm (it used to open
  kc's menu; `⌘P` still does). At a zsh, bash, fish or PowerShell prompt, kc's
  integration redraws the prompt at the top, with what you've typed;
  while a program runs, its screen stays. `^] K` does the same in a
  terminal.
- **The menu bar** (macOS) has Shell, Edit, View, Go, Window and Help
  menus: every key above, with what's in kc's menu (history, folders,
  scripts, actions, layouts, themes, tab colours…) for those who'd rather look than
  remember, and the system's Services, Minimize and full screen.
- **The scrollbar** at the right edge shows where you are in the
  scrollback, whenever there's something to scroll back to. Drag it, or
  click its track to jump there. It has a margin of its own, so it never
  covers the text. In a split tab it's for the pane with the keyboard; if
  that pane has another to its right, the bar is thinner, and shows only
  while you're scrolled back, for a moment after you scroll, and when the
  mouse is over it. Full-screen programs (vim, less) do their own
  scrolling, so there's no bar for them.
- **Links**: hold `⌘` (ctrl elsewhere) and the link under the mouse is
  underlined, whether or not the mouse moves; click to open it.

### Screen readers

**On Linux and Windows, use `kc --tui`** in a terminal your screen reader
works with, not the window: Gio, which draws the window, has no
accessibility there, so a screen reader finds nothing in it. To make that
the default, put `ui = tui` in the [config file](#configuration-reference), or set
`KC_UI=tui`; plain `kc` then runs in the terminal too.

On macOS, VoiceOver reads the window as a text area labelled with the tab
("Terminal, tab 2 of 3: ~/src"): the screen's text, with the caret where
the cursor is, so `VO+L` reads the current line. It's brought up to date
at most a few times a second. kc's footer messages ("Copied", "Kept the
clipboard…") are announced. The tab strip and kc's panels aren't
separate elements yet.

### Panels

kc's menu and its windows (history, folders, jump, scripts, layouts and
themes) are drawn as the window's own panels. Each has a text field for
the filter and rows you can click. The mouse wheel moves through them, and
a click outside closes them. The keys are the same as in the terminal; see
each feature below.

### Fonts, emoji and ligatures

- The terminal font is Menlo on macOS, Cascadia Mono or Consolas on
  Windows, and DejaVu Sans Mono on Linux. `font = ` takes a
  comma-separated list, tried in order. `font-size = ` sets the size in
  points (default 13).
- Emoji are drawn in colour from the system's emoji font (Apple Color
  Emoji, Segoe UI Emoji or Noto Color Emoji).
- Fonts with ligatures, such as Fira Code or JetBrains Mono, join `->`,
  `!=`, `===` and the like. `font-ligatures = false` turns that off.
- Box-drawing and block characters (`┌─┐ █ ▄`) are drawn to meet across
  rows, as in Ghostty and kitty, whatever the font. Braille (`⠋⠙⠹`, the
  dots many spinners are made of) is drawn too, since few fonts have it.

---

## The menu and keys

Every key goes to the program in the tab except one: **`ctrl+]`**, the
prefix. It opens kc's menu, which lists every action with its key. Press
the key, or click the action, and the menu closes and the action runs.

```
┌─ ^] kc menu ─────────────────────────────────────────────────────────────────┐
│ Tabs                      Find and copy              Go and run              │
│     t  new tab                /  search                  h  history          │
│     x  close tab          space  hints                   f  folders          │
│     r  rename                 y  copy                    j  jump to a folder │
│     p  pin                    X  cut                     s  scripts          │
│     k  tab colour             v  paste                   a  actions          │
│   1-9  go to tab              o  copy last output        L  layouts          │
│   ← →  previous / next        K  clear scrollback                            │
│   < >  move left / right    ↑ ↓  prev / next prompt  Panes                   │
│     u  reopen closed                                     |  split beside     │
│     n  notify when done   kc                             -  split below      │
│     B  broadcast              z  zen                   ⇧←→  go to pane       │
│                               c  colours / theme         ;  next pane        │
│                               S  settings              ⌃←→  resize pane      │
│                               R  record                  =  equal sizes      │
│                               l  log to files            Z  zoom pane        │
│                               w  what's new                                  │
│                               ?  help                                        │
│                               q  quit                                        │
├──────────────────────────────────────────────────────────────────────────────┤
│ press a key or click · esc closes · ^] ^] sends ^] to the program            │
└──────────────────────────────────────────────────────────────────────────────┘
```

- Some entries change to say what they would undo: `unpin`,
  `stop broadcast`, `stop recording`, `stop logging`, `don't notify`,
  `unzoom`; in a split tab, `close tab` becomes `close pane`.
- A key the menu doesn't know is shown as a miss, and the menu stays open.
- `esc`, `ctrl+c` or `ctrl+g` close the menu without doing anything.
- `^] ^]` sends `ctrl+]` itself to the program (telnet, for instance,
  uses it).
- In the menu, `tab` and `shift+tab` also go to the next and previous tab,
  and `,` and `.` also move the tab left and right.

### Choosing another prefix

`--prefix KEY` or `prefix = KEY` in the config file. Write the key as
modifiers and a key joined by `+`: `ctrl+a`, `alt+space`, `ctrl+\`, `f12`.
The modifiers are `ctrl`, `alt`, `shift` and `super`. The named keys are
`space`, `tab`, `enter`, `esc`, `backspace`, `f1`, `f2` and `f12`; any
other key is a single character. kc refuses a prefix it can't read.

### Direct keys in `kc --tui`

Terminals that report every key (Ghostty, kitty, WezTerm, foot, recent
iTerm2) let kc take some keys without the prefix:

| Key | Does |
|---|---|
| `ctrl+shift+t` | new tab |
| `ctrl+shift+w` | close tab |
| `ctrl+shift+r` | rename |
| `ctrl+shift+p` | pin / unpin |
| `alt+1`–`alt+9` | go to tab |
| `ctrl+tab`, `ctrl+shift+tab` | next, previous tab |
| `ctrl+shift+pgup`, `ctrl+shift+pgdn` | move the tab left, right |
| `ctrl+shift+c` `x` `v` | copy, cut, paste |
| `ctrl+shift+h` | history |
| `ctrl+shift+f` | folders |
| `ctrl+shift+j` | jump to a folder |
| `ctrl+shift+s` | scripts |
| `ctrl+shift+l` | layouts |
| `f1` | help |

In the window, the [window shortcuts](#window-shortcuts) take precedence
over these, so there `ctrl+shift+F` searches and `ctrl+shift+P` opens the
menu.

---

## Tabs

### Opening and closing

- `^] t` (`⌘T`) opens a tab in the current tab's folder, just to the
  right of it.
- `^] x` (`⌘W`) closes the tab. If a command or a program other than the
  shell is still running in it, kc asks first.
- A pinned tab can't be closed: unpin it first.
- `^] u` (`⌘⇧T`) reopens the last tab you closed, with its name, folder
  and pin.
- When a tab's shell exits, the tab closes. A pinned tab stays, marked
  `◌`: press `enter` in it to start a new shell, or `^] p` then `^] x` to
  close it.

### Names

A tab is named after the program running in it (`vim`, `claude`, `ssh`),
or else its folder, until you name it. For programs run by an interpreter,
such as `node …/bin/claude`, kc uses the script's name.

`^] r`, `⌘R` or a double-click renames the tab. `enter` keeps the name
and `esc` cancels. An empty name goes back to the automatic one.

### Pinning

`^] p` pins or unpins the tab. Pinned tabs:

- are marked `◆` and sit on the left of the strip;
- can't be closed until they're unpinned;
- stay open when their shell exits;
- come back next time even with `restore = pinned`.

### Moving and choosing

| Key | Does |
|---|---|
| `^] 1`–`^] 9` | go to tab 1–9 |
| `^] ←` `^] →` | previous, next tab (wrapping around) |
| `^] <` `^] >` | move the tab left, right |
| drag | move a tab with the mouse |

### Colours

A tab colour is a label, to tell tabs apart at a glance: red for the tab
on a production server, blue for work. It doesn't change the terminal's
own colours. The whole tab is filled with it: the current tab in full,
the others a little quieter, so you can still see which one you're on.
In `kc --tui` the current coloured tab is also bold and underlined.

`^] k` opens the tab colour window: move through the colours to try each
on the tab, enter keeps one, esc puts the old one back. In the window,
right-click a tab and choose **Tab colour…** to pick from swatches. The
colours are red, orange, yellow, green, blue, purple, pink and grey, or
none. They come from the fixed part of the 256-colour palette, so terminal
colour schemes don't change them.

The `tab-colours` setting colours tabs by rule:

```
tab-colours = ssh*prod*=red, ~/git/work/*=blue
```

Each rule is `pattern=colour`, separated by commas. `*` matches anything
and `?` matches one character, ignoring case. A rule is matched against
the command running in the tab, the program in the foreground, and the
tab's folder (written both with `~` and in full). The first rule that
matches wins. A colour you give a tab with `^] k` always comes before the
rules. So `ssh*prod*=red` turns a tab red while it's connected to a
production host, and back when you log out.

---

## Split panes

A tab can be split into panes, each a shell of its own, side by side or
one above the other, as often as there's room.

| Key | Window | Does |
|---|---|---|
| `^] \|` | `⌘D` | split: a new shell beside this pane, in its folder |
| `^] -` | `⌘⇧D` | split: a new shell below this pane |
| `^] shift+←↑↓→` | `⌘⌥←↑↓→` | go to the pane that way |
| `^] ;` | | go to the next pane (round the end) |
| `^] ctrl+←↑↓→` | drag the divider | move the divider beside the pane that way |
| `^] =` | | give the panes equal room |
| `^] Z` | `⌘⇧↩` | zoom: let the pane fill the tab for now, or put it back |
| `^] x` | `⌘W` | close the pane: the one beside it takes its room |

- The pane with the keyboard is the one you type into, search, select,
  copy from and scroll with the keys; the location line shows its folder,
  and the dividers along its edges are lit.
- **Click** a pane to give it the keyboard. The **wheel** scrolls the pane
  under the mouse. **Drag** a divider to make panes bigger or smaller.
- The tab keeps its name, pin and colour, which belong to the whole tab.
  An unnamed tab is named after the pane with the keyboard. Its icon shows
  what matters most in any pane: a bell or an agent waiting for you in a
  pane you can't see still marks the tab.
- A pane whose shell exits closes. Closing a split tab from the tab bar (or
  `⌘W` on its last pane) closes all of it, asking first if anything is
  running in any pane.
- Broadcast types into every pane of every tab.
- Split tabs come back split next time, with each pane's folder, its
  screen (with `restore-content`), the sizes and the pane that had the
  keyboard.

## Tab icons, agents and `kc status`

Each tab's icon shows what's happening in it. When several apply, the one
higher in this table wins:

| Icon | State | When |
|---|---|---|
| `◌` | exited | a pinned tab's shell has exited |
| `●` | needs you | something rang the bell or sent a notification, or a program said it's waiting for you |
| `⠋` (spinning) | working | a program said so, its title is animating, or a command has printed in the last 1.5 seconds |
| `✗` | failed | a command that took 10 seconds or more failed while you weren't looking at the tab |
| `✓` | done | a command that took 10 seconds or more finished while you weren't looking at the tab |

`✓` and `✗` clear when you go to the tab. A command ended with `ctrl+c`
(exit status 130) counts as finished, not failed. The location line
spells the state out, for example `claude · working 2m 14s`.

### Coding agents

kc recognises these agents when they're in a tab's foreground: Claude Code
(`claude`, `claude-code`), Codex, Aider, Gemini, opencode, Goose, Amp,
Cursor Agent and Crush. It shows the spinner while their output changes,
and `●` when they ring the bell or post a notification.

For exact icons with Claude Code, add kc's hooks:

```sh
kc hook claude
```

This prints hooks for `~/.claude/settings.json`. Merge them with any
hooks you already have:

| Claude Code event | Runs |
|---|---|
| `UserPromptSubmit`, `PreToolUse` | `kc status working` |
| `Notification` | `kc status attention` (with Claude's message) |
| `Stop` | `kc status done` |
| `SessionEnd` | `kc status clear` |

### `kc status`

Any program running in a kc tab can set the tab's icon:

```sh
kc status working                  # spinner
kc status attention "Approve the edit?"
kc status done
kc status failed
kc status idle
kc status clear                    # back to automatic
```

`busy` means the same as `working`; `waiting` and `blocked` mean the same
as `attention`; `error` means the same as `failed`. The message is
optional. With no message and JSON on standard input (as Claude Code hooks
get), kc uses the JSON's `"message"`.

Outside kc (no `$KC_NONCE`), `kc status` does nothing and exits 0, so
hooks are safe to keep when you use another terminal.

### Escape sequences kc understands

Programs don't need `kc status`; kc also reads:

| Sequence | Used for |
|---|---|
| OSC 7501 (Program Status Protocol): `state=…:app=…:msg=…` | state `idle`, `working`, `done`, `blocked`, `error` or `clear`, with an optional message and progress |
| OSC 9;4 (ConEmu progress) | a progress report: working, or done |
| OSC 9 (iTerm2) and OSC 777 `notify` (rxvt, Ghostty) | a notification: the tab needs you |
| BEL | the tab needs you |
| OSC 0 and 2 (titles) | a title that keeps changing means working |
| OSC 52 | setting the clipboard (reading it is refused) |
| OSC 133 (prompt marks) | [prompt jumps, command marks and copying output](#shells-that-mark-their-own-prompts-osc-133) |

---

## The location line and footer

The **location line** sits at the bottom, just above the footer, on a
band of its own colour so that it stands apart from the terminal's text:

```
 ~/site  ⎇ main · zsh · last: npm run build ✓ 4.2s
```

It shows the tab's folder, the git branch (read from `.git/HEAD`, without
running git; a short commit hash when HEAD is detached), what's running,
and how the last command ended. Each part of the folder is a link: click
`~` or `site` to `cd` there.

The **footer** shows `^] menu` and a reminder of what's in it, messages
from kc (such as "Copied: …"), and the date and time on the right. Set
the clock with `clock-format`, as a Go layout (`15:04`) or a strftime
format (`%H:%M`). The default, `%a %-d %b %H:%M`, shows `Mon 7 Dec 14:32`.
While you search, pick hints or broadcast, the footer shows that mode's
keys instead.

---

## Shell integration

kc loads a small script into zsh, bash, fish and PowerShell that tells kc about each
command: what it was, its folder, when it started, how it ended and how
long it took. In zsh it also reports the line you're typing; bash and
PowerShell can't, so there kc reads the line off the screen, after a mark the integration
adds to the end of your prompt. This feeds
[history](#history), [folders](#folders-and-jump),
[script suggestions](#scripts-and-project-commands),
[command marks](#command-marks-and-prompt-jumps), "copy last output",
prompt jumps and the `✓`/`✗` icons.

Your dotfiles aren't changed. kc starts each shell so that it loads the
integration after your own startup files:

| Shell | How |
|---|---|
| zsh | `ZDOTDIR` points at kc's folder, whose files source your own (from your original `ZDOTDIR` or home) and then add kc's |
| bash | `--rcfile`, which sources your usual login files, then kc's |
| fish | `XDG_DATA_DIRS` gains kc's folder, which fish reads for `vendor_conf.d` |
| PowerShell | `-NoExit -Command`, which loads kc's after your profile. It's run as text, not as a script file, so Windows' default execution policy doesn't stop it, or need changing |

The scripts are written to kc's cache folder, one copy per kc version.

- **bash 3.2**, the one macOS ships, reports commands but can't take
  requests from kc (putting a history entry or script on the command
  line). There, kc pastes the text instead.
- **fish** doesn't show script suggestions as you type. The scripts window
  (`^] s`) works.
- **PowerShell** 7 on any system, or the 5.1 that comes with Windows
  (`shell = pwsh` or `shell = powershell`). It needs PSReadLine, which both
  come with; Windows PowerShell turns that off when a screen reader is
  running, and kc then hears only the folder and prompts. kc uses the key
  sequence `F12` `k` there to put text on the command line.
- **Other shells**, and the Command Prompt, run as plain terminals.
  Tabs, search, hints, copy and paste, layouts and logging all work.
  History, folders, script suggestions, command marks, "copy last output"
  and prompt jumps don't.
- **`--no-integration`** or `integration = false` turns the integration
  off.
- **Over ssh**, or in any shell kc didn't start, load it yourself:
  `kc integration zsh` (or `bash`, `fish`, `pwsh`) prints the script to
  source.

### Shells that mark their own prompts (OSC 133)

Many shells and prompts can mark where each prompt, command and output
begins with OSC 133: fish does by itself, and Starship, Oh My Posh and the
scripts for iTerm2, WezTerm, kitty, Ghostty and Windows Terminal can. kc
reads those marks, so [command marks and prompt
jumps](#command-marks-and-prompt-jumps) and "copy last output" work over
ssh, in containers and in shells kc has no script for.

Any program can print them, so kc uses them only for that: they never add
to the history, change the tab's folder or icon, or make kc think it's at a
prompt. In a tab whose shell has kc's own integration, they count only
inside a command it's running, such as `ssh`.

### The environment in a tab

| Variable | Value |
|---|---|
| `TERM` | `xterm-256color` |
| `COLORTERM` | `truecolor` |
| `TERM_PROGRAM` | `kc` (set with `term-program =`) |
| `TERM_PROGRAM_VERSION` | kc's version |
| `KC_TAB` | the tab's id |
| `KC_NONCE` | the tab's secret, which kc's own escape sequences must carry |
| `KC_DIR` | the tab's private folder, for requests between kc and the shell |

kc removes variables that other terminals set (`TERM_SESSION_ID`,
`ITERM_SESSION_ID`, `GHOSTTY_*` and so on), so programs don't think they're
running somewhere else.

---

## History

`^] h` opens every command you've run in kc's tabs, newest first, one row
per command (its latest run). Each row shows `✓` or `✗` for how it ended
(commands imported from your shell have no mark), then its folder, how long
it took and how long ago it ran.

| Key | Does |
|---|---|
| type | filter: every word must appear in the command, ignoring case |
| `↑` `↓`, `ctrl+p` `ctrl+n`, `pgup` `pgdn`, `home` `end` | choose |
| `enter` | put the command on the command line, to edit or run |
| `alt+enter` | run it straight away |
| `tab` | show this tab's commands, then this folder's, then everywhere's |
| `ctrl+y` | copy the command |
| `ctrl+d`, `delete` | forget the command (every run of it) |
| `ctrl+u` | clear the filter |
| `esc` | close |

- Commands that start with a space aren't saved, as in your shell. kc
  starts its own commands (such as the `cd` from the folders window) with
  a space for the same reason. Nor are commands longer than 256 KB.
- The first time kc starts, it imports your shell's own history: zsh
  (plain or extended format), bash (with or without timestamps) or fish,
  from `$HISTFILE` or the shell's usual file.
- `history-on-up = true` makes `↑` at an empty prompt open the history
  window, showing this folder's commands.
- `esc` at a prompt clears what you've typed (zsh, and bash 4 or later:
  the shells kc can ask to change the command line). In zsh, with nothing
  typed, `esc` still goes to the shell, and while a program runs it's
  always the program's. `esc-clears = false` turns this off, if you use
  vi mode or press `esc` as Meta (`esc .` for the last argument).
- History is kept in `history.jsonl` in the state folder, one JSON line
  per command, readable only by you. Past 60,000 lines it's rewritten with
  the newest 50,000. Every kc that's open adds to the same file; each
  shows the others' commands once it's started again.

---

## Folders and jump

### Folders: `^] f`

Browse from the current tab's folder. Folders come first, then files, each
sorted by name; files show their size and when they changed.

| Key | Does |
|---|---|
| type | filter this folder's entries |
| `enter` | `cd` the tab there (a file: its folder) |
| `alt+enter` | open the folder in the window, without going there |
| `→` | into the folder |
| `←`, `backspace` with an empty filter | up a level |
| `~` with an empty filter | your home folder |
| `ctrl+t` | open a new tab there |
| `tab` | type the path (quoted) on the command line |
| `ctrl+o` | show it in the Finder, Explorer or your file manager |
| `ctrl+a` | show or hide hidden files |
| `esc` | close |

kc changes folder by typing a short `cd` (with `~` for home) that starts
with a space, so it stays out of your shell's history.

### Jump: `^] j`

The folders you go to most, as `z` and zoxide keep them. kc counts each
visit and weighs it by how recent it was: four times as much in the last
hour, twice in the last day, half in the last week and a quarter after
that. Up to 2,000 folders are remembered.

| Key | Does |
|---|---|
| type | parts of the path: every word must appear, in order; a match in the last part counts double |
| `enter` | go there |
| `ctrl+t` | open a new tab there |
| `ctrl+d`, `delete` | forget the folder |
| `esc` | close |

Folders that no longer exist are left out. The list is kept in
`places.json` in the state folder, which every kc that's open adds to.

---

## Scripts and project commands

### Suggestions as you type

Type a command that runs a script, and kc lists the scripts above the
prompt, filtered as you type (in zsh and bash; in fish, use
[the scripts window](#the-scripts-window--s)):

| You type | kc shows |
|---|---|
| `npm run`, `pnpm run`, `yarn run`, `bun run` (or `run-script`) | `package.json` scripts |
| `pnpm b…`, `yarn b…` | `package.json` scripts that match (so `yarn add` shows nothing) |
| `deno task` | `deno.json` tasks |
| `composer run` (or `run-script`) | `composer.json` scripts |
| `make` | Makefile targets |
| `just` | justfile recipes |
| `task` | Taskfile tasks |
| `mise run` | mise tasks |
| `cargo` | cargo aliases, the common cargo commands, and the package's binaries and examples |
| `cargo run --bin`, `cargo run --example` (or `build`) | the package's binaries, or its examples |
| `uv run`, `poetry run`, `pdm run`, `hatch run` | the project's scripts (and pdm's or hatch's own), and `pytest` |
| `poe` | poethepoet tasks |
| `./gradlew`, `gradle` | Gradle tasks |
| `./mvnw`, `mvn` | Maven phases and plugin goals |
| `rake`, `bundle exec rake` | rake tasks |

| Key | Does |
|---|---|
| `↑` `↓` | choose |
| `tab` | complete the name |
| `enter` | complete it and run it |
| `esc` | hide the list for this line |

Names that start with what you've typed come first, then names that
contain it. kc types the rest of the name as if you had.

### The scripts window: `^] s`

Lists everything the current folder offers, in this order: the project's
own `.kc` commands, npm scripts, deno tasks, composer scripts, make
targets, just recipes, Taskfile tasks, mise tasks, cargo commands, Python
scripts, poe tasks, Gradle tasks, Maven phases and rake tasks. `enter` runs one, `tab` puts it on the command line, and typing
filters. A file kc can't read shows its error in the list.

### Where kc looks

| Provider | File | Found |
|---|---|---|
| kc | `.kc` | here or in a folder above |
| npm | `package.json` | here or above, as npm finds it |
| make | `GNUmakefile`, `makefile`, `Makefile` | in this folder only, as make does |
| just | `justfile`, `Justfile`, `.justfile` | here or above |
| task | `Taskfile.yml`, `Taskfile.yaml` (or lower-case) | here or above |
| deno | `deno.json`, `deno.jsonc` | here or above |
| composer | `composer.json` | here or above |
| mise | `mise.toml`, `.mise.toml`, `.config/mise.toml`, `.config/mise/config.toml`, `mise/config.toml` | here or above (the nearest one) |
| cargo | `Cargo.toml`, and aliases from `.cargo/config.toml` | here or above, as cargo finds it |
| python, poe | `pyproject.toml` | here or above |
| gradle | `build.gradle(.kts)`, `settings.gradle(.kts)` | here or above |
| maven | `pom.xml` | here or above |
| rake | `Rakefile`, `rakefile`, `Rakefile.rb` | here or above, as rake finds it |

- **npm** scripts are listed in the order they're written. The runner
  follows the lock file beside `package.json`: `pnpm-lock.yaml` → `pnpm
  run`, `yarn.lock` → `yarn run`, `bun.lock` or `bun.lockb` → `bun run`,
  otherwise `npm run`.
- **make** targets are those defined at the start of a line. Text after
  `##` on a target's line is its description (the `make help`
  convention). If any target has one, only documented targets are listed.
  Pattern rules and targets starting with `.` are left out.
- **just** recipes take the comment line above them as their description.
  Private recipes (starting with `_`) are left out.
- **Taskfile** tasks take their `desc:`.
- **deno** tasks are listed in the order they're written, with their
  `description` if they have one, otherwise their command. Comments and
  trailing commas in `deno.jsonc` are fine.
- **composer** scripts take their description from
  `scripts-descriptions`, otherwise their commands.
- **mise** tasks are those in `[tasks]` and `[tasks.name]`, with their
  `description` or else their `run` command. Hidden tasks (`hide = true`)
  are left out.
- **cargo** has no scripts of its own, so kc offers the aliases in
  `.cargo/config.toml`, then the common commands (`build`, `build
  --release`, `check`, `run`, `run --release`, `test`, `bench`, `clippy`,
  `fmt`, `doc --open`, `update`, `clean`), then `run --bin` for each
  binary when there's more than one, and `run --example` for each example.
  Binaries and examples are found as cargo finds them: `src/main.rs`,
  `src/bin/`, `examples/`, and `[[bin]]` and `[[example]]` in `Cargo.toml`.
- **Python** projects are run with the tool their lock file names
  (`uv.lock` → `uv run`, `poetry.lock` → `poetry run`, `pdm.lock` →
  `pdm run`), or else the tool `pyproject.toml` configures (`[tool.uv]`,
  `[tool.poetry]`, `[tool.pdm]`, `[tool.hatch]`). kc offers the
  `[project.scripts]` and `[tool.poetry.scripts]` entry points, pdm's
  `[tool.pdm.scripts]` or hatch's `[tool.hatch.envs.*.scripts]` (as
  `env:name` outside the default environment), `pytest` if the project
  mentions it, and the tool's common commands (`uv sync`, `poetry
  install`, `hatch test`…). With no tool, the entry points are run by
  name. Scripts starting with `_` are left out.
- **poe** ([poethepoet](https://poethepoet.natn.io)) tasks come from
  `[tool.poe.tasks]`, with their `help`.
- **Gradle** has no list of tasks to read without running it, so kc
  offers the tasks the build file registers (`tasks.register("name")`,
  `task name`, with their `description`), those its plugins add (`run` for
  `application`, `bootRun`, `quarkusDev`, `installDebug`), and the common
  ones (`build`, `test`, `check`, `assemble`, `clean`, `tasks`). It runs
  them with the build's `gradlew` (as `../gradlew` from a module) if
  there is one.
- **Maven**: the plugins' goals (`spring-boot:run`, `quarkus:dev`,
  `exec:java`, `jetty:run`) and the lifecycle (`clean install`,
  `package`, `test`, `verify`, `compile`, `install`, `clean`), with the
  build's `mvnw` if there is one.
- **rake** tasks are read with their namespaces (`db:migrate`) and the
  `desc` above each. As `rake -T` does, if any task has a `desc`, only
  those are listed.

Files are re-read only when they change.

### `.kc` files

A project's own commands, one per line as `name: command`, with the
comment lines above each as its description:

```
# Deploy the site to staging
deploy: ./scripts/deploy.sh staging

# Follow the web server's logs
logs: kubectl logs -f deploy/web
```

Names may use letters, digits, `_`, `.` and `-`. A blank line ends a
comment. A line that isn't a comment or `name: command` is an error,
shown in the scripts window with its line number.

## Actions

An action is a list of commands you write once and run with `^] a`:
committing and pushing, a deploy, anything you type the same few lines
for. Where a command needs something different each time, write `$1`,
`$2` and so on; kc asks for each when the action runs.

### The actions window: `^] a`

| Key | Does |
|---|---|
| type | filter the actions |
| an action's code | run that action: `^] a gu` runs the action whose code is `gu` |
| `enter` | run the action chosen: ask for its values, then show it to run |
| `ctrl+a` | add an action. What's typed in the filter line is its name |
| `ctrl+e` | change the action chosen |
| `ctrl+y` | clone the action chosen: a copy, called `NAME-copy` until you rename it, saved as a new action |
| `ctrl+d` | delete the action chosen, after asking |
| `ctrl+o` | open the actions file: puts `$EDITOR FILE` (or `vi`) on the command line. With no file yet, kc writes one with an example first |
| `esc` | close |

The window shows each action's code, if it has one, on the left. Typing
a code starts its action at once, so `^] a gu` is all it takes. Codes are
one or two letters or digits, in any case, and no code starts another
(an action can't have `g` while another has `gu`), so typing one is never
ambiguous. A one-letter code starts its action as soon as it's typed,
which leaves that letter for filtering; two-letter codes don't get in the
way of typing a name.

Running an action:

1. A small popup asks for each variable in turn, lowest first, by what
   it's for if the file says (`# $1: commit message`), else `$1`. It lists
   every value, with what you've given so far. `enter` goes to the next,
   `↑` goes back to change one, `esc` cancels.
2. With every value in (or straight away, for an action without
   variables), kc shows the commands filled in, as they'll run. `enter`
   runs them; `↑` goes back to the values; `esc` cancels. With
   `action-review = false`, kc skips this and runs the action as soon as
   its values are in (an action without variables runs at once).
3. The lines run in the tab one at a time, each typed once the one before
   has finished. The footer shows which line is running. A line that
   fails (or that you stop with `ctrl+c`) stops the rest, so a
   `git commit` with nothing to commit doesn't go on to push.

### Adding, changing and cloning actions

`ctrl+a`, `ctrl+e` and `ctrl+y` show the action in the window a row at a
time: its name, its code, its description, each command, a row to add one, and,
for each `$1`, `$2`… its commands use, what kc asks for it.

| Key | Does |
|---|---|
| `↑` `↓` | choose a row |
| `enter`, or type | change the row: the filter line holds its value. `enter` keeps it, `esc` cancels |
| `ctrl+a` | add a command below the one chosen |
| `ctrl+d` | delete the command chosen, or clear the code, the description or what a variable asks for |
| `alt+↑` `alt+↓` | move the command chosen up or down |
| `ctrl+s` | save, and go back to the actions |
| `esc` | go back to the actions, asking first if there are changes |

A new action asks for its name, then its code (`enter` on an empty one
for none), then its description, then its commands:
`enter` after a command starts the next, and `enter` on an empty one
ends them. A command left empty is taken out. The rows for variables
come and go as the commands use them.

Saving writes just that action into the actions file, in its place; the
rest of the file, comments and all, stays as you wrote it. Comments among
an action's own commands (other than `# $1: text`) aren't kept when you
change it here. A clone has no code until you give it one. A file with a mistake in it isn't changed: `ctrl+o` opens
it to put right.

While an action is running, `^] a` offers to stop it: the lines not yet
typed are dropped, and the one running carries on.

An action needs the tab to be at a prompt. Knowing when each line ends
needs kc's [shell integration](#shell-integration); in a shell without
it, kc types every line at once, as if typed ahead, and can't stop when
one fails.

### The actions file

Actions are kept in one plain text file, `actions` in kc's config folder
(`~/.config/kc/actions`):

```
# Commit everything and push it
action commit-push
  # code: cp
  # $1: commit message
  # $2: branch
  git add .
  git commit -m "$1"
  git push origin $2

# Tag a release
action tag
  # code: t
  # $1: version, as 1.2.3
  git tag -a v$1 -m "Release $1"
  git push origin v$1
```

- `action NAME` at the start of a line starts an action. The lines after
  it, indented or not, are its commands, until the next `action`.
- Comment lines just above `action` describe it in the window; without
  them, the window shows its commands.
- `# $1: text` inside an action says what to ask for `$1`.
- `# code: XY` inside an action gives it a code: one or two letters or
  digits that run it from the actions window (`^] a XY`).
- `$1` (or `${1}`) may be used any number of times, in any of the lines:
  it's asked for once. Variables may be skipped: an action using `$1` and
  `$3` asks for those two.
- Values are put in exactly as typed, without quoting: write `"$1"` where
  the value may have spaces. Other `$` words, such as `$HOME`, are left for
  the shell.
- Other blank and `#` lines are ignored. A mistake in the file (a command
  before the first `action`, an action with no commands, two actions with
  the same name, a code that clashes with another) is shown in the window
  with its line number.

Actions are yours, wherever you are; a project's own commands belong in
its [`.kc` file](#kc-files), shown by `^] s`.

---

## Selecting, copying, cutting and pasting

### Selecting

| Mouse | Does |
|---|---|
| drag | select |
| double-click | select a word |
| triple-click | select a line |
| shift+click | extend the selection |
| drag past the top or bottom | keep scrolling while you hold it there |
| shift+drag | select in a program that uses the mouse, such as vim or htop |

With `copy-on-select` on (the default), the selection is copied when you
let go.

### Opening links

In the window, hold `⌘` (`ctrl` on Linux and Windows) and move the mouse
over a web address: it's underlined, the pointer becomes a hand, and
where it goes is shown at the bottom of the terminal. Click to open it in
your browser (a `mailto:` link opens your mail app). This works for
addresses in the text, even one that wraps onto the next row, and for
links a program writes itself (OSC 8 hyperlinks), whose text can differ
from where they go: check the address shown before you click.

Only `http`, `https` and `mailto` links open. `file:` links and other
schemes don't, because the system would run what they name (an app, a
script), and anything printed in a tab can write a link. In `kc --tui`,
your terminal opens links itself.

### Copy, cut and paste

| Key | Does |
|---|---|
| `^] y`, `⌘C`, `ctrl+shift+c` | copy the selection |
| `^] X`, `⌘X`, `ctrl+shift+x` | cut: remove the selected part of the command you're typing, and copy it |
| `^] v`, `⌘V`, `ctrl+shift+v` | paste |
| `^] o` | copy the output of the last command that finished |

- **Paste confirmation**: pasting several lines at a shell prompt asks
  first ("Paste 5 lines? Each may run as a command."), and so does pasting
  what a program put on the clipboard, with a look at it ("Paste what
  site put on the clipboard? curl https://… | sh"): it may have come from
  a file you only looked at. A single line pasted at a prompt never runs
  by itself: its trailing newline is dropped, so you press Enter.
  `paste-confirm = false` turns all of this off.
- **Pastes are cleaned** of escape sequences, so pasted text can't end
  bracketed paste early and run commands.
- **The clipboard**: the window uses the system clipboard itself. `kc
  --tui` uses `pbcopy` on macOS, the Windows clipboard on Windows, and
  `wl-copy`, `xclip` or `xsel` on Linux; over ssh, or with none of those,
  it copies through your terminal with OSC 52.
- **Programs can set the clipboard** (OSC 52), and kc says so in the
  footer, but they can never read it. Any program can send OSC 52, `cat`
  of a file or a server over ssh as much as vim, so by default
  (`clipboard-write = current`) only the tab you're looking at may, while
  kc has focus. `clipboard-write = allow` lets every tab;
  `clipboard-write = deny` lets none. A program can set it at most four
  times a second; writes in between are held, and the newest is made a
  moment later.
- **In Ghostty** (with `kc --tui`), Cmd+C copies Ghostty's own selection,
  which is empty because kc has the mouse. `kc --setup-ghostty` prints the
  one line of Ghostty config that passes Cmd+C on to kc. Cmd+X and Cmd+V
  already work.

---

## Scrolling

| Input | Does |
|---|---|
| mouse wheel | scroll back three lines at a time |
| `shift+pgup` `shift+pgdn` | scroll half a screen |
| `shift+home` `shift+end` | scroll to the top of the scrollback, and back to the bottom |
| any other key | back to the bottom, and the key goes to the program |

Programs that use the mouse get the wheel themselves (hold shift to
scroll kc instead). In full-screen programs that don't use the mouse,
such as `less` and `man`, the wheel sends arrow keys. Each tab keeps
`scrollback` lines (default 10,000).

---

## Search

`^] /` (`⌘F`, `ctrl+shift+F`) searches everything the tab has printed,
typed in the footer. Every match is highlighted as you type, and the
search starts from the nearest match at or above where you were, as `less`
does when searching backwards.

| Key | Does |
|---|---|
| type | the search; a capital letter makes case matter |
| `↑`, `ctrl+p`, `shift+tab` | older match |
| `↓`, `ctrl+n`, `tab` | newer match |
| `enter` | select the match (and copy it) |
| `ctrl+u` | clear the search |
| `esc` | stop searching |

The footer shows which match you're on and how many there are.

---

## Hints

`^] space` labels everything worth copying on screen with a letter or
two:

- URLs (`http`, `https`, `ftp`, `file`, `ssh`)
- IP addresses, with a port if there is one
- paths, absolute, relative or with `~`, with `:line:column` after them as
  compilers print
- `file.ext:line` references
- git hashes (7 to 40 hex digits)

Type a label to **copy** that text. Type it with **shift** to **paste**
it at the cursor, which is handy for the file in a compiler error or the
commit you want to check out. `esc` cancels.

Press **space** first, so `^] space space`, and the label **opens** it:

- a web address, in your browser. When kc itself runs over ssh, it copies
  the address instead. Other addresses (`file:`, `ssh:`) aren't opened;
- a file, in your editor, at the line and column after it for editors kc
  knows (vi, Vim, Neovim, nano, Emacs, Helix, VS Code, Zed, Sublime Text
  and others). At a prompt the editor runs in that tab; if something's
  running there, in a new one. Relative paths are looked for in the tab's
  folder, then in those above it up to the top of the git repository, and
  `a/` and `b/` from `git diff` are understood;
- a folder, by going there.

The editor is the `editor` setting, or `$EDITOR` as kc was started with it,
or `vi` (`notepad` on Windows). Started from the Dock or an app menu, kc
doesn't see an `$EDITOR` set in your shell's startup files, so use the
setting.

Labels use the easiest keys first (`a s d f j k l …`), and the newest
output, lowest on screen, gets the shortest labels. Text that appears more
than once gets one label. Full stops, commas and unmatched closing
brackets at the end of a match are left off, and bare `/`, `..` and hex
that's really a word or a number aren't labelled.

---

## Command marks and prompt jumps

With the shell integration, or a shell that
[marks its own prompts](#shells-that-mark-their-own-prompts-osc-133), a command that failed or took a second or
more gets a mark at the right of its line, where the line is empty:
`✓ 2.1s` or `✗ 1` (the exit status). Quick successes stay unmarked.
**Click a mark** to select that command's output. `command-marks = false`
hides them.

`^] ↑` and `^] ↓` scroll to the previous and next prompt, so you can step
through long output a command at a time.

---

## Layouts

A layout is a named set of tabs, with their names, folders, colours and
pins, and the command running in each.

### The layouts window: `^] L`

| Key | Does |
|---|---|
| `enter` | open the layout's tabs |
| type a name, then `ctrl+s` | save the open tabs as that layout (with no name typed: over the chosen one) |
| `ctrl+e` | edit the layout's file: puts `$EDITOR FILE` (or `vi`) on the command line |
| `ctrl+d`, `delete` | delete the layout |
| `esc` | close |

Each row shows how many tabs the layout has and a summary of them. When
saving, a tab with a command running keeps that command as its `run`.

### Opening a layout

- `kc --layout NAME`, or `layout = NAME` in the config file to open one
  every time.
- `enter` in the layouts window.

The layout's tabs open after the others. Each one types its `run` command
when its shell is ready. A tab that's already open with the same name and
folder (a pinned tab that came back, say) isn't opened twice.

### The file format

Layouts are plain text files in `layouts/` in kc's config folder
(`~/.config/kc/layouts/NAME`), so you can write them by hand:

```
# My web project
tab server
  folder ~/git/site
  run    npm run dev
  colour green
  pinned
tab tests
  folder ~/git/site
  run    npm test -- --watch
tab claude
  folder ~/git/site
```

- `tab NAME` starts a tab. The lines after it, indented or not, describe
  it until the next `tab`.
- `folder` (or `dir`): where it opens. `~` is your home folder.
- `run`: a command to type when the shell is ready.
- `colour` (or `color`): one of the [tab colours](#colours).
- `pinned` (or `pin`), optionally followed by `yes`/`no`, `true`/`false`
  or `on`/`off`.
- Blank lines and lines starting with `#` are ignored.

Layout names start with a letter or digit and may contain letters,
digits, `.`, `_` and `-`, up to 64 characters.

---

## Picking up where you left off

Close kc and open it again, and your tabs come back: their names, folders,
colours and pins, the order they were in, and the tab you were on.

With `restore-content` on (the default), each tab also shows what it
showed when kc closed or crashed (up to 5,000 lines of scrollback and screen), above
a dim `Restored from …` line and a new prompt. So the `claude --resume …`
line Claude Code prints as you quit it is still there to copy.

| Setting | Brings back |
|---|---|
| `restore = all` (the default) | every tab |
| `restore = pinned` | pinned tabs only |
| `restore = none` | nothing |
| `restore-content = false` | the tabs, without what they showed |

`--restore` sets it for one run.

With more than one kc open, only the first brings back last time's tabs;
the others [start afresh](#which-tabs-open). Each saves its tabs when it
closes, so the kc you close last is the one that comes back next time.

- Programs that were running aren't started again: each tab gets a new
  shell.
- A tab whose folder no longer exists opens in your home folder.
- Screens are saved when kc closes, and every 30 seconds while it runs if
  they've changed, so a crash or a force quit loses at most about the last
  half minute.
- The theme you chose and whether [logging](#logging-tabs-to-files) is on
  are remembered too.
- The tabs are kept in `session.json` and their screens in `screens/`, in
  the state folder, readable only by you.
- **A saved screen is what the tab showed, secrets included**: a token a
  command printed is in `screens/` until about 30 seconds after that tab
  is closed or stops showing it, or until kc closes. Run `clear` in a tab
  to empty its scrollback, and nothing it showed before is kept;
  `restore-content = false` keeps no screens at all.

---

## Notifications

- `^] n` while a command is running: a desktop notification when it
  finishes, saying whether it succeeded. `^] n` again cancels.
- `^] n` in a tab running Claude Code (or another agent kc knows: codex,
  aider, gemini…): a notification each time it finishes a turn, or stops to
  ask you something, while you're in another tab or app. It stays on until
  the agent exits. kc tells a turn by Claude's animated title, so it works
  without hooks; with `kc hook claude`'s hooks it can also say *Waiting for
  you* when Claude asks permission. A turn that ends while you're
  elsewhere marks the tab `✓` either way.
- `notify-after = 30`: a notification whenever a command, or an agent's
  turn, that took 30 seconds or more finishes in a tab you aren't looking
  at (or while kc's window isn't focused). The default, 0, never does this.

Programs' own notifications (OSC 9 and OSC 777) mark the tab `●` and are
passed on, cleaned of escape sequences: at most five in ten seconds from
each tab, after which they only mark the tab. kc's own notifications,
above, don't count towards that.

---

## Broadcast

`^] B` broadcasts: everything you type and paste goes to every tab whose
shell is running, until `^] B` again. The footer says `BROADCAST` the
whole time. Script suggestions are paused while broadcasting.

---

## Recording

`^] R` records the current tab to an [asciinema](https://asciinema.org)
file; `^] R` again stops. Recordings are saved as
`~/kc-recordings/NAME-YYYY-MM-DD-HHMMSS.cast`, where NAME is the tab's
name. Play one with `asciinema play FILE`. `record-folder =` saves them
elsewhere. Recordings are readable only by you, and have `[KC_NONCE]` in
place of the tab's secret if a program prints it.

---

## Logging tabs to files

`^] l` logs every tab's output to a plain text file; `^] l` again stops.
Logging stays on, next time too, until you turn it off.

- Files are named after the tab if you named it, with the date and time
  the log started (`build-2026-12-08-091500.log`), or just the date and
  time. They go in `~/kc-logs/`, or `log-folder =`.
- Colours and other escape sequences are left out. Carriage returns,
  backspaces and simple cursor moves are applied, so progress bars end up
  as their final line.
- Full-screen programs such as vim and less aren't logged, since their
  redraws would only be noise.
- Logs are readable only by you, and never contain kc's own messages
  with the tab's secret. If a program prints the secret (`$KC_NONCE`), as
  `env` does, the log has `[KC_NONCE]` in its place.

---

## Themes

| Theme | Looks like |
|---|---|
| `blue` (default) | soft navy, gold titles: easy on the eyes |
| `kooper` | the classic Kooper look: white on bright blue, cyan bars, shared with [Kooper Server](https://github.com/colboycolinmeeks/kooperserver) |
| `bw` | black on white in the window; your terminal's own colours in `kc --tui` |
| `wb` | white on black |
| `amber` | an amber monitor: every program glows amber |
| `green` | a green monitor |

`^] c`, or a right-click on the empty tab strip, opens the theme window.
Each theme shows as you move to it; `enter` keeps it (and kc remembers it
next time), and `esc` goes back to the one you had.

`--theme NAME` sets the theme for one run, over the one you chose in the
window. `theme = NAME` in the config file, then `$KC_THEME`, set the theme
until you choose one in the window.

---

## Zen

`^] z` hides the tab bar and the location line, leaving just the terminal
and the footer. `^] z` again brings them back.

---

## Help, what's new and the version

- `^] ?` (or `f1` in `kc --tui`) shows every key.
- `^] w` shows what's new: the release notes for every version, the same
  as [CHANGELOG.md](CHANGELOG.md).
- `kc --version` prints the version, release name, release date and build
  details.
- `kc --help` lists every option and setting.

---

## Configuration reference

Settings go in `~/.config/kc/config` (or `$XDG_CONFIG_HOME/kc/config`),
one `name = value` per line. `#` starts a comment. Options on the command
line win over the file. For true/false settings, `yes`/`no`, `on`/`off`
and `1`/`0` work too.

### The settings window: `⌘,` or `^] S`

Lists every setting with its value now and what it does. `enter` switches
a true/false one, goes to the next choice, or lets you type a value (then
`enter` saves it, `esc` keeps it); `←` `→` step choices and numbers;
typing finds a setting. Each change is saved to the config file at once,
on the setting's own line, so your comments and order stay, and is
applied at once, except where the row says *new tabs* (`shell`,
`scrollback`, `term-program`) or *next start* (`prefix`, `integration`,
`layout`, `ui`). `theme` opens the theme window, and `logging` turns
logging on or off, as `^] l` does. The window's own settings (`font`,
`font-size`, `font-ligatures`) are listed only in the window, where a
new font shows straight away.

```
# ~/.config/kc/config
theme = blue
clock-format = %H:%M
restore = all
notify-after = 30
tab-colours = ssh*prod*=red, ~/git/work/*=blue
font = JetBrains Mono, Menlo
font-size = 14
```

| Setting | Default | What it does |
|---|---|---|
| `ui` | `auto` | `auto`, `gui` or `tui`: the window, or this terminal |
| `theme` | `blue` | `blue`, `kooper`, `bw`, `wb`, `amber` or `green` |
| `shell` | your login shell | the shell for new tabs |
| `prefix` | `ctrl+]` | the key that opens kc's menu |
| `restore` | `all` | tabs to reopen: `all`, `pinned` or `none` |
| `restore-content` | `true` | reopened tabs show what they showed (up to 5,000 lines) |
| `layout` | | a layout to open every time |
| `integration` | `true` | load kc's shell integration |
| `scrollback` | `10000` | lines kept per tab |
| `copy-on-select` | `true` | copy the selection when you let go |
| `paste-confirm` | `true` | ask before pasting several lines, or what a program put on the clipboard, at a prompt; a pasted line never runs by itself |
| `clipboard-write` | `current` | which programs may set the clipboard (OSC 52): `current` (the tab you're looking at, while kc has focus), `allow` or `deny` |
| `history-on-up` | `false` | `↑` at an empty prompt opens the history window |
| `esc-clears` | `true` | `esc` at a shell prompt clears what's typed |
| `action-review` | `true` | show an action's commands, filled in, to run or cancel; `false` runs it as soon as its values are in |
| `command-marks` | `true` | `✓`/`✗` and the time beside slow or failed commands |
| `clock-format` | `%a %-d %b %H:%M` | the footer clock: a Go layout or strftime |
| `notify-after` | `0` (never) | seconds: notify when a command this long finishes unseen |
| `tab-colours` | | `pattern=colour` rules, comma-separated |
| `record-folder` | `~/kc-recordings` | where `^] R` saves recordings |
| `log-folder` | `~/kc-logs` | where `^] l` writes logs |
| `editor` | `$EDITOR`, or `vi` | the command that opens files, for [hints](#hints) and kc's own files |
| `term-program` | `kc` | the value of `$TERM_PROGRAM` in tabs |
| `font` | Menlo / Cascadia Mono, Consolas / DejaVu Sans Mono | the window's fonts, comma-separated |
| `font-size` | `13` | the window's text size, in points |
| `font-ligatures` | `true` | let fonts join characters such as `->` and `!=` |

### Command-line options

```
      --theme NAME     colour theme: blue, kooper, bw, wb, amber or green
      --shell PATH     the shell for new tabs
      --prefix KEY     the prefix key
      --restore WHAT   tabs to reopen from last time: all, pinned or none
      --layout NAME    also open a layout's tabs
      --no-integration don't load kc's shell integration
      --gui            open the window
      --tui            run in this terminal
      --setup-ghostty  print the Ghostty setting for Cmd+C, and exit
  -v, --version        print the version and exit
  -h, --help           show the help and exit
```

### Environment variables

| Variable | Effect |
|---|---|
| `KC_THEME` | default for `--theme` |
| `KC_UI` | default for `ui =` (`auto`, `gui` or `tui`) |
| `KC_FOREGROUND` | if set, the window stays attached to the terminal that started it |
| `SHELL` | the shell, unless `--shell` or `shell =` is given |
| `XDG_CONFIG_HOME`, `XDG_STATE_HOME` | where kc's config and state folders are (on every system, macOS included) |

---

## Files and folders

kc follows the XDG variables on every system, macOS included, falling back
to `~/.config` and `~/.local/state`:

| Path | Holds |
|---|---|
| `~/.config/kc/config` | settings |
| `~/.config/kc/layouts/` | layouts |
| `~/.config/kc/actions` | your actions |
| `~/.local/state/kc/session.json` | the tabs to restore, the chosen theme, whether logging is on |
| `~/.local/state/kc/screens/` | what each tab showed, for restoring |
| `~/.local/state/kc/history.jsonl` | command history |
| `~/.local/state/kc/places.json` | folders for jump |
| `~/.local/state/kc/*.jsonl.lock`, `*.json.lock` | empty files, held for a moment by the kc changing the file of that name |
| `~/.local/state/kc/window.log` | what the detached window printed |
| `~/.local/state/kc/running.lock` | held by every kc that's open, so a new one knows whether it's the first |
| *cache*`/kc/integration-VERSION/` | the shell integration scripts |
| *cache*`/kc/tabs/ID/` | each tab's private folder (`$KC_DIR`) |
| `~/kc-recordings/` | recordings |
| `~/kc-logs/` | tab logs |

*cache* is the system's cache folder: `~/Library/Caches` on macOS,
`~/.cache` on Linux and `%LocalAppData%` on Windows. kc creates its
folders readable only by you, and writes `session.json` through a
temporary file so a crash can't leave half of one.

To try kc without touching your own settings, point it at other folders:

```sh
XDG_CONFIG_HOME=/tmp/kc-try XDG_STATE_HOME=/tmp/kc-try kc
```

---

## Platform notes

### macOS

macOS 12 or later, on Apple silicon or Intel. Releases carry **Kooper
Console.app** (`kc-VERSION-macos-app.zip`), one app for both. It isn't
notarised by Apple yet, so the first time you open it, choose **Open
Anyway** in System Settings → Privacy & Security (the
[README](README.md#macos) has the steps). Opened from the Dock, it still
runs your login shell (found with `dscl`) and sets a UTF-8 locale. The
app's `Contents/MacOS/kc` is the same `kc` as in the `darwin` archives:
linked onto your `PATH`, it opens the window from a terminal too.

From a checkout, `make app` builds the app for your Mac, and
`make install-app` copies it to /Applications. macOS remembers the
permissions you give an app (Accessibility, the folders its programs may
open) by its signature: [docs/development.md](docs/development.md#the-macos-app)
says how to sign your builds so those stay.

### Linux

On x86-64 and ARM64, with the window on X11 or Wayland. The release
builds need glibc 2.35 or later (Ubuntu 22.04, Debian 12, Fedora 36 and
later) and the desktop's own libraries (Wayland, X11, EGL, xkbcommon).
From a checkout, `make install-app` builds kc, copies it to `~/git/bin`
(`DEPLOY_DIR=` for another folder) and adds it to your desktop's app menu,
on a Chromebook too. Run it again to update, then quit kc and open it.
`make install-desktop` adds only the menu entry, for the `kc` on your
desktop's `PATH`, which may not be your shell's. Or copy `kooper-console.desktop` and `kooper-console.png` from the release
archive to `~/.local/share/applications` and your icons folder. The window
uses the desktop's clipboard itself; `kc --tui` needs `wl-clipboard`,
`xclip` or `xsel` for it, and without one copies through OSC 52.

### Windows

Windows 10 or 11, on x64 or ARM, with the window. Support is new and less
tried than on macOS and Linux. kc runs the Command Prompt (`%COMSPEC%`, or
set `shell =` for PowerShell) in ConPTY terminals. PowerShell gets the
[shell integration](#shell-integration); the Command Prompt can't, so there
the history and script suggestions don't see what you type. In the Command Prompt, kc goes to a folder with `cd /d
"path"` (so it changes drive too), and quotes paths it types in double
quotes; `%NAME%` in a path is still expanded by cmd if it's set. Opened
from Explorer, no console window shows behind the app. `kc.exe` isn't
code-signed yet, so SmartScreen may ask the first time: **More info**, then
**Run anyway**.

### FreeBSD

The release archive is built without the window, which needs cgo there.
It runs `kc --tui` in any terminal with 256 colours and mouse support,
such as Ghostty, iTerm2, kitty, WezTerm, Alacritty or Terminal. Built from
source with cgo, it has the window too.

### Ghostty and other terminals

Everything above works in `kc --tui`. In terminals that report every key,
the [direct keys](#direct-keys-in-kc---tui) work too. In Ghostty, run
`kc --setup-ghostty` once so that Cmd+C copies kc's selection.

---

## Safety

kc runs the programs you start, as you, and adds nothing between them and
your system. What it does on purpose:

- **kc's own escape sequences carry a secret.** The shell integration and
  `kc status` send OSC 7766 messages carrying the tab's `KC_NONCE`.
  Sequences without it, such as from `cat`-ing a file, are ignored, so
  programs can't make kc act for them.
- **The clipboard is write-only for programs**, and guarded. They can set
  it (OSC 52) but never read it; by default only from the tab you're
  looking at while kc has focus (`clipboard-write`), at most four times a
  second; and pasting what a program put there into a shell asks first.
- **A pasted line never runs by itself.** At a shell prompt its trailing
  newline is dropped, even in shells without bracketed paste.
- **Text from programs is cleaned.** Titles, folder names and
  notifications are stripped of escape sequences before kc shows them or
  passes them on, and a tab's programs can show at most five notifications
  in ten seconds.
- **Pastes are cleaned**, so they can't end bracketed paste early and run
  commands.
- **Your data is private.** History, sessions, screens, recordings and
  logs are readable only by you. In screens, recordings and logs, the
  tab's secret is replaced with `[KC_NONCE]` if a program prints it whole.
- **Broadcast only sends what you type while the footer says BROADCAST.**

Report security problems privately: see [SECURITY.md](SECURITY.md).
