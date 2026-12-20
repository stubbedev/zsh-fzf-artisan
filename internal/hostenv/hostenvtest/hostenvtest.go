package hostenvtest

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/stubbedev/phpkit/composer"
	"github.com/stubbedev/phpkit/hostfs"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv"
)

const msgNoPasswd = "the isolated host has no passwd entry"

var errNoPasswd = errors.New(msgNoPasswd)

func Isolated(tb testing.TB, vars map[string]string) hostenv.Env {
	tb.Helper()
	environ := make([]string, 0, len(vars)+1)
	if _, ok := vars[composer.HomeEnv]; !ok {
		environ = append(environ, hostenv.Assignment(composer.HomeEnv, tb.TempDir()))
	}
	for _, name := range slices.Sorted(maps.Keys(vars)) {
		environ = append(environ, hostenv.Assignment(name, vars[name]))
	}
	return hostenv.New(composer.Host{
		FS:         hostfs.OS(),
		Environ:    environ,
		PasswdHome: func() (string, error) { return token.TextNone, errNoPasswd },
	})
}
