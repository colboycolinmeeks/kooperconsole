// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"os"
	"path/filepath"
)

// held keeps the running lock's file open for as long as kc runs: closing
// it (or the garbage collector doing so) would let the lock go.
var held *os.File

// MarkRunning notes that this kc is running, for as long as the process
// lives, and says whether it is the only one. Every kc holds a shared lock
// on running.lock in the state folder; the first tries for it alone, and
// gets it only if no other kc is open. The system lets go of the lock when
// the process ends, however it ends, so a crash leaves nothing behind.
//
// If the lock can't be made, kc behaves as if it were alone.
func MarkRunning(state string) (alone bool) {
	if state == "" || held != nil {
		return true
	}
	if err := os.MkdirAll(state, 0o700); err != nil {
		return true
	}
	f, err := os.OpenFile(filepath.Join(state, "running.lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return true
	}
	alone, ok := lockRunning(f)
	if !ok {
		f.Close()
		return true
	}
	held = f
	return alone
}
