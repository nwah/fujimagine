package tnfs

import (
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

// FS is a set of read-only in-memory files. Directories exist implicitly, as
// the parents of files.
type FS struct {
	mu    sync.RWMutex
	files map[string]*file
}

type file struct {
	path string
	data []byte
	mod  time.Time
}

type entry struct {
	name string
	dir  bool
	size int
	mod  time.Time
}

// NewFS returns an empty file system.
func NewFS() *FS { return &FS{files: map[string]*file{}} }

func clean(p string) string { return path.Clean("/" + p) }

// Put stores data at p, replacing what was there. A client that already has
// the old file open keeps reading the old contents. The caller must not modify
// data afterwards.
func (f *FS) Put(p string, data []byte) {
	p = clean(p)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[p] = &file{path: p, data: data, mod: time.Now()}
}

// Remove deletes p and everything under it.
func (f *FS) Remove(p string) {
	p = clean(p)
	f.mu.Lock()
	defer f.mu.Unlock()
	for name := range f.files {
		if name == p || strings.HasPrefix(name, p+"/") {
			delete(f.files, name)
		}
	}
}

func (f *FS) file(p string) *file {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.files[clean(p)]
}

func under(dir string) string {
	if dir == "/" {
		return "/"
	}
	return dir + "/"
}

func (f *FS) isDir(p string) bool {
	p = clean(p)
	if p == "/" {
		return true
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	for name := range f.files {
		if strings.HasPrefix(name, under(p)) {
			return true
		}
	}
	return false
}

// list returns the entries of dir, directories first, each group by name.
func (f *FS) list(dir string) []entry {
	prefix := under(clean(dir))
	seen := map[string]bool{}
	var out []entry
	f.mu.RLock()
	for name, fl := range f.files {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		first, _, deeper := strings.Cut(rest, "/")
		if seen[first] {
			continue
		}
		seen[first] = true
		e := entry{name: first, dir: deeper, mod: fl.mod}
		if !deeper {
			e.size = len(fl.data)
		}
		out = append(out, e)
	}
	f.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].dir != out[j].dir {
			return out[i].dir
		}
		return strings.ToLower(out[i].name) < strings.ToLower(out[j].name)
	})
	return out
}
