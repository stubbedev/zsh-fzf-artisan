package hostenv

import (
	"iter"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/phpkit/composer"
	"github.com/stubbedev/phpkit/token"
)

const (
	Home      = "HOME"
	XDGPrefix = "XDG_"

	assign = string(rune(token.CharEquals))
)

type Env struct {
	host composer.Host
	vars map[string]string
}

func New(host composer.Host, environ []string) Env {
	vars := make(map[string]string, len(environ))
	for _, kv := range environ {
		if name, value, ok := strings.Cut(kv, assign); ok {
			vars[name] = value
		}
	}
	host.Environ = composer.Environ(environ)
	return Env{host: host, vars: vars}
}

func Assignment(name, value string) string { return name + assign + value }

func (e Env) Lookup(name string) (string, bool) {
	v, ok := e.vars[name]
	return v, ok
}

func (e Env) Composer() composer.Host { return e.host }

func (e Env) Matching(match func(name string) bool) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, name := range slices.Sorted(maps.Keys(e.vars)) {
			if match(name) && !yield(name, e.vars[name]) {
				return
			}
		}
	}
}
