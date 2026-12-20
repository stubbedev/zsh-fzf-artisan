package discover_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	projectDir   = "testdata/project"
	commandsFile = "testdata/commands.json"
	sourcesFile  = "sources"
	sourceFields = 3

	errCommands = "commands:\n%+v\nwant:\n%+v"
	errSources  = "sources:\n%v\nwant:\n%v"
)

func TestDiscover(t *testing.T) {
	t.Parallel()

	dir, err := filepath.Abs(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	p, err := project.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := autoload.Load(p.Dir)
	if err != nil {
		t.Fatal(err)
	}
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	lib := phpsrc.NewLibrary(a)
	defer lib.Close()
	got, err := discover.Discover(discover.Inputs{Project: p, Packages: packages, Library: lib})
	if err != nil {
		t.Fatal(err)
	}

	list, err := os.ReadFile(commandsFile)
	if err != nil {
		t.Fatal(err)
	}
	want, err := console.DecodeList(list)
	if err != nil {
		t.Fatal(err)
	}
	for i := range want {
		want[i].Options = console.WithGlobals(want[i].Options)
	}
	if !reflect.DeepEqual(got.Commands, want) {
		t.Errorf(errCommands, got.Commands, want)
	}

	wantSources := map[string][]extract.Source{}
	for _, c := range casefile.Fixed(t, sourcesFile, sourceFields) {
		name, rel, command := c[0], c[1], c[2]
		wantSources[name] = append(wantSources[name], extract.Source{Path: filepath.Join(dir, rel), Command: command})
	}
	if !reflect.DeepEqual(got.Sources, wantSources) {
		t.Errorf(errSources, got.Sources, wantSources)
	}
}
