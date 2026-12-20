package catalog_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/golden"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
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
	ruleCases      = "rules.cases"
	corruptIndex   = "corrupt_index.cases"
	catalogGolden  = "catalog" + golden.Extension
	refFields      = 3
	errDescribed   = "Values after Encode = %+v, want %+v"
	errValues      = "%s %s %s = %q, want %q"
	errConfigKeys  = "config keys %q lack %q"
	errLateConfig  = "config keys %q include %q, written after the walker took config/"
	lateConfig     = "late"
	lateSource     = "<?php return ['key' => 1];"
	errKind        = "unknown kind %q"
	errTable       = "table of %q = %q, want %q"
	errTableNamer  = "TableNamer(%s) = %v, %v, want %v and an error containing %q"
	errBuildSet    = "BuildSet(%d) = %+v, want %+v from Build"
	errAccepted    = "%s(%q) = %v, want an error for a corrupt index"
	errCounts      = "Counts = %v, want %v from the values of each set"
	funcValues     = "Values"
	funcCounts     = "Counts"
)

func inputs(t *testing.T) catalog.Inputs {
	t.Helper()
	return inputsAt(t, projectDir)
}

func inputsAt(t *testing.T, path string) catalog.Inputs {
	t.Helper()
	dir, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	a := autoload.New(dir, hostenvtest.Isolated(t, nil).Composer(), &cache.Memo{})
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

func decode(tb testing.TB, data []byte, s catalog.Set) []complete.Candidate {
	tb.Helper()
	values, err := catalog.Values(data, s)
	if err != nil {
		tb.Fatal(err)
	}
	return values
}

func ref(t *testing.T, fields []string) (string, console.Ref) {
	t.Helper()
	kind, ok := console.ParseKind(fields[1])
	if !ok {
		t.Fatalf(errKind, fields[1])
	}
	return fields[0], console.Ref{Kind: kind, Name: fields[2]}
}

func TestBuild(t *testing.T) {
	t.Parallel()

	data := build(t)
	for _, tc := range casefile.Read(t, buildCases) {
		command, r := ref(t, tc)
		want := tc[refFields:]
		var got []string
		if set, ok := catalog.For(command, r); ok {
			got = values(decode(t, data, set))
		}
		if !slices.Equal(got, want) {
			t.Errorf(errValues, command, r.Kind, r.Name, got, want)
		}
	}

	config, _ := catalog.For(ref(t, casefile.Fixed(t, configRefCases, refFields)[0]))
	keys := values(decode(t, data, config))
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
	if got := decode(t, c.Encode(), catalog.ConfigKeys); !slices.Equal(got, c[catalog.ConfigKeys]) {
		t.Errorf(errDescribed, got, c[catalog.ConfigKeys])
	}
}

func TestEncodedCatalog(t *testing.T) {
	t.Parallel()

	golden.Check(t, filepath.Join(casefile.Dir, catalogGolden), string(build(t)))
}

func TestDefaultTableNames(t *testing.T) {
	t.Parallel()

	table, ok, err := catalog.TableNamer(inputs(t))
	if !ok || err != nil {
		t.Fatalf(errTableNamer, projectDir, ok, err, true, token.TextNone)
	}
	for _, c := range casefile.Fixed(t, tableCases, 2) {
		if got := table(c[0]); got != c[1] {
			t.Errorf(errTable, c[0], got, c[1])
		}
	}
}

func TestPluralisationRules(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, ruleCases, 3) {
		_, ok, err := catalog.TableNamer(inputsAt(t, filepath.Join(casefile.Dir, c[0])))
		want, wantErr := casefile.Bool(t, c[1]), c[2]
		if ok != want || (err == nil) != (wantErr == token.TextNone) || err != nil && !strings.Contains(err.Error(), wantErr) {
			t.Errorf(errTableNamer, c[0], ok, err, want, wantErr)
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
		if want := decode(t, data, s); !slices.Equal(got, want) {
			t.Errorf(errBuildSet, s, got, want)
		}
	}
}

func TestCorruptIndexIsAnError(t *testing.T) {
	t.Parallel()

	for _, data := range casefile.Strings(t, corruptIndex) {
		for s := range catalog.NumSets {
			if got, err := catalog.Values([]byte(data), s); err == nil {
				t.Errorf(errAccepted, funcValues, data, got)
			}
		}
		if got, err := catalog.Counts([]byte(data)); err == nil {
			t.Errorf(errAccepted, funcCounts, data, got)
		}
	}
}

func TestCountsMatchValues(t *testing.T) {
	t.Parallel()

	data := build(t)
	got, err := catalog.Counts(data)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{}
	for s := range catalog.NumSets {
		if n := len(decode(t, data, s)); n > 0 {
			want[catalog.Tag(s)] = n
		}
	}
	if !maps.Equal(got, want) {
		t.Errorf(errCounts, got, want)
	}
}

func TestConfigKeysComeFromTheWalkersTree(t *testing.T) {
	t.Parallel()

	in := inputs(t)
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(in.Project.Dir)); err != nil {
		t.Fatal(err)
	}
	in.Project = project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
	in.Walker.Tree(in.Project.Path(project.ConfigDir))
	if err := os.WriteFile(filepath.Join(in.Project.Path(project.ConfigDir), lateConfig+phpsrc.Extension), []byte(lateSource), 0o600); err != nil {
		t.Fatal(err)
	}
	config, _ := catalog.For(ref(t, casefile.Fixed(t, configRefCases, refFields)[0]))
	got, err := catalog.BuildSet(in, config)
	if err != nil {
		t.Fatal(err)
	}
	if keys := values(got); slices.Contains(keys, lateConfig) {
		t.Errorf(errLateConfig, keys, lateConfig)
	}
}
