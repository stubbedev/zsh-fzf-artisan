package catalog

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	envExample = "example"
	envBackup  = "backup"
	envBak     = "bak"
	envDist    = "dist"
)

var ignoredEnvs = []string{envExample, envBackup, envBak, envDist}

type Inputs struct {
	Project  project.Project
	Packages []autoload.Package
	Locator  phpsrc.Locator
}

type builder struct {
	errs []error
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
		described(Models, func(b *builder, in Inputs) []complete.Candidate { return b.models(in.Project) }),
		described(Seeders, func(_ *builder, in Inputs) []complete.Candidate {
			return candidates(classFiles(in.Project, project.SeedersDir))
		}),
		described(Events, func(_ *builder, in Inputs) []complete.Candidate {
			return candidates(classFiles(in.Project, project.EventsDir))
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
	}
}

func Build(in Inputs) (*Catalog, error) {
	b := &builder{}
	c := &Catalog{}
	for _, src := range sources() {
		for i, values := range src.build(b, in) {
			c[src.sets[i]] = values
		}
	}
	for s := firstSuggestion; s < numSets; s++ {
		n := s.suggestion()
		c[s] = n.suggest(in.Project, c[n.base.set])
	}
	return c, errors.Join(b.errs...)
}

func BuildSet(in Inputs, s Set) ([]complete.Candidate, error) {
	if s >= firstSuggestion {
		n := s.suggestion()
		bases, err := BuildSet(in, n.base.set)
		return n.suggest(in.Project, bases), err
	}
	b := &builder{}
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

func classFiles(p project.Project, dir string) map[string]string {
	files := map[string]string{}
	project.WalkPHP(p.Path(dir), func(path string) {
		stem := strings.TrimSuffix(filepath.Base(path), phpsrc.Extension)
		if _, seen := files[stem]; !seen {
			files[stem] = relative(p.Dir, path)
		}
	})
	return files
}

func counted(n int, noun string) string {
	if n != 1 {
		noun = plural(noun)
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
