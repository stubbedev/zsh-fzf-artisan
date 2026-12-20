package catalog

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/phpkit/ast"
	"github.com/stubbedev/phpkit/lexer"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	phpunitArguments = `PHPUnit\TextUI\CliArguments\Builder`
	phpunitHelp      = `PHPUnit\TextUI\Help`
	pestHelp         = `Pest\Plugins\Help`
	pestVendor       = "pestphp/"
	pestSources      = "src"
	longOptions      = "LONG_OPTIONS"
	helpFlags        = "arg"
	helpDescription  = "desc"
	fnSprintf        = "sprintf"
	paramFormat      = "format"
	paramValues      = "values"
	formatString     = "%s"

	specShortcutSeparator = "|"
	specValue             = "="
	specOptionalValue     = specValue + specValue

	descriptionFilter       = "Filter which tests to run (phpunit)"
	descriptionGroup        = "Only run tests from the specified group(s) (phpunit)"
	descriptionExcludeGroup = "Exclude tests from the specified group(s) (phpunit)"
	descriptionTestsuite    = "Only run tests from the specified test suite (phpunit)"
)

var testOptionsFallback = []console.Option{
	{Name: console.OptionFilter, Description: descriptionFilter, AcceptValue: true, ValueRequired: true},
	{Name: console.OptionGroup, Description: descriptionGroup, AcceptValue: true, ValueRequired: true},
	{Name: console.OptionExcludeGroup, Description: descriptionExcludeGroup, AcceptValue: true, ValueRequired: true},
	{Name: console.OptionTestsuite, Description: descriptionTestsuite, AcceptValue: true, ValueRequired: true},
}

type valueMode uint8

const (
	valueNone valueMode = iota
	valueOptional
	valueRequired
)

func (m valueMode) apply(o *console.Option) {
	o.AcceptValue = m != valueNone
	o.ValueRequired = m == valueRequired
}

type runnerOptions struct {
	order  []string
	byName map[string]*console.Option
}

func (r *runnerOptions) add(name string) (*console.Option, bool) {
	if o, ok := r.byName[name]; ok {
		return o, false
	}
	o := &console.Option{Name: name}
	r.byName[name] = o
	r.order = append(r.order, name)
	return o, true
}

type runnerSources struct {
	arguments string
	help      string
	pestHelp  string
	pest      []string
}

func locateRunners(in Inputs) runnerSources {
	return runnerSources{
		arguments: in.Locator.Locate(phpunitArguments),
		help:      in.Locator.Locate(phpunitHelp),
		pestHelp:  in.Locator.Locate(pestHelp),
		pest:      pestSourceFiles(in.Walker, in.Packages),
	}
}

func (s runnerSources) paths() []string {
	return append([]string{s.arguments, s.help, s.pestHelp}, s.pest...)
}

func (b *builder) testOptions(in Inputs) []complete.Candidate {
	src := locateRunners(in)
	paths := src.paths()
	var enc cache.Encoder
	enc.Strings(paths)
	key := string(enc.Bytes())
	stamps := cache.Stamps{}
	if e, ok := b.memo.Lookup(memoTestOptions, key); ok && e.Fresh(stamps.Of) {
		dec := cache.NewDecoder(e.Data())
		out := decodeCandidates(dec)
		err := dec.End()
		if err == nil {
			b.memo.Add(memoTestOptions, key, e.Deps(), e.Data())
			return out
		}
		b.note(fmt.Errorf(errFact, phpunitArguments, err))
	}
	failures := len(b.errs)
	out := b.scanTestOptions(src)
	if len(b.errs) > failures {
		return out
	}
	deps := make([]cache.Dep, 0, len(paths))
	for _, path := range paths {
		if path != token.TextNone {
			deps = append(deps, cache.Dep{Path: path, Stamp: stamps.Of(path)})
		}
	}
	enc.Reset()
	encodeCandidates(&enc, out)
	b.memo.Add(memoTestOptions, key, deps, string(enc.Bytes()))
	return out
}

