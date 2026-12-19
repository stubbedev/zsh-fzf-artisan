package freshness_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

func TestCommandSourcesSeeRemovedFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	commands := filepath.Join(dir, "app/Console/Commands")
	if err := os.MkdirAll(commands, 0o755); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(commands, "Gone.php")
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
		t.Errorf("removing a command file left the newest source at %v (was %v)", after, before)
	}
}

func TestStampDetectsChanges(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	present := filepath.Join(dir, "a.php")
	absent := filepath.Join(dir, "b.php")
	if err := os.WriteFile(present, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	stamps := freshness.Stamp([]string{present, absent})
	if freshness.Changed(stamps) {
		t.Fatal("unchanged files reported as changed")
	}
	if err := os.WriteFile(absent, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !freshness.Changed(stamps) {
		t.Error("a created dependency went unnoticed")
	}
	stamps = freshness.Stamp([]string{present})
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(present, later, later); err != nil {
		t.Fatal(err)
	}
	if !freshness.Changed(stamps) {
		t.Error("a modified dependency went unnoticed")
	}
}
