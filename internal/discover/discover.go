package discover

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/phpkit/ast"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/closures"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	laravelCommand = `Illuminate\Console\Command`
	symfonyCommand = `Symfony\Component\Console\Command\Command`
	asCommand      = `Symfony\Component\Console\Attribute\AsCommand`
	commandSuffix  = "Command.php"
	commandsDir    = "Commands"
	commandDir     = "Command"
	maxLineage     = 8

	capitalTestsDir = "Tests"
	stubsDir        = "stubs"

	errRead          = "reading %s: %w"
	registerCommands = "commands"
)

var bases = []string{laravelCommand, symfonyCommand}

type Result struct {
	Globals     []console.Option
	Commands    []console.Command
	Sources     map[string][]extract.Source
	ConsoleDirs []string
	Env         []string
}

type Inputs struct {
	Project   project.Project
	Composer  project.Composer
	Packages  []autoload.Package
	Library   *phpsrc.Library
	Memo      *cache.Memo
	Walker    *walk.Walker
	LookupEnv func(string) (string, bool)
}

type discoverer struct {
	in     Inputs
	memo   *cache.Memo
	stamps cache.Stamps
	seen   map[string]bool
	code   codebase
	result Result
}

func Discover(in Inputs) (Result, error) {
	d := &discoverer{
		in: in, memo: in.Memo, stamps: cache.Stamps{}, seen: map[string]bool{},
		code: codebase{lib: in.Library}, result: Result{Sources: map[string][]extract.Source{}},
	}
	if d.memo == nil {
		d.memo = &cache.Memo{}
	}
	d.code.namespace.offer(in.Project.Namespace(in.Composer))
	globals, globalsErr := d.globals()
	d.result.Globals = globals
	app := d.appPaths()
	paths := slices.Clone(app)
	for _, p := range in.Packages {
		if laravelPackage(p) {
			paths = append(paths, packagePaths(in.Walker, p.Dir)...)
		}
	}
	registered, gated, configErr := d.providerCommands()
	paths = append(paths, registered...)
	slices.Sort(paths[len(app):])
	paths = append(paths[:len(app)], slices.DeleteFunc(slices.Compact(paths[len(app):]), func(p string) bool { return gated[p] })...)
	found, err := d.candidates(paths)
	err = errors.Join(globalsErr, configErr, err)
	for i, commands := range found {
		if i == len(app) {
			d.closures()
		}
		for _, c := range commands {
			if !d.seen[c.cmd.Name] {
				d.add(c.cmd, c.sources)
			}
		}
	}
	if len(found) == len(app) {
		d.closures()
	}
	slices.SortStableFunc(d.result.Commands, func(a, b console.Command) int {
		an, _, aok := strings.Cut(a.Name, console.NamespaceSeparator)
		bn, _, bok := strings.Cut(b.Name, console.NamespaceSeparator)
		if aok != bok {
			if aok {
				return 1
			}
			return -1
		}
		if c := cmp.Compare(an, bn); c != 0 && aok {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return d.result, err
}

func parseCandidates(paths []string) ([]*phpsrc.File, error) {
	files := make([]*phpsrc.File, len(paths))
	errs := make([]error, len(paths))
	phpsrc.Each(len(paths), func(_, i int) { files[i], errs[i] = parseCandidate(paths[i]) })
	return files, errors.Join(errs...)
}

func parseCandidate(path string) (*phpsrc.File, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf(errRead, path, err)
	}
	return phpsrc.Parse(path, string(data))
}

func laravelPackage(p autoload.Package) bool {
	return p.Name == autoload.FrameworkPackage || p.Name == autoload.ConsolePackage || len(p.Providers) > 0
}

func (d *discoverer) appPaths() []string {
	d.result.ConsoleDirs = d.in.Walker.ConsoleDirs(d.in.Project.SourceRoots(d.in.Composer))
	var paths []string
	for _, dir := range d.result.ConsoleDirs {
		d.in.Walker.PHP(dir, func(path string) { paths = append(paths, path) })
	}
	paths = append(paths, d.registered()...)
	slices.Sort(paths)
	return slices.Compact(paths)
}

func (d *discoverer) registered() []string {
	var out []string
	for _, rel := range []string{project.BootstrapApp, project.ConsoleKernel} {
		if f, err := d.in.Library.Open(d.in.Project.Path(rel)); err == nil {
			out = append(out, d.classFiles(f, f.Tree.Program().Node())...)
		}
	}
	return out
}

func (d *discoverer) providerCommands() ([]string, map[string]bool, error) {
	conf, err := projectConfiguration(d.in.Project, d.in.Library, d.in.LookupEnv)
	var providers []*phpsrc.File
	for _, p := range d.in.Packages {
		for _, provider := range p.Providers {
			path := d.in.Library.Locate(provider)
			if path == token.TextNone {
				continue
			}
			if f, err := d.in.Library.Open(path); err == nil {
				providers = append(providers, f)
			}
		}
	}
	for _, f := range providers {
		d.configMerges(conf, f)
	}
	var registered []string
	live, dead := map[string]bool{}, map[string]bool{}
	for _, f := range providers {
		d.registrations(conf, f, f.Tree.Program().Node(), true, func(paths []string, reachable bool) {
			for _, path := range paths {
				if reachable {
					live[path] = true
					registered = append(registered, path)
				} else {
					dead[path] = true
				}
			}
		})
	}
	for path := range live {
		delete(dead, path)
	}
	d.result.Env = conf.consultedEnv()
	return registered, dead, err
}

func (d *discoverer) configMerges(conf *configuration, f *phpsrc.File) {
	e := newEvaluator(d.code, nil, 0, &definition{})
	fr := frame{f: f, binds: map[string]value{}}
	ast.Walk(f.Tree.Program().Node(), func(n ast.Node) bool {
		if call, ok := ast.As[ast.MethodCall](n); ok {
			conf.merge(e, fr, call)
		}
		return true
	})
}

func (d *discoverer) registrations(conf *configuration, f *phpsrc.File, n ast.Node, reachable bool, add func([]string, bool)) {
	if n.IsNil() {
		return
	}
	switch n.Kind() {
	case ast.KindIf:
		s := ast.Narrow[ast.If](n)
		taken := false
		visit := func(cond ast.Expr, body ast.Stmt) {
			t := conf.cond(f, cond)
			d.registrations(conf, f, body.Node(), reachable && !taken && t != no, add)
			taken = taken || t == yes
		}
		visit(s.Cond(), s.Then())
		for _, ei := range s.ElseIfs().All() {
			visit(ei.Cond(), ei.Body())
		}
		d.registrations(conf, f, s.Else().Node(), reachable && !taken, add)
		return
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](n)
		if strings.EqualFold(f.Identifier(call.Name()), registerCommands) {
			add(d.classFiles(f, call.Args().Node()), reachable)
			return
		}
	}
	ast.Children(n, func(c ast.Node) { d.registrations(conf, f, c, reachable, add) })
}

func (d *discoverer) classFiles(f *phpsrc.File, n ast.Node) []string {
	var out []string
	ast.Walk(n, func(n ast.Node) bool {
		fetch, ok := ast.As[ast.ClassConstFetch](n)
		if !ok || f.Identifier(fetch.Name()) != phpsrc.ClassKeyword {
			return true
		}
		if path := d.in.Library.Locate(f.Class(fetch.Class())); path != token.TextNone {
			out = append(out, path)
		}
		return true
	})
	return out
}

func packagePaths(w *walk.Walker, dir string) []string {
	var paths []string
	walkCommandFiles(w, dir, scopeSuffixed, func(path string) { paths = append(paths, path) })
	slices.Sort(paths)
	return paths
}

type scope uint8

const (
	scopeSuffixed scope = iota
	scopeDirect
	scopeRecursive
)

func (s scope) enter(dir string) scope {
	switch {
	case s == scopeRecursive || dir == commandsDir || dir == commandDir:
		return scopeRecursive
	case dir == project.ConsoleDir:
		return scopeDirect
	}
	return scopeSuffixed
}

func (s scope) includes(file string) bool {
	return s != scopeSuffixed || strings.HasSuffix(file, commandSuffix)
}

func walkCommandFiles(w *walk.Walker, dir string, in scope, visit func(string)) {
	for _, e := range w.List(dir) {
		switch {
		case !e.Dir:
			if in.includes(e.Name) {
				visit(filepath.Join(dir, e.Name))
			}
		case e.Name != project.TestsDir && e.Name != capitalTestsDir && e.Name != stubsDir:
			walkCommandFiles(w, filepath.Join(dir, e.Name), in.enter(e.Name), visit)
		}
	}
}

func (d *discoverer) classes(f *phpsrc.File) []found {
	var out []found
	for _, c := range f.ClassLikes() {
		if c.Abstract || c.Enum {
			continue
		}
		if cmd, sources, ok := d.classCommand(f, c); ok {
			out = append(out, found{cmd, sources})
		}
	}
	return out
}

func (d *discoverer) add(cmd console.Command, sources []extract.Source) {
	cmd.Options = console.WithGlobals(cmd.Options, d.result.Globals)
	d.seen[cmd.Name] = true
	d.result.Commands = append(d.result.Commands, cmd)
	d.result.Sources[cmd.Name] = sources
}

func (d *discoverer) closures() {
	path := d.in.Project.Path(project.ConsoleRoutes)
	f, err := d.in.Library.Open(path)
	if err != nil {
		return
	}
	for _, c := range closures.Commands(f) {
		if !d.seen[c.Definition.Name] {
			d.add(c.Definition, []extract.Source{{Path: path, Command: c.Definition.Name}})
		}
	}
}

type level struct {
	file  *phpsrc.File
	class phpsrc.ClassLike
}

func (d *discoverer) lineage(f *phpsrc.File, c phpsrc.ClassLike) ([]level, int, bool) {
	levels := []level{{f, c}}
	own := 0
	for range maxLineage {
		parent := levels[len(levels)-1].class.Extends
		if parent == token.TextNone {
			break
		}
		if own == 0 && slices.ContainsFunc(bases, func(b string) bool { return strings.EqualFold(b, parent) }) {
			own = len(levels)
		}
		pf, pc, ok := d.in.Library.Class(parent)
		if !ok {
			break
		}
		levels = append(levels, level{pf, pc})
	}
	if own == 0 {
		return levels, len(levels), false
	}
	return levels, own, true
}

func (d *discoverer) classCommand(f *phpsrc.File, c phpsrc.ClassLike) (console.Command, []extract.Source, bool) {
	levels, own, based := d.lineage(f, c)
	def := definition{}
	for _, l := range levels[:own] {
		def.read(l.file, l.class)
	}
	if !based && !def.named() {
		return console.Command{}, nil, false
	}
	evaluate(d.code, levels, own, &def)
	cmd, ok := def.command()
	if !ok {
		return console.Command{}, nil, false
	}
	sources := make([]extract.Source, 0, own)
	for _, l := range levels[:own] {
		sources = append(sources, extract.Source{Path: l.file.Path})
	}
	return cmd, slices.CompactFunc(sources, func(a, b extract.Source) bool { return a.Path == b.Path }), true
}
