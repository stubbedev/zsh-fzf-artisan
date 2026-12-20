package catalog

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/phpkit/ast"
	"github.com/stubbedev/phpkit/lexer"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	envExample = "example"
	envBackup  = "backup"
	envBak     = "bak"
	envDist    = "dist"

	errFact = "decoding the memoized facts of %s: %w"
)

const (
	memoTests cache.MemoTable = iota
	memoModels
	memoTables
	memoRoutes
	memoConfig
	memoProviders
	memoFormats
	memoTestOptions
	memoRules
)

var ignoredEnvs = []string{envExample, envBackup, envBak, envDist}

type Inputs struct {
	Project  project.Project
	Packages []autoload.Package
	Locator  phpsrc.Locator
	Walker   *walk.Walker
}

type builder struct {
	errs   []error
	memo   *cache.Memo
	walker *walk.Walker
}

func (b *builder) note(err error) {
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		b.errs = append(b.errs, err)
	}
}

func (b *builder) read(path string) ([]byte, bool) {
	data, err := os.ReadFile(path)
	b.note(err)
	return data, err == nil
}

func (b *builder) parse(path string, use func(*phpsrc.File)) {
	b.note(phpsrc.Inspect(path, use))
}

type factCodec[T any] struct {
	scan func(*phpsrc.File, *cache.Encoder)
	read func(*cache.Decoder) T
}

type fileFacts[T any] struct {
	path  string
	facts T
}

type fact[T any] struct {
	data  string
	facts T
	err   error
	ok    bool
}

func memoized[T any](b *builder, table cache.MemoTable, files []cache.Dep, codec factCodec[T]) []fileFacts[T] {
	results := make([]fact[T], len(files))
	scratch := make([]cache.Encoder, phpsrc.Workers(len(files)))
	phpsrc.Each(len(files), func(w, i int) { results[i] = codec.fact(b.memo, table, files[i], &scratch[w]) })
	out := make([]fileFacts[T], 0, len(files))
	for i, r := range results {
		b.note(r.err)
		if !r.ok {
			continue
		}
		b.memo.Add(table, files[i].Path, files[i:i+1], r.data)
		out = append(out, fileFacts[T]{files[i].Path, r.facts})
	}
	return out
}

func (c factCodec[T]) fact(memo *cache.Memo, table cache.MemoTable, file cache.Dep, enc *cache.Encoder) fact[T] {
	path, stamp := file.Path, file.Stamp
	var stale error
	if e, ok := memo.Lookup(table, path); ok && e.Fresh(func(string) cache.Stamp { return stamp }) {
		facts, err := c.decode(e.Data())
		if err == nil {
			return fact[T]{data: e.Data(), facts: facts, ok: true}
		}
		stale = fmt.Errorf(errFact, path, err)
	}
	enc.Reset()
	if err := phpsrc.Inspect(path, func(f *phpsrc.File) { c.scan(f, enc) }); err != nil {
		return fact[T]{err: errors.Join(stale, err)}
	}
	data := string(enc.Bytes())
	facts, err := c.decode(data)
	if err != nil {
		return fact[T]{err: errors.Join(stale, fmt.Errorf(errFact, path, err))}
	}
	return fact[T]{data: data, facts: facts, err: stale, ok: true}
}

func (c factCodec[T]) decode(data string) (T, error) {
	dec := cache.NewDecoder(data)
	facts := c.read(dec)
	return facts, dec.End()
}

type source struct {
	sets  []Set
	build func(b *builder, in Inputs) [][]complete.Candidate
}

func one(s Set, build func(b *builder, in Inputs) []string) source {
	return described(s, func(b *builder, in Inputs) []complete.Candidate { return complete.Plain(build(b, in)) })
}

func described(s Set, build func(b *builder, in Inputs) []complete.Candidate) source {
	return source{[]Set{s}, func(b *builder, in Inputs) [][]complete.Candidate { return [][]complete.Candidate{build(b, in)} }}
}

func two(first, second Set, build func(b *builder, in Inputs) ([]complete.Candidate, []complete.Candidate)) source {
	return source{[]Set{first, second}, func(b *builder, in Inputs) [][]complete.Candidate {
		x, y := build(b, in)
		return [][]complete.Candidate{x, y}
	}}
}

