package freshness_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	commandSourceCases = "command_sources.cases"
	configSourceCases  = "config_sources.cases"
	vendorDirCases     = "vendor_dirs.cases"
	vendorDirFields    = 3
	composerDir        = "composer"
	installedJSON      = "installed.json"
	pairFields         = 2
	entryChangeCases   = "entry_changes.cases"
	entryChangeFields  = 5
	projectFixture     = "project"
	probeFile          = "probe"
	sourcesCommands    = "commands"
	sourcesCatalog     = "catalog"
	opRemove           = "remove"
	opRename           = "rename"
	opCreate           = "create"
	opRewind           = "rewind"
	listingsMemo       = "listings.memo"
	settledAhead       = time.Minute

	errRemovedUnseen = "removing a command file left the newest source at %v (was %v)"
	errConfigUnseen  = "touching %s left the newest command source at %v (was %v)"
	errVendorUnseen  = "%s: updating %s left the newest source at %v (was %v)"
	errEntryChange   = "%s %s %s %s: newest source %v, was %v; want newer %v"
	errUnknownOp     = "unknown operation %q"
	errUnknownSource = "unknown sources %q"
)

func noEnv(string) (string, bool) { return token.TextNone, false }

func uncached() *walk.Walker { return walk.New(&cache.Memo{}) }

func memoized(t *testing.T, path string) *walk.Walker {
	t.Helper()
	memo, err := cache.OpenMemo(path, time.Now().Add(settledAhead), cache.Context{})
	if err != nil {
		t.Fatal(err)
	}
	return walk.New(memo)
}

func persist(t *testing.T, p project.Project, path string, w *walk.Walker) {
	t.Helper()
	if data, changed := w.Encode(p.Owns); changed {
		if err := cache.WriteAtomic(path, data); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCommandSourcesSeeRemovedFiles(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, commandSourceCases, pairFields) {
		dir := t.TempDir()
		commands := filepath.Join(dir, c[0])
		if err := os.MkdirAll(commands, 0o755); err != nil {
			t.Fatal(err)
		}
		gone := filepath.Join(commands, c[1])
		if err := os.WriteFile(gone, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		for _, p := range []string{gone, commands} {
			if err := os.Chtimes(p, old, old); err != nil {
				t.Fatal(err)
			}
		}
		p := project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
		before, err := freshness.CommandSources(p, noEnv, uncached())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(gone); err != nil {
			t.Fatal(err)
		}
		if after, err := freshness.CommandSources(p, noEnv, uncached()); err != nil || !after.After(before) {
			t.Errorf(errRemovedUnseen, after, before)
		}
	}
}

func TestCommandSourcesSeeDiscoveryConfiguration(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, configSourceCases, 1) {
		dir := t.TempDir()
		path := filepath.Join(dir, filepath.FromSlash(c[0]))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Dir(path), old, old); err != nil {
			t.Fatal(err)
		}
		p := project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
		before, err := freshness.CommandSources(p, noEnv, uncached())
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		if err := os.Chtimes(path, now, now); err != nil {
			t.Fatal(err)
		}
		if after, err := freshness.CommandSources(p, noEnv, uncached()); err != nil || !after.After(before) {
			t.Errorf(errConfigUnseen, c[0], after, before)
		}
	}
}

func TestSourcesFollowTheComposerVendorDir(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, vendorDirCases, vendorDirFields) {
		dir := t.TempDir()
		manifest, err := os.ReadFile(filepath.Join(casefile.Dir, c[0]))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, project.Manifest), manifest, 0o644); err != nil {
			t.Fatal(err)
		}
		installed := filepath.Join(dir, filepath.FromSlash(c[2]), composerDir, installedJSON)
		if err := os.MkdirAll(filepath.Dir(installed), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(installed, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		for _, path := range []string{installed, filepath.Join(dir, project.Manifest)} {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
		env := func(key string) (string, bool) {
			return c[1], key == project.EnvVendorDir && c[1] != token.TextNone
		}
		p := project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
		commandsBefore, err := freshness.CommandSources(p, env, uncached())
		if err != nil {
			t.Fatal(err)
		}
		catalogBefore, err := freshness.CatalogSources(p, env, uncached())
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		if err := os.Chtimes(installed, now, now); err != nil {
			t.Fatal(err)
		}
		if after, err := freshness.CommandSources(p, env, uncached()); err != nil || !after.After(commandsBefore) {
			t.Errorf(errVendorUnseen, c[2], installed, after, commandsBefore)
		}
		if after, err := freshness.CatalogSources(p, env, uncached()); err != nil || !after.After(catalogBefore) {
			t.Errorf(errVendorUnseen, c[2], installed, after, catalogBefore)
		}
	}
}

var sources = map[string]func(project.Project, func(string) (string, bool), *walk.Walker) (time.Time, error){
	sourcesCommands: freshness.CommandSources,
	sourcesCatalog:  freshness.CatalogSources,
}

func TestSourcesSeeEntryChanges(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, entryChangeCases, entryChangeFields) {
		of, ok := sources[c[0]]
		if !ok {
			t.Fatalf(errUnknownSource, c[0])
		}
		op, rel, target, stale := c[1], c[2], c[3], casefile.Bool(t, c[4])
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(filepath.Join(casefile.Dir, projectFixture))); err != nil {
			t.Fatal(err)
		}
		p := project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
		listings := filepath.Join(t.TempDir(), listingsMemo)
		w := memoized(t, listings)
		before, err := of(p, noEnv, w)
		if err != nil {
			t.Fatal(err)
		}
		persist(t, p, listings, w)
		waitPast(t, before)
		change(t, op, filepath.Join(dir, filepath.FromSlash(rel)), filepath.Join(dir, filepath.FromSlash(target)))
		after, err := of(p, noEnv, memoized(t, listings))
		if err != nil || after.After(before) != stale {
			t.Errorf(errEntryChange, c[0], op, rel, target, after, before, stale)
		}
	}
}

func change(t *testing.T, op, path, target string) {
	t.Helper()
	var err error
	switch op {
	case opRemove:
		err = os.RemoveAll(path)
	case opRename:
		err = os.Rename(path, target)
	case opCreate:
		err = os.WriteFile(path, nil, 0o644)
	case opRewind:
		err = rewind(path, target)
	default:
		t.Fatalf(errUnknownOp, op)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func rewind(path, target string) error {
	dir := filepath.Dir(path)
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	now := time.Now()
	return errors.Join(os.Rename(path, target), os.Chtimes(target, now, now), os.Chtimes(dir, info.ModTime(), info.ModTime()))
}

func waitPast(t *testing.T, instant time.Time) {
	t.Helper()
	probe := filepath.Join(t.TempDir(), probeFile)
	for {
		if err := os.WriteFile(probe, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(probe)
		if err != nil {
			t.Fatal(err)
		}
		if info.ModTime().After(instant) {
			return
		}
		if err := os.Remove(probe); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
}
