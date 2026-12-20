package catalog

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

const (
	queueKey           = "queue"
	configKeySeparator = "."
)

func item(f *phpsrc.File, arr ast.Array, key string) (ast.Expr, bool) {
	for _, it := range arr.Items().All() {
		if k, ok := f.String(it.Key()); ok && k == key {
			return it.Value(), true
		}
	}
	return ast.Expr{}, false
}

func (b *builder) configKeys(path, key string) []string {
	var out []string
	b.parse(path, func(f *phpsrc.File) {
		root, ok := f.Tree.ReturnedArray()
		if !ok {
			return
		}
		value, ok := item(f, root, key)
		inner, isArray := ast.As[ast.Array](value)
		if !ok || !isArray {
			return
		}
		for _, it := range inner.Items().All() {
			if k, ok := f.String(it.Key()); ok {
				out = append(out, k)
			}
		}
	})
	return out
}

func (b *builder) configDottedKeys(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	set := map[string]struct{}{}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, phpsrc.Extension) {
			continue
		}
		stem := strings.TrimSuffix(name, phpsrc.Extension)
		set[stem] = struct{}{}
		b.parse(filepath.Join(dir, name), func(f *phpsrc.File) {
			if root, ok := f.Tree.ReturnedArray(); ok {
				dotted(f, root, stem, set)
			}
		})
	}
	return sorted(set)
}

func dotted(f *phpsrc.File, arr ast.Array, prefix string, out map[string]struct{}) {
	for _, it := range arr.Items().All() {
		k, ok := f.String(it.Key())
		if !ok {
			continue
		}
		key := prefix + configKeySeparator + k
		out[key] = struct{}{}
		if inner, ok := ast.As[ast.Array](it.Value()); ok {
			dotted(f, inner, key, out)
		}
	}
}

func (b *builder) queueNames(path string) []string {
	set := map[string]struct{}{}
	b.parse(path, func(f *phpsrc.File) {
		root, ok := f.Tree.ReturnedArray()
		if !ok {
			return
		}
		conns, ok := item(f, root, connectionsKey)
		arr, isArray := ast.As[ast.Array](conns)
		if !ok || !isArray {
			return
		}
		for _, conn := range arr.Items().All() {
			fields, ok := ast.As[ast.Array](conn.Value())
			if !ok {
				continue
			}
			if q, ok := item(f, fields, queueKey); ok {
				if v, ok := stringOrEnvDefault(f, q); ok {
					set[v] = struct{}{}
				}
			}
		}
	})
	return sorted(set)
}

func stringOrEnvDefault(f *phpsrc.File, e ast.Expr) (string, bool) {
	if s, ok := f.String(e); ok {
		return s, true
	}
	call, ok := ast.As[ast.Call](e)
	if !ok || f.Function(call) != phpsrc.FnEnv {
		return token.TextNone, false
	}
	return f.String(f.Arg(call.Args(), 1, phpsrc.ParamDefault))
}
