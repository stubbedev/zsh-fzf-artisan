package cache_test

import (
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
)

func TestResolve(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
		want cache.Dir
	}{
		{"explicit", map[string]string{"ARTISAN_CACHE_DIR": "/c", "XDG_CACHE_HOME": "/x", "HOME": "/h"}, "/c"},
		{"xdg", map[string]string{"ARTISAN_CACHE_DIR": "", "XDG_CACHE_HOME": "/x", "HOME": "/h"}, "/x/artisan"},
		{"home", map[string]string{"HOME": "/h"}, "/h/.cache/artisan"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := cache.Resolve(func(k string) (string, bool) { v, ok := tc.env[k]; return v, ok })
			if err != nil || got != tc.want {
				t.Errorf("Resolve = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
	if _, err := cache.Resolve(func(string) (string, bool) { return "", false }); err == nil {
		t.Error("Resolve without any location succeeded")
	}
}

func TestKeysDifferByProjectAndVersion(t *testing.T) {
	t.Parallel()

	d := cache.Dir("/c")
	keys := map[string]bool{}
	for _, k := range []string{d.Project("/a", "1").Key, d.Project("/b", "1").Key, d.Project("/a", "2").Key} {
		if keys[k] || len(k) != 16 {
			t.Errorf("key %q repeated or malformed", k)
		}
		keys[k] = true
	}
}
