package walk_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	treeFixture  = "tree"
	editsDir     = "edits"
	changeCases  = "changes.cases"
	changeFields = 4
	memoFile     = "walk.memo"
	settledAhead = time.Minute

	opAdd    = "add"
	opEdit   = "edit"
	opRewind = "rewind"
	opDelete = "delete"
	opRename = "rename"

	linePHP     = "php %s\n"
	lineConsole = "console %s\n"
	lineFile    = "file %s %+v\n"
	lineNewest  = "newest %d\n"

	errUnknownOp   = "unknown operation %q"
	errDiverged    = "after %v: the memoized walk differs from a fresh one\nmemoized\n%s\nfresh\n%s"
	errVisible     = "after %v: a fresh walk changed %v, want %v"
	errMemoUnused  = "a walk over an unchanged tree re-read directories, want every listing from the memo"
	errUnsettled   = "a listing read while its directory was still settling was memoized"
	errAgeFixtures = "aging %s: %w"
	errResnapshot  = "after %v: a second Tree of the same walk differs from the first\nfirst\n%v\nsecond\n%v"
	errRestamped   = "after %v: Stamp(%s) = %+v, want the stamp of the walk's tree %+v"
)

func copyTree(t *testing.T, mtime time.Time) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join(casefile.Dir, treeFixture))); err != nil {
		t.Fatal(err)
	}
	err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			return fmt.Errorf(errAgeFixtures, path, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func observe(w *walk.Walker, root string) string {
	var b strings.Builder
	w.PHP(root, func(path string) { fmt.Fprintf(&b, linePHP, path) })
	for _, dir := range w.ConsoleDirs([]string{filepath.Join(root, project.AppDir)}) {
		fmt.Fprintf(&b, lineConsole, dir)
	}
	tree := w.Tree(root)
	for _, f := range tree.Files() {
		fmt.Fprintf(&b, lineFile, f.Path, f.Stamp)
	}
	fmt.Fprintf(&b, lineNewest, tree.Newest())
	return b.String()
}

type memoized struct {
	path  string
	start time.Time
}

func (m memoized) walk(t *testing.T, root string) (string, bool) {
	t.Helper()
	memo, err := cache.OpenMemo(m.path, m.start, cache.Context{})
	if err != nil {
		t.Fatal(err)
	}
	w := walk.New(memo)
	seen := observe(w, root)
	if err := w.Err(); err != nil {
		t.Fatal(err)
	}
	data, changed := w.Encode(project.Project{Dir: root}.Owns)
	if changed {
		if err := cache.WriteAtomic(m.path, data); err != nil {
			t.Fatal(err)
		}
	}
	return seen, changed
}

func fresh(root string) string { return observe(walk.New(&cache.Memo{}), root) }

func change(t *testing.T, root string, c []string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(c[1]))
	var err error
	switch c[0] {
	case opAdd, opEdit:
		err = write(path, filepath.Join(casefile.Dir, editsDir, c[2]))
	case opRewind:
		err = rewind(path, filepath.Join(root, filepath.FromSlash(c[2])))
	case opDelete:
		err = os.RemoveAll(path)
	case opRename:
		err = os.Rename(path, filepath.Join(root, filepath.FromSlash(c[2])))
	default:
		t.Fatalf(errUnknownOp, c[0])
	}
	if err != nil {
		t.Fatal(err)
	}
}

func write(path, from string) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func rewind(path, to string) error {
	dir := filepath.Dir(path)
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	now := time.Now()
	return errors.Join(os.Rename(path, to), os.Chtimes(to, now, now), os.Chtimes(dir, info.ModTime(), info.ModTime()))
}

func TestMemoizedWalkMatchesFreshWalk(t *testing.T) {
	t.Parallel()

	root := copyTree(t, time.Now().Add(-time.Hour))
	m := memoized{path: filepath.Join(t.TempDir(), memoFile), start: time.Now().Add(settledAhead)}
	m.walk(t, root)
	if _, changed := m.walk(t, root); changed {
		t.Fatal(errMemoUnused)
	}
	for _, c := range casefile.Fixed(t, changeCases, changeFields) {
		before := fresh(root)
		change(t, root, c)
		got, _ := m.walk(t, root)
		want := fresh(root)
		if got != want {
			t.Fatalf(errDiverged, c, got, want)
		}
		if visible := casefile.Bool(t, c[3]); (want != before) != visible {
			t.Errorf(errVisible, c, want != before, visible)
		}
	}
}

func TestUnsettledListingsAreNotMemoized(t *testing.T) {
	t.Parallel()

	root := copyTree(t, time.Now())
	m := memoized{path: filepath.Join(t.TempDir(), memoFile), start: time.Now()}
	m.walk(t, root)
	if _, changed := m.walk(t, root); !changed {
		t.Error(errUnsettled)
	}
}

func TestTreeIsTakenOncePerWalk(t *testing.T) {
	t.Parallel()

	root := copyTree(t, time.Now().Add(-time.Hour))
	w := walk.New(&cache.Memo{})
	first := w.Tree(root).Files()
	for _, c := range casefile.Fixed(t, changeCases, changeFields) {
		change(t, root, c)
		if second := w.Tree(root).Files(); !slices.Equal(second, first) {
			t.Fatalf(errResnapshot, c, first, second)
		}
		for _, f := range first {
			if got := w.Stamp(f.Path); got != f.Stamp {
				t.Fatalf(errRestamped, c, f.Path, got, f.Stamp)
			}
		}
	}
}
