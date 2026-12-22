package discover_test

import (
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/phpkit/composer"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	parityAppEnv = "ARTISAN_PARITY_APP"

	skipNoApp       = " names no Laravel app to compare against"
	errMissing      = "%s: not discovered"
	errMetadata     = "%s: description %q hidden %v aliases %q, php says %q %v %q"
	errArguments    = "%s arguments:\n%+v\nphp says:\n%+v"
	errOptions      = "%s options:\n%+v\nphp says:\n%+v"
	errUndiscovered = "%s: discovered but not listed by php"
)

func TestParityWithArtisanList(t *testing.T) {
	t.Parallel()

	env := hostenv.New(composer.OSHost(), os.Environ())
	dir, ok := env.Lookup(parityAppEnv)
	if !ok {
		t.Skip(parityAppEnv + skipNoApp)
	}
	p, err := project.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	out, err := php.List(t.Context(), php.Configured{Env: php.Env{Vars: env, LookPath: exec.LookPath}}, p)
	if err != nil {
		t.Fatal(err)
	}
	want, err := console.DecodeList(out)
	if err != nil {
		t.Fatal(err)
	}
	c, err := p.Composer(env.Composer())
	if err != nil {
		t.Fatal(err)
	}
	a := autoload.New(p.Dir, env.Composer(), &cache.Memo{})
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	lib := phpsrc.NewLibrary(a)
	defer lib.Close()
	result, err := discover.Discover(discover.Inputs{Project: p, Composer: c, Packages: packages, Library: lib, Walker: walk.New(&cache.Memo{}), LookupEnv: env.Lookup})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]console.Command{}
	for _, c := range result.Commands {
		got[c.Name] = c
	}
	for _, w := range want {
		if strings.HasPrefix(w.Name, console.InternalPrefix) {
			delete(got, w.Name)
			continue
		}
		g, ok := got[w.Name]
		if !ok {
			t.Errorf(errMissing, w.Name)
			continue
		}
		delete(got, w.Name)
		if g.Description != w.Description || g.Hidden != w.Hidden || !slices.Equal(g.Aliases, w.Aliases) {
			t.Errorf(errMetadata, w.Name, g.Description, g.Hidden, g.Aliases, w.Description, w.Hidden, w.Aliases)
		}
		if !reflect.DeepEqual(g.Arguments, w.Arguments) {
			t.Errorf(errArguments, w.Name, g.Arguments, w.Arguments)
		}
		if !reflect.DeepEqual(g.Options, w.Options) {
			t.Errorf(errOptions, w.Name, g.Options, w.Options)
		}
	}
	for name := range got {
		t.Errorf(errUndiscovered, name)
	}
}
