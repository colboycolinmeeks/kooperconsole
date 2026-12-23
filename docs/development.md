# Development

## Building and testing

You need Go (see `go.mod`; Go downloads a newer toolchain automatically if
needed) and `make`. Run `make help` for every target.

| Target | What it does |
|---|---|
| `make` / `make build` | Build `bin/kc`, stamping the build date (the version comes from `internal/version/version.go`) |
| `make run ARGS="--theme bw"` | Build and run (the window; `ARGS=--tui` for the terminal) |
| `make app` | Build `bin/Kooper Console.app` (macOS) |
| `make install-app` | Build and install the app: to /Applications on macOS; to `~/git/bin` and the app menu on Linux |
| `make debug` | Build with debug symbols and the race detector |
| `make test` / `make test-race` | Run the tests |
| `make cover` | Coverage summary, plus `coverage.html` |
| `make check` | Format check, `go vet`, staticcheck and the tests with the race detector, as CI runs them |
| `make vuln` | Look for known vulnerabilities in the dependencies and in Go itself (govulncheck, pinned in the Makefile). A CI job of its own, as one can be found without any change to kc |
| `make fmt` / `make lint` | `gofmt`; `go vet` and staticcheck (pinned in the Makefile, fetched by `go run`) |
| `make docs` | Regenerate `CHANGELOG.md` and `THIRD_PARTY_LICENSES.md` |
| `make godoc` | Browse the code's doc comments as a local pkg.go.dev at http://localhost:6060 (pkgsite, pinned in the Makefile) |
| `make godoc-site` | Write the doc comments as a static HTML site in `apidocs/`, internal packages included (doc2go, pinned in the Makefile) |
| `make licenses` | Regenerate just `THIRD_PARTY_LICENSES.md` (run it after changing dependencies) |
| `make version` | Print the version that will be built |
| `make release` | Build into `dist/` for Linux, macOS, FreeBSD and Windows (with the window where cgo can be used; set `PLATFORMS` for fewer) |
| `make winres` | Make the icon, version and manifest resources for `kc.exe` (the release workflow runs it; the files aren't kept in git) |
| `make macos-app` | Build the universal, signed (and, given credentials, notarised) `Kooper Console.app` into `dist/` |
| `make package` | `make release`, then archives, `SHA256SUMS` and `RELEASE_NOTES.md` in `dist/` |
| `make install` / `make uninstall` | Install `kc` into `$GOBIN` (or `$GOPATH/bin`), or remove it |
| `make deploy` | Copy `bin/kc` to `~/git/bin` |
| `make clean` | Remove build output |

`CHANGELOG.md` and `THIRD_PARTY_LICENSES.md` are generated. Tests (and CI)
fail if they don't match the code, so run `make docs` after changing release
notes or dependencies. Every Go file must start with the licence header (see
[CONTRIBUTING.md](../CONTRIBUTING.md#code-style)).

To try a change without touching your own settings, run kc with its own
config and state:

```sh
XDG_CONFIG_HOME=/tmp/kc-try XDG_STATE_HOME=/tmp/kc-try ./bin/kc
```

`KC_FOREGROUND=1` keeps the window attached to the terminal you started it
from, so you see what it prints.

The window needs cgo: Xcode's command line tools on macOS, and on Linux gcc
and the headers listed in the README's Building section.

## Layout

```
cmd/kc/main.go         entry point: calls app.Run
cmd/kc/e2e_test.go     end-to-end tests: the real kc in a pseudo-terminal
internal/app/          flags, config file, --help, --version, kc status/hook/integration
internal/ui/           the Bubble Tea program: tabs, keys, mouse, windows, drawing, themes;
                       engine.go is the same, for the window (no tab bar)
internal/gui/          the window (Gio): tab strip, text grid, keys, mouse, tab menu
internal/term/         one tab's terminal: the pty (ConPTY on Windows), the emulator, kc's escape sequences, the foreground program
internal/shellint/     the zsh, bash, fish and PowerShell integration scripts, and how each shell is started with them
internal/history/      kc's command history, and importing the shell's
internal/places/       folder listings, frequent folders, the git branch
internal/tasks/        scripts from package.json, deno.json, composer.json, Makefile, justfile, Taskfile, mise.toml,
                       Cargo.toml, pyproject.toml, Gradle, Maven and Rakefile
internal/session/      the tabs saved between runs; config and state folders
internal/config/       the config file, and changing one setting in place (the settings window)
internal/layout/       layouts: sets of tabs to open (^] L, kc --layout)
internal/useraction/   your actions (^] a): the actions file, its $1 $2… values, saving one in place
internal/clipboard/    the system clipboard (pbcopy, wl-copy, xclip, xsel)
internal/textutil/     making text safe for the terminal; fitting it to columns
internal/version/      the version, release notes, --version text, CHANGELOG generation
assets/                the icon: icon.svg (the Kooper paw from kooperutilities' favicon,
                       with KC on it), PNGs at 32, 128 and 512, kc.icns and Info.plist for the macOS app
```

## Testing

Each package has its own tests, next to the code.

- **The UI** is a Bubble Tea model, so it can be tested without a terminal:
  `testModel` builds one whose tabs have emulators but no processes, `press`
  sends keys (`press(m, "ctrl+]", "t")`), `ev` delivers what a shell would
  report, and `screen` returns what `View()` draws without colours.
  `TestFooterFitsEveryWidth` draws every width from 20 to 200 columns.
- **The window** (`internal/gui`) is drawn headlessly and its pixels
  checked; input goes in through Gio's `input.Router`. Run with
  `KC_FRAMES=/some/folder` to save each frame as a PNG.
- **The terminal** (`internal/term`) is fed bytes with `Feed` and checked
  through `LineText`, `Render` and the events it sends.
- **The shell integration** tests start real zsh, bash, fish and PowerShell (each is
  skipped if not installed), type into them, and check the events kc gets
  back, including requests that put text on the command line.
- **End to end**, `cmd/kc` builds kc and runs it in a pseudo-terminal with
  an emulator standing in for your terminal, in a temporary home folder. It
  types keys and waits for text on the screen. Run with `KC_SCREENS=1` to
  log the screens it checks:

  ```sh
  KC_SCREENS=1 go test ./cmd/kc/ -run TestEndToEnd -v
  ```

- **The command** is `app.Run(args, stdout, stderr)`, which returns the exit
  code. `TestHelpDocumentsEveryFlag` fails if an option is missing from
  `--help`.

## Trying it by hand

The window's tests draw frames headlessly, which can't show focus, input
methods, real fonts, screens of different scales, the menu bar or a
screen reader. Before each release, try these in the window (`make run`,
or `bin/kc`), on macOS and, where you can, Windows and Linux. A clean
config keeps your own tabs out of it:

```sh
XDG_CONFIG_HOME=$(mktemp -d) XDG_STATE_HOME=$(mktemp -d) KC_FOREGROUND=1 bin/kc
```

**Window and tabs**

- [ ] Resize the window, quit, reopen: same size (and place, on macOS).
  Move it to a screen with another scale and back; it keeps its size.
- [ ] `⌘T`, `⌘W`, `⌘1`–`⌘9`, `⌘⇧[` `⌘⇧]`, dragging a tab, right-click a
  tab: colours (the strip shows the colour), pin, close.
- [ ] Quit with `⌘Q` and from the menu bar with a tab running `sleep 60`:
  it asks. Reopen: tabs, names, colours and what they showed come back.

**Split panes and settings**

- [ ] `⌘D`, `⌘⇧D`, `⌘⌥` arrows, click a pane, drag a divider, `⌘⇧↩`,
  `⌘W` on a pane: the cursor and typing are in the right pane, and the
  scrollbar sits at its edge. Quit and reopen: the split comes back.
- [ ] `⌘,`: change the theme, the font size and a bool setting; they apply,
  and the config file keeps its comments.

**Keys and text**

- [ ] Typing with an input method (Japanese or Chinese), with dead keys
  (`⌥e e` → é), and emoji from the Edit menu's Emoji & Symbols.
- [ ] `esc` at a prompt clears what's typed; in vim it's vim's.
- [ ] `⌘K` with a long scrollback: it's gone, the prompt is at the top
  with what you'd typed. In `top`, `⌘K` leaves the screen alone.
- [ ] Every menu bar menu: each item does what its key does.

**Mouse and clipboard**

- [ ] Hold `⌘` over a URL without moving the mouse: it's underlined;
  `⌘`-click opens it; let go of `⌘`: the underline goes.
- [ ] Scroll back: the scrollbar shows; drag it to the top and bottom,
  click its track; it goes a moment after you're back at the bottom.
- [ ] Select and `⌘C`, paste with `⌘V` into kc and into another app;
  paste three lines at a prompt (it asks); paste one line ending in a
  newline (it doesn't run).
- [ ] In one tab, `printf '\e]52;c;%s\a' $(printf hi | base64)`: "Copied";
  the same from a background tab (`sleep 3; printf …`, then switch):
  "Kept the clipboard".

**Screen reader (macOS)**

- [ ] With VoiceOver on (`⌘F5`), `VO+L` reads the line with the cursor,
  `ls` output is read as it comes, and "Copied to the clipboard" is
  announced.

## CI

[CI](../.github/workflows/ci.yml) runs on every push to `main` and every
pull request: `make check` and a build with the window on Ubuntu and macOS,
`make release` (every platform builds) on Ubuntu, and `go vet`, a build
and the tests on Windows. On Linux, CI first removes group and world write access from the runner's
zsh function folders (`compaudit`), or zsh's `compinit` stops every test
shell to ask about them. The Windows job doesn't fail the run yet
(`continue-on-error`): many tests still assume POSIX paths and shells.
Once they pass there, remove that line.

## The macOS app

`make app` builds `bin/Kooper Console.app` for this Mac and signs it.
macOS remembers the permissions given to an app (Accessibility, and the
folders it may open) by its signature, and counts what programs in its tabs
do as the app's own. Signed ad hoc, every build is a new app to macOS and
those permissions go back to off. To keep them, make a certificate once:
Keychain Access → Certificate Assistant → Create a Certificate, named
`kc dev`, type **Code Signing**. `make app` uses it when the keychain has
it, or another named by `KC_SIGN_IDENTITY`. The first time, macOS asks
whether codesign may use the key: **Always Allow**. Give the permissions
once more after the first signed build; later builds keep them.

`make macos-app` ([scripts/macos-app.sh](../scripts/macos-app.sh)) builds
`dist/kc-VERSION-macos-app.zip`: **Kooper Console.app** with one universal
binary (Apple silicon and Intel), signed with the hardened runtime and
[the entitlements](../assets/kc.entitlements) a terminal needs (macOS
counts what programs in its tabs do as the app's own). Without
credentials it's signed ad hoc, which is fine for this Mac only.

To sign and notarise it, you need an Apple Developer account:

1. A **Developer ID Application** certificate (Xcode → Settings →
   Accounts → Manage Certificates, or developer.apple.com). Export it with
   its private key from Keychain Access as a `.p12`, with a password.
2. An **App Store Connect API key** for notarising (App Store Connect →
   Users and Access → Integrations → Keys, "Developer" access): the
   `AuthKey_XXXX.p8` file, its key ID and the issuer ID.

On your Mac:

```sh
MACOS_SIGN_IDENTITY="Developer ID Application: NAME (TEAMID)" \
NOTARY_KEY=~/keys/AuthKey_XXXX.p8 NOTARY_KEY_ID=XXXX NOTARY_ISSUER=… \
make macos-app
```

(or keep the notary credentials in the keychain once, with `xcrun
notarytool store-credentials kc`, and pass `NOTARY_PROFILE=kc`).

For releases, add these as the repository's Actions secrets (Settings →
Secrets and variables → Actions):

| Secret | |
|---|---|
| `MACOS_CERTIFICATE` | the `.p12`, base64: `base64 -i cert.p12 \| pbcopy` |
| `MACOS_CERTIFICATE_PASSWORD` | its password |
| `MACOS_SIGN_IDENTITY` | `Developer ID Application: NAME (TEAMID)` |
| `NOTARY_KEY` | the contents of `AuthKey_XXXX.p8` |
| `NOTARY_KEY_ID`, `NOTARY_ISSUER` | the key's ID and the issuer ID |

The Release workflow then signs, notarises and staples the app on its Mac
runner, and publishes it with the archives. Without the secrets, it
publishes the app signed ad hoc, with a warning in the run, and adds
[the steps to open it](../.github/release-macos-unsigned.md) (Open Anyway
in System Settings) to the release notes.

## Signing kc.exe

Unsigned, `kc.exe` gets SmartScreen's *Windows protected your PC*. Signed,
it names its publisher; SmartScreen may still ask until the certificate or
the file has built up a reputation.

Certificate authorities now keep the key on hardware or in a service of
theirs, so signing means an account with a service, not a file. `make
release` signs each `kc.exe` it builds when these are set, with
[scripts/windows-sign.sh](../scripts/windows-sign.sh). It uses
[Jsign](https://ebourg.github.io/jsign/), which works with most services
and needs Java. For releases, add them as Actions secrets:

| Secret | Azure Artifact Signing | SSL.com eSigner |
|---|---|---|
| `WINDOWS_SIGN_STORETYPE` | `TRUSTEDSIGNING` | `ESIGNER` |
| `WINDOWS_SIGN_STOREPASS` | `tenantId\|clientId\|clientSecret` | `username\|password` |
| `WINDOWS_SIGN_KEYSTORE` | the region's endpoint, such as `weu.codesigning.azure.net` | |
| `WINDOWS_SIGN_ALIAS` | `account/profile` | the credential ID, if there are several |
| `WINDOWS_SIGN_KEYPASS` | | the base64 TOTP secret |

Jsign's page has the values for other services. Without the secrets, the
workflow publishes `kc.exe` unsigned, with a warning in the run, and adds
[the steps to open it](../.github/release-windows-unsigned.md) to the
release notes. Once a release is signed, take the SmartScreen steps out of
the README's Windows section, as the Gatekeeper ones from its macOS section
once that app is notarised.

## Screenshots

`make screenshots` redraws `docs/images/window.png`, in the README, and
`docs/images/social-preview.png`, the picture shown with links to the
repository. It's kc's real window, drawn off screen, with real shells in a
made-up project
([screenshot_test.go](../internal/gui/screenshot_test.go)), so nothing of
yours is in it. Run it on a Mac, for the same fonts, when the window's look
changes. GitHub takes the social preview only by hand: **Settings → General
→ Social preview → Edit**.

## Homebrew and winget

`make packages`, run once a release is published, writes both from its
`SHA256SUMS` ([scripts/packages.sh](../scripts/packages.sh)):

- **Homebrew:** [Casks/kooper-console.rb](../Casks/kooper-console.rb).
  This repository is its own tap, so the cask is out as soon as it's on
  `main`. Once the app is notarised, run it with `NOTARISED=1`, which drops
  the note about Open Anyway. Homebrew's main cask list takes only
  notarised apps that are well enough known.
- **winget:** the three files in [packaging/winget](../packaging/winget).
  They reach `winget install` through a pull request to
  [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs), which
  holds them in `manifests/c/ColinMeeks/KooperConsole/VERSION/`. On Windows,
  check them first with `winget validate --manifest packaging\winget`, and
  try them with `winget settings --enable LocalManifestFiles` and
  `winget install --manifest packaging\winget`.

## Versions and releases

The version is `Version` in [internal/version/version.go](../internal/version/version.go),
and `Releases` in the same file holds the notes for every release, newest
first. Those notes are shown by **What's new** (`^] w`), and generate
`CHANGELOG.md` and the GitHub release description.

To make a release:

1. Bump `Version` and add an entry at the top of `Releases` with the
   version, a name, today's date and the notes.
2. Update the release badge and the `kc --version` example in `README.md`,
   and the version at the top of `DOCUMENTATION.md`
   (`TestReadmeMentionsVersion` checks the badge).
3. Run `make docs` and `make check`, go through
   [Trying it by hand](#trying-it-by-hand), and commit and push.
4. Optionally, a dry run: **Actions → Release → Run workflow** on `main`
   checks and builds everything as a release would, without publishing.
   The archives and the release notes are the run's artifacts, to try
   before tagging.
5. Tag and push:

   ```sh
   git tag -a v1.0.0 -m "Kooper Console 1.0.0"
   git push origin v1.0.0
   ```

6. When the release is out, run `make packages`, commit what it wrote and
   push it, and send winget its pull request
   ([Homebrew and winget](#homebrew-and-winget)).

The [Release workflow](../.github/workflows/release.yml) checks that the tag
matches `Version`, runs `make check`, and builds every platform with
`make package`, each where its window can be built:

| Runner | Builds |
|---|---|
| `macos-15-intel` | `darwin-amd64`, `darwin-arm64`, and the universal `macos-app` |
| `ubuntu-22.04` | `linux-amd64`, `windows-amd64`, `windows-arm64` (with `make winres` first, for the icon and version in `kc.exe`), and `freebsd-amd64` (without the window) |
| `ubuntu-22.04-arm` | `linux-arm64` |

Linux is built on the oldest Ubuntu GitHub offers so the binaries run on
glibc 2.35 and later. The workflow then publishes one GitHub release with
the archives, one `SHA256SUMS`, and the release notes followed by
[the table of downloads](../.github/release-downloads.md).
