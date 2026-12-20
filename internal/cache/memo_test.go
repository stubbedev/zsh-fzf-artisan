package cache_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
)

const (
	memoCases     = "memo.cases"
	memoFields    = 4
	memoFile      = "project.memo"
	contextFile   = "composer.lock"
	memoEnvCases  = "memo_env.cases"
	memoEnvFields = 3
	fileContent   = "<?php\n"
	moreContent   = "// edited\n"

	errLookup        = "Lookup(%s, %q) = %q, %v; want %q"
	errStale         = "Lookup(%s, %q) is stale before any change"
	errFreshAfter    = "Lookup(%s, %q) is fresh after %s changed"
	errMemoFresh     = "Fresh = %v; want %v"
	errUnvisitedLost = "KeepUnvisited dropped the fresh record %q"
	errStaleCarried  = "KeepUnvisited carried the stale record %q"
	errContextKept   = "records survived a changed context file"
	errEnvKept       = "records survived %s changing from %q to %q"
	errCorruptOpened = "byte %d flipped or cut: error %v, records %v; want an error and no records"
	errUnsettledKept = "a record depending on a file modified during the build was kept"
	errSettledLost   = "a settled record was lost: %q"
	errClashKept     = "records that saw two stamps of %s were kept"
)

type memoRecord struct {
	table cache.MemoTable
	key   string
	data  string
	dep   string
}

func memoRecords(t testing.TB) []memoRecord {
	t.Helper()
	var out []memoRecord
	for _, c := range casefile.Fixed(t, memoCases, memoFields) {
		out = append(out, memoRecord{cache.MemoTable(casefile.Int(t, c[0])), c[1], c[2], c[3]})
	}
	return out
}

