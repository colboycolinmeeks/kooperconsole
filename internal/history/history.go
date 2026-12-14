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
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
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

// Store is the history file and its entries in memory, oldest first.
type Store struct {
	mu      sync.Mutex
	path    string
	entries []Entry
}

// Open reads the history file. A missing file is an empty history; lines
// that can't be read are skipped.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) == nil && e.Cmd != "" {
			s.entries = append(s.entries, e)
		}
	}
	return s, sc.Err()
}

// Recordable reports whether cmd goes into history: not blank, and not
// starting with a space (the shells' "ignore space" convention, also used
// by kc for the commands it types itself).
func Recordable(cmd string) bool {
	return strings.TrimSpace(cmd) != "" && !strings.HasPrefix(cmd, " ")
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
	if len(s.entries) > Max {
		s.entries = append([]Entry(nil), s.entries[len(s.entries)-Keep:]...)
		return s.rewrite()
	}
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

func (s *Store) rewrite() error {
	var buf bytes.Buffer
	for _, e := range s.entries {
		b, _ := json.Marshal(e)
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Remove deletes every entry for cmd.
func (s *Store) Remove(cmd string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.entries[:0]
	for _, e := range s.entries {
		if e.Cmd != cmd {
			out = append(out, e)
		}
	}
	s.entries = out
	if s.path == "" {
		return nil
	}
	return s.rewrite()
}

// Import adds entries from the shell's own history, before kc's own (they
// are older), and saves them.
func (s *Store) Import(entries []Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(append([]Entry(nil), entries...), s.entries...)
	if len(s.entries) > Max {
		s.entries = s.entries[len(s.entries)-Keep:]
	}
	if s.path == "" {
		return nil
	}
	return s.rewrite()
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
// ("- cmd: …" / "  when: …"). Multi-line zsh commands (lines ending in \)
// are joined.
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
	}
	return ""
}
