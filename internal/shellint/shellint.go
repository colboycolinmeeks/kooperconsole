// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package shellint holds kc's shell integration scripts (zsh, bash, fish,
// PowerShell)
// and says how to start each shell so that it loads them without anyone
// editing their dotfiles: ZDOTDIR for zsh, --rcfile for bash, XDG_DATA_DIRS
// for fish, -Command for PowerShell, as Ghostty and VS Code do.
package shellint

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed all:scripts
var scripts embed.FS

// Kind is the shell kc knows how to integrate with: "zsh", "bash", "fish",
// "pwsh" (PowerShell, also Windows's own powershell.exe), or "" for any
// other. The path may use / or \.
func Kind(shell string) string {
	switch strings.TrimPrefix(filepath.Base(shell), "-") {
	case "zsh":
		return "zsh"
	case "bash":
		return "bash"
	case "fish":
		return "fish"
	}
	name := strings.ToLower(shell[strings.LastIndexAny(shell, `/\`)+1:])
	switch strings.TrimSuffix(strings.TrimPrefix(name, "-"), ".exe") {
	case "pwsh", "pwsh-preview", "powershell":
		return "pwsh"
	}
	return ""
}

// IsCmd reports whether shell is the Windows Command Prompt (cmd.exe),
// which kc types different commands for. The path may use / or \.
func IsCmd(shell string) bool {
	name := shell[strings.LastIndexAny(shell, `/\`)+1:]
	name = strings.ToLower(name)
	return name == "cmd.exe" || name == "cmd"
}

// Install writes the scripts to dir (replacing older copies) and returns
// it. dir is created private to the user.
func Install(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	err := fs.WalkDir(scripts, "scripts", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(path, "scripts"), "/")
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		b, err := scripts.ReadFile(path)
		if err != nil {
			return err
		}
		tmp := target + ".tmp"
		if err := os.WriteFile(tmp, b, 0o600); err != nil {
			return err
		}
		return os.Rename(tmp, target)
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

// Script returns the integration script for a shell, for
// `kc integration SHELL`.
func Script(kind string) (string, error) {
	name := map[string]string{"zsh": "scripts/kc.zsh", "bash": "scripts/kc.bash", "fish": "scripts/fish/vendor_conf.d/kc.fish",
		"pwsh": "scripts/kc.ps1", "powershell": "scripts/kc.ps1"}[kind]
	if name == "" {
		return "", fmt.Errorf("no integration for %q (have: zsh, bash, fish, pwsh)", kind)
	}
	b, err := scripts.ReadFile(name)
	return string(b), err
}

// Launch is how to start a shell.
type Launch struct {
	Argv []string // Argv[0] is the path to run
	Arg0 string   // the name the shell sees: "-zsh" makes a login shell
	Env  []string
}

// pwshLoad has PowerShell load kc's script. It has no double quotes, which
// Windows command lines make hard to pass.
const pwshLoad = ". ([scriptblock]::Create([IO.File]::ReadAllText([IO.Path]::Combine($env:KC_INTEGRATION, 'kc.ps1'))))"

// Prepare returns how to start shell (a path) as a login shell, with the
// integration in dir loaded when integrate is true. env is the environment
// to start from; the result adds what the integration needs.
func Prepare(shell, dir string, integrate bool, env []string) Launch {
	base := filepath.Base(shell)
	l := Launch{Argv: []string{shell}, Arg0: "-" + base, Env: env}
	kind := Kind(shell)
	if !integrate || dir == "" || kind == "" {
		return l
	}
	l.Env = setEnv(l.Env, "KC_INTEGRATION", dir)
	switch kind {
	case "zsh":
		orig, had := lookup(env, "ZDOTDIR")
		if had {
			l.Env = setEnv(l.Env, "KC_ZDOTDIR", orig)
		} else {
			l.Env = setEnv(l.Env, "KC_ZDOTDIR", "")
		}
		l.Env = setEnv(l.Env, "ZDOTDIR", filepath.Join(dir, "zsh"))
	case "bash":
		// A login bash ignores --rcfile, so start an interactive one and let
		// kc's bashrc read the login files.
		l.Arg0 = base
		l.Argv = []string{shell, "--rcfile", filepath.Join(dir, "bashrc"), "-i"}
		l.Env = setEnv(l.Env, "KC_BASH_LOGIN", "1")
	case "pwsh":
		// After your profile. The script is read and run as text because
		// Windows, by default, runs no script files at all.
		l.Argv = []string{shell, "-NoExit", "-Command", pwshLoad}
	case "fish":
		orig, _ := lookup(env, "XDG_DATA_DIRS")
		l.Env = setEnv(l.Env, "KC_XDG_DATA_DIRS", orig)
		dirs := dir
		if orig != "" {
			dirs += string(os.PathListSeparator) + orig
		} else {
			dirs += string(os.PathListSeparator) + "/usr/local/share:/usr/share"
		}
		l.Env = setEnv(l.Env, "XDG_DATA_DIRS", dirs)
	}
	return l
}

func lookup(env []string, key string) (string, bool) {
	for i := len(env) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(env[i], "="); ok && k == key {
			return v, true
		}
	}
	return "", false
}

// setEnv returns env with key set to value, replacing any earlier value.
func setEnv(env []string, key, value string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); k != key {
			out = append(out, kv)
		}
	}
	return append(out, key+"="+value)
}

// SetEnv is setEnv for other packages: env with key set to value.
func SetEnv(env []string, key, value string) []string { return setEnv(env, key, value) }

// Unset returns env without key.
func Unset(env []string, key string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if k, _, _ := strings.Cut(kv, "="); k != key {
			out = append(out, kv)
		}
	}
	return out
}
