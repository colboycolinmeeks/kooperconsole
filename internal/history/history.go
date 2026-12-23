// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package history is kc's record of the commands run in its tabs: the
// command, its folder, how it ended and how long it took, one JSON line
// each in history.jsonl.
package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/colboycolinmeeks/kooperconsole/internal/filelock"
)

// Entry is one command run.
type Entry struct {
	Cmd   string    `json:"cmd"`
	Dir   string    `json:"dir,omitempty"`
	Exit  int       `json:"exit"`
	Start time.Time `json:"start"`
	Ms    int64     `json:"ms,omitempty"`
	Tab   string    `json:"tab,omitempty"`
	// Imported entries came from the shell's own history file: no folder,
	// result or duration.
	Imported bool `json:"imported,omitempty"`
}

// Limits on the file: past Max lines it is rewritten with the newest Keep.
const (
	Max  = 60000
	Keep = 50000
)

// maxCmd is the longest command recorded, in bytes: one longer is a paste
// gone wrong, or data. It's left out, not cut short, which could make it
// do something else when run again. maxLine is the longest line read back:
// room for any command up to maxCmd, written as JSON.
const (
	maxCmd  = 256 << 10
	maxLine = 2 << 20
)

// Store is the history file and its entries in memory, oldest first.
//
// Several kcs may be open, sharing the file. Each adds to it, and one that
// has to write it anew (Remove, Import, or past Max) starts from what's in
// the file by then, not from its own memory, all with the file locked.
type Store struct {
	mu      sync.Mutex
	path    string
	entries []Entry
}

// Open reads the history file. A missing file is an empty history; lines
// that can't be read are skipped.
func Open(path string) (*Store, error) {
	entries, err := read(path)
	return &Store{path: path, entries: entries}, err
}

// read is the entries in the file at path, none if there's no such file.
func read(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var entries []Entry
	r := bufio.NewReaderSize(f, 64*1024)
	var line []byte
	long := false // the line is past maxLine: skip to its end
	for {
		part, err := r.ReadSlice('\n')
		if long = long || len(line)+len(part) > maxLine; !long {
			line = append(line, part...)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		var e Entry
		if !long && json.Unmarshal(line, &e) == nil && e.Cmd != "" {
			entries = append(entries, e)
		}
		line, long = line[:0], false
		if err == io.EOF {
			return entries, nil
		}
		if err != nil {
			return entries, err
		}
	}
}

// Recordable reports whether cmd goes into history: not blank, and not
// starting with a space (the shells' "ignore space" convention, also used
// by kc for the commands it types itself), nor longer than maxCmd.
func Recordable(cmd string) bool {
	return strings.TrimSpace(cmd) != "" && !strings.HasPrefix(cmd, " ") && len(cmd) <= maxCmd
}

// Add records an entry and appends it to the file.
func (s *Store) Add(e Entry) error {
	if !Recordable(e.Cmd) {
		return nil
	}
	e.Cmd = strings.TrimRight(e.Cmd, " \t\r\n")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, e)
	if s.path == "" {
		return nil
	}
	// Even without the lock it's added: at worst it's lost, if another kc
	// is writing the file anew just now.
	unlock, err := filelock.Lock(s.path)
	if err == nil {
		defer unlock()
	}
	if err := s.appendFile(e); err != nil {
		return err
	}
	if len(s.entries) > Max && err == nil {
		return s.rewrite(func(es []Entry) []Entry { return es })
	}
	return nil
}

