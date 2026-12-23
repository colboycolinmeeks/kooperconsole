<img src="assets/icon.svg" alt="" width="96" align="right">

# Kooper Console

[![CI](https://github.com/colboycolinmeeks/kooperconsole/actions/workflows/ci.yml/badge.svg)](https://github.com/colboycolinmeeks/kooperconsole/actions/workflows/ci.yml)
[![Release](https://img.shields.io/badge/release-v1.2.0-blue)](https://github.com/colboycolinmeeks/kooperconsole/releases/latest)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

**Kooper Console** (`kc`) is a terminal with tabs. Name, pin and
rearrange tabs, see at a glance which one is busy or needs you, find any
command you've run, move between folders, and run your project's scripts
without remembering their names.

It opens its own window: the tabs are a real tab strip, and each tab's
terminal is drawn as text below it. Over ssh, or with `kc --tui`, it runs
inside your terminal instead, with the same keys and windows.

> **Using a screen reader on Linux or Windows?** Run `kc --tui` in a
> terminal your screen reader works with: kc's own window can't be read
> there yet. On macOS, VoiceOver reads the window. See
> [Screen readers](DOCUMENTATION.md#screen-readers).

<img src="docs/images/window.png" width="100%" alt="Kooper Console's window. Three tabs: server, which is pinned, site, and notes, with a dot because it needs attention. The site tab is split into three panes: a build and a failing test, git log and git status, and npm run being typed, with a list of the project's scripts to choose from.">

- **Tabs you can keep:** name them, drag them into order, and pin the ones
  you always want. Pinned tabs sit on the left and can't be closed by
  accident.
- **Split panes:** `⌘D` puts a new shell beside the one you're in, `⌘⇧D`
  below it. Click a pane to type in it, drag a divider to resize, and
  `⌘⇧↩` lets one pane fill the tab for a moment. Split tabs come back
  split.
- **Pick up where you left off:** close kc and open it again, and every tab
  comes back with its name, folder and what it showed, so the
  `claude --resume …` line Claude Code printed as you quit it is still
  there to copy. Programs that were running aren't restarted. What the
  tabs showed is kept on disk, readable only by you, until it's replaced;
  `clear` a tab that showed a secret, or set `restore-content = false`.
- **Tab icons that tell you things:** a spinner while a command or an agent
  such as Claude Code is working, `●` when a tab you aren't looking at needs
  you, `✓` or `✗` when a long command finishes.
- **History you can see:** every command, newest first, with its result,
  time and folder, filtered as you type. `enter` puts it on your command
  line.
- **Folders:** browse to a folder and go there, or jump to the ones you use
  most.
- **Scripts:** type `npm run` (or `make`, `cargo`, `just`, `task`,
  `deno task`, `composer run`, `mise run`, `pnpm`, `yarn`, `bun run`,
  `uv run`, `poetry run`, `pdm run`, `./gradlew`, `mvn`, `rake`) and
  the scripts in that folder appear for easy insertion.
- **Actions:** keep the few commands you always type together, such as
  add, commit and push, under a name or a two-letter code. `^] a` runs
  them a line at a time, asks for the commit message first, and stops if
  a line fails.
- **Cut, copy and paste** as everywhere else, plus copy-on-select and
  "copy the last command's output".
- **Find anything on screen:** search the output as you type, or press
  `^] space` and type a label to copy any URL, path, `file:line` or hash.
- **Layouts:** save your tabs, with their folders and the commands running
  in them, and `kc --layout dev` brings the whole set back.
- **The date and time** on the right of the footer, and six themes: `blue`,
  a soft navy with gold titles (the default); `kooper`, the bright original
  Kooper look shared with [Kooper Server](https://github.com/colboycolinmeeks/kooperserver);
  `bw`, black on white, and `wb`, white on black; and `amber` and `green`
  phosphor. `^] c` or a
  right-click on the tab strip switches, and kc remembers your choice.

This README is a tour. [DOCUMENTATION.md](DOCUMENTATION.md) covers every
feature in detail: all the keys, settings, file formats and where kc keeps
its files.

## Install

Download Kooper Console for your system from the
[latest release](https://github.com/colboycolinmeeks/kooperconsole/releases/latest).
`SHA256SUMS` on the same page checks what you downloaded:
`shasum -a 256 -c SHA256SUMS --ignore-missing` (or `sha256sum -c` on Linux).

| System | Download |
|---|---|
| macOS 12 or later, Apple silicon or Intel | `kc-VERSION-macos-app.zip` (the app), or `kc-VERSION-darwin-arm64.tar.gz` / `-darwin-amd64.tar.gz` (just `kc`) |
| Windows 10 or 11, x64 or ARM | `kc-VERSION-windows-amd64.zip` or `kc-VERSION-windows-arm64.zip` |
| Linux, x86-64 or ARM64 | `kc-VERSION-linux-amd64.tar.gz` or `kc-VERSION-linux-arm64.tar.gz` |
| FreeBSD, x86-64 | `kc-VERSION-freebsd-amd64.tar.gz` (in a terminal only) |

### macOS

With [Homebrew](https://brew.sh), which also updates it (`brew upgrade`):

```sh
brew tap colboycolinmeeks/kooperconsole https://github.com/colboycolinmeeks/kooperconsole
brew install --cask colboycolinmeeks/kooperconsole/kooper-console
```

That puts `kc` on your `PATH` too. Or by hand: unzip
`kc-VERSION-macos-app.zip` and drag **Kooper Console** into Applications. It's one app for Apple silicon and Intel.

The app isn't notarised by Apple yet, so the first time you open it macOS
says it can't check it for malicious software. Click **Done**, go to
**System Settings → Privacy & Security**, and click **Open Anyway** beside
*"Kooper Console" was blocked*; then open it again and confirm. macOS
remembers that for this version. (Or, in Terminal:
`xattr -dr com.apple.quarantine "/Applications/Kooper Console.app"`.)

To start the window from a terminal too, link `kc` onto your `PATH`:

```sh
sudo ln -s "/Applications/Kooper Console.app/Contents/MacOS/kc" /usr/local/bin/kc
```

The `darwin` archives hold just `kc`, for the terminal: put it on your
`PATH` and run `xattr -d com.apple.quarantine kc` once.

### Windows

Unzip the archive somewhere of your own, such as
`%LOCALAPPDATA%\Programs\Kooper Console`, and open `kc.exe`. Right-click it
to pin it to Start or the taskbar, or add the folder to your `PATH` to run
`kc` from a prompt. `kc.exe` isn't code-signed yet, so the first time
SmartScreen may say *Windows protected your PC*: click **More info**, then
**Run anyway**.

New tabs run the Command Prompt (`%COMSPEC%`); `shell = pwsh` in the
config file (or `powershell`, for the one Windows comes with), or
`--shell`, picks PowerShell, where history, folders and script suggestions
work too.

> **Windows support is a preview.** kc builds and runs there, and its tests
> pass on Windows, but it hasn't yet been tried by hand on a Windows
> machine. In the Command Prompt, the history and script suggestions don't
> see what you type: they need PowerShell. Please
> [report what you find](https://github.com/colboycolinmeeks/kooperconsole/issues).

### Linux

Unpack the archive and put `kc` on your `PATH`:

```sh
tar -xzf kc-VERSION-linux-amd64.tar.gz
install -m 0755 kc-VERSION-linux-amd64/kc ~/.local/bin/kc
```

The window runs on Wayland or X11, with any glibc from 2.35 (Ubuntu
22.04, Debian 12, Fedora 36 and later). It uses the desktop's own
libraries (Wayland, X11, EGL, xkbcommon), which any desktop has. To add
Kooper Console to your desktop's app menu, copy `kooper-console.desktop`
from the archive to `~/.local/share/applications/`, and
`kooper-console.png` to `~/.local/share/icons/hicolor/512x512/apps/`.

### In a terminal, and from source

`kc --tui` runs Kooper Console inside a terminal that has 256 colours and
the mouse, such as Ghostty, iTerm2, kitty, WezTerm, Alacritty or Terminal;
kc does that by itself over ssh, or where there's no screen. The FreeBSD
build works only this way.

With Go 1.27 or later:

```sh
go install github.com/colboycolinmeeks/kooperconsole/cmd/kc@latest
```

The window needs cgo on macOS and Linux (see [Building](#building)). From
a checkout, `make app` builds Kooper Console.app for your Mac and
`make install-app` copies it to Applications. On Linux, Chromebooks
included, `make install-app` builds kc, copies it to `~/git/bin` (set
`DEPLOY_DIR` for another folder) and adds it to your app menu; run it again
to update.

New tabs run your login shell: `$SHELL`, or, when an app launcher doesn't
set it, the shell your account has (`dscl` on macOS, the password database
on Linux). `shell =` in the config file or `--shell` picks another.

## Usage

```sh
kc              # open the window, with last time's tabs (and one here)
kc ~/git/app    # the new tab starts in ~/git/app
kc --tui        # run in this terminal instead
```

From a terminal, the window opens on its own and you get your prompt back.

### The window

The tabs are at the top: click one to go to it, drag it to move it,
double-click to rename it, middle-click (or its `×`) to close it, and `+`
for a new one. Right-click a tab for its menu: rename, pin, colour, notify
when done, record, log, close. Below them is the terminal, then the
location line (the tab's folder, git branch and what's running, on a band
of its own colour; click a folder in it to go there), and the footer with
the time.

| macOS | Linux and Windows | |
|---|---|---|
| `⌘T` (or `⌘N`) `⌘W` | `ctrl+shift+T` `W` | new tab, close tab |
| `⌘1`–`⌘9` | `ctrl+shift+1`–`9` | go to a tab (9: the last) |
| `⌘[` `⌘]`, `ctrl+tab`, `ctrl+pgup` `pgdn` | `ctrl+shift+[` `]`, `ctrl+tab`, `ctrl+pgup` `pgdn` | previous, next tab |
| `⌘⇧T` | | reopen a closed tab |
| `⌘D` `⌘⇧D` | `ctrl+shift+D` `E` | split the pane beside, below |
| `⌘⌥←↑↓→` | `ctrl+shift+alt+←↑↓→` | go to the pane that way |
| `⌘⇧↩` | `ctrl+shift+enter` | zoom the pane |
| `⌘C` `⌘X` `⌘V` | `ctrl+shift+C` `X` `V` | copy, cut, paste |
| `⌘F` | `ctrl+shift+F` | search |
| `⌘R` | `ctrl+shift+R` | rename the tab |
| `⌘P`, `ctrl+]` | `ctrl+shift+P`, `ctrl+]` | kc's menu |
| `⌘K` | `ctrl+shift+K` | clear the scrollback |
| `⌘+` `⌘-` `⌘0` | `ctrl+shift++` `-` `0` | text size |
| `⌘Q` | `ctrl+shift+Q` | quit |
| `⌘,` | `ctrl+shift+,` | settings |

On macOS the menu bar has every one of these, and kc's menu's actions
too. VoiceOver reads the window's text; on Linux and Windows, use
`kc --tui` with a screen reader (see
[Screen readers](DOCUMENTATION.md#screen-readers)).

Right-click the empty part of the tab strip to change the theme. `^] c`
does it too, in the window or a terminal: each theme shows as you move to
it, `enter` keeps it, and kc remembers it next time (`--theme` overrides).
In the window, `bw` is black on white; in a terminal it's the terminal's
own colours. `wb` is white on black everywhere.

kc's menu and its windows (history, folders, jump, scripts, layouts,
themes) are the window's own panels: a text field for the filter, rows
you can click, the wheel to move through them, and a click outside to
close. Typing works as in a terminal.

The terminal's font is Menlo on macOS, Cascadia Mono or Consolas on
Windows and DejaVu Sans Mono on Linux; `font` and `font-size` in the config
file change it. Emoji are drawn in colour from the system's emoji font
(Apple Color Emoji, Segoe UI Emoji, Noto Color Emoji). Fonts with
ligatures, such as Fira Code or JetBrains Mono, join `->` `!=` `===` and
the like; `font-ligatures = false` turns that off.

### Keys and the menu

Every key goes to the program in the tab, except one: **`ctrl+]`** (shown as
`^]`) opens kc's menu. Each action in it has a key beside it; press the key,
or click the action, and the menu closes. So `^] t` opens a tab and `^] h`
the history, and there's nothing to remember: the menu shows it all.
Press `^]` twice to send it to the program. `--prefix` picks another key.

```
┌─ ^] kc menu ──────────────────────────────────────────────────────────────────┐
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

In `kc --tui`, in terminals that report every key (Ghostty, kitty,
WezTerm, foot, recent iTerm2), kc's direct keys work too: `ctrl+shift+t` for a new tab,
`ctrl+tab` for the next one, `alt+1`–`alt+9` to go to one, and
`ctrl+shift` with `h`, `f`, `j`, `s` or `l` for history, folders, jump,
scripts and layouts. [DOCUMENTATION.md](DOCUMENTATION.md#direct-keys-in-kc---tui)
lists them all.

### Tabs

The current tab is highlighted; `◆` marks a pinned tab. A tab is named
after the program running in it, or its folder, until you name it.

| Icon | Means |
|---|---|
| `⠋` (spinning) | working: a command is producing output, or an agent says it's working |
| `●` | needs you: an agent is waiting, or something rang the bell |
| `✓` `✗` | a command that took 10 seconds or more finished, in a tab you weren't looking at |
| `◆` | pinned |
| `◌` | a pinned tab whose shell exited: `enter` starts a new one |

Click a tab to go to it, drag it to move it, double-click to rename it and
middle-click to close it. When a pinned tab's shell exits, the tab stays;
`enter` starts a new shell in it.

### Claude Code and other agents

kc knows when Claude Code, Codex, Aider, Gemini, opencode, Goose, Amp,
Cursor Agent or Crush is running in a tab, and shows the spinner while their output changes. For an exact icon,
add kc's hooks to Claude Code:

```sh
kc hook claude    # prints the hooks to add to ~/.claude/settings.json
```

Any program can set its tab's icon with `kc status working`,
`kc status attention "Approve the edit?"`, `kc status done`,
`kc status failed`, `kc status idle` or `kc status clear`; outside kc it
does nothing. Programs that use the
Program Status Protocol (OSC 7501) or report progress (OSC 9;4) are
understood without changes.

### Your shell

kc loads a small integration into zsh, bash (4 or later for everything;
the bash 3.2 that comes with macOS reports commands but can't take them
from kc), fish and PowerShell, without changing your dotfiles. It tells kc each
command, its folder and result, which is what the history, folders,
scripts and tab icons use. `--no-integration` turns it off. For a shell
kc didn't start, for example over ssh, `kc integration zsh` prints the
script to source. Shells that mark their prompts themselves (OSC 133, as
fish, Starship and others can) get prompt jumps, `✓`/`✗` marks and output
copying without it, over ssh too.

Commands that start with a space aren't saved in kc's history, as in your
shell. The first time kc starts, it imports your shell's history.

### Cut, copy and paste

- **Paste** with your terminal's usual key (Cmd+V, ctrl+shift+v). kc asks
  before pasting several lines at a prompt.
- **Select** by dragging (double-click a word, triple-click a line). The
  selection is copied when you let go. Hold shift to select in a program
  that uses the mouse, such as vim.
- **Copy** with `^] y` or `ctrl+shift+c`. In Ghostty, run
  `kc --setup-ghostty` for the one line of config that lets Cmd+C copy kc's
  selection.
- **Cut** with `^] X` or `ctrl+shift+x` removes the selected part of the
  command you're typing and copies it.
- `^] o` copies the last command's output.

Over ssh, or on Linux without wl-clipboard, xclip or xsel, kc copies
through your terminal (OSC 52). Programs in kc can set the clipboard the
same way, but never read it.

### Search and hints

`^] /` searches everything the tab has printed, highlighting matches as
you type; a capital letter makes case matter. `↑` and `↓` go to older and
newer matches, `enter` selects one (copying it), `esc` goes back.

`^] space` labels every URL, path, `file:line`, git hash and IP address on
screen with a letter or two. Type a label to copy that text, or type it
with shift to paste it at the cursor: handy for the file in a compiler
error, or the commit you want to check out. Press `space` first to open it
instead: a URL in your browser, a file in your editor at that line.

Commands that failed or took a second or more get a mark at the right of
their line: `✓ 2.1s` or `✗ 1`. Click a mark to select that command's output.

### Layouts

`^] L`, then type a name and `ctrl+s`, saves your tabs as a layout: their
names, folders, colours, pins, and the command running in each. Start kc
with `kc --layout NAME` (or `layout = NAME` in the config file) and they
all open, each typing its command when its shell is ready. Layouts are
plain files in `~/.config/kc/layouts/` that you can write by hand:

```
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

A project can carry its own commands in a `.kc` file, one per line, with
comments above as descriptions. `^] s` shows them first:

```
# Deploy the site to staging
deploy: ./scripts/deploy.sh staging
logs: kubectl logs -f deploy/web
```

### Actions

`^] a` runs your own actions: a few commands kept under a name in
`~/.config/kc/actions`. kc asks for each `$1`, `$2`… they use in a small
popup, shows the commands filled in to run or cancel (`action-review =
false` skips that), then runs them one line at a time, stopping if one
fails. Give an action a code of one or two letters and `^] a` then the
code runs it: `^] a cp` below. In the window, `ctrl+a` adds an action,
`ctrl+e` changes one, `ctrl+y` clones it and `ctrl+d` deletes it;
`ctrl+o` opens the file.

```
# Commit everything and push it
action commit-push
  # code: cp
  # $1: commit message
  git add .
  git commit -m "$1"
  git push origin $2
```

### More

- `^] k` chooses a tab's colour, which fills the whole tab. The `tab-colours`
  setting colours tabs by rule: `tab-colours = ssh*prod*=red, ~/git/work/*=blue`.
- `^] n` while a command runs: a desktop notification when it finishes.
  In a tab running Claude Code (or another agent), it notifies each time
  Claude finishes or needs you while you're in another tab or app, until
  Claude exits. `notify-after = 30` does that for every command, or
  Claude turn, over 30 seconds in a tab you aren't looking at.
- `^] B` broadcasts: what you type goes to every tab, until `^] B` again.
  The footer says so the whole time.
- `^] R` records the tab to `~/kc-recordings/` for
  [asciinema](https://asciinema.org); `^] R` again stops.
- `^] l` logs every tab's output to a text file in `~/kc-logs/`, named
  after the tab if you named it and the date and time it started
  (`build-2026-12-08-091500.log`), or just the date and time. Colours and
  cursor movement are left out, and so are full-screen programs such as vim.
  It's off until you turn it on, and then stays on, next time too, until
  `^] l` again.

## Keys

In the menu, after `^]`:

| Key | Action | Key | Action |
|---|---|---|---|
| `t` | new tab | `h` | history |
| `x` | close tab | `f` | folders |
| `1`–`9` | go to tab | `j` | jump to a frequent folder |
| `←` `→` | previous / next tab | `s` | scripts and project commands |
| `<` `>` | move tab | `a` `L` | your actions, layouts |
| `r` | rename tab | `y` `X` `v` | copy, cut, paste |
| `p` | pin / unpin | `o` | copy the last output |
| `k` | this tab's colour | `/` | search the output |
| `u` | reopen closed tab | `space` | hints |
| `n` | notify when done | `↑` `↓` | previous / next prompt |
| `B` | broadcast to every tab | `z` | zen: hide the bars |
| `R` | record for asciinema | `c` | colours (the theme) |
| `l` | log every tab to a file | `w` | what's new |
| `\|` `-` | split the pane beside, below | `shift+←↑↓→` | go to the pane that way |
| `;` | next pane | `ctrl+←↑↓→` | move the divider |
| `=` | equal pane sizes | `Z` | zoom the pane |
| `S` | settings | `K` | clear the scrollback |
| `?` | help | `q` | quit |

`shift+pgup` and `shift+pgdn` scroll back, and `shift+home` and
`shift+end` go to the top and bottom; the mouse wheel scrolls too. In the
history and folder windows, type to filter, `enter` to use, `tab` to switch
what's shown and `esc` to close; the footer of each window lists its keys.

## Options

```
kc [options] [folder]

      --theme NAME     colour theme: blue, kooper, bw, wb, amber or green
      --shell PATH     the shell for new tabs (default $SHELL)
      --prefix KEY     the prefix key (default ctrl+])
      --restore WHAT   tabs to reopen from last time: all, pinned or none
      --layout NAME    also open a layout's tabs
      --no-integration don't load kc's shell integration
      --gui            open the window (the default where there's a screen)
      --tui            run in this terminal
      --setup-ghostty  print the Ghostty setting for Cmd+C, and exit
  -v, --version        print the version and exit
  -h, --help           show the help and exit
```

Change settings in the settings window (`⌘,` in the window, `^] S`
anywhere): it saves them to `~/.config/kc/config`, which you can also
edit, one `name = value` per line:

```
theme = bw
clock-format = %H:%M
restore = pinned
```

`kc --help` lists every setting: `ui` (`auto`, `gui` or `tui`), `font`,
`font-size`, `font-ligatures`, `scrollback`, `copy-on-select`,
`paste-confirm`, `clipboard-write` (which programs may set the clipboard), `restore-content`, `history-on-up` (↑ at an empty prompt opens the history
window), `esc-clears` (esc at a prompt clears what's typed), `action-review` (show an action filled in before it runs), `layout`, `tab-colours`, `notify-after`, `command-marks`,
`record-folder`, `log-folder` and the rest.

`KC_THEME` and `KC_UI` set the defaults for `--theme` and `ui`, and
`KC_FOREGROUND=1` keeps the window attached to the terminal that started
it. [DOCUMENTATION.md](DOCUMENTATION.md#configuration-reference) has
every setting with its default.

## Safety

kc runs the programs you start, as you; it adds nothing between them and
your system. A few things it does on purpose:

- Programs can't make kc act on their behalf: the shell integration's
  messages carry a secret only that tab's shell knows, and kc ignores the
  rest. Programs can set the clipboard but not read it.
- Titles, folder names and notifications from programs are cleaned of
  escape sequences before kc shows them or passes them on.
- Pastes are cleaned of escape sequences, so pasted text can't end
  bracketed paste early and run commands.
- kc's history (`~/.local/state/kc/history.jsonl`), recordings and logs
  are readable only by you. Recordings and logs never contain kc's own
  messages with the tab's secret, and if a program prints the secret, as
  `env` does, they show `[KC_NONCE]` instead.
- Broadcast only sends what you type while the footer says BROADCAST.

Report security problems privately: see [SECURITY.md](SECURITY.md).

## Versions

`kc --version` prints the version, the release name and the build:

```
$ kc --version
Kooper Console 1.2.0 "Starlight"
A terminal with tabs, history and folders.

  Version:     1.2.0
  Release:     Starlight
  Released:    2026-12-22
  ...
```

`^] w` shows what's new. Every release is listed in
[CHANGELOG.md](CHANGELOG.md).

## Building

Needs Go 1.27 or later, and for the window a C compiler (cgo): Xcode's
command line tools on macOS; on Linux, gcc and the X11, Wayland, EGL and
Vulkan headers (on Debian and Ubuntu: `libwayland-dev libx11-dev
libx11-xcb-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev
libffi-dev libxcursor-dev libvulkan-dev`). Without cgo, kc builds without
its window. `make help` lists every target.

```sh
make            # build bin/kc
make run        # build and run
make app        # build Kooper Console.app (macOS)
make check      # gofmt check, vet, staticcheck, tests with the race detector (what CI runs)
make vuln       # known vulnerabilities in the dependencies and Go itself (govulncheck; CI runs it too)
make install    # install kc into $GOBIN or $GOPATH/bin
make package    # release archives, SHA256SUMS and release notes in dist/
make docs       # regenerate CHANGELOG.md and THIRD_PARTY_LICENSES.md
make godoc      # browse the code's doc comments at http://localhost:6060
make godoc-site # write them as a static HTML site in apidocs/
```

[DOCUMENTATION.md](DOCUMENTATION.md) is the full user guide;
[docs/development.md](docs/development.md) describes the code layout and
the tests.

## Contributing

Bug reports, ideas and pull requests are welcome: see
[CONTRIBUTING.md](CONTRIBUTING.md).

## Licence

Kooper Console is licensed under the [Apache License 2.0](LICENSE).
Copyright 2026 Colin Meeks. The `kc` binary includes open source modules
under their own licences, listed in
[THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
