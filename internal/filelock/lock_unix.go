// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package filelock

import (
	"errors"
	"os"
	"syscall"
)

// tryLock takes the lock on f, or reports that another process has it.
func tryLock(f *os.File) (busy bool) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR)
}
