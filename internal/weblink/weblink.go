// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package weblink opens web and mail links with the system's own handler,
// and nothing else.
package weblink

import (
	"errors"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
)

// Openable reports whether u is a link kc will hand to the system: web
// and mail links only. Never file: (the system would run what it names:
// an app, a script) nor any other scheme that would start a program, as
// anything shown in a tab can write a link.
func Openable(u string) bool {
	p, err := url.Parse(u)
	if err != nil {
		return false
	}
	switch strings.ToLower(p.Scheme) {
	case "http", "https":
		return p.Host != ""
	case "mailto":
		return p.Opaque != ""
	}
	return false
}

// Open opens u with the system's own handler for it: the browser,
// the mail app. Only links that pass Openable get here: the check is
// made again, so nothing else can be.
func Open(u string) error {
	if !Openable(u) {
		return errors.New("not a web or mail link: " + u)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		// rundll32 is a windowed program, so no console flashes up.
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