func writeAt(t testing.TB, path string, mtime time.Time, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

type memoProject struct {
	dir     string
	records []memoRecord
	context cache.Context
	start   time.Time
}

func newMemoProject(t testing.TB) memoProject {
	t.Helper()
	p := memoProject{dir: t.TempDir(), records: memoRecords(t), start: time.Now()}
	p.context = cache.Context{Files: []string{p.path(contextFile)}, Env: memoEnv(t)}
	old := p.start.Add(-time.Hour)
	writeAt(t, p.context.Files[0], old, fileContent)
	for _, r := range p.records {
		writeAt(t, p.path(r.dep), old, fileContent)
	}
	return p
}

func (p memoProject) path(rel string) string { return filepath.Join(p.dir, filepath.FromSlash(rel)) }

func (p memoProject) build(t testing.TB) *cache.Memo {
	t.Helper()
	m := cache.NewMemo(p.start, p.context)
	deps := map[string][]cache.Dep{}
	for _, r := range p.records {
		deps[r.key] = append(deps[r.key], cache.Dep{Path: p.path(r.dep), Stamp: cache.StampOf(p.path(r.dep))})
	}
	added := map[string]bool{}
	for _, r := range p.records {
		if !added[r.key] {
			m.Add(r.table, r.key, deps[r.key], r.data)
			added[r.key] = true
		}
	}
	return m
}

func (p memoProject) save(t testing.TB, m *cache.Memo) string {
	t.Helper()
	path := p.path(memoFile)
	if err := cache.WriteAtomic(path, m.Encode()); err != nil {
		t.Fatal(err)
	}
	return path
}

func (p memoProject) open(t testing.TB, path string) *cache.Memo {
	t.Helper()
	m, err := cache.OpenMemo(path, p.start, p.context)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func (p memoProject) fresh(t testing.TB, path string, want bool) {
	t.Helper()
	if got := p.open(t, path).Fresh(cache.StampOf); got != want {
		t.Errorf(errMemoFresh, got, want)
	}
}

func TestMemoRoundTripAndStaleness(t *testing.T) {
	t.Parallel()

	p := newMemoProject(t)
	path := p.save(t, p.build(t))
	m := p.open(t, path)
	for _, r := range p.records {
		e, ok := m.Lookup(r.table, r.key)
		if !ok || e.Data() != r.data {
			t.Fatalf(errLookup, memoFile, r.key, e.Data(), ok, r.data)
		}
		if !e.Fresh(cache.StampOf) {
			t.Errorf(errStale, memoFile, r.key)
		}
	}
	p.fresh(t, path, true)
	changed := p.records[len(p.records)-1]
	writeAt(t, p.path(changed.dep), p.start.Add(-time.Hour), fileContent+moreContent)
	for _, r := range p.records {
		e, _ := m.Lookup(r.table, r.key)
		if e.Fresh(cache.StampOf) == (r.key == changed.key) {
			t.Errorf(errFreshAfter, memoFile, r.key, changed.dep)
		}
	}
	p.fresh(t, path, false)
}

func TestMemoDropsEverythingWhenTheContextChanges(t *testing.T) {
	t.Parallel()

	p := newMemoProject(t)
	path := p.save(t, p.build(t))
	writeAt(t, p.context.Files[0], p.start.Add(-time.Hour), fileContent+moreContent)
	m := p.open(t, path)
	for _, r := range p.records {
		if _, ok := m.Lookup(r.table, r.key); ok {
			t.Fatal(errContextKept)
		}
	}
	p.fresh(t, path, false)
}

func TestMemoDropsEverythingWhenTheEnvironmentChanges(t *testing.T) {
	t.Parallel()

	for i, c := range casefile.Fixed(t, memoEnvCases, memoEnvFields) {
		p := newMemoProject(t)
		path := p.save(t, p.build(t))
		p.context.Env = slices.Clone(p.context.Env)
		p.context.Env[i].Value = c[2]
		m := p.open(t, path)
		for _, r := range p.records {
			if _, ok := m.Lookup(r.table, r.key); ok {
				t.Fatalf(errEnvKept, c[0], c[1], c[2])
			}
		}
	}
}

func memoEnv(t testing.TB) []cache.Setting {
	t.Helper()
	var out []cache.Setting
	for _, c := range casefile.Fixed(t, memoEnvCases, memoEnvFields) {
		out = append(out, cache.Setting{Name: c[0], Value: c[1]})
	}
	return out
}

func TestMemoKeepsOnlySettledRecords(t *testing.T) {
	t.Parallel()

	p := newMemoProject(t)
	racy := p.records[0]
	writeAt(t, p.path(racy.dep), p.start, fileContent)
	path := p.save(t, p.build(t))
	m := p.open(t, path)
	for _, r := range p.records {
		_, ok := m.Lookup(r.table, r.key)
		switch {
		case r.key == racy.key && ok:
			t.Error(errUnsettledKept)
		case r.key != racy.key && !ok:
			t.Errorf(errSettledLost, r.key)
		}
	}
	p.fresh(t, path, false)
}

func TestMemoDropsRecordsThatSawTwoStamps(t *testing.T) {
	t.Parallel()

	p := newMemoProject(t)
	m := cache.NewMemo(p.start, p.context)
	first, second := p.records[0], p.records[1]
	dep := p.path(first.dep)
	stamp := cache.StampOf(dep)
	m.Add(first.table, first.key, []cache.Dep{{Path: dep, Stamp: stamp}}, first.data)
	stamp.Size++
	m.Add(second.table, second.key, []cache.Dep{{Path: dep, Stamp: stamp}}, second.data)
	opened := p.open(t, p.save(t, m))
	for _, r := range []memoRecord{first, second} {
		if _, ok := opened.Lookup(r.table, r.key); ok {
			t.Errorf(errClashKept, first.dep)
		}
	}
}

func TestCorruptMemoIsReportedAndEmpty(t *testing.T) {
	t.Parallel()

	p := newMemoProject(t)
	data := p.build(t).Encode()
	corrupt := p.path(memoFile)
	check := func(at int, broken []byte) {
		t.Helper()
		if err := os.WriteFile(corrupt, broken, 0o600); err != nil {
			t.Fatal(err)
		}
		m, err := cache.OpenMemo(corrupt, p.start, p.context)
		_, found := m.Lookup(p.records[0].table, p.records[0].key)
		if err == nil || found {
			t.Fatalf(errCorruptOpened, at, err, found)
		}
	}
	for i := range data {
		broken := append([]byte(nil), data...)
		broken[i] ^= 0xff
		check(i, broken)
		check(i, data[:i])
	}
}

func TestKeepUnvisitedCarriesOnlyFreshRecords(t *testing.T) {
	t.Parallel()

	p := newMemoProject(t)
	path := p.save(t, p.build(t))
	visited, stale := p.records[0], p.records[len(p.records)-1]
	writeAt(t, p.path(stale.dep), p.start.Add(-time.Hour), fileContent+moreContent)
	m := p.open(t, path)
	e, _ := m.Lookup(visited.table, visited.key)
	m.Add(visited.table, visited.key, e.Deps(), e.Data())
	for _, r := range p.records {
		m.KeepUnvisited(r.table, cache.StampOf)
	}
	opened := p.open(t, p.save(t, m))
	for _, r := range p.records {
		_, ok := opened.Lookup(r.table, r.key)
		switch {
		case r.key == stale.key && ok:
			t.Errorf(errStaleCarried, r.key)
		case r.key != stale.key && !ok:
			t.Errorf(errUnvisitedLost, r.key)
		}
	}
}

func FuzzParseMemo(f *testing.F) {
	f.Add(cache.MemoBody(newMemoProject(f).build(f)))
	f.Fuzz(func(_ *testing.T, body string) {
		_ = cache.ParseMemo(body)
	})
}
