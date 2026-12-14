// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Command kc is Kooper Console: a terminal with tabs, history and folders
// that runs inside your terminal.
package main

import (
	"os"

	"github.com/colboycolinmeeks/kooperconsole/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
}
