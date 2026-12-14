// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"syscall"
	"unsafe"
)

// releaseConsole lets go of the console window Windows opens for kc when
// it's started from Explorer or the Start menu, so only the app's window
// shows. A console kc shares with a shell (started from one) is kept.
func releaseConsole() {
	k := syscall.NewLazyDLL("kernel32.dll")
	list := k.NewProc("GetConsoleProcessList")
	var pids [2]uint32
	n, _, _ := list.Call(uintptr(unsafe.Pointer(&pids[0])), 2)
	if n == 1 {
		k.NewProc("FreeConsole").Call()
	}
}
