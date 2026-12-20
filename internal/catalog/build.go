package catalog

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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
	queueConfig       = "config/queue.php"
	envExample        = "example"
	envBackup         = "backup"
	envBak            = "bak"
	envDist           = "dist"
	databaseConfig    = "config/database.php"
	cacheConfig       = "config/cache.php"
	filesystemsConfig = "config/filesystems.php"
	authConfig        = "config/auth.php"
	connectionsKey    = "connections"
	storesKey         = "stores"
	disksKey          = "disks"
	guardsKey         = "guards"
	passwordsKey      = "passwords"
)

var (
	ignoredEnvs    = []string{envExample, envBackup, envBak, envDist}
	configSections = []struct {
		set  Set
		file string
		key  string
	}{
		{QueueConnections, queueConfig, connectionsKey},
		{DatabaseConnections, databaseConfig, connectionsKey},
		{Stores, cacheConfig, storesKey},
		{Disks, filesystemsConfig, disksKey},
		{Guards, authConfig, guardsKey},
		{PasswordBrokers, authConfig, passwordsKey},
	}
)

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

func two(first, second Set, build func(b *builder, in Inputs) ([]string, []string)) source {
	return source{[]Set{first, second}, func(b *builder, in Inputs) [][]complete.Candidate {
		x, y := build(b, in)
		return [][]complete.Candidate{complete.Plain(x), complete.Plain(y)}
	}}
}

func sources() []source {
	out := []source{
		one(Models, func(_ *builder, in Inputs) []string { return classStems(in.Project.Path(project.ModelsDir)) }),
		one(Seeders, func(_ *builder, in Inputs) []string { return classStems(in.Project.Path(project.SeedersDir)) }),
		one(Events, func(_ *builder, in Inputs) []string { return classStems(in.Project.Path(project.EventsDir)) }),
		one(ConfigKeys, func(b *builder, in Inputs) []string { return b.configDottedKeys(in.Project.Path(project.ConfigDir)) }),
		two(Tests, Groups, func(b *builder, in Inputs) ([]string, []string) {
			return b.testNamesAndGroups(in.Project.Path(project.TestsDir))
		}),
		one(Migrations, func(_ *builder, in Inputs) []string { return migrationPaths(in.Project.Path(project.MigrationsDir)) }),
		one(Environments, func(_ *builder, in Inputs) []string { return envNames(in.Project.Dir) }),
		one(Tables, func(b *builder, in Inputs) []string { return b.tableNames(in.Project.Path(project.MigrationsDir)) }),
		one(Suites, func(b *builder, in Inputs) []string { return b.testsuiteNames(in.Project.Dir) }),
		two(RouteNames, RouteURIs, func(b *builder, in Inputs) ([]string, []string) {
			return b.routes(in.Project.Path(project.RoutesDir), in.Project.Path(project.ConsoleRoutes))
		}),
		one(Queues, func(b *builder, in Inputs) []string { return b.queueNames(in.Project.Path(queueConfig)) }),
		two(Providers, PublishTags, func(b *builder, in Inputs) ([]string, []string) { return b.providersAndTags(in) }),
		one(FrameworkConfigs, func(_ *builder, in Inputs) []string { return frameworkConfigs(in.Packages) }),
		one(Shells, func(_ *builder, in Inputs) []string { return completionShells(in.Packages) }),
		one(DescriptorFormats, func(b *builder, in Inputs) []string { return b.descriptorFormats(in.Packages) }),
		one(HTTPMethods, func(*builder, Inputs) []string { return httpMethods }),
	}
	for _, s := range configSections {
		out = append(out, one(s.set, func(b *builder, in Inputs) []string { return b.configKeys(in.Project.Path(s.file), s.key) }))
	}
	return out
}

func Build(in Inputs) (*Catalog, error) {
	b := &builder{}
	c := &Catalog{}
	for _, src := range sources() {
		for i, values := range src.build(b, in) {
			c[src.sets[i]] = values
		}
	}
	return c, errors.Join(b.errs...)
}

func BuildSet(in Inputs, s Set) ([]complete.Candidate, error) {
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

func classStems(dir string) []string {
	set := map[string]struct{}{}
	project.WalkPHP(dir, func(path string) {
		set[strings.TrimSuffix(filepath.Base(path), phpsrc.Extension)] = struct{}{}
	})
	return sorted(set)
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

func (b *builder) routes(dir, consoleRoutes string) ([]string, []string) {
	names := map[string]struct{}{}
	uris := map[string]struct{}{}
	project.WalkPHP(dir, func(path string) {
		if path == consoleRoutes {
			return
		}
		b.parse(path, func(f *phpsrc.File) {
			r := routeScan{f: f, names: names, uris: uris}
			for s := range f.Tree.Program().TopLevel() {
				r.stmt(s.Node(), token.TextNone, token.TextNone)
			}
		})
	})
	for n := range names {
		if strings.HasSuffix(n, routeNameSeparator) {
			delete(names, n)
		}
	}
	return sorted(names), sorted(uris)
}