func sources() []source {
	return []source{
		described(Models, func(b *builder, in Inputs) []complete.Candidate { return b.models(in) }),
		described(Seeders, func(_ *builder, in Inputs) []complete.Candidate {
			return candidates(classFiles(in.Walker, in.Project, project.SeedersDir))
		}),
		described(Events, func(_ *builder, in Inputs) []complete.Candidate {
			return candidates(classFiles(in.Walker, in.Project, project.EventsDir))
		}),
		configSource(),
		two(Tests, Groups, func(b *builder, in Inputs) ([]complete.Candidate, []complete.Candidate) {
			return b.testNamesAndGroups(in.Project)
		}),
		one(Migrations, func(_ *builder, in Inputs) []string { return migrationPaths(in.Project.Path(project.MigrationsDir)) }),
		one(Environments, func(_ *builder, in Inputs) []string { return envNames(in.Project.Dir) }),
		one(Tables, func(b *builder, in Inputs) []string { return b.tableNames(in.Project.Path(project.MigrationsDir)) }),
		one(Suites, func(b *builder, in Inputs) []string { return b.testsuiteNames(in.Project.Dir) }),
		two(RouteNames, RouteURIs, func(b *builder, in Inputs) ([]complete.Candidate, []complete.Candidate) {
			return b.routes(in.Project.Path(project.RoutesDir), in.Project.Path(project.ConsoleRoutes))
		}),
		two(Providers, PublishTags, func(b *builder, in Inputs) ([]complete.Candidate, []complete.Candidate) {
			return b.providersAndTags(in)
		}),
		one(FrameworkConfigs, func(_ *builder, in Inputs) []string { return frameworkConfigs(in.Packages) }),
		one(Shells, func(_ *builder, in Inputs) []string { return completionShells(in.Packages) }),
		one(DescriptorFormats, func(b *builder, in Inputs) []string { return b.descriptorFormats(in.Packages) }),
		one(HTTPMethods, func(*builder, Inputs) []string { return httpMethods }),
		described(TestOptions, func(b *builder, in Inputs) []complete.Candidate { return b.testOptions(in) }),
	}
}

func Build(in Inputs, memo *cache.Memo) (*Catalog, error) {
	b := &builder{memo: memo, walker: in.Walker}
	c := &Catalog{}
	for _, src := range sources() {
		for i, values := range src.build(b, in) {
			c[src.sets[i]] = values
		}
	}
	for s := firstSuggestion; s < numSets; s++ {
		n := s.suggestion()
		c[s] = n.suggest(in, c[n.base.set])
	}
	return c, errors.Join(b.errs...)
}

func BuildSet(in Inputs, s Set) ([]complete.Candidate, error) {
	if s >= firstSuggestion {
		n := s.suggestion()
		bases, err := BuildSet(in, n.base.set)
		return n.suggest(in, bases), err
	}
	b := &builder{memo: &cache.Memo{}, walker: in.Walker}
	for _, src := range sources() {
		if i := slices.Index(src.sets, s); i >= 0 {
			return src.build(b, in)[i], errors.Join(b.errs...)
		}
	}
	return nil, nil
}

func sorted(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for v := range set {
		if v != token.TextNone {
			out = append(out, v)
		}
	}
	slices.Sort(out)
	return out
}

func candidates(described map[string]string) []complete.Candidate {
	out := make([]complete.Candidate, 0, len(described))
	for _, v := range slices.Sorted(maps.Keys(described)) {
		if v != token.TextNone {
			out = append(out, complete.Candidate{Value: v, Description: described[v]})
		}
	}
	return out
}

type grouped map[string]map[string]struct{}

func (g grouped) add(key, value string) {
	if g[key] == nil {
		g[key] = map[string]struct{}{}
	}
	g[key][value] = struct{}{}
}

func (g grouped) joined() map[string]string {
	out := make(map[string]string, len(g))
	for key, values := range g {
		out[key] = strings.Join(sorted(values), listSeparator)
	}
	return out
}

func relative(root, path string) string {
	return filepath.ToSlash(strings.TrimLeft(strings.TrimPrefix(path, root), string(filepath.Separator)))
}

func classFiles(w *walk.Walker, p project.Project, dir string) map[string]string {
	files := map[string]string{}
	w.PHP(p.Path(dir), func(path string) {
		stem := strings.TrimSuffix(filepath.Base(path), phpsrc.Extension)
		if _, seen := files[stem]; !seen {
			files[stem] = relative(p.Dir, path)
		}
	})
	return files
}

func counted(n int, singular, plural string) string {
	noun := plural
	if n == 1 {
		noun = singular
	}
	return strconv.Itoa(n) + textSpace + noun
}

func envNames(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	set := map[string]struct{}{}
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), project.EnvPrefix)
		if !ok || rest == token.TextNone || strings.ContainsRune(rest, token.CharDot) || slices.Contains(ignoredEnvs, rest) {
			continue
		}
		set[rest] = struct{}{}
	}
	return sorted(set)
}

type firstArgument func(f *phpsrc.File, n ast.Node) (ast.Expr, bool)

func staticCallArgument(class, method, param string) firstArgument {
	return func(f *phpsrc.File, n ast.Node) (ast.Expr, bool) {
		call, ok := ast.As[ast.StaticCall](n)
		if !ok || !strings.EqualFold(f.Identifier(call.Name()), method) || !strings.EqualFold(lexer.LastSegment(f.Class(call.Class())), class) {
			return ast.Expr{}, false
		}
		return f.Arg(call.Args(), 0, param), true
	}
}

func methodCallArgument(method, param string) firstArgument {
	return func(f *phpsrc.File, n ast.Node) (ast.Expr, bool) {
		call, ok := ast.As[ast.MethodCall](n)
		if !ok || !strings.EqualFold(f.Identifier(call.Name()), method) {
			return ast.Expr{}, false
		}
		return f.Arg(call.Args(), 0, param), true
	}
}

func callStrings(f *phpsrc.File, argument firstArgument, out map[string]struct{}) {
	ast.Walk(f.Tree.Program().Node(), func(n ast.Node) bool {
		if arg, ok := argument(f, n); ok {
			if s, ok := f.String(arg); ok && s != token.TextNone {
				out[s] = struct{}{}
			}
		}
		return true
	})
}
