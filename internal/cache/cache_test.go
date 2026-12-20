package cache_test

import (
	"testing"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
)

const (
	resolveCases = "resolve.json"
	keyCases     = "keys.cases"
	keyFields    = 3

	errResolve   = "Resolve = %q, %v; want %q"
	errNoHomeOK  = "Resolve without any location succeeded"
	errKeyRepeat = "key %q repeated or malformed"
)

type resolveCase struct {
	Name string
	Env  map[string]string
	Want cache.Dir
}

func TestResolve(t *testing.T) {
	t.Parallel()

	for _, tc := range casefile.JSON[[]resolveCase](t, resolveCases) {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()

			got, err := cache.Resolve(func(k string) (string, bool) { v, ok := tc.Env[k]; return v, ok })
			if err != nil || got != tc.Want {
				t.Errorf(errResolve, got, err, tc.Want)
			}
		})
	}
	if _, err := cache.Resolve(func(string) (string, bool) { return token.TextNone, false }); err == nil {
		t.Error(errNoHomeOK)
	}
}

func TestKeysDifferByProjectAndVersion(t *testing.T) {
	t.Parallel()

	keys := map[string]bool{}
	for _, c := range casefile.Fixed(t, keyCases, keyFields) {
		k := cache.Dir(c[0]).Project(c[1], c[2]).Key
		if keys[k] || len(k) != 16 {
			t.Errorf(errKeyRepeat, k)
		}
		keys[k] = true
	}
}
