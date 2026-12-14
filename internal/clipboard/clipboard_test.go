// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package clipboard

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestCommand(t *testing.T) {
	have := func(names ...string) func(string) (string, error) {
		return func(n string) (string, error) {
			for _, h := range names {
				if h == n {
					return "/usr/bin/" + n, nil
				}
			}
			return "", exec.ErrNotFound
		}
	}
	cases := []struct {
		goos    string
		wayland bool
		paste   bool
		tools   []string
		want    string
	}{
		{"darwin", false, false, []string{"pbcopy"}, "pbcopy"},
		{"darwin", false, true, []string{"pbpaste"}, "pbpaste"},
		{"linux", true, false, []string{"wl-copy", "xclip"}, "wl-copy"},
		{"linux", false, false, []string{"wl-copy", "xclip"}, "xclip -selection clipboard"},
		{"linux", false, true, []string{"xsel"}, "xsel --clipboard --output"},
		{"linux", true, true, []string{"wl-paste"}, "wl-paste --no-newline"},
	}
	for _, c := range cases {
		argv, err := Command(c.goos, c.wayland, c.paste, have(c.tools...))
		if err != nil || strings.Join(argv, " ") != c.want {
			t.Errorf("%+v: %v %v", c, argv, err)
		}
	}
	if _, err := Command("linux", false, false, have()); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no tools: %v", err)
	}
}
