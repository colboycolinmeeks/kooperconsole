// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"context"
	"errors"
	"os"
	"os/exec"

	"github.com/charmbracelet/x/xpty"
)

// ptyConn is the terminal end kc reads the program's output from and
// writes its input to: a ConPTY on Windows.
type ptyConn interface {
	Read([]byte) (int, error)
	Write([]byte) (int, error)
	Close() error
	Resize(cols, rows int) error
	Fd() uintptr
}

func startPty(cmd *exec.Cmd, cols, rows int) (ptyConn, error) {
	p, err := xpty.NewConPty(cols, rows)
	if err != nil {
		return nil, err
	}
	if err := p.Start(cmd); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

// waitCmd waits for the program: Go's own Wait doesn't work with ConPTY.
func waitCmd(cmd *exec.Cmd) error { return xpty.WaitProcess(context.Background(), cmd) }

// hangup ends the program; Windows has no SIGHUP.
func hangup(p *os.Process) { _ = p.Kill() }

func kill(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

// foregroundGroup isn't known on Windows.
func foregroundGroup(ptyConn) (int, error) { return 0, errors.New("not supported") }