// appendFile adds e to the end of the file.
func (s *Store) appendFile(e Entry) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	b, _ := json.Marshal(e)
	_, err = f.Write(append(b, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// rewrite changes the entries in the file with change, keeps the newest if
// there are too many, and writes it anew; they become the ones in memory
// too. If the file can't be read whole it's left alone. The file must be
// locked.
func (s *Store) rewrite(change func([]Entry) []Entry) error {
	entries, err := read(s.path)
	if err != nil {
		return err
	}
	entries = newest(change(entries))
	var buf bytes.Buffer
	for _, e := range entries {
		b, _ := json.Marshal(e)
		buf.Write(b)
		buf.WriteByte('\n')
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	s.entries = entries
	return nil
}

// newest is entries, or the newest Keep of them if there are more than Max.
func newest(entries []Entry) []Entry {
	if len(entries) > Max {
		return append([]Entry(nil), entries[len(entries)-Keep:]...)
	}
	return entries
}

// change applies change to the entries, in the file and in memory.
func (s *Store) change(change func([]Entry) []Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		s.entries = newest(change(s.entries))
		return nil
	}
	unlock, err := filelock.Lock(s.path)
	if err != nil {
		return err
	}
	defer unlock()
	return s.rewrite(change)
}

// Remove deletes every entry for cmd.
func (s *Store) Remove(cmd string) error {
	return s.change(func(entries []Entry) []Entry {
		return slices.DeleteFunc(entries, func(e Entry) bool { return e.Cmd == cmd })
	})
}

// Import adds entries from the shell's own history, before kc's own (they
// are older), and saves them.
func (s *Store) Import(entries []Entry) error {
	return s.change(func(own []Entry) []Entry {
		var out []Entry
		for _, e := range entries {
			if len(e.Cmd) <= maxCmd {
				out = append(out, e)
			}
		}
		return append(out, own...)
	})
}

// Len is the number of entries.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}

// Scope narrows a query.
type Scope struct {
	Tab string // only commands run in this tab
	Dir string // only commands run in this folder
}

// Query returns matching entries, newest first, one per command (its latest
// run). filter matches anywhere in the command, ignoring case; several
// words must all match.
func (s *Store) Query(filter string, scope Scope) []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	words := strings.Fields(strings.ToLower(filter))
	seen := map[string]bool{}
	var out []Entry
	for i := len(s.entries) - 1; i >= 0; i-- {
		e := s.entries[i]
		if seen[e.Cmd] {
			continue
		}
		if scope.Tab != "" && e.Tab != scope.Tab || scope.Dir != "" && e.Dir != scope.Dir {
			continue
		}
		lc := strings.ToLower(e.Cmd)
		ok := true
		for _, w := range words {
			if !strings.Contains(lc, w) {
				ok = false
				break
			}
		}
		if ok {
			seen[e.Cmd] = true
			out = append(out, e)
		}
	}
	return out
}

// ReadShellHistory reads a shell's history file: zsh (plain or extended,
// ": START:DURATION;CMD"), bash (with or without "#TIME" lines) or fish
// ("- cmd: …" / "  when: …"), or PowerShell ("pwsh", plain). Multi-line
// commands of zsh (lines ending in \) and PowerShell (in `) are joined.
func ReadShellHistory(path, kind string) ([]Entry, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// zsh writes "metafied" bytes for non-ASCII; undo it.
	if kind == "zsh" {
		b = unmetafy(b)
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	var out []Entry
	switch kind {
	case "fish":
		var cur *Entry
		for _, l := range lines {
			switch {
			case strings.HasPrefix(l, "- cmd: "):
				if cur != nil {
					out = append(out, *cur)
				}
				cmd := strings.NewReplacer(`\n`, "\n", `\\`, `\`).Replace(strings.TrimPrefix(l, "- cmd: "))
				cur = &Entry{Cmd: cmd, Imported: true}
			case strings.HasPrefix(l, "  when: ") && cur != nil:
				if n, err := strconv.ParseInt(strings.TrimPrefix(l, "  when: "), 10, 64); err == nil {
					cur.Start = time.Unix(n, 0)
				}
			}
		}
		if cur != nil {
			out = append(out, *cur)
		}
	default:
		var when time.Time
		for i := 0; i < len(lines); i++ {
			l := lines[i]
			if kind == "bash" && strings.HasPrefix(l, "#") {
				if n, err := strconv.ParseInt(l[1:], 10, 64); err == nil {
					when = time.Unix(n, 0)
					continue
				}
			}
			if kind == "zsh" && strings.HasPrefix(l, ": ") {
				if meta, cmd, ok := strings.Cut(l[2:], ";"); ok {
					if n, err := strconv.ParseInt(strings.SplitN(meta, ":", 2)[0], 10, 64); err == nil {
						when = time.Unix(n, 0)
					}
					l = cmd
				}
			}
			for kind == "pwsh" && strings.HasSuffix(l, "`") && i+1 < len(lines) {
				i++
				l = l[:len(l)-1] + "\n" + lines[i]
			}
			for kind == "zsh" && strings.HasSuffix(l, `\`) && i+1 < len(lines) {
				i++
				l = l[:len(l)-1] + "\n" + lines[i]
			}
			if strings.TrimSpace(l) != "" {
				out = append(out, Entry{Cmd: l, Start: when, Imported: true})
			}
			when = time.Time{}
		}
	}
	return out, nil // history files are already oldest first
}

// unmetafy undoes zsh's history encoding: 0x83 followed by a byte XOR 32.
func unmetafy(b []byte) []byte {
	if bytes.IndexByte(b, 0x83) < 0 {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] == 0x83 && i+1 < len(b) {
			i++
			out = append(out, b[i]^32)
			continue
		}
		out = append(out, b[i])
	}
	return out
}

// ShellHistoryFile is where a shell keeps its history: $HISTFILE if set,
// else the shell's default.
func ShellHistoryFile(kind, home, histfile string) string {
	if histfile != "" {
		return histfile
	}
	switch kind {
	case "zsh":
		return filepath.Join(home, ".zsh_history")
	case "bash":
		return filepath.Join(home, ".bash_history")
	case "fish":
		dir := os.Getenv("XDG_DATA_HOME")
		if dir == "" {
			dir = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(dir, "fish", "fish_history")
	case "pwsh":
		// PSReadLine's: Windows PowerShell and PowerShell 7 share it.
		const name = "ConsoleHost_history.txt"
		if runtime.GOOS == "windows" {
			return filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "PowerShell", "PSReadLine", name)
		}
		dir := os.Getenv("XDG_DATA_HOME")
		if dir == "" {
			dir = filepath.Join(home, ".local", "share")
		}
		return filepath.Join(dir, "powershell", "PSReadLine", name)
	}
	return ""
}
