package phpsrc

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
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

func WalkTree(dir string) *Tree {
	return treeWalk{slots: make(chan struct{}, runtime.GOMAXPROCS(0))}.dir(dir)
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
		out = append(out, cache.Dep{Path: filepath.Join(t.path, e.name), Stamp: e.stamp})
	}
	return out
}

type treeWalk struct{ slots chan struct{} }

func (w treeWalk) dir(dir string) *Tree {
	info, err := os.Stat(dir)
	if err != nil {
		return &Tree{}
	}
	listed := ReadDir(dir)
	t := &Tree{path: dir, modTime: info.ModTime().UnixNano(), entries: make([]treeEntry, 0, len(listed))}
	var subdirs sync.WaitGroup
	for _, e := range listed {
		name := e.Name()
		switch {
		case e.IsDir():
			if !project.Ignored(name) {
				t.entries = append(t.entries, treeEntry{name: name})
				slot := &t.entries[len(t.entries)-1]
				w.spawn(&subdirs, func() { slot.dir = w.dir(filepath.Join(dir, name)) })
			}
		case e.Type().IsRegular() && project.IsPHP(name):
			if info, err := e.Info(); err == nil {
				t.entries = append(t.entries, treeEntry{name: name, stamp: cache.InfoStamp(info)})
			}
		}
	}
	subdirs.Wait()
	return t
}

func (w treeWalk) spawn(wg *sync.WaitGroup, visit func()) {
	select {
	case w.slots <- struct{}{}:
		wg.Go(func() {
			defer func() { <-w.slots }()
			visit()
		})
	default:
		visit()
	}
}

func ReadDir(dir string) []os.DirEntry {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	entries, _ := f.ReadDir(-1)
	return entries
}
