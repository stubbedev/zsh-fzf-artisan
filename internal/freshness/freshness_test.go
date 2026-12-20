package freshness_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	commandSourceCases = "command_sources.cases"
	configSourceCases  = "config_sources.cases"
	vendorDirCases     = "vendor_dirs.cases"
	vendorDirFields    = 3
	composerDir        = "composer"
	installedJSON      = "installed.json"
	pairFields         = 2

	errRemovedUnseen = "removing a command file left the newest source at %v (was %v)"
	errConfigUnseen  = "touching %s left the newest command source at %v (was %v)"
	errVendorUnseen  = "%s: updating %s left the newest source at %v (was %v)"
)

func noEnv(string) (string, bool) { return token.TextNone, false }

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
		before, err := freshness.CommandSources(p, noEnv)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(gone); err != nil {
			t.Fatal(err)
		}
		if after, err := freshness.CommandSources(p, noEnv); err != nil || !after.After(before) {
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
		before, err := freshness.CommandSources(p, noEnv)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		if err := os.Chtimes(path, now, now); err != nil {
			t.Fatal(err)
		}
		if after, err := freshness.CommandSources(p, noEnv); err != nil || !after.After(before) {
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
		commandsBefore, err := freshness.CommandSources(p, env)
		if err != nil {
			t.Fatal(err)
		}
		catalogBefore, err := freshness.CatalogSources(p, env)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now()
		if err := os.Chtimes(installed, now, now); err != nil {
			t.Fatal(err)
		}
		if after, err := freshness.CommandSources(p, env); err != nil || !after.After(commandsBefore) {
			t.Errorf(errVendorUnseen, c[2], installed, after, commandsBefore)
		}
		if after, err := freshness.CatalogSources(p, env); err != nil || !after.After(catalogBefore) {
			t.Errorf(errVendorUnseen, c[2], installed, after, catalogBefore)
		}
	}
}
