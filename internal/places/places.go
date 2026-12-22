// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package places knows about folders: listing one for the folder browser,
// remembering the ones you use (frecency, as z and zoxide do) for jump, and
// reading a folder's git branch for the location line.
package places

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/colboycolinmeeks/kooperconsole/internal/filelock"
)

// Entry is a file or folder in a listing.
type Entry struct {
	Name    string
	Dir     bool
	Link    bool // a symlink (Dir says what it points to)
	Size    int64
	ModTime time.Time
}

// List reads a folder: folders first, then files, each by name ignoring
// case. Names starting with "." are left out unless hidden.
func List(dir string, hidden bool) ([]Entry, error) {
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(des))
	for _, d := range des {
		if !hidden && strings.HasPrefix(d.Name(), ".") {
			continue
		}
		e := Entry{Name: d.Name(), Dir: d.IsDir(), Link: d.Type()&os.ModeSymlink != 0}
		if info, err := d.Info(); err == nil {
			e.Size, e.ModTime = info.Size(), info.ModTime()
		}
		if e.Link {
			if st, err := os.Stat(filepath.Join(dir, d.Name())); err == nil {
				e.Dir = st.IsDir()
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// visit is one folder's record.
type visit struct {
	Count float64 `json:"n"`
	Last  int64   `json:"t"`
}

// Store remembers the folders you go to. Several kcs may be open, sharing
// the file: Save adds what's changed here to what's in the file by then.
type Store struct {
	mu     sync.Mutex
	path   string
	dirs   map[string]*visit
	recent map[string]*visit // visits since the last Save
	forgot map[string]bool   // folders forgotten since then
}

// MaxPlaces caps the folders remembered: past it, the lowest scores go.
const MaxPlaces = 2000

// Open reads places.json; a missing file is an empty store.
func Open(path string) (*Store, error) {
	dirs, err := read(path)
	return &Store{path: path, dirs: dirs, recent: map[string]*visit{}, forgot: map[string]bool{}}, err
}

// read is the folders in the file at path, none if there's no such file.
func read(path string) (map[string]*visit, error) {
	dirs := map[string]*visit{}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return dirs, nil
	}
	if err != nil {
		return dirs, err
	}
	err = json.Unmarshal(b, &dirs)
	for d, v := range dirs {
		if v == nil {
			delete(dirs, d)
		}
	}
	if dirs == nil {
		dirs = map[string]*visit{}
	}
	return dirs, err
}

// Visit counts a visit to dir.
func (s *Store) Visit(dir string, now time.Time) {
	if dir == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	add(s.dirs, dir, visit{1, now.Unix()})
	add(s.recent, dir, visit{1, now.Unix()})
	if len(s.dirs) > MaxPlaces {
		s.trim(now)
	}
}

// add adds visits to dir to those in dirs.
func add(dirs map[string]*visit, dir string, more visit) {
	v := dirs[dir]
	if v == nil {
		v = &visit{}
		dirs[dir] = v
	}
	v.Count += more.Count
	v.Last = max(v.Last, more.Last)
}

func (s *Store) trim(now time.Time) {
	type kv struct {
		dir   string
		score float64
	}
	all := make([]kv, 0, len(s.dirs))
	for d, v := range s.dirs {
		all = append(all, kv{d, score(v, now)})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].score > all[j].score })
	for _, x := range all[MaxPlaces*9/10:] {
		delete(s.dirs, x.dir)
	}
}

// score is frecency: visits, weighted by how recent the last one was.
func score(v *visit, now time.Time) float64 {
	age := now.Sub(time.Unix(v.Last, 0))
	switch {
	case age < time.Hour:
		return v.Count * 4
	case age < 24*time.Hour:
		return v.Count * 2
	case age < 7*24*time.Hour:
		return v.Count / 2
	}
	return v.Count / 4
}

// Save writes places.json: what's in it now, which another kc may have
// changed, with the visits and the folders forgotten here since last time.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return nil
	}
	unlock, err := filelock.Lock(s.path)
	if err != nil {
		return err
	}
	defer unlock()
	if dirs, err := read(s.path); err == nil { // else it's damaged: write ours
		for d := range s.forgot {
			delete(dirs, d)
		}
		for d, v := range s.recent {
			add(dirs, d, *v)
		}
		s.dirs = dirs
		if len(s.dirs) > MaxPlaces {
			s.trim(time.Now())
		}
	}
	b, err := json.Marshal(s.dirs)
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	clear(s.recent)
	clear(s.forgot)
	return nil
}

// Forget removes dir.
func (s *Store) Forget(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.dirs, dir)
	delete(s.recent, dir)
	s.forgot[dir] = true
}

// Query returns the folders matching filter, best first. Every word of
// filter must appear in the path, in order, ignoring case; a match in the
// last part of the path counts double. Folders that no longer exist are
// left out.
func (s *Store) Query(filter string, now time.Time) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	words := strings.Fields(strings.ToLower(filter))
	type kv struct {
		dir   string
		score float64
	}
	var hits []kv
	for d, v := range s.dirs {
		ld := strings.ToLower(d)
		pos, ok := 0, true
		for _, w := range words {
			i := strings.Index(ld[pos:], w)
			if i < 0 {
				ok = false
				break
			}
			pos += i + len(w)
		}
		if !ok {
			continue
		}
		sc := score(v, now)
		if len(words) > 0 && strings.Contains(strings.ToLower(filepath.Base(d)), words[len(words)-1]) {
			sc *= 2
		}
		hits = append(hits, kv{d, sc})
	}
	sort.Slice(hits, func(i, j int) bool {
		if math.Abs(hits[i].score-hits[j].score) > 1e-9 {
			return hits[i].score > hits[j].score
		}
		return hits[i].dir < hits[j].dir
	})
	var out []string
	for _, h := range hits {
		if st, err := os.Stat(h.dir); err == nil && st.IsDir() {
			out = append(out, h.dir)
		}
	}
	return out
}

// GitBranch returns the branch of the git repository dir is in, from
// .git/HEAD, without running git: "" outside a repository, the short
// commit when HEAD is detached.
func GitBranch(dir string) string {
	for d := dir; ; {
		gitPath := filepath.Join(d, ".git")
		if st, err := os.Stat(gitPath); err == nil {
			head := filepath.Join(gitPath, "HEAD")
			if !st.IsDir() {
				// A worktree or submodule: ".git" is a file saying "gitdir: PATH".
				b, err := os.ReadFile(gitPath)
				if err != nil {
					return ""
				}
				gd := strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir:"))
				if !filepath.IsAbs(gd) {
					gd = filepath.Join(d, gd)
				}
				head = filepath.Join(gd, "HEAD")
			}
			b, err := os.ReadFile(head)
			if err != nil {
				return ""
			}
			h := strings.TrimSpace(string(b))
			if ref, ok := strings.CutPrefix(h, "ref: refs/heads/"); ok {
				return ref
			}
			if len(h) >= 7 {
				return h[:7]
			}
			return h
		}
		parent := filepath.Dir(d)
		if parent == d {
			return ""
		}
		d = parent
	}
}

// Tilde writes path with the home folder as ~.
func Tilde(path, home string) string {
	if home == "" || home == "/" {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}

// Expand turns a leading ~ into home. It takes ~/ everywhere, and ~\ on
// Windows, where Tilde writes it.
func Expand(path, home string) string {
	if path == "~" {
		return home
	}
	for _, p := range []string{"~/", "~" + string(filepath.Separator)} {
		if rest, ok := strings.CutPrefix(path, p); ok {
			return filepath.Join(home, rest)
		}
	}
	return path
}
