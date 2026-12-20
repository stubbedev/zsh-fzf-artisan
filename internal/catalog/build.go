package catalog

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	queueConfig        = "config/queue.php"
	completionScripts  = "Resources"
	completionPrefix   = "completion."
	descriptorHelper   = "Helper/DescriptorHelper.php"
	errPhpunit         = "reading the test suites of %s: %w"
	schemaClass        = "Schema"
	createMethod       = "create"
	tableParam         = "table"
	registerMethod     = "register"
	formatParam        = "format"
	serviceProvider    = "ServiceProvider.php"
	publishesNeedle    = "publishes"
	groupsParam        = "groups"
	envExample         = "example"
	envBackup          = "backup"
	envBak             = "bak"
	envDist            = "dist"
	databaseConfig     = "config/database.php"
	cacheConfig        = "config/cache.php"
	filesystemsConfig  = "config/filesystems.php"
	authConfig         = "config/auth.php"
	connectionsKey     = "connections"
	storesKey          = "stores"
	disksKey           = "disks"
	guardsKey          = "guards"
	passwordsKey       = "passwords"
	queueKey           = "queue"
	configKeySeparator = "."
)

var (
	phpunitFiles   = []string{project.PhpunitXML, project.PhpunitXMLDist, project.PhpunitDistXML}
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
	build func(b *builder, in Inputs) [][]string
}

func one(s Set, build func(b *builder, in Inputs) []string) source {
	return source{[]Set{s}, func(b *builder, in Inputs) [][]string { return [][]string{build(b, in)} }}
}

func two(first, second Set, build func(b *builder, in Inputs) ([]string, []string)) source {
	return source{[]Set{first, second}, func(b *builder, in Inputs) [][]string {
		x, y := build(b, in)
		return [][]string{x, y}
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

func BuildSet(in Inputs, s Set) ([]string, error) {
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

func returnedArray(f *phpsrc.File) (ast.Array, bool) { return f.Tree.ReturnedArray() }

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
		root, ok := returnedArray(f)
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
			if root, ok := returnedArray(f); ok {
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

func migrationPaths(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), phpsrc.Extension) {
			out = append(out, project.MigrationsDir+token.TextPathSeparator+e.Name())
		}
	}
	return out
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
		if !ok || !strings.EqualFold(f.Identifier(call.Name()), method) || !strings.EqualFold(phpsrc.ShortName(f.Class(call.Class())), class) {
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

func (b *builder) tableNames(dir string) []string {
	var paths []string
	project.WalkPHP(dir, func(path string) { paths = append(paths, path) })
	created := staticCallArgument(schemaClass, createMethod, tableParam)
	sets, err := phpsrc.InspectAll(paths,
		func() map[string]struct{} { return map[string]struct{}{} },
		func(set map[string]struct{}, f *phpsrc.File) { callStrings(f, created, set) })
	b.note(err)
	set := map[string]struct{}{}
	for _, s := range sets {
		maps.Copy(set, s)
	}
	return sorted(set)
}

type phpunitConfig struct {
	Suites []struct {
		Name string `xml:"name,attr"`
	} `xml:"testsuites>testsuite"`
}

func (b *builder) testsuiteNames(dir string) []string {
	set := map[string]struct{}{}
	for _, name := range phpunitFiles {
		path := filepath.Join(dir, name)
		data, ok := b.read(path)
		if !ok {
			continue
		}
		var config phpunitConfig
		if err := xml.Unmarshal(data, &config); err != nil {
			b.note(fmt.Errorf(errPhpunit, path, err))
			continue
		}
		for _, suite := range config.Suites {
			if suite.Name != token.TextNone {
				set[suite.Name] = struct{}{}
			}
		}
	}
	return sorted(set)
}

func (b *builder) queueNames(path string) []string {
	set := map[string]struct{}{}
	b.parse(path, func(f *phpsrc.File) {
		root, ok := returnedArray(f)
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

func frameworkConfigs(packages []autoload.Package) []string {
	for _, p := range packages {
		if p.Name != autoload.FrameworkPackage {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(p.Dir, project.ConfigDir))
		if err != nil {
			return nil
		}
		var out []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), phpsrc.Extension) {
				out = append(out, strings.TrimSuffix(e.Name(), phpsrc.Extension))
			}
		}
		return out
	}
	return nil
}

func completionShells(packages []autoload.Package) []string {
	for _, p := range packages {
		if p.Name != autoload.ConsolePackage {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(p.Dir, completionScripts))
		if err != nil {
			return nil
		}
		var out []string
		for _, e := range entries {
			if shell, ok := strings.CutPrefix(e.Name(), completionPrefix); ok && !e.IsDir() {
				out = append(out, shell)
			}
		}
		return out
	}
	return nil
}

func (b *builder) descriptorFormats(packages []autoload.Package) []string {
	i := slices.IndexFunc(packages, func(p autoload.Package) bool { return p.Name == autoload.ConsolePackage })
	if i < 0 {
		return nil
	}
	set := map[string]struct{}{}
	b.parse(filepath.Join(packages[i].Dir, descriptorHelper), func(f *phpsrc.File) {
		callStrings(f, methodCallArgument(registerMethod, formatParam), set)
	})
	return sorted(set)
}

type providerScan struct{ providers, tags map[string]struct{} }

func (b *builder) providersAndTags(in Inputs) ([]string, []string) {
	appDir := filepath.Join(in.Project.Dir, project.ProvidersDir)
	var paths []string
	project.WalkPHP(appDir, func(path string) { paths = append(paths, path) })
	listed := map[string]struct{}{}
	for _, p := range in.Packages {
		for _, provider := range p.Providers {
			listed[strings.TrimPrefix(provider, token.TextNamespaceSeparator)] = struct{}{}
			if path := in.Locator.Locate(provider); path != token.TextNone {
				paths = append(paths, path)
			}
		}
		if p.Name == autoload.FrameworkPackage {
			project.WalkPHP(p.Dir, func(path string) {
				if strings.HasSuffix(path, serviceProvider) {
					paths = append(paths, path)
				}
			})
		}
	}
	slices.Sort(paths)
	scans, err := phpsrc.InspectAll(slices.Compact(paths),
		func() providerScan { return providerScan{map[string]struct{}{}, map[string]struct{}{}} },
		func(scan providerScan, f *phpsrc.File) {
			if strings.HasPrefix(f.Path, appDir) {
				for _, c := range f.ClassLikes() {
					scan.providers[c.Name] = struct{}{}
				}
			}
			publishTags(f, scan.tags)
		})
	b.note(err)
	tags := map[string]struct{}{}
	for _, scan := range scans {
		maps.Copy(listed, scan.providers)
		maps.Copy(tags, scan.tags)
	}
	return sorted(listed), sorted(tags)
}

func publishTags(f *phpsrc.File, out map[string]struct{}) {
	ast.Walk(f.Tree.Program().Node(), func(n ast.Node) bool {
		call, ok := ast.As[ast.MethodCall](n)
		if !ok {
			return true
		}
		name := strings.ToLower(f.Identifier(call.Name()))
		if !strings.HasPrefix(name, publishesNeedle) {
			return true
		}
		groups := f.Arg(call.Args(), 1, groupsParam)
		if s, ok := f.String(groups); ok {
			out[s] = struct{}{}
		}
		if arr, ok := ast.As[ast.Array](groups); ok {
			for _, it := range arr.Items().All() {
				if s, ok := f.String(it.Value()); ok {
					out[s] = struct{}{}
				}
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
