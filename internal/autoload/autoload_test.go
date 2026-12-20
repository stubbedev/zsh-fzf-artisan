package autoload_test

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/phpkit/composer"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
)

const (
	projectFixture    = "project"
	environmentCases  = "environment.cases"
	environmentFields = 3
	memoFile          = "autoload.memo"
	settledAhead      = time.Minute

	keyCases  = "environment_keys.cases"
	keyFields = 3

	errPackages  = "%s=%q: packages %v, want only %s"
	errKeyed     = "setting %s=%q: key changed = %v, want %v"
	errKeptValue = "key keeps the value of %s in the clear: %q"
)

func session(t *testing.T, dir, memoPath string, env hostenv.Env) []autoload.Package {
	t.Helper()
	memo, err := cache.OpenMemo(memoPath, time.Now().Add(settledAhead), cache.Context{Env: autoload.Environment(env)})
	if err != nil {
		t.Fatal(err)
	}
	a := autoload.New(dir, env.Composer(), memo)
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
		base := map[string]string{composer.HomeEnv: t.TempDir()}
		session(t, dir, memoPath, hostenvtest.Isolated(t, base))
		changed := maps.Clone(base)
		if c[0] != token.TextNone {
			changed[c[0]] = c[1]
		}
		got := session(t, dir, memoPath, hostenvtest.Isolated(t, changed))
		if len(got) != 1 || got[0].Name != c[2] {
			t.Errorf(errPackages, c[0], c[1], got, c[2])
		}
	}
}

func TestEnvironmentKeysWhatShapesComposer(t *testing.T) {
	t.Parallel()

	base := map[string]string{composer.HomeEnv: t.TempDir()}
	before := autoload.Environment(hostenvtest.Isolated(t, base))
	for _, c := range casefile.Fixed(t, keyCases, keyFields) {
		changed := maps.Clone(base)
		changed[c[0]] = c[1]
		after := autoload.Environment(hostenvtest.Isolated(t, changed))
		if got, want := !slices.Equal(before, after), casefile.Bool(t, c[2]); got != want {
			t.Errorf(errKeyed, c[0], c[1], got, want)
		}
		for _, s := range after {
			if s.Value == c[1] {
				t.Errorf(errKeptValue, s.Name, s.Value)
			}
		}
	}
}
