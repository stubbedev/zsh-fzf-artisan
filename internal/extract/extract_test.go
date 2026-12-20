package extract_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/golden"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	testCommand = "app:test"
	wantFile    = "want.txt"
	depsCases   = "deps.txt"
	commandsDir = "app/Console"
	errDeps     = "deps %v lack %s"
)

func TestExtract(t *testing.T) {
	t.Parallel()

	cases, err := os.ReadDir(casefile.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if !c.IsDir() {
			continue
		}
		t.Run(c.Name(), func(t *testing.T) {
			t.Parallel()

			dir := caseDir(t, c.Name())
			golden.Check(t, filepath.Join(dir, wantFile), string(extractCase(t, dir)))
		})
	}
}

func caseDir(t *testing.T, name string) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join(casefile.Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func extractCase(t *testing.T, dir string) []byte {
	t.Helper()
	a := autoload.New(dir, hostenvtest.Isolated(t, nil).Composer(), &cache.Memo{})
	lib := phpsrc.NewLibrary(a)
	defer lib.Close()
	var sources []extract.Source
	if routes := filepath.Join(dir, project.ConsoleRoutes); fileExists(routes) {
		sources = append(sources, extract.Source{Path: routes, Command: testCommand})
	}
	walk.New(&cache.Memo{}).PHP(filepath.Join(dir, commandsDir), func(path string) {
		sources = append(sources, extract.Source{Path: path})
	})
	out := extract.Extract(lib, sources).AppendEncoded(nil, testCommand)
	if err := a.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestDependenciesIncludeResolvedClasses(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, depsCases, 3) {
		t.Run(c[0], func(t *testing.T) {
			t.Parallel()

			dir := caseDir(t, c[0])
			a := autoload.New(dir, hostenvtest.Isolated(t, nil).Composer(), &cache.Memo{})
			lib := phpsrc.NewLibrary(a)
			defer lib.Close()
			extract.Extract(lib, []extract.Source{{Path: filepath.Join(dir, c[1])}})
			if err := a.Err(); err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(dir, c[2])
			if !slices.Contains(lib.Deps(), want) {
				t.Errorf(errDeps, lib.Deps(), want)
			}
		})
	}
}
