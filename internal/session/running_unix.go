// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package session

import (
	"os"
	"syscall"
)

// lockRunning takes the lock alone if it can (alone), then shares it so
// the next kc sees this one. ok is false if no lock could be taken.
func lockRunning(f *os.File) (alone, ok bool) {
	fd := int(f.Fd())
	alone = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB) == nil
	// From alone to shared, or waiting for a shared lock while another kc
	// is just starting and holds it alone for a moment.
	return alone, syscall.Flock(fd, syscall.LOCK_SH) == nil
}
