package engine_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/engine"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	incrementalProject = "incremental/project"
	incrementalEdits   = "incremental/edits"
	incrementalCases   = "incremental.cases"
	memoHitCases       = "memo_hits.cases"
	memoHitFields      = 3
	memoTouchCases     = "memo_touches.cases"
	consoleDirCases    = "console_dirs.cases"
	consoleDirFields   = 4

	extJSON = ".json"
	extLock = ".lock"
	extXML  = ".xml"

	opEdit   = "edit"
	opAdd    = "add"
	opDelete = "delete"
	opRename = "rename"
	opRewind = "rewind"

	testScopeCases    = "test_scope.cases"
	testScopeFields   = 2
	testCommandFile   = "app/Console/Commands/RunTestsCommand.php"
	testCommandSource = "RunTestsCommand.php"
	addedTestFile     = "tests/Unit/NewTest.php"
	addedTestSource   = "NewTest.php"

	benchTestsDir   = "tests"
	benchConsoleDir = "app/Console"
	benchTest       = "test"
	benchNothing    = "nothing"
	benchCommand    = "command"

	errUnknownOp     = "unknown operation %q"
	errDiverged      = "after %v: incremental snapshot differs from a full rebuild\nincremental %q\nfull        %q"
	errTabDiverged   = "after %v: first Tab over memos differs from a first Tab without them\nmemos   %q\nwithout %q"
	errTabMemoUnused = "after rewriting %s in place: first Tab over memos changed, want the memoized facts\nbefore %q\nafter  %q"
	errMemoUnused    = "after rewriting %s in place: incremental snapshot changed, want the memoized facts\nbefore %q\nafter  %q"
	errFullBlind     = "after rewriting %s in place: a full rebuild saw no change, the case proves nothing"
	errNoBenchFile   = "no PHP file under %s to touch"

	errCorruptUnreported = "Refresh over corrupt memos = %v, want an error wrapping cache.ErrCorrupt"
	errCorruptReports    = "corrupt memos reported %d times in %v, want %d"
	errCorruptKept       = "the memos stayed corrupt after a refresh: %v"
	errNoWalkMemo        = "no directory listings memoized after a refresh: %v"
	errRelisted          = "after %v: listed the commands again = %v, want %v"
	errTestScope         = "Tab on %s: refresh saw the added test = %v, want %v"
)

var copiedExtensions = []string{phpsrc.Extension, extJSON, extLock, extXML}

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func staticEngine(tb testing.TB, dir cache.Dir, now func() time.Time, env hostenv.Env) *engine.Engine {
	tb.Helper()
	return engine.New(engine.Config{
		Cache:   dir,
		Version: testVersion,
		PHP:     &fakePHP{err: errNoPHP},
		Now:     now,
		Spawn:   func([]string) error { return nil },
		Warn:    func(err error) { tb.Error(err) },
		Env:     env,
	})
}

func refreshStatic(tb testing.TB, e *engine.Engine, app string) {
	tb.Helper()
	if err := e.Refresh(app); err != nil && !errors.Is(err, errNoPHP) {
		tb.Fatalf(errRefreshOnlyPHP, err)
	}
}

func refreshed(tb testing.TB, e *engine.Engine, dir cache.Dir, app string) snapshot.Snapshot {
	tb.Helper()
	refreshStatic(tb, e, app)
	return stored(tb, dir, app)
}

