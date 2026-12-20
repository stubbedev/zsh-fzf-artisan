package catalog_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/golden"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	projectDir     = "testdata/project"
	describedCases = "described.cases"
	buildCases     = "build.cases"
	configRefCases = "config_ref.cases"
	configKeyCases = "config_keys.cases"
	tableCases     = "tables.cases"
	catalogGolden  = "catalog" + golden.Extension
	refFields      = 3
	errDescribed   = "Values after Encode = %+v, want %+v"
	errValues      = "%s %s %s = %q, want %q"
	errConfigKeys  = "config keys %q lack %q"
	errKind        = "unknown kind %q"
	errTable       = "TableOf(%q) = %q, want %q"
	errBuildSet    = "BuildSet(%d) = %+v, want %+v from Build"
)

func inputs(t *testing.T) catalog.Inputs {
	t.Helper()
	dir, err := filepath.Abs(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	a := autoload.New(dir, os.LookupEnv, &cache.Memo{})
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	p := project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
	return catalog.Inputs{Project: p, Packages: packages, Locator: a, Walker: walk.New(&cache.Memo{})}
}

func build(t *testing.T) []byte {
	t.Helper()
	c, err := catalog.Build(inputs(t), &cache.Memo{})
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
			got = values(catalog.Values(data, set))
		}
		if !slices.Equal(got, want) {
			t.Errorf(errValues, command, r.Kind, r.Name, got, want)
		}
	}

	config, _ := catalog.For(ref(t, casefile.Fixed(t, configRefCases, refFields)[0]))
	keys := values(catalog.Values(data, config))
	for _, k := range casefile.Strings(t, configKeyCases) {
		if !slices.Contains(keys, k) {
			t.Errorf(errConfigKeys, keys, k)
		}
	}
}

func values(candidates []complete.Candidate) []string {
	var out []string
	for _, c := range candidates {
		out = append(out, c.Value)
	}
	return out
}

func TestDescriptionsSurviveEncoding(t *testing.T) {
	t.Parallel()

	var c catalog.Catalog
	for _, row := range casefile.Fixed(t, describedCases, 2) {
		c[catalog.ConfigKeys] = append(c[catalog.ConfigKeys], complete.Candidate{Value: row[0], Description: row[1]})
	}
	if got := catalog.Values(c.Encode(), catalog.ConfigKeys); !slices.Equal(got, c[catalog.ConfigKeys]) {
		t.Errorf(errDescribed, got, c[catalog.ConfigKeys])
	}
}

func TestEncodedCatalog(t *testing.T) {
	t.Parallel()

	golden.Check(t, filepath.Join(casefile.Dir, catalogGolden), string(build(t)))
}

func TestDefaultTableNames(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, tableCases, 2) {
		if got := catalog.TableOf(c[0]); got != c[1] {
			t.Errorf(errTable, c[0], got, c[1])
		}
	}
}

func TestBuildSetMatchesBuild(t *testing.T) {
	t.Parallel()

	in := inputs(t)
	data := build(t)
	for s := range catalog.NumSets {
		got, err := catalog.BuildSet(in, s)
		if err != nil {
			t.Fatal(err)
		}
		if want := catalog.Values(data, s); !slices.Equal(got, want) {
			t.Errorf(errBuildSet, s, got, want)
		}
	}
}
