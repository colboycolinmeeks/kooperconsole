// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package term

import (
	"bytes"
	"encoding/binary"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// processInfo reads a process's name and arguments with sysctl, without
// cgo: kern.proc.pid for the name, kern.procargs2 for the arguments.
func processInfo(pid int) (Process, bool) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return Process{}, false
	}
	comm := kp.Proc.P_comm[:]
	if i := bytes.IndexByte(comm, 0); i >= 0 {
		comm = comm[:i]
	}
	p := Process{Pid: pid, Name: string(comm)}
	if raw, err := unix.SysctlRaw("kern.procargs2", pid); err == nil {
		p.Args = parseProcargs2(raw)
		if len(p.Args) > 0 && len(p.Name) >= 15 {
			// p_comm is cut at 16 bytes; argv[0] has the whole name.
			p.Name = filepath.Base(p.Args[0])
		}
	}
	return p, true
}

// parseProcargs2 reads kern.procargs2: argc (int32), the executable's path,
// padding NULs, then argc NUL-terminated arguments.
func parseProcargs2(b []byte) []string {
	if len(b) < 4 {
		return nil
	}
	argc := int(binary.LittleEndian.Uint32(b))
	b = b[4:]
	i := bytes.IndexByte(b, 0)
	if i < 0 {
		return nil
	}
	b = b[i:]
	for len(b) > 0 && b[0] == 0 {
		b = b[1:]
	}
	var args []string
	for len(args) < argc && len(b) > 0 {
		j := bytes.IndexByte(b, 0)
		if j < 0 {
			args = append(args, string(b))
			break
		}
		args = append(args, string(b[:j]))
		b = b[j+1:]
	}
	return args
}