func firstTab(t *testing.T, e *engine.Engine, dir cache.Dir, app string) snapshot.Snapshot {
	t.Helper()
	if err := os.Remove(dir.Project(app, testVersion).Path(cache.SuffixSnapshot)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := e.Complete(app, requests(t)(requestCommands), io.Discard); err != nil {
		t.Fatal(err)
	}
	return stored(t, dir, app)
}

func stored(tb testing.TB, dir cache.Dir, app string) snapshot.Snapshot {
	tb.Helper()
	data, err := os.ReadFile(dir.Project(app, testVersion).Path(cache.SuffixSnapshot))
	if err != nil {
		tb.Fatal(err)
	}
	snap, err := snapshot.Decode(data)
	if err != nil {
		tb.Fatal(err)
	}
	snap.DefsAt, snap.ValuesAt, snap.CatalogAt, snap.RuntimeAt, snap.MigrationsAt = 0, 0, 0, 0, 0
	return snap
}

func sections(snap snapshot.Snapshot) map[string]string {
	out := map[string]string{}
	v := reflect.ValueOf(snap)
	for i := range v.NumField() {
		if data, ok := reflect.TypeAssert[[]byte](v.Field(i)); ok {
			out[v.Type().Field(i).Name] = string(data)
		}
	}
	return out
}

func copyProject(tb testing.TB, src string, keep func(name string) bool, mtime time.Time) string {
	tb.Helper()
	dst := tb.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir() && path != src && project.Ignored(d.Name()) && d.Name() != project.VendorDir:
			return filepath.SkipDir
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case !d.Type().IsRegular() || !keep(d.Name()):
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		tb.Fatal(err)
	}
	if err := age(dst, mtime); err != nil {
		tb.Fatal(err)
	}
	p, err := project.Find(dst)
	if err != nil {
		tb.Fatal(err)
	}
	return p.Dir
}

func age(dir string, mtime time.Time) error {
	return filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Chtimes(path, mtime, mtime)
	})
}

func keepAll(string) bool { return true }

