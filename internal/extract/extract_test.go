package extract_test

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	testCommand   = "app:test"
	wantFile      = "want.txt"
	consoleRoutes = "routes/console.php"
	commandsDir   = "app/Console"
)

var update = flag.Bool("update", false, "rewrite the want.txt files from the extractor's output")

func TestExtract(t *testing.T) {
	t.Parallel()

	cases, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name(), func(t *testing.T) {
			t.Parallel()

			dir, err := filepath.Abs(filepath.Join("testdata", c.Name()))
			if err != nil {
				t.Fatal(err)
			}
			got := extractCase(t, dir)
			want, err := os.ReadFile(filepath.Join(dir, wantFile))
			if *update {
				if err := os.WriteFile(filepath.Join(dir, wantFile), got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(want) {
				t.Errorf("values:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func extractCase(t *testing.T, dir string) []byte {
	t.Helper()
	a, err := autoload.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	lib := phpsrc.NewLibrary(a)
	defer lib.Close()
	var sources []extract.Source
	if routes := filepath.Join(dir, consoleRoutes); fileExists(routes) {
		sources = append(sources, extract.Source{Path: routes, Command: testCommand})
	}
	project.WalkPHP(filepath.Join(dir, commandsDir), func(path string) {
		sources = append(sources, extract.Source{Path: path})
	})
	return extract.Extract(lib, sources).AppendEncoded(nil, testCommand)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestDependenciesIncludeResolvedClasses(t *testing.T) {
	t.Parallel()

	dir, err := filepath.Abs(filepath.Join("testdata", "enums"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := autoload.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	lib := phpsrc.NewLibrary(a)
	defer lib.Close()
	cmd := filepath.Join(dir, "app/Console/Commands/SyncCommand.php")
	extract.Extract(lib, []extract.Source{{Path: cmd}})
	want := filepath.Join(dir, "app/Enums/Source.php")
	if !slices.Contains(lib.Deps(), want) {
		t.Errorf("deps %v lack %s", lib.Deps(), want)
	}
}
