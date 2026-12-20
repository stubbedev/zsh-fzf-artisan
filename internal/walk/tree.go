package walk

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
)

type Tree struct {
	path    string
	modTime int64
	entries []treeEntry
}

type treeEntry struct {
	name  string
	stamp cache.Stamp
	dir   *Tree
}

func (w *Walker) Tree(dir string) *Tree {
	return memoize(&w.mu, w.trees, dir, func() *Tree { return w.tree(dir) })
}

func (w *Walker) Stamp(path string) cache.Stamp {
	dir := filepath.Dir(path)
	w.mu.Lock()
	_, treed := w.trees[dir]
	w.mu.Unlock()
	if !treed {
		return cache.StampOf(path)
	}
	entries := w.Tree(dir).entries
	i, found := slices.BinarySearchFunc(entries, filepath.Base(path), func(e treeEntry, name string) int { return cmp.Compare(e.name, name) })
	if !found || entries[i].dir != nil {
		return cache.StampOf(path)
	}
	return entries[i].stamp
}

func (w *Walker) tree(dir string) *Tree {
	l := w.list(dir)
	if !l.found {
		return &Tree{}
	}
	t := &Tree{path: dir, modTime: l.modTime, entries: make([]treeEntry, 0, len(l.entries))}
	var subdirs sync.WaitGroup
	for _, e := range l.entries {
		path := join(dir, e.Name)
		if e.Dir {
			t.entries = append(t.entries, treeEntry{name: e.Name})
			slot := &t.entries[len(t.entries)-1]
			w.spawn(&subdirs, func() { slot.dir = w.Tree(path) })
			continue
		}
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			t.entries = append(t.entries, treeEntry{name: e.Name, stamp: cache.InfoStamp(info)})
		}
	}
	subdirs.Wait()
	return t
}

func (t *Tree) Newest() int64 {
	newest := t.modTime
	for _, e := range t.entries {
		if e.dir != nil {
			newest = max(newest, e.dir.Newest())
			continue
		}
		newest = max(newest, e.stamp.ModTime)
	}
	return newest
}

func (t *Tree) Files() []cache.Dep { return t.appendFiles(make([]cache.Dep, 0, t.count())) }

func (t *Tree) TopFiles() []cache.Dep {
	out := make([]cache.Dep, 0, len(t.entries))
	for _, e := range t.entries {
		if e.dir == nil {
			out = append(out, cache.Dep{Path: join(t.path, e.name), Stamp: e.stamp})
		}
	}
	return out
}

func (t *Tree) count() int {
	n := 0
	for _, e := range t.entries {
		if e.dir != nil {
			n += e.dir.count()
			continue
		}
		n++
	}
	return n
}

func (t *Tree) appendFiles(out []cache.Dep) []cache.Dep {
	for _, e := range t.entries {
		if e.dir != nil {
			out = e.dir.appendFiles(out)
			continue
		}
		out = append(out, cache.Dep{Path: join(t.path, e.name), Stamp: e.stamp})
	}
	return out
}
