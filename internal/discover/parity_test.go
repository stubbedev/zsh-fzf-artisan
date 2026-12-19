package discover_test

import (
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	parityAppEnv   = "ARTISAN_PARITY_APP"
	internalPrefix = "_"
)

var globalOptions = []string{"help", "silent", "quiet", "verbose", "version", "ansi", "no-ansi", "no-interaction", "env"}

func withoutGlobals(options []console.Option) []console.Option {
	return slices.DeleteFunc(slices.Clone(options), func(o console.Option) bool { return slices.Contains(globalOptions, o.Name) })
}

func TestStaticDefinitionsMatchArtisanList(t *testing.T) {
	t.Parallel()

	dir, ok := os.LookupEnv(parityAppEnv)
	if !ok {
		t.Skip(parityAppEnv + " names no Laravel app to compare against")
	}
	p, err := project.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("php", p.Artisan, "list", "--format=json")
	cmd.Dir = p.Dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	want, err := console.DecodeList(out)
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
	result, err := discover.Discover(discover.Inputs{Project: p, Packages: packages, Library: lib})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]console.Command{}
	for _, c := range result.Commands {
		got[c.Name] = c
	}
	for _, w := range want {
		if strings.HasPrefix(w.Name, internalPrefix) {
			delete(got, w.Name)
			continue
		}
		g, ok := got[w.Name]
		if !ok {
			t.Errorf("%s: not discovered", w.Name)
			continue
		}
		delete(got, w.Name)
		if g.Description != w.Description || g.Hidden != w.Hidden || !slices.Equal(g.Aliases, w.Aliases) {
			t.Errorf("%s: description %q hidden %v aliases %q, php says %q %v %q", w.Name, g.Description, g.Hidden, g.Aliases, w.Description, w.Hidden, w.Aliases)
		}
		if !reflect.DeepEqual(g.Arguments, w.Arguments) {
			t.Errorf("%s arguments:\n%+v\nphp says:\n%+v", w.Name, g.Arguments, w.Arguments)
		}
		if gopts, wopts := withoutGlobals(g.Options), withoutGlobals(w.Options); !reflect.DeepEqual(gopts, wopts) {
			t.Errorf("%s options:\n%+v\nphp says:\n%+v", w.Name, gopts, wopts)
		}
	}
	for name := range got {
		t.Errorf("%s: discovered but not listed by php", name)
	}
}
