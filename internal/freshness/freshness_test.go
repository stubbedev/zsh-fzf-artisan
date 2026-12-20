package freshness_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/phpkit/composer"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/tempdir"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	commandSourceCases = "command_sources.cases"
	configSourceCases  = "config_sources.cases"
	layoutCases        = "layouts.cases"
	layoutFields       = 8
	manifestVariable   = "LAYOUT_MANIFEST"
	envVendorDir       = "COMPOSER_VENDOR_DIR"
	manifestReferenced = "sub/composer.json"
	layoutsFixture     = "layouts"
	composerDir        = "composer"
	installedJSON      = "installed.json"
	pairFields         = 2
	entryChangeCases   = "entry_changes.cases"
	entryChangeFields  = 5
	envChangeCases     = "env_changes.cases"
	envChangeFields    = 7
	projectFixture     = "project"
	probeFile          = "probe"
	sourcesCommands    = "commands"
	sourcesCatalog     = "catalog"
	sourcesTests       = "tests"
	opRemove           = "remove"
	opRename           = "rename"
	opCreate           = "create"
	opRewind           = "rewind"
	opMkdir            = "mkdir"
	listingsMemo       = "listings.memo"
	settledAhead       = time.Minute

	errRemovedUnseen = "removing a command file left the newest source at %v (was %v)"
	errConfigUnseen  = "touching %s left the newest command source at %v (was %v)"
	errUnseen        = "%v: updating %s left the %s sources unchanged"
	errLayout        = "%v: Composer layout %s = %s, want %s"
	errAutoload      = "%v: autoload sources %v do not include %s"
	errEntryChange   = "%s %s %s %s: stale = %v, want %v"
	errEnvChange     = "%q: changed = %v, want %v"
	errUnknownOp     = "unknown operation %q"
	errUnknownSource = "unknown sources %q"
)

func composerOf(t *testing.T, p project.Project, env hostenv.Env) project.Composer {
	t.Helper()
	c, err := p.Composer(env.Composer())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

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
		c := composerOf(t, p, hostenvtest.Isolated(t, nil))
		before := freshness.CommandSources(p, c, uncached()).Newest
		if err := os.Remove(gone); err != nil {
			t.Fatal(err)
		}
		if after := freshness.CommandSources(p, c, uncached()).Newest; !after.After(before) {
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
		layout := composerOf(t, p, hostenvtest.Isolated(t, nil))
		before := freshness.CommandSources(p, layout, uncached()).Newest
		now := time.Now()
		if err := os.Chtimes(path, now, now); err != nil {
			t.Fatal(err)
		}
		if after := freshness.CommandSources(p, layout, uncached()).Newest; !after.After(before) {
			t.Errorf(errConfigUnseen, c[0], after, before)
		}
	}
}

func TestSourcesFollowTheComposerLayout(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, layoutCases, layoutFields) {
		dir := tempdir.Resolved(t)
		if err := os.CopyFS(dir, os.DirFS(filepath.Join(casefile.Dir, layoutsFixture, c[0]))); err != nil {
			t.Fatal(err)
		}
		vars := map[string]string{manifestVariable: manifestReferenced}
		for name, value := range map[string]string{project.EnvManifest: c[1], envVendorDir: c[2], composer.HomeEnv: c[3]} {
			if value != token.TextNone {
				vars[name] = value
			}
		}
		p := project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
		layout := composerOf(t, p, hostenvtest.Isolated(t, vars))
		for _, want := range [][2]string{{layout.Manifest, c[4]}, {layout.Lock, c[5]}, {layout.Vendor, c[6]}} {
			if rel, err := filepath.Rel(dir, want[0]); err != nil || filepath.ToSlash(rel) != want[1] {
				t.Errorf(errLayout, c, want[0], rel, want[1])
			}
		}
		autoloads := freshness.AutoloadSources(layout)
		watched := []string{layout.Manifest, layout.Lock}
		if c[7] != token.TextNone {
			watched = append(watched, filepath.Join(dir, filepath.FromSlash(c[7])))
		}
		for _, path := range watched {
			if !slices.Contains(autoloads, path) {
				t.Errorf(errAutoload, c, autoloads, path)
			}
		}
		installed := filepath.Join(layout.Vendor, composerDir, installedJSON)
		for _, path := range []string{layout.Lock, installed} {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		old := time.Now().Add(-time.Hour)
		for _, path := range []string{installed, layout.Lock, layout.Manifest} {
			if err := os.Chtimes(path, old, old); err != nil {
				t.Fatal(err)
			}
		}
		commandsBefore := freshness.CommandSources(p, layout, uncached()).Newest
		catalogBefore := freshness.CatalogSources(p, layout, uncached())
		now := time.Now()
		if err := os.Chtimes(layout.Lock, now, now); err != nil {
			t.Fatal(err)
		}
		if after := freshness.CommandSources(p, layout, uncached()).Newest; !after.After(commandsBefore) {
			t.Errorf(errUnseen, c, layout.Lock, sourcesCommands)
		}
		if err := os.Chtimes(installed, now, now); err != nil {
			t.Fatal(err)
		}
		if after := freshness.CatalogSources(p, layout, uncached()); !after.After(catalogBefore) {
			t.Errorf(errUnseen, c, installed, sourcesCatalog)
		}
		if c[7] == token.TextNone {
			continue
		}
		global := filepath.Join(dir, filepath.FromSlash(c[7]))
		before := freshness.CommandSources(p, layout, uncached()).Newest
		later := before.Add(time.Minute)
		if err := os.Chtimes(global, later, later); err != nil {
			t.Fatal(err)
		}
		if after := freshness.CommandSources(p, layout, uncached()).Newest; !after.After(before) {
			t.Errorf(errUnseen, c, global, sourcesCommands)
		}
	}
}

