package catalog

import (
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	queueKey           = "queue"
	driverKey          = "driver"
	providerKey        = "provider"
	configKeySeparator = "."

	queueConfig       = "queue"
	databaseConfig    = "database"
	cacheConfig       = "cache"
	filesystemsConfig = "filesystems"
	authConfig        = "auth"
	connectionsKey    = "connections"
	storesKey         = "stores"
	disksKey          = "disks"
	guardsKey         = "guards"
	passwordsKey      = "passwords"

	describedArray = token.TextArray + token.TextLeftParen
	describedClose = string(rune(token.CharRightParen))
	describedEnv   = phpsrc.FnEnv + token.TextLeftParen
	describedMinus = string(rune(token.CharMinus))
	envKeyParam    = "key"
)

const (
	configKeysAt = iota
	queuesAt
	sectionsAt
)

type configSection struct {
	set         Set
	file        string
	key         string
	describedBy string
}

var configSections = []configSection{
	{QueueConnections, queueConfig, connectionsKey, driverKey},
	{DatabaseConnections, databaseConfig, connectionsKey, driverKey},
	{Stores, cacheConfig, storesKey, driverKey},
	{Disks, filesystemsConfig, disksKey, driverKey},
	{Guards, authConfig, guardsKey, driverKey},
	{PasswordBrokers, authConfig, passwordsKey, providerKey},
}

func configSource() source {
	sets := make([]Set, sectionsAt, sectionsAt+len(configSections))
	sets[configKeysAt], sets[queuesAt] = ConfigKeys, Queues
	for _, s := range configSections {
		sets = append(sets, s.set)
	}
	return source{sets, func(b *builder, in Inputs) [][]complete.Candidate { return b.config(in.Project) }}
}

type configScan struct {
	keys     map[string]string
	queues   map[string]struct{}
	sections [][]complete.Candidate
}

func (b *builder) config(p project.Project) [][]complete.Candidate {
	dir := p.Path(project.ConfigDir)
	entries, err := os.ReadDir(dir)
	b.note(err)
	keys := map[string]string{}
	var paths []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, phpsrc.Extension) {
			continue
		}
		path := filepath.Join(dir, name)
		keys[strings.TrimSuffix(name, phpsrc.Extension)] = relative(p.Dir, path)
		paths = append(paths, path)
	}
	scans, err := phpsrc.InspectAll(paths,
		func() configScan {
			return configScan{map[string]string{}, map[string]struct{}{}, make([][]complete.Candidate, len(configSections))}
		},
		scanConfig)
	b.note(err)
	queues := map[string]struct{}{}
	out := make([][]complete.Candidate, sectionsAt+len(configSections))
	for _, scan := range scans {
		maps.Copy(keys, scan.keys)
		maps.Copy(queues, scan.queues)
		for i, section := range scan.sections {
			out[sectionsAt+i] = append(out[sectionsAt+i], section...)
		}
	}
	out[configKeysAt], out[queuesAt] = candidates(keys), complete.Plain(sorted(queues))
	return out
}

func scanConfig(scan configScan, f *phpsrc.File) {
	root, ok := f.Tree.ReturnedArray()
	if !ok {
		return
	}
	stem := strings.TrimSuffix(filepath.Base(f.Path), phpsrc.Extension)
	dotted(f, root, stem, scan.keys)
	for i, s := range configSections {
		if s.file == stem {
			scan.sections[i] = section(f, root, s)
		}
	}
	if stem == queueConfig {
		queueNames(f, root, scan.queues)
	}
}

func item(f *phpsrc.File, arr ast.Array, key string) (ast.Expr, bool) {
	for _, it := range arr.Items().All() {
		if k, ok := f.String(it.Key()); ok && k == key {
			return it.Value(), true
		}
	}
	return ast.Expr{}, false
}

func nested(f *phpsrc.File, arr ast.Array, key string) (ast.Array, bool) {
	value, ok := item(f, arr, key)
	if !ok {
		return ast.Array{}, false
	}
	return ast.As[ast.Array](value)
}

func section(f *phpsrc.File, root ast.Array, s configSection) []complete.Candidate {
	entries, ok := nested(f, root, s.key)
	if !ok {
		return nil
	}
	var out []complete.Candidate
	for _, it := range entries.Items().All() {
		k, ok := f.String(it.Key())
		if !ok {
			continue
		}
		c := complete.Candidate{Value: k}
		if fields, ok := ast.As[ast.Array](it.Value()); ok {
			if v, ok := item(f, fields, s.describedBy); ok {
				c.Description, _ = stringOrEnvDefault(f, v)
			}
		}
		out = append(out, c)
	}
	return out
}

func dotted(f *phpsrc.File, arr ast.Array, prefix string, out map[string]string) {
	for _, it := range arr.Items().All() {
		k, ok := f.String(it.Key())
		if !ok {
			continue
		}
		key := prefix + configKeySeparator + k
		inner, isArray := ast.As[ast.Array](it.Value())
		if !isArray {
			out[key] = describeValue(f, it.Value())
			continue
		}
		out[key] = describedArray + strconv.Itoa(inner.Items().Len()) + describedClose
		dotted(f, inner, key, out)
	}
}

func describeValue(f *phpsrc.File, e ast.Expr) string {
	if cast, ok := ast.As[ast.Cast](e); ok {
		return describeValue(f, cast.Operand())
	}
	if s, ok := literal(f, e); ok {
		return s
	}
	call, ok := ast.As[ast.Call](e)
	if !ok || f.Function(call) != phpsrc.FnEnv {
		return token.TextNone
	}
	name, ok := f.String(f.Arg(call.Args(), 0, envKeyParam))
	if !ok {
		return token.TextNone
	}
	if fallback, ok := literal(f, f.Arg(call.Args(), 1, phpsrc.ParamDefault)); ok {
		return describedEnv + name + listSeparator + fallback + describedClose
	}
	return describedEnv + name + describedClose
}

func literal(f *phpsrc.File, e ast.Expr) (string, bool) {
	switch e.Kind() {
	case ast.KindLiteral:
		return f.Text(e.Node()), true
	case ast.KindConstFetch:
		text := f.Text(e.Node())
		switch strings.ToLower(text) {
		case token.TextTrue, token.TextFalse, token.TextNull:
			return text, true
		}
	case ast.KindUnary:
		u := ast.Narrow[ast.Unary](e.Node())
		if operand, ok := literal(f, u.Operand()); ok && u.Op() == token.Minus {
			return describedMinus + operand, true
		}
	}
	return token.TextNone, false
}

func queueNames(f *phpsrc.File, root ast.Array, out map[string]struct{}) {
	conns, ok := nested(f, root, connectionsKey)
	if !ok {
		return
	}
	for _, conn := range conns.Items().All() {
		fields, ok := ast.As[ast.Array](conn.Value())
		if !ok {
			continue
		}
		if q, ok := item(f, fields, queueKey); ok {
			if v, ok := stringOrEnvDefault(f, q); ok {
				out[v] = struct{}{}
			}
		}
	}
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
