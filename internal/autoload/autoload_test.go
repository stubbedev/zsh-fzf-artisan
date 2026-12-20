package autoload_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
)

const (
	projectFixture    = "project"
	environmentCases  = "environment.cases"
	environmentFields = 3
	memoFile          = "autoload.memo"
	settledAhead      = time.Minute

	errPackages = "%s=%q: packages %v, want only %s"
)

func noEnv(string) (string, bool) { return token.TextNone, false }

func session(t *testing.T, dir, memoPath string, lookupEnv func(string) (string, bool)) []autoload.Package {
	t.Helper()
	memo, err := cache.OpenMemo(memoPath, time.Now().Add(settledAhead), cache.Context{Env: autoload.Environment(lookupEnv)})
	if err != nil {
		t.Fatal(err)
	}
	a := autoload.New(dir, lookupEnv, memo)
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	if data, changed := a.Encode(); changed {
		if err := cache.WriteAtomic(memoPath, data); err != nil {
			t.Fatal(err)
		}
	}
	return packages
}

func TestMemoFollowsComposerEnvironment(t *testing.T) {
	t.Parallel()

	dir, err := filepath.Abs(filepath.Join(casefile.Dir, projectFixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range casefile.Fixed(t, environmentCases, environmentFields) {
		memoPath := filepath.Join(t.TempDir(), memoFile)
		session(t, dir, memoPath, noEnv)
		env := func(name string) (string, bool) { return c[1], name == c[0] }
		got := session(t, dir, memoPath, env)
		if len(got) != 1 || got[0].Name != c[2] {
			t.Errorf(errPackages, c[0], c[1], got, c[2])
		}
	}
}
