// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package filelock

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "file")
	unlock, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path); !errors.Is(err, ErrBusy) {
		t.Errorf("a second Lock: %v, want ErrBusy", err)
	}
	time.AfterFunc(50*time.Millisecond, unlock)
	unlock, err = Lock(path) // waits its turn
	if err != nil {
		t.Fatal(err)
	}
	unlock()
}
