// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package clipboard copies to and pastes from the system clipboard with
// the tool each system provides.
package clipboard

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ErrRemote means kc is running over ssh: the clipboard that matters is on
// the machine you're sitting at, reached with OSC 52 through your terminal.
var ErrRemote = errors.New("running over ssh: use the terminal's clipboard (OSC 52)")

// ErrUnavailable means no clipboard tool is installed (on Linux and the
// BSDs: wl-clipboard, xclip or xsel). The UI then uses the terminal's
// clipboard (OSC 52) too.
var ErrUnavailable = errors.New("no clipboard tool found: install wl-clipboard, xclip or xsel")

// Remote reports whether kc runs in an ssh session.
func Remote() bool {
	return os.Getenv("SSH_TTY") != "" || os.Getenv("SSH_CONNECTION") != ""
}

// Copy puts text on the system clipboard.
func Copy(text string) error {
	if Remote() {
		return ErrRemote
	}
	args, err := Command(runtime.GOOS, os.Getenv("WAYLAND_DISPLAY") != "", false, exec.LookPath)
	if err != nil {
		return err
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin = strings.NewReader(text)
	return cmd.Run()
}

// Paste returns the text on the system clipboard.
func Paste() (string, error) {
	if Remote() {
		return "", ErrRemote
	}
	args, err := Command(runtime.GOOS, os.Getenv("WAYLAND_DISPLAY") != "", true, exec.LookPath)
	if err != nil {
		return "", err
	}
	out, err := exec.Command(args[0], args[1:]...).Output()
	s := string(out)
	if runtime.GOOS == "windows" {
		s = strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	}
	return s, err
}

// Command picks the command that copies its input (paste false) or prints
// the clipboard (paste true). lookPath reports whether a program is
// installed.
func Command(goos string, wayland, paste bool, lookPath func(string) (string, error)) ([]string, error) {
	switch goos {
	case "darwin":
		if paste {
			return []string{"pbpaste"}, nil
		}
		return []string{"pbcopy"}, nil
	case "windows":
		if paste {
			return []string{"powershell.exe", "-NoProfile", "-Command", "Get-Clipboard -Raw"}, nil
		}
		return []string{"clip.exe"}, nil
	}
	var candidates [][]string
	if paste {
		candidates = [][]string{{"xclip", "-selection", "clipboard", "-o"}, {"xsel", "--clipboard", "--output"}}
		if wayland {
			candidates = append([][]string{{"wl-paste", "--no-newline"}}, candidates...)
		}
	} else {
		candidates = [][]string{{"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}}
		if wayland {
			candidates = append([][]string{{"wl-copy"}}, candidates...)
		}
	}
	for _, c := range candidates {
		if _, err := lookPath(c[0]); err == nil {
			return c, nil
		}
	}
	return nil, ErrUnavailable
}
