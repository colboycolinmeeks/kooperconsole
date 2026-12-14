// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// detach starts this kc again, on its own (a new session, no terminal),
// to open the window; what it writes goes to logPath.
func detach(logPath string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return err
	}
	log, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Env = append(os.Environ(), "KC_FOREGROUND=1")
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
