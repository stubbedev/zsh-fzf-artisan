package catalog

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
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

type sectionFacts struct {
	index  int
	values []complete.Candidate
}

type configFacts struct {
	keys     []complete.Candidate
	queues   []string
	sections []sectionFacts
}

var configCodec = factCodec[configFacts]{scan: scanConfig, read: readConfig}

func (b *builder) config(p project.Project) [][]complete.Candidate {
	dir := p.Path(project.ConfigDir)
	entries, err := os.ReadDir(dir)
	b.note(err)
	keys := map[string]string{}
	var files []cache.Dep
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, phpsrc.Extension) {
			continue
		}
		path := filepath.Join(dir, name)
		keys[strings.TrimSuffix(name, phpsrc.Extension)] = relative(p.Dir, path)
		files = append(files, cache.Dep{Path: path, Stamp: cache.StampOf(path)})
	}
	queues := map[string]struct{}{}
	out := make([][]complete.Candidate, sectionsAt+len(configSections))
	for _, file := range memoized(b, memoConfig, files, configCodec) {
		for _, k := range file.facts.keys {
			keys[k.Value] = k.Description
		}
		for _, q := range file.facts.queues {
			queues[q] = struct{}{}
		}
		for _, s := range file.facts.sections {
			out[sectionsAt+s.index] = append(out[sectionsAt+s.index], s.values...)
		}
	}
	out[configKeysAt], out[queuesAt] = candidates(keys), complete.Plain(sorted(queues))
	return out
}

func scanConfig(f *phpsrc.File, enc *cache.Encoder) {
	var facts configFacts
	if root, ok := f.Tree.ReturnedArray(); ok {
		facts = configOf(f, root)
	}
	encodeCandidates(enc, facts.keys)
	enc.Strings(facts.queues)
	enc.Int(len(facts.sections))
	for _, s := range facts.sections {
		enc.Int(s.index)
		encodeCandidates(enc, s.values)
	}
}

func readConfig(dec *cache.Decoder) configFacts {
	facts := configFacts{keys: decodeCandidates(dec), queues: dec.Strings()}
	facts.sections = make([]sectionFacts, dec.Len())
	for i := range facts.sections {
		facts.sections[i] = sectionFacts{index: dec.Index(len(configSections)), values: decodeCandidates(dec)}
	}
	return facts
}

func configOf(f *phpsrc.File, root ast.Array) configFacts {
	stem := strings.TrimSuffix(filepath.Base(f.Path), phpsrc.Extension)
	keys := map[string]string{}
	dotted(f, root, stem, keys)
	facts := configFacts{keys: candidates(keys)}
	for i, s := range configSections {
		if s.file == stem {
			facts.sections = append(facts.sections, sectionFacts{i, section(f, root, s)})
		}
	}
	if stem == queueConfig {
		queues := map[string]struct{}{}
		queueNames(f, root, queues)
		facts.queues = sorted(queues)
	}
	return facts
}

func encodeCandidates(enc *cache.Encoder, list []complete.Candidate) {
	enc.Int(len(list))
	for _, c := range list {
		enc.String(c.Value)
		enc.String(c.Description)
	}
}

func decodeCandidates(dec *cache.Decoder) []complete.Candidate {
	n := dec.Len()
	if n == 0 {
		return nil
	}
	out := make([]complete.Candidate, n)
	for i := range out {
		out[i] = complete.Candidate{Value: dec.String(), Description: dec.String()}
	}
	return out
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