func keepSources(name string) bool {
	if strings.HasPrefix(name, discover.EnvFile) || name == project.ArtisanFile {
		return true
	}
	for _, ext := range copiedExtensions {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

func mutate(t *testing.T, app string, c []string, mtime time.Time) {
	t.Helper()
	path := filepath.Join(app, filepath.FromSlash(c[1]))
	touched := []string{path, filepath.Dir(path)}
	var err error
	switch c[0] {
	case opEdit, opAdd:
		err = add(path, readFixture(t, filepath.Join(incrementalEdits, c[2])))
	case opRewind:
		to := filepath.Join(app, filepath.FromSlash(c[2]))
		err = rewind(path, to)
		touched = []string{to}
	case opDelete:
		err = os.RemoveAll(path)
		touched = touched[1:]
	case opRename:
		to := filepath.Join(app, filepath.FromSlash(c[2]))
		err = os.Rename(path, to)
		touched = []string{to, filepath.Dir(to), filepath.Dir(path)}
	default:
		t.Fatalf(errUnknownOp, c[0])
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range touched {
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
}

func add(path string, data []byte) error {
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
	return errors.Join(os.Rename(path, to), os.Chtimes(dir, info.ModTime(), info.ModTime()))
}

func rewriteInPlace(t *testing.T, path string, data []byte) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close(), os.Chtimes(path, info.ModTime(), info.ModTime())); err != nil {
		t.Fatal(err)
	}
}

type fixtureRun struct {
	app   string
	clock *clock
	dir   cache.Dir
	e     *engine.Engine
	tabs  cache.Dir
	tab   *engine.Engine
	env   hostenv.Env
}

func newFixtureRun(t *testing.T) *fixtureRun {
	t.Helper()
	built := time.Now().Add(time.Hour).Truncate(time.Second)
	r := &fixtureRun{
		app:   copyProject(t, filepath.Join(casefile.Dir, incrementalProject), keepAll, built.Add(-time.Hour)),
		clock: &clock{built},
		dir:   cache.Dir(t.TempDir()),
		env:   hostenvtest.Isolated(t, nil),
	}
	r.e = staticEngine(t, r.dir, r.clock.Now, r.env)
	r.tabs = cache.Dir(t.TempDir())
	r.tab = staticEngine(t, r.tabs, r.clock.Now, r.env)
	r.refreshed(t)
	if _, err := os.Stat(r.dir.Project(r.app, testVersion).Path(cache.SuffixWalkMemo)); err != nil {
		t.Fatalf(errNoWalkMemo, err)
	}
	r.firstTab(t)
	return r
}

func (r *fixtureRun) step() time.Time {
	r.clock.now = r.clock.now.Add(time.Minute)
	return r.clock.now.Add(-30 * time.Second)
}

func (r *fixtureRun) touch(t *testing.T, rel string) {
	t.Helper()
	mtime := r.step()
	if err := os.Chtimes(filepath.Join(r.app, filepath.FromSlash(rel)), mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func (r *fixtureRun) refreshed(t *testing.T) snapshot.Snapshot {
	t.Helper()
	return refreshed(t, r.e, r.dir, r.app)
}

func (r *fixtureRun) full(t *testing.T) snapshot.Snapshot {
	t.Helper()
	dir := cache.Dir(t.TempDir())
	return refreshed(t, staticEngine(t, dir, r.clock.Now, r.env), dir, r.app)
}

func (r *fixtureRun) firstTab(t *testing.T) snapshot.Snapshot {
	t.Helper()
	return firstTab(t, r.tab, r.tabs, r.app)
}

func (r *fixtureRun) fullFirstTab(t *testing.T) snapshot.Snapshot {
	t.Helper()
	dir := cache.Dir(t.TempDir())
	return firstTab(t, staticEngine(t, dir, r.clock.Now, r.env), dir, r.app)
}

func TestIncrementalRefreshMatchesFullRebuild(t *testing.T) {
	t.Parallel()

	r := newFixtureRun(t)
	var last, lastTab snapshot.Snapshot
	for _, op := range casefile.Read(t, incrementalCases) {
		mutate(t, r.app, op, r.step())
		got, want := r.refreshed(t), r.full(t)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf(errDiverged, op, sections(got), sections(want))
		}
		last = got
		gotTab, wantTab := r.firstTab(t), r.fullFirstTab(t)
		if !reflect.DeepEqual(gotTab, wantTab) {
			t.Fatalf(errTabDiverged, op, sections(gotTab), sections(wantTab))
		}
		lastTab = gotTab
	}
	for _, hit := range casefile.Fixed(t, memoHitCases, memoHitFields) {
		rewriteInPlace(t, filepath.Join(r.app, filepath.FromSlash(hit[0])), readFixture(t, filepath.Join(incrementalEdits, hit[1])))
		r.touch(t, hit[2])
		if got := r.refreshed(t); !reflect.DeepEqual(got, last) {
			t.Errorf(errMemoUnused, hit[0], sections(last), sections(got))
		}
		if got := r.firstTab(t); !reflect.DeepEqual(got, lastTab) {
			t.Errorf(errTabMemoUnused, hit[0], sections(lastTab), sections(got))
		}
		if reflect.DeepEqual(r.full(t), last) {
			t.Errorf(errFullBlind, hit[0])
		}
	}
}

func TestCommandsAreListedAgainWhenTheConsoleDirectoriesChange(t *testing.T) {
	t.Parallel()

	built := time.Now().Add(time.Hour).Truncate(time.Second)
	app := copyProject(t, filepath.Join(casefile.Dir, incrementalProject), keepAll, built.Add(-time.Hour))
	now := &clock{built}
	fake := &fakePHP{list: readFixture(t, listFixture), runtime: readFixture(t, runtimeOutputFixture)}
	e := engine.New(engine.Config{
		Cache:   cache.Dir(t.TempDir()),
		Version: testVersion,
		PHP:     fake,
		Now:     now.Now,
		Spawn:   func([]string) error { return nil },
		Warn:    func(err error) { t.Error(err) },
		Env:     hostenvtest.Isolated(t, nil),
	})
	refreshStatic(t, e, app)
	for _, c := range casefile.Fixed(t, consoleDirCases, consoleDirFields) {
		now.now = now.now.Add(time.Minute)
		mutate(t, app, c, now.now.Add(-time.Second))
		before := fake.lists()
		refreshStatic(t, e, app)
		if relisted, want := fake.lists() > before, casefile.Bool(t, c[3]); relisted != want {
			t.Errorf(errRelisted, c[:3], relisted, want)
		}
	}
}

func TestCorruptMemoIsReportedAndRebuilt(t *testing.T) {
	t.Parallel()

	r := newFixtureRun(t)
	memos := []string{cache.SuffixCatalogMemo, cache.SuffixCommandsMemo, cache.SuffixValuesMemo, cache.SuffixAutoloadMemo}
	r.corrupt(t, memos)
	for _, rel := range casefile.Strings(t, memoTouchCases) {
		r.touch(t, rel)
	}
	err := r.e.Refresh(r.app)
	if !errors.Is(err, cache.ErrCorrupt) {
		t.Fatalf(errCorruptUnreported, err)
	}
	if n := strings.Count(err.Error(), cache.ErrCorrupt.Error()); n != len(memos) {
		t.Errorf(errCorruptReports, n, err, len(memos))
	}
	if got, want := refreshed(t, r.e, r.dir, r.app), r.full(t); !reflect.DeepEqual(got, want) {
		t.Fatalf(errDiverged, memos, sections(got), sections(want))
	}
	for _, rel := range casefile.Strings(t, memoTouchCases) {
		r.touch(t, rel)
	}
	if err := r.e.Refresh(r.app); errors.Is(err, cache.ErrCorrupt) {
		t.Fatalf(errCorruptKept, err)
	}
}

func TestCorruptValuesMemoIsReportedOnce(t *testing.T) {
	t.Parallel()

	r := newFixtureRun(t)
	r.corrupt(t, []string{cache.SuffixValuesMemo})
	err := r.e.Refresh(r.app)
	if n := strings.Count(fmt.Sprint(err), cache.ErrCorrupt.Error()); n != 1 {
		t.Errorf(errCorruptReports, n, err, 1)
	}
}

func (r *fixtureRun) corrupt(t *testing.T, memos []string) {
	t.Helper()
	for _, suffix := range memos {
		if err := os.WriteFile(r.dir.Project(r.app, testVersion).Path(suffix), []byte(suffix), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func BenchmarkRefreshIncremental(b *testing.B) {
	src, _ := benchApp(b)
	app := copyProject(b, src, keepSources, time.Now().Add(-time.Hour))
	time.Sleep(cache.RacyWindow)
	e := benchEngine(b, cache.Dir(b.TempDir()))
	refresh(b, e, app)
	b.Run(benchNothing, func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			refreshStatic(b, e, app)
		}
	})
	for _, c := range [][2]string{{benchTest, benchTestsDir}, {benchCommand, benchConsoleDir}} {
		file := firstPHP(filepath.Join(app, filepath.FromSlash(c[1])))
		if file == token.TextNone {
			b.Logf(errNoBenchFile, c[1])
			continue
		}
		b.Run(c[0], func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				now := time.Now()
				if err := os.Chtimes(file, now, now); err != nil {
					b.Fatal(err)
				}
				refreshStatic(b, e, app)
			}
		})
	}
}

func firstPHP(dir string) string {
	var first string
	walk.New(&cache.Memo{}).PHP(dir, func(path string) {
		if first == token.TextNone {
			first = path
		}
	})
	return first
}

func TestTabRefreshChecksTestsOnlyForCommandsThatReadThem(t *testing.T) {
	t.Parallel()

	request := requests(t)
	for _, c := range casefile.Fixed(t, testScopeCases, testScopeFields) {
		built := time.Now().Add(time.Hour).Truncate(time.Second)
		app := copyProject(t, filepath.Join(casefile.Dir, incrementalProject), keepAll, built.Add(-time.Hour))
		if err := add(filepath.Join(app, filepath.FromSlash(testCommandFile)), readFixture(t, filepath.Join(incrementalEdits, testCommandSource))); err != nil {
			t.Fatal(err)
		}
		if err := age(app, built.Add(-time.Hour)); err != nil {
			t.Fatal(err)
		}
		clock := &clock{built}
		dir := cache.Dir(t.TempDir())
		e := staticEngine(t, dir, clock.Now, hostenvtest.Isolated(t, nil))
		before := refreshed(t, e, dir, app).Catalog
		clock.now = clock.now.Add(time.Minute)
		mutate(t, app, []string{opAdd, addedTestFile, addedTestSource}, clock.now.Add(-30*time.Second))
		if err := e.RefreshIfIdle(app, request(c[0])); err != nil && !errors.Is(err, errNoPHP) {
			t.Fatalf(errRefreshOnlyPHP, err)
		}
		got := !bytes.Equal(stored(t, dir, app).Catalog, before)
		if want := casefile.Bool(t, c[1]); got != want {
			t.Errorf(errTestScope, c[0], got, want)
		}
	}
}
