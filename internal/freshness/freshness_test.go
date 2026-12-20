package freshness_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	commandSourceCases = "command_sources.cases"
	stampCases         = "stamps.cases"
	pairFields         = 2

	errRemovedUnseen  = "removing a command file left the newest source at %v (was %v)"
	errUnchanged      = "unchanged files reported as changed"
	errCreatedUnseen  = "a created dependency went unnoticed"
	errModifiedUnseen = "a modified dependency went unnoticed"
)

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
		before, err := freshness.CommandSources(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(gone); err != nil {
			t.Fatal(err)
		}
		if after, err := freshness.CommandSources(p); err != nil || !after.After(before) {
			t.Errorf(errRemovedUnseen, after, before)
		}
	}
}

func TestStampDetectsChanges(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, stampCases, pairFields) {
		dir := t.TempDir()
		present := filepath.Join(dir, c[0])
		absent := filepath.Join(dir, c[1])
		if err := os.WriteFile(present, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		stamps := freshness.Stamp([]string{present, absent})
		if freshness.Changed(stamps) {
			t.Fatal(errUnchanged)
		}
		if err := os.WriteFile(absent, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if !freshness.Changed(stamps) {
			t.Error(errCreatedUnseen)
		}
		stamps = freshness.Stamp([]string{present})
		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(present, later, later); err != nil {
			t.Fatal(err)
		}
		if !freshness.Changed(stamps) {
			t.Error(errModifiedUnseen)
		}
	}
}
