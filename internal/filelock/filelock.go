// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package filelock lets the kcs that are open take turns changing a file
// they share, such as the history.
package filelock

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Wait is how long Lock waits for another kc to finish.
const Wait = 2 * time.Second

// ErrBusy means another kc held the lock for longer than Wait.
var ErrBusy = errors.New("another kc is using it")

// Lock takes the lock for the file at path, a file of its own beside it
// (path.lock), so path itself can be replaced meanwhile. Call unlock when
// done; the system does if the process ends first. Where the file system
// has no locks, Lock succeeds without one.
func Lock(path string) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	for end := time.Now().Add(Wait); ; time.Sleep(5 * time.Millisecond) {
		busy := tryLock(f)
		if !busy {
			return func() { f.Close() }, nil
		}
		if time.Now().After(end) {
			f.Close()
			return nil, fmt.Errorf("%s: %w", path, ErrBusy)
		}
	}
}
