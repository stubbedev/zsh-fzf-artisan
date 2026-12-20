package catalog_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	projectDir     = "testdata/project"
	buildCases     = "build.cases"
	configRefCases = "config_ref.cases"
	configKeyCases = "config_keys.cases"
	refFields      = 3
	errValues      = "%s %s %s = %q, want %q"
	errConfigKeys  = "config keys %q lack %q"
	errKind        = "unknown kind %q"
)

func build(t *testing.T) []byte {
	t.Helper()
	dir, err := filepath.Abs(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := autoload.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	p := project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
	c, err := catalog.Build(catalog.Inputs{Project: p, Packages: packages, Locator: a})
	if err != nil {
		t.Fatal(err)
	}
	return c.Encode()
}

func ref(t *testing.T, fields []string) (string, console.Ref) {
	t.Helper()
	kinds := []console.Kind{console.KindArgument, console.KindOption}
	i := slices.IndexFunc(kinds, func(k console.Kind) bool {
		return k.String() == fields[1]
	})
	if i < 0 {
		t.Fatalf(errKind, fields[1])
	}
	return fields[0], console.Ref{Kind: kinds[i], Name: fields[2]}
}

func TestBuild(t *testing.T) {
	t.Parallel()

	data := build(t)
	for _, tc := range casefile.Read(t, buildCases) {
		command, r := ref(t, tc)
		want := tc[refFields:]
		var got []string
		if set, ok := catalog.For(command, r); ok {
			got = catalog.Values(data, set)
		}
		if !slices.Equal(got, want) {
			t.Errorf(errValues, command, r.Kind, r.Name, got, want)
		}
	}

	config, _ := catalog.For(ref(t, casefile.Fixed(t, configRefCases, refFields)[0]))
	keys := catalog.Values(data, config)
	for _, k := range casefile.Strings(t, configKeyCases) {
		if !slices.Contains(keys, k) {
			t.Errorf(errConfigKeys, keys, k)
		}
	}
}
