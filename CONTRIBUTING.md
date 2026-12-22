# Contributing to Kooper Console

Thanks for your interest in Kooper Console! Bug reports, ideas, documentation
fixes and code are all welcome.

By taking part you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Ways to help

- **Report a bug:** open an [issue](https://github.com/colboycolinmeeks/kooperconsole/issues/new/choose).
  Include the output of `kc --version`, the options you ran it with, your
  terminal, shell and operating system, and the steps that cause it.
- **Suggest a feature:** open an issue describing what you want to do and
  why.
- **Fix something:** issues labelled `good first issue` are a good start.
  For anything bigger than a small fix, please open an issue first so we can
  agree on the approach before you spend time on it.
- **Security problems:** please **don't** open a public issue; see
  [SECURITY.md](SECURITY.md).

## Development setup

You need Go (see `go.mod`; Go downloads a newer toolchain automatically if
needed), `make` and a terminal. The shell integration tests run zsh, bash
and fish when they're installed, and skip the ones that aren't.

```sh
git clone https://github.com/colboycolinmeeks/kooperconsole.git
cd kooperconsole
make            # builds ./bin/kc
make check      # gofmt check, go vet, staticcheck and the tests with the race detector: what CI runs
make vuln       # govulncheck: known vulnerabilities in the dependencies and Go; CI runs it too
./bin/kc
```

[docs/development.md](docs/development.md) explains the code layout and the
build and release targets.

## Making a change

1. Fork the repository and create a branch from `main`.
2. Make your change, with tests. The UI is a Bubble Tea model, so tests
   send it keys and check what `View()` draws; the end-to-end tests in
   `cmd/kc` run the real kc in a pseudo-terminal. See
   [docs/development.md](docs/development.md#testing).
3. Keep the documentation in step: user-visible behaviour (keys, options,
   environment variables) goes in [README.md](README.md) and
   [DOCUMENTATION.md](DOCUMENTATION.md), the `--help` text
   (`internal/app/help.go`, where a test checks every option is listed) and
   the help screen (`^] ?`, made from the actions in `internal/ui/keys.go`).
4. Run `make check`. Tests fail if `CHANGELOG.md` or
   `THIRD_PARTY_LICENSES.md` is out of date (run `make docs`), or if a Go
   file lacks the licence header.
5. Open a pull request and fill in the template.

### Code style

- `gofmt` formatting (`make fmt`), and `go vet` clean.
- Every Go file starts with the licence header:

  ```go
  // Copyright 2026 Colin Meeks
  // SPDX-License-Identifier: Apache-2.0
  ```

  Keep that header in files you change. You keep the copyright in your own
  contributions; there is no CLA to sign.
- Prefer small, focused pull requests. Commit messages in the style
  `feat: …`, `fix: …`, `docs: …` are appreciated but not required.
- Anything kc shows outside the pane that comes from a program or from disk
  (titles, file names, folders, commands) must go through `textutil.Clean`
  (`textutil.Pad` and `Truncate` already do this).
- Programs in a tab must not be able to make kc act for them: kc's own
  escape sequences need the tab's nonce, and nothing a program sends may
  read the clipboard or reach the host terminal unchecked. Changes here
  need a test.
- New dependencies need a good reason, and must have a licence compatible
  with Apache 2.0 (MIT, BSD, Apache 2.0 and similar).

### Release notes

If your change is something users will notice, add a line to the notes of
the next release at the top of `Releases` in
[internal/version/version.go](internal/version/version.go), or mention it in
the pull request and the maintainer will. Those notes become **What's new**
(`^] w`), `CHANGELOG.md` and the GitHub release description.

## Licence

Kooper Console is licensed under the [Apache License 2.0](LICENSE). Under
section 5 of that licence, any contribution you intentionally submit for
inclusion (for example as a pull request) is licensed under the same terms,
unless you clearly state otherwise. Only submit work that you wrote or have
the right to submit under this licence.
