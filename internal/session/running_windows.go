// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package session

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockRunning takes the lock alone if it can (alone), then shares it so
// the next kc sees this one. ok is false if no lock could be taken.
func lockRunning(f *os.File) (alone, ok bool) {
	h := windows.Handle(f.Fd())
	lock := func(flags uint32) error {
		return windows.LockFileEx(h, flags, 0, 1, 0, new(windows.Overlapped))
	}
	alone = lock(windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY) == nil
	if alone {
		// Windows can't turn a lock shared in place.
		if windows.UnlockFileEx(h, 0, 1, 0, new(windows.Overlapped)) != nil {
			return true, true
		}
	}
	return alone, lock(0) == nil
}
