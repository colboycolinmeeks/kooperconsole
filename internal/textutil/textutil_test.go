// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package textutil

import (
	"os/exec"
	"testing"
)

func TestClean(t *testing.T) {
	if got := Clean("ok \x1b]0;evil\a\x9b"); got != "ok ?]0;evil??" {
		t.Errorf("Clean = %q", got)
	}
	if got := OneLine("a\r\nb\tc"); got != "a b c" {
		t.Errorf("OneLine = %q", got)
	}
	if got := Pad("日本語", 5); got != "日本…" {
		t.Errorf("Pad wide = %q", got)
	}
	if got := TruncLeft("/a/very/long/path", 8); got != "…ng/path" {
		t.Errorf("TruncLeft = %q", got)
	}
	if Plural(1, "tab", "tabs") != "1 tab" || Plural(3, "tab", "tabs") != "3 tabs" {
		t.Error("Plural")
	}
}

func TestShellQuote(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("needs sh")
	}
	for _, s := range []string{"plain/path", "with space", "it's", "$(echo injected);echo injected `echo x`", "a\"b", ""} {
		q := ShellQuote(s)
		out, err := exec.Command("sh", "-c", "printf %s "+q).Output()
		if err != nil || string(out) != s {
			t.Errorf("ShellQuote(%q) = %s gave %q, %v", s, q, out, err)
		}
	}
}

func TestCmdQuote(t *testing.T) {
	for s, want := range map[string]string{
		`C:\Users\colin`:       `C:\Users\colin`,
		`D:\work\kc-1.0`:       `D:\work\kc-1.0`,
		`C:\Program Files\Git`: `"C:\Program Files\Git"`,
		`C:\a&b\(x)`:           `"C:\a&b\(x)"`,
		`C:\it's here`:         `"C:\it's here"`,
		`C:\Users\colin\é`:     `"C:\Users\colin\é"`,
		"":                     `""`,
	} {
		if got := CmdQuote(s); got != want {
			t.Errorf("CmdQuote(%q) = %s, want %s", s, got, want)
		}
	}
}
