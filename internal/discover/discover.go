package discover

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/php-parser-go/ast"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	laravelCommand  = `Illuminate\Console\Command`
	symfonyCommand  = `Symfony\Component\Console\Command\Command`
	asCommand       = `Symfony\Component\Console\Attribute\AsCommand`
	frameworkPkg    = "laravel/framework"
	symfonyConsole  = "symfony/console"
	appDir          = "app"
	consoleRoutes   = "routes/console.php"
	bootstrapApp    = "bootstrap/app.php"
	consoleKernel   = "app/Console/Kernel.php"
	commandSuffix   = "Command.php"
	commandsDir     = "Commands"
	commandDir      = "Command"
	classConstant   = "class"
	maxLineage      = 8
	envOption       = "env"
	envDescription  = "The environment the command should run under"
	artisanFacade   = "Artisan"
	artisanCommand  = "command"
	closurePurpose  = "purpose"
	closureDescribe = "describe"

	errRead = "reading %s: %w"
)

var (
	commandMarkers = [][]byte{[]byte("signature"), []byte("Signature"), []byte("$name"), []byte("AsCommand"), []byte("setName"), []byte("defaultName")}
	commandNeedle  = []byte("Command")
	bases          = []string{laravelCommand, symfonyCommand}
)

type Result struct {
	Commands []console.Command
	Sources  map[string][]extract.Source
}

type Inputs struct {
	Project  project.Project
	Packages []autoload.Package
	Library  *phpsrc.Library
}

type discoverer struct {
	in     Inputs
	seen   map[string]bool
	traits traitCache
	result Result
}

func Discover(in Inputs) (Result, error) {
	d := &discoverer{in: in, seen: map[string]bool{}, traits: traitCache{}, result: Result{Sources: map[string][]extract.Source{}}}
	app := d.appPaths()
	paths := slices.Clone(app)
	for _, p := range in.Packages {
		if laravelPackage(p) {
			paths = append(paths, packagePaths(p.Dir)...)
		}
	}
	files, err := parseCandidates(paths)
	for i, f := range files {
		if i == len(app) {
			d.closures()
		}
		if f != nil {
			in.Library.Add(f)
			d.classes(f)
		}
	}
	if len(files) == len(app) {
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
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(paths)) {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= len(paths) {
					return
				}
				files[i], errs[i] = parseCandidate(paths[i])
			}
		})
	}
	wg.Wait()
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
	if !bytes.Contains(data, commandNeedle) || !containsAny(data, commandMarkers) {
		return nil, nil
	}
	return phpsrc.Parse(path, string(data))
}

func laravelPackage(p autoload.Package) bool {
	return p.Name == frameworkPkg || p.Name == symfonyConsole || len(p.Providers) > 0
}

func (d *discoverer) appPaths() []string {
	var paths []string
	project.WalkConsolePHP(d.in.Project.Path(appDir), func(path string) { paths = append(paths, path) })
	paths = append(paths, d.registered()...)
	slices.Sort(paths)
	return slices.Compact(paths)
}

func (d *discoverer) registered() []string {
	var out []string
	for _, rel := range []string{bootstrapApp, consoleKernel} {
		f, err := d.in.Library.Open(d.in.Project.Path(rel))
		if err != nil {
			continue
		}
		ast.Walk(f.Tree.Program().Node(), func(n ast.Node) bool {
			fetch, ok := ast.As[ast.ClassConstFetch](n)
			if !ok || f.Identifier(fetch.Name()) != classConstant {
				return true
			}
			if path := d.in.Library.Locate(f.Class(fetch.Class())); path != "" {
				out = append(out, path)
			}
			return true
		})
	}
	return out
}

func packagePaths(dir string) []string {
	var paths []string
	walkCommandFiles(dir, false, func(path string) { paths = append(paths, path) })
	slices.Sort(paths)
	return paths
}

func walkCommandFiles(dir string, inCommands bool, visit func(string)) {
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case e.IsDir():
			if project.Ignored(name) || name == "tests" || name == "Tests" || name == "stubs" {
				continue
			}
			walkCommandFiles(filepath.Join(dir, name), inCommands || name == project.ConsoleDir || name == commandsDir || name == commandDir, visit)
		case e.Type().IsRegular() && project.IsPHP(name) && (inCommands || strings.HasSuffix(name, commandSuffix)):
			visit(filepath.Join(dir, name))
		}
	}
}

func (d *discoverer) classes(f *phpsrc.File) {
	for _, c := range f.ClassLikes() {
		if c.Abstract || c.Enum {
			continue
		}
		cmd, sources, ok := d.classCommand(f, c)
		if !ok || d.seen[cmd.Name] {
			continue
		}
		d.add(cmd, sources)
	}
}

func containsAny(data []byte, needles [][]byte) bool {
	for _, n := range needles {
		if bytes.Contains(data, n) {
			return true
		}
	}
	return false
}

func (d *discoverer) add(cmd console.Command, sources []extract.Source) {
	cmd.Options = append(cmd.Options, console.Option{Name: envOption, AcceptValue: true, Description: envDescription})
	d.seen[cmd.Name] = true
	d.result.Commands = append(d.result.Commands, cmd)
	d.result.Sources[cmd.Name] = sources
}

func (d *discoverer) closures() {
	path := d.in.Project.Path(consoleRoutes)
	f, err := d.in.Library.Open(path)
	if err != nil {
		return
	}
	ast.Walk(f.Tree.Program().Node(), func(n ast.Node) bool {
		stmt, ok := ast.As[ast.ExprStmt](n)
		if !ok {
			return true
		}
		cmd, ok := closureCommand(f, stmt.Expr())
		if ok && !d.seen[cmd.Name] {
			d.add(cmd, []extract.Source{{Path: path, Command: cmd.Name}})
		}
		return false
	})
}

func closureCommand(f *phpsrc.File, e ast.Expr) (console.Command, bool) {
	description := ""
	for {
		switch e.Kind() {
		case ast.KindMethodCall:
			call := ast.Narrow[ast.MethodCall](e)
			switch strings.ToLower(f.Identifier(call.Name())) {
			case closurePurpose, closureDescribe:
				if s, ok := f.String(f.Arg(call.Args(), 0, "description")); ok && description == "" {
					description = s
				}
			}
			e = call.Object()
			continue
		case ast.KindStaticCall:
			call := ast.Narrow[ast.StaticCall](e)
			if phpsrc.ShortName(f.Class(call.Class())) != artisanFacade || !strings.EqualFold(f.Identifier(call.Name()), artisanCommand) {
				return console.Command{}, false
			}
			sig, ok := f.String(f.Arg(call.Args(), 0, "signature"))
			if !ok {
				return console.Command{}, false
			}
			cmd := console.ParseSignature(sig)
			cmd.Description = console.Clean(description)
			return cmd, cmd.Name != ""
		}
		return console.Command{}, false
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
		if parent == "" {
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
	evaluate(d.in.Library, d.traits, levels, own, &def)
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
