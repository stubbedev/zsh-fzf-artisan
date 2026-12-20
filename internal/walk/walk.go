package walk

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"sync"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	memoListings cache.MemoTable = iota

	errListing = "decoding the memoized listing of %s: %w"

	opOpen       = "open"
	opReadDirent = "readdirent"
	opClose      = "close"
)

type Entry struct {
	Name string
	Dir  bool
}

type listing struct {
	modTime int64
	entries []Entry
	found   bool
}

type pending[T any] struct {
	once sync.Once
	v    T
}

func memoize[T any](mu *sync.Mutex, done map[string]*pending[T], key string, build func() T) T {
	mu.Lock()
	p, ok := done[key]
	if !ok {
		p = &pending[T]{}
		done[key] = p
	}
	mu.Unlock()
	p.once.Do(func() { p.v = build() })
	return p.v
}

type hit struct {
	dir   string
	entry cache.MemoEntry
}

type readListing struct {
	dir     string
	stamp   cache.Stamp
	entries []Entry
}

type Walker struct {
	mu     sync.Mutex
	memo   *cache.Memo
	listed map[string]*pending[listing]
	trees  map[string]*pending[*Tree]
	hits   []hit
	reads  []readListing
	errs   []error
	slots  chan struct{}
}

func New(memo *cache.Memo) *Walker {
	return &Walker{memo: memo, listed: map[string]*pending[listing]{}, trees: map[string]*pending[*Tree]{}, slots: make(chan struct{}, runtime.GOMAXPROCS(0))}
}

func (w *Walker) List(dir string) []Entry { return w.list(dir).entries }

func (w *Walker) list(dir string) listing {
	return memoize(&w.mu, w.listed, dir, func() listing { return w.read(dir) })
}

func (w *Walker) read(dir string) listing {
	change, err := cache.ChangeOf(dir)
	if err != nil {
		return listing{}
	}
	stamp := change.ChangeStamp()
	if entries, ok := w.memoized(dir, stamp); ok {
		return listing{modTime: change.ModTime, entries: entries, found: true}
	}
	entries, err := readDir(dir)
	if err == nil {
		w.mu.Lock()
		w.reads = append(w.reads, readListing{dir, stamp, entries})
		w.mu.Unlock()
	}
	return listing{modTime: change.ModTime, entries: entries, found: true}
}

func (w *Walker) memoized(dir string, stamp cache.Stamp) ([]Entry, bool) {
	w.mu.Lock()
	e, ok := w.memo.Lookup(memoListings, dir)
	w.mu.Unlock()
	if !ok || !e.Fresh(func(string) cache.Stamp { return stamp }) {
		return nil, false
	}
	entries, err := decodeEntries(e.Data())
	w.mu.Lock()
	defer w.mu.Unlock()
	if err != nil {
		w.errs = append(w.errs, fmt.Errorf(errListing, dir, err))
		return nil, false
	}
	w.hits = append(w.hits, hit{dir, e})
	return entries, true
}

func (w *Walker) Encode(keep func(dir string) bool) ([]byte, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !slices.ContainsFunc(w.reads, func(r readListing) bool { return keep(r.dir) }) {
		return nil, false
	}
	for _, h := range w.hits {
		w.memo.Add(memoListings, h.dir, h.entry.Deps(), h.entry.Data())
	}
	for _, r := range w.reads {
		if keep(r.dir) {
			w.memo.Add(memoListings, r.dir, []cache.Dep{{Path: r.dir, Stamp: r.stamp}}, encodeEntries(r.entries))
		}
	}
	w.memo.KeepUnvisited(memoListings, stampOf)
	return w.memo.Encode(), true
}

func (w *Walker) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return errors.Join(w.errs...)
}

func stampOf(dir string) cache.Stamp {
	change, err := cache.ChangeOf(dir)
	if err != nil {
		return cache.Stamp{}
	}
	return change.ChangeStamp()
}

func sortEntries(entries []Entry) []Entry {
	slices.SortFunc(entries, func(a, b Entry) int { return cmp.Compare(a.Name, b.Name) })
	return entries
}

func encodeEntries(entries []Entry) string {
	var enc cache.Encoder
	enc.Int(len(entries))
	for _, e := range entries {
		enc.String(e.Name)
		enc.Bool(e.Dir)
	}
	return string(enc.Bytes())
}

func decodeEntries(data string) ([]Entry, error) {
	dec := cache.NewDecoder(data)
	out := make([]Entry, dec.Len())
	for i := range out {
		out[i] = Entry{Name: dec.String(), Dir: dec.Bool()}
	}
	return out, dec.End()
}

func (w *Walker) spawn(wg *sync.WaitGroup, visit func()) {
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

func join(dir, name string) string { return dir + string(filepath.Separator) + name }

func (w *Walker) PHP(dir string, visit func(path string)) {
	for _, e := range w.List(dir) {
		path := join(dir, e.Name)
		if e.Dir {
			w.PHP(path, visit)
			continue
		}
		visit(path)
	}
}

func (w *Walker) ConsoleDirs(roots []string) []string {
	var mu sync.Mutex
	var found []string
	var searches sync.WaitGroup
	var search func(dir string)
	search = func(dir string) {
		for _, e := range w.List(dir) {
			if !e.Dir {
				continue
			}
			path := join(dir, e.Name)
			if e.Name == project.ConsoleDir {
				mu.Lock()
				found = append(found, path)
				mu.Unlock()
				continue
			}
			w.spawn(&searches, func() { search(path) })
		}
	}
	for _, root := range roots {
		w.spawn(&searches, func() { search(root) })
	}
	searches.Wait()
	slices.Sort(found)
	return slices.Compact(found)
}
