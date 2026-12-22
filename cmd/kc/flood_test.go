// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"
	"time"
)

// TestEndToEndFloods prints what once froze kc for good: more events than
// the UI can keep up with, and queries nobody reads the answers to.
func TestEndToEndFloods(t *testing.T) {
	for name, cmd := range map[string]string{
		"bells":   `head -c 200000 /dev/zero | tr '\0' '\a'`,
		"titles":  `yes $'\e]2;hi\a' | head -n 20000`,
		"queries": `stty raw -echo; yes $'\e[c' | head -n 20000; sleep 1; stty sane`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := startKC(t, 100, 24, map[string]string{".zshrc": zshrc})
			h.typeText(cmd + "; clear; echo flood-$((40+2))\r")
			h.waitFor("flood-42", 20*time.Second)
			h.typeText("\x1d")
			h.waitFor("reopen closed", 5*time.Second) // kc's menu still opens
		})
	}
}
