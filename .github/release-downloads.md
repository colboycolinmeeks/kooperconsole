## Downloads

| System | File | What's in it |
|---|---|---|
| macOS (Apple silicon and Intel) | `kc-@VERSION@-macos-app.zip` | **Kooper Console.app**: unzip it and move it to Applications |
| macOS, Apple silicon | `kc-@VERSION@-darwin-arm64.tar.gz` | `kc` for the terminal (it opens the same window) |
| macOS, Intel | `kc-@VERSION@-darwin-amd64.tar.gz` | `kc` for the terminal |
| Windows, x64 | `kc-@VERSION@-windows-amd64.zip` | `kc.exe` |
| Windows, ARM | `kc-@VERSION@-windows-arm64.zip` | `kc.exe` |
| Linux, x86-64 | `kc-@VERSION@-linux-amd64.tar.gz` | `kc`, with its `.desktop` file and icon |
| Linux, ARM64 | `kc-@VERSION@-linux-arm64.tar.gz` | `kc`, with its `.desktop` file and icon |
| FreeBSD, x86-64 | `kc-@VERSION@-freebsd-amd64.tar.gz` | `kc`, terminal version only (`kc --tui`) |

**Using a screen reader on Linux or Windows?** Run `kc --tui` in a
terminal: kc's window can't be read there yet.

Each archive also holds the README, changelog and licences. `SHA256SUMS`
lists every file's checksum: `shasum -a 256 -c SHA256SUMS --ignore-missing`
(or `sha256sum -c`) checks what you downloaded.

The [README](https://github.com/colboycolinmeeks/kooperconsole#install)
has the steps for each system.
