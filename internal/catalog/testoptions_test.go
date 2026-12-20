package catalog_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/golden"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	runnersDir         = "testdata/runners"
	testOptionsGolden  = "test_options" + golden.Extension
	testOptionsDecoded = "test_options_decoded" + golden.Extension
	optionFormat       = "%+v\n"
	testOptionsMemo    = "catalog.memo"

	testOptionsMemoCases = "test_options_memo.cases"
	errOptionsMemoUnused = "test options after an in-place rewrite = %+v, want the memoized %+v"
	errOptionsBlind      = "a build without the memo saw no change, the case proves nothing"
)

func runnerInputs(t *testing.T, dir string) catalog.Inputs {
	t.Helper()
	a := autoload.New(dir, hostenvtest.Isolated(t, nil).Composer(), &cache.Memo{})
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	return catalog.Inputs{Project: project.Project{Dir: dir}, Packages: packages, Locator: a, Walker: walk.New(&cache.Memo{})}
}

func TestOptionsOfTheInstalledTestRunners(t *testing.T) {
	t.Parallel()

	dir, err := filepath.Abs(runnersDir)
	if err != nil {
		t.Fatal(err)
	}
	values, err := catalog.BuildSet(runnerInputs(t, dir), catalog.TestOptions)
	if err != nil {
		t.Fatal(err)
	}
	var c catalog.Catalog
	c[catalog.TestOptions] = values
	golden.Check(t, filepath.Join(casefile.Dir, testOptionsGolden), string(c.Encode()))
	var decoded strings.Builder
	for _, o := range catalog.Options(decode(t, c.Encode(), catalog.TestOptions)) {
		fmt.Fprintf(&decoded, optionFormat, o)
	}
	golden.Check(t, filepath.Join(casefile.Dir, testOptionsDecoded), decoded.String())
}

func TestOptionsAreMemoizedByTheirSources(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(runnersDir)); err != nil {
		t.Fatal(err)
	}
	in := runnerInputs(t, dir)
	start := time.Now().Add(time.Hour)
	memoPath := filepath.Join(t.TempDir(), testOptionsMemo)
	built := func(memo *cache.Memo) []complete.Candidate {
		t.Helper()
		c, err := catalog.Build(in, memo)
		if err != nil {
			t.Fatal(err)
		}
		if err := cache.WriteAtomic(memoPath, memo.Encode()); err != nil {
			t.Fatal(err)
		}
		return c[catalog.TestOptions]
	}
	before := built(cache.NewMemo(start, cache.Context{}))
	for _, c := range casefile.Fixed(t, testOptionsMemoCases, 2) {
		rewriteInPlace(t, filepath.Join(dir, filepath.FromSlash(c[0])), filepath.Join(casefile.Dir, c[1]))
	}
	memo, err := cache.OpenMemo(memoPath, start, cache.Context{})
	if err != nil {
		t.Fatal(err)
	}
	if got := built(memo); !reflect.DeepEqual(got, before) {
		t.Errorf(errOptionsMemoUnused, got, before)
	}
	full, err := catalog.BuildSet(in, catalog.TestOptions)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(full, before) {
		t.Error(errOptionsBlind)
	}
}

func rewriteInPlace(t *testing.T, path, replacement string) {
	t.Helper()
	data, err := os.ReadFile(replacement)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close(), os.Chtimes(path, info.ModTime(), info.ModTime())); err != nil {
		t.Fatal(err)
	}
}
