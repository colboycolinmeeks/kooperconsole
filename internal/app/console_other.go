// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package app

// releaseConsole does nothing: only Windows gives kc a console of its own.
func releaseConsole() {}