func (b *builder) scanTestOptions(src runnerSources) []complete.Candidate {
	r := &runnerOptions{byName: map[string]*console.Option{}}
	b.phpunitOptions(src, r)
	b.pestOptions(src, r)
	options := testOptionsFallback
	if len(r.order) > 0 {
		options = make([]console.Option, len(r.order))
		for i, name := range r.order {
			options[i] = *r.byName[name]
		}
	}
	out := make([]complete.Candidate, len(options))
	for i := range options {
		out[i] = complete.Candidate{Value: spec(&options[i]), Description: options[i].Description}
	}
	return out
}

func (b *builder) phpunitOptions(src runnerSources, r *runnerOptions) {
	if src.arguments == token.TextNone {
		return
	}
	b.parse(src.arguments, func(f *phpsrc.File) {
		c, ok := f.Find(phpunitArguments)
		if !ok {
			return
		}
		list, ok := ast.As[ast.Array](f.Constants(c)[longOptions])
		if !ok {
			return
		}
		for _, it := range list.Items().All() {
			if s, ok := f.String(it.Value()); ok {
				name, mode := getopt(s)
				o, _ := r.add(name)
				mode.apply(o)
			}
		}
	})
	if len(r.order) == 0 {
		return
	}
	b.help(src.help, func(long string, shortcuts []string, description string) {
		o, ok := r.byName[long]
		if !ok {
			return
		}
		if o.Description == token.TextNone {
			o.Description = description
		}
		for _, s := range shortcuts {
			if !slices.Contains(o.Shortcuts, s) {
				o.Shortcuts = append(o.Shortcuts, s)
			}
		}
	})
}

func (b *builder) pestOptions(src runnerSources, r *runnerOptions) {
	if src.pestHelp == token.TextNone {
		return
	}
	added := map[string]*console.Option{}
	b.help(src.pestHelp, func(long string, _ []string, description string) {
		o, isNew := r.add(long)
		if isNew {
			added[long] = o
		}
		if o.Description == token.TextNone {
			o.Description = description
		}
	})
	if len(added) == 0 {
		return
	}
	for name, mode := range b.inputOptionModes(src.pest) {
		if o, ok := added[name]; ok {
			mode.apply(o)
		}
	}
}

func pestSourceFiles(w *walk.Walker, packages []autoload.Package) []string {
	var paths []string
	for _, p := range packages {
		if strings.HasPrefix(p.Name, pestVendor) {
			w.PHP(filepath.Join(p.Dir, pestSources), func(path string) { paths = append(paths, path) })
		}
	}
	return paths
}

func (b *builder) inputOptionModes(paths []string) map[string]valueMode {
	scans, err := phpsrc.InspectAll(paths,
		func() map[string]valueMode { return map[string]valueMode{} },
		func(modes map[string]valueMode, f *phpsrc.File) {
			for _, c := range f.ClassLikes() {
				scope := classScope{f: f, name: c.Name, constants: f.Constants(c)}
				for _, m := range c.Members.All() {
					ast.Walk(m, func(n ast.Node) bool {
						if call, ok := ast.As[ast.New](n); ok {
							scope.inputOption(call, modes)
						}
						return true
					})
				}
			}
		})
	b.note(err)
	merged := map[string]valueMode{}
	for _, scan := range scans {
		for name, mode := range scan {
			merged[name] = max(merged[name], mode)
		}
	}
	return merged
}

type classScope struct {
	f         *phpsrc.File
	name      string
	constants map[string]ast.Expr
}

func (c classScope) inputOption(n ast.New, modes map[string]valueMode) {
	f := c.f
	if !strings.EqualFold(lexer.LastSegment(f.Class(n.Class())), console.ClassInputOption) {
		return
	}
	name, ok := c.text(f.Arg(n.Args(), 0, console.ParamName))
	if !ok {
		return
	}
	name = strings.TrimPrefix(name, console.OptionPrefix)
	mode := valueNone
	ast.Walk(f.Arg(n.Args(), 2, console.ParamMode), func(n ast.Node) bool {
		fetch, ok := ast.As[ast.ClassConstFetch](n)
		if !ok {
			return true
		}
		switch f.Identifier(fetch.Name()) {
		case console.InputValueRequired:
			mode = max(mode, valueRequired)
		case console.InputValueOptional:
			mode = max(mode, valueOptional)
		}
		return true
	})
	modes[name] = max(modes[name], mode)
}

