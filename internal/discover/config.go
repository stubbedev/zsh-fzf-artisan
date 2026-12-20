package discover

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/phpkit/ast"
	"github.com/stubbedev/phpkit/lexer"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	EnvFile      = ".env"
	envExport    = "export "
	envAssign    = "="
	envComment   = "#"
	envInline    = " #"
	envQuotes    = `"'`
	envFalseZero = "0"

	envOpen        = "("
	envClose       = ")"
	configKeySplit = "."

	nameConfig        = "config"
	methodMergeConfig = "mergeconfigfrom"
	paramKey          = "key"
	paramPath         = "path"

	errEnv = "reading %s: %w"
)

type configuration struct {
	dir       string
	lookupEnv func(string) (string, bool)
	dotenv    map[string]string
	consulted map[string]bool
	merged    map[string][]value
	lib       *phpsrc.Library
}

func (c *configuration) env(name string) (string, bool) {
	c.consulted[name] = true
	if s, ok := c.lookupEnv(name); ok {
		return s, true
	}
	s, ok := c.dotenv[name]
	return s, ok
}

func (c *configuration) consultedEnv() []string {
	return slices.Sorted(maps.Keys(c.consulted))
}

func readEnv(path string) (map[string]string, error) {
	env := map[string]string{}
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return env, nil
	}
	if err != nil {
		return env, fmt.Errorf(errEnv, path, err)
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		line := strings.TrimPrefix(strings.TrimSpace(lines.Text()), envExport)
		key, raw, ok := strings.Cut(line, envAssign)
		if !ok || strings.HasPrefix(line, envComment) {
			continue
		}
		env[strings.TrimSpace(key)] = envValue(strings.TrimSpace(raw))
	}
	if err := lines.Err(); err != nil {
		return env, fmt.Errorf(errEnv, path, err)
	}
	return env, nil
}

func envValue(raw string) string {
	if len(raw) >= 2 && strings.ContainsRune(envQuotes, rune(raw[0])) {
		if end := strings.IndexByte(raw[1:], raw[0]); end >= 0 {
			return raw[1 : end+1]
		}
	}
	if i := strings.Index(raw, envInline); i >= 0 {
		raw = raw[:i]
	}
	return strings.TrimSpace(raw)
}

func envTruth(s string) tristate {
	switch strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(s), envOpen), envClose) {
	case token.TextTrue:
		return yes
	case token.TextFalse, token.TextEmpty, token.TextNull:
		return no
	}
	return stringTruth(s)
}

func stringTruth(s string) tristate {
	return known(s != token.TextNone && s != envFalseZero)
}

func (c *configuration) merge(e *evaluator, fr frame, call ast.MethodCall) {
	f := fr.f
	if strings.ToLower(f.Identifier(call.Name())) != methodMergeConfig {
		return
	}
	name, ok := e.text(fr, value{f, f.Arg(call.Args(), 1, paramKey)})
	if !ok {
		return
	}
	src := value{}
	if path, ok := e.text(fr, value{f, f.Arg(call.Args(), 0, paramPath)}); ok {
		src = c.configFile(filepath.Clean(path))
	}
	c.merged[name] = append(c.merged[name], src)
}

func (c *configuration) configFile(path string) value {
	f, err := c.lib.Open(path)
	if err != nil {
		return value{}
	}
	for _, ret := range phpsrc.Returns(f.Tree.Program().Node()) {
		if ret.Kind() == ast.KindArray {
			return value{f, ret}
		}
	}
	return value{}
}

func (c *configuration) cond(f *phpsrc.File, x ast.Expr) tristate {
	switch x.Kind() {
	case ast.KindUnary:
		u := ast.Narrow[ast.Unary](x)
		if u.Op() == token.Bang {
			return c.cond(f, u.Operand()).not()
		}
	case ast.KindCall:
		call := ast.Narrow[ast.Call](x)
		if f.Function(call) == nameConfig {
			return c.lookup(f, call.Args())
		}
	case ast.KindStaticCall:
		call := ast.Narrow[ast.StaticCall](x)
		if strings.EqualFold(lexer.LastSegment(f.Class(call.Class())), nameConfig) && strings.EqualFold(f.Identifier(call.Name()), methodGet) {
			return c.lookup(f, call.Args())
		}
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](x)
		if strings.EqualFold(f.Identifier(call.Name()), methodGet) && isConfigRepository(f, call.Object()) {
			return c.lookup(f, call.Args())
		}
	}
	return unknown
}

func isConfigRepository(f *phpsrc.File, x ast.Expr) bool {
	switch x.Kind() {
	case ast.KindCall:
		call := ast.Narrow[ast.Call](x)
		return f.Function(call) == nameConfig && len(phpsrc.Args(call.Args())) == 0
	case ast.KindArrayDimFetch:
		dim, ok := f.String(ast.Narrow[ast.ArrayDimFetch](x).Dim())
		return ok && dim == nameConfig
	}
	return false
}

func (c *configuration) lookup(f *phpsrc.File, args ast.ArgList) tristate {
	key, ok := f.String(f.Arg(args, 0, paramKey))
	if !ok {
		return unknown
	}
	name, rest, ok := strings.Cut(key, configKeySplit)
	if !ok {
		return unknown
	}
	sources := append([]value{c.configFile(filepath.Join(c.dir, name+phpsrc.Extension))}, c.merged[name]...)
	for _, src := range sources {
		if src.f == nil {
			continue
		}
		if v, ok := configItem(src, strings.Split(rest, configKeySplit)); ok {
			return c.truth(v)
		}
	}
	for _, src := range c.merged[name] {
		if src.f == nil {
			return unknown
		}
	}
	return c.truth(value{f, f.Arg(args, 1, phpsrc.ParamDefault)})
}

func configItem(v value, path []string) (value, bool) {
	for _, key := range path {
		arr, ok := ast.As[ast.Array](v.e)
		if !ok {
			return value{}, false
		}
		found := false
		for _, it := range arr.Items().All() {
			if k, ok := v.f.String(it.Key()); ok && k == key {
				v, found = value{v.f, it.Value()}, true
				break
			}
		}
		if !found {
			return value{}, false
		}
	}
	return v, true
}

func (c *configuration) truth(v value) tristate {
	if v.e.IsNil() {
		return no
	}
	if b, ok := boolValue(v.f, v.e); ok {
		return known(b)
	}
	if s, ok := v.f.Scalar(v.e); ok {
		return stringTruth(s)
	}
	switch v.e.Kind() {
	case ast.KindConstFetch:
		if strings.EqualFold(v.f.Text(v.e.Node()), token.TextNull) {
			return no
		}
	case ast.KindCall:
		call := ast.Narrow[ast.Call](v.e)
		if v.f.Function(call) != phpsrc.FnEnv {
			return unknown
		}
		name, ok := v.f.String(v.f.Arg(call.Args(), 0, paramKey))
		if !ok {
			return unknown
		}
		if s, ok := c.env(name); ok {
			return envTruth(s)
		}
		return c.truth(value{v.f, v.f.Arg(call.Args(), 1, phpsrc.ParamDefault)})
	}
	return unknown
}

func projectConfiguration(p project.Project, lib *phpsrc.Library, lookupEnv func(string) (string, bool)) (*configuration, error) {
	dotenv, err := readEnv(p.Path(EnvFile))
	return &configuration{
		dir: p.Path(project.ConfigDir), lookupEnv: lookupEnv, dotenv: dotenv,
		consulted: map[string]bool{}, merged: map[string][]value{}, lib: lib,
	}, err
}
