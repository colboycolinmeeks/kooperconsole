// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package term

import (
	"os"
	"os/exec"
	"syscall"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// ptyConn is the terminal end kc reads the program's output from and
// writes its input to.
type ptyConn interface {
	Read([]byte) (int, error)
	Write([]byte) (int, error)
	Close() error
	Resize(cols, rows int) error
	Fd() uintptr
}

type unixPty struct{ *os.File }

func (p unixPty) Resize(cols, rows int) error {
	return pty.Setsize(p.File, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

// startPty starts cmd in a new session on a new pseudo-terminal.
func startPty(cmd *exec.Cmd, cols, rows int) (ptyConn, error) {
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		return nil, err
	}
	return unixPty{f}, nil
}

func waitCmd(cmd *exec.Cmd) error { return cmd.Wait() }

// hangup sends SIGHUP to the program's process group, as a terminal does
// when its window closes.
func hangup(p *os.Process) {
	_ = syscall.Kill(-p.Pid, syscall.SIGHUP)
	_ = p.Signal(syscall.SIGHUP)
}

// kill ends the process group of pid.
func kill(pid int) { _ = syscall.Kill(-pid, syscall.SIGKILL) }

// foregroundGroup is the terminal's foreground process group.
func foregroundGroup(p ptyConn) (int, error) {
	return unix.IoctlGetInt(int(p.Fd()), unix.TIOCGPGRP)
}