func (c classScope) text(e ast.Expr) (string, bool) {
	f := c.f
	if s, ok := f.String(e); ok {
		return s, true
	}
	if fetch, ok := ast.As[ast.ClassConstFetch](e); ok {
		class := f.Class(fetch.Class())
		if !phpsrc.IsRelativeClass(class) && !strings.EqualFold(class, c.name) {
			return token.TextNone, false
		}
		return f.String(c.constants[f.Identifier(fetch.Name())])
	}
	call, ok := ast.As[ast.Call](e)
	if !ok || f.Function(call) != fnSprintf {
		return token.TextNone, false
	}
	format, ok := c.text(f.Arg(call.Args(), 0, paramFormat))
	if !ok || strings.Count(format, formatString) != 1 {
		return token.TextNone, false
	}
	value, ok := c.text(f.Arg(call.Args(), 1, paramValues))
	return strings.Replace(format, formatString, value, 1), ok
}

func (b *builder) help(path string, entry func(long string, shortcuts []string, description string)) {
	if path == token.TextNone {
		return
	}
	b.parse(path, func(f *phpsrc.File) {
		ast.Walk(f.Tree.Program().Node(), func(n ast.Node) bool {
			arr, ok := ast.As[ast.Array](n)
			if !ok {
				return true
			}
			flags, hasFlags := arrayString(f, arr, helpFlags)
			description, hasDescription := arrayString(f, arr, helpDescription)
			if !hasFlags || !hasDescription {
				return true
			}
			if long, shortcuts, ok := helpOption(flags); ok {
				entry(long, shortcuts, console.Clean(description))
			}
			return false
		})
	})
}

func arrayString(f *phpsrc.File, arr ast.Array, key string) (string, bool) {
	value, ok := item(f, arr, key)
	if !ok {
		return token.TextNone, false
	}
	return f.String(value)
}

func helpOption(flags string) (string, []string, bool) {
	long := token.TextNone
	var shortcuts []string
	for word := range strings.FieldsSeq(flags) {
		var wordLong string
		var wordShortcuts []string
		for part := range strings.SplitSeq(word, specShortcutSeparator) {
			name, isLong := strings.CutPrefix(part, console.OptionPrefix)
			if isLong {
				wordLong, _, _ = strings.Cut(name, console.ValueSeparator)
				continue
			}
			if short, ok := strings.CutPrefix(part, console.ShortcutPrefix); ok && short != token.TextNone {
				wordShortcuts = append(wordShortcuts, short)
			}
		}
		if wordLong != token.TextNone {
			long, shortcuts = wordLong, wordShortcuts
		}
	}
	return long, shortcuts, long != token.TextNone
}

func getopt(s string) (string, valueMode) {
	if name, ok := strings.CutSuffix(s, specOptionalValue); ok {
		return name, valueOptional
	}
	if name, ok := strings.CutSuffix(s, specValue); ok {
		return name, valueRequired
	}
	return s, valueNone
}

func spec(o *console.Option) string {
	var b strings.Builder
	for _, s := range o.Shortcuts {
		b.WriteString(s)
		b.WriteString(specShortcutSeparator)
	}
	b.WriteString(o.Name)
	switch {
	case o.ValueRequired:
		b.WriteString(specValue)
	case o.AcceptValue:
		b.WriteString(specOptionalValue)
	}
	return b.String()
}

func Options(values []complete.Candidate) []console.Option {
	out := make([]console.Option, len(values))
	for i, v := range values {
		flags, mode := getopt(v.Value)
		parts := strings.Split(flags, specShortcutSeparator)
		o := &out[i]
		o.Name, o.Description = parts[len(parts)-1], v.Description
		if len(parts) > 1 {
			o.Shortcuts = parts[:len(parts)-1]
		}
		mode.apply(o)
	}
	return out
}