type staleSince func(project.Project, project.Composer, *walk.Walker) bool

var sources = map[string]func(project.Project, project.Composer, *walk.Walker) staleSince{
	sourcesCommands: func(p project.Project, c project.Composer, w *walk.Walker) staleSince {
		before := freshness.CommandSources(p, c, w)
		return func(p project.Project, c project.Composer, w *walk.Walker) bool {
			return freshness.CommandSources(p, c, w).Stale(before.Newest.UnixNano(), before.Watched)
		}
	},
	sourcesCatalog: func(p project.Project, c project.Composer, w *walk.Walker) staleSince {
		before := freshness.CatalogSources(p, c, w)
		return func(p project.Project, c project.Composer, w *walk.Walker) bool {
			return freshness.CatalogSources(p, c, w).After(before)
		}
	},
	sourcesTests: func(p project.Project, _ project.Composer, w *walk.Walker) staleSince {
		before := freshness.TestSources(p, w)
		return func(p project.Project, _ project.Composer, w *walk.Walker) bool {
			return freshness.TestSources(p, w).After(before)
		}
	},
}

func TestSourcesSeeEntryChanges(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, entryChangeCases, entryChangeFields) {
		of, ok := sources[c[0]]
		if !ok {
			t.Fatalf(errUnknownSource, c[0])
		}
		op, rel, target, want := c[1], c[2], c[3], casefile.Bool(t, c[4])
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(filepath.Join(casefile.Dir, projectFixture))); err != nil {
			t.Fatal(err)
		}
		p := project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
		listings := filepath.Join(t.TempDir(), listingsMemo)
		w := memoized(t, listings)
		env := hostenvtest.Isolated(t, nil)
		stale := of(p, composerOf(t, p, env), w)
		persist(t, p, listings, w)
		waitPast(t, time.Now())
		change(t, op, filepath.Join(dir, filepath.FromSlash(rel)), filepath.Join(dir, filepath.FromSlash(target)))
		if got := stale(p, composerOf(t, p, env), memoized(t, listings)); got != want {
			t.Errorf(errEntryChange, c[0], op, rel, target, got, want)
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
	case opMkdir:
		err = mkdirOld(path)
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

func mkdirOld(path string) error {
	first := path
	for parent := filepath.Dir(path); ; parent = filepath.Dir(parent) {
		if _, err := os.Stat(parent); err == nil {
			break
		}
		first = parent
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}
	old := time.Now().Add(-time.Hour)
	for dir := path; ; dir = filepath.Dir(dir) {
		if err := os.Chtimes(dir, old, old); err != nil {
			return err
		}
		if dir == first {
			return nil
		}
	}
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

func envOf(t *testing.T, home, name string, set bool, value string) hostenv.Env {
	t.Helper()
	vars := map[string]string{composer.HomeEnv: home}
	if set {
		vars[name] = value
	}
	return hostenvtest.Isolated(t, vars)
}

func TestEnvChanged(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	for _, c := range casefile.Fixed(t, envChangeCases, envChangeFields) {
		before := envOf(t, home, c[0], casefile.Bool(t, c[2]), c[3])
		after := envOf(t, home, c[0], casefile.Bool(t, c[4]), c[5])
		var consulted []string
		if casefile.Bool(t, c[1]) {
			consulted = []string{c[0]}
		}
		encoded := freshness.EncodeEnv(consulted, before)
		if got, want := freshness.EnvChanged(encoded, after), casefile.Bool(t, c[6]); got != want {
			t.Errorf(errEnvChange, c, got, want)
		}
	}
}
