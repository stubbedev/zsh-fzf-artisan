package catalog

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/stubbedev/phpkit/ast"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

const (
	inflectibleClass    = `Doctrine\Inflector\Rules\English\Inflectible`
	uninflectedClass    = `Doctrine\Inflector\Rules\English\Uninflected`
	pluralizerClass     = `Illuminate\Support\Pluralizer`
	pluralMethod        = "getPlural"
	irregularMethod     = "getIrregular"
	uncountableProperty = "uncountable"

	errRulesAbsent  = "reading the pluralisation rules: %w"
	errRulesMissing = "reading the pluralisation rules: %s not found"
	errRuleShape    = "reading the pluralisation rules: %s yields %q, want %d strings"
)

type rulePart uint8

const (
	regularRules rulePart = iota
	irregularRules
	uninflectedRules
	uncountableRules
	numRuleParts
)

type ruleSource struct {
	class  string
	member string
	arity  int
	items  func(f *phpsrc.File, c phpsrc.ClassLike, member string) ([][]string, bool)
}

var ruleSources = [numRuleParts]ruleSource{
	regularRules:     {inflectibleClass, pluralMethod, 2, yieldedItems},
	irregularRules:   {inflectibleClass, irregularMethod, 2, yieldedItems},
	uninflectedRules: {uninflectedClass, pluralMethod, 1, yieldedItems},
	uncountableRules: {pluralizerClass, uncountableProperty, 1, arrayItems},
}

func (s ruleSource) String() string { return s.class + token.TextDoubleColon + s.member }

type ruleItems struct {
	found bool
	items [][]string
}

type ruleFacts [numRuleParts]ruleItems

type ruleTables [numRuleParts][][]string

var ruleCodec = factCodec[ruleFacts]{scan: scanRules, read: readRules}

func scanRules(f *phpsrc.File, enc *cache.Encoder) {
	for _, s := range ruleSources {
		var items [][]string
		c, found := f.Find(s.class)
		if found {
			items, found = s.items(f, c, s.member)
		}
		enc.Bool(found)
		enc.Int(len(items))
		for _, item := range items {
			enc.Strings(item)
		}
	}
}

func readRules(dec *cache.Decoder) ruleFacts {
	var facts ruleFacts
	for i := range facts {
		facts[i].found = dec.Bool()
		facts[i].items = make([][]string, dec.Len())
		for j := range facts[i].items {
			facts[i].items[j] = dec.Strings()
		}
	}
	return facts
}

func ruleClasses() []string {
	var out []string
	for _, s := range ruleSources {
		if !slices.Contains(out, s.class) {
			out = append(out, s.class)
		}
	}
	return out
}

func (b *builder) pluralizer(in Inputs) (pluralizer, bool) {
	var files []cache.Dep
	for _, class := range ruleClasses() {
		if path := in.Locator.Locate(class); path != token.TextNone {
			files = append(files, cache.Dep{Path: path, Stamp: cache.StampOf(path)})
		}
	}
	var facts ruleFacts
	for _, file := range memoized(b, memoRules, files, ruleCodec) {
		for i, part := range file.facts {
			if part.found {
				facts[i] = part
			}
		}
	}
	var p pluralizer
	items, err := facts.validated()
	if err == nil {
		p, err = newPluralizer(items)
	}
	b.note(err)
	return p, err == nil
}

func (facts ruleFacts) validated() (ruleTables, error) {
	var items ruleTables
	var missing []string
	for i, part := range facts {
		s := ruleSources[i]
		if !part.found {
			missing = append(missing, s.String())
			continue
		}
		for _, item := range part.items {
			if len(item) != s.arity {
				return ruleTables{}, fmt.Errorf(errRuleShape, s, item, s.arity)
			}
		}
		items[i] = part.items
	}
	switch len(missing) {
	case 0:
		return items, nil
	case len(facts):
		return ruleTables{}, fmt.Errorf(errRulesAbsent, fs.ErrNotExist)
	}
	return ruleTables{}, fmt.Errorf(errRulesMissing, strings.Join(missing, listSeparator))
}

func yieldedItems(f *phpsrc.File, c phpsrc.ClassLike, method string) ([][]string, bool) {
	m, ok := f.Method(c, method)
	if !ok {
		return nil, false
	}
	var out [][]string
	ast.Walk(m.Body(), func(n ast.Node) bool {
		switch n.Kind() {
		case ast.KindYield:
			out = append(out, stringsIn(f, ast.Narrow[ast.Yield](n).Value()))
			return false
		case ast.KindYieldFrom:
			delegated, ok := delegatedItems(f, c, ast.Narrow[ast.YieldFrom](n).Operand())
			if !ok {
				delegated = [][]string{nil}
			}
			out = append(out, delegated...)
			return false
		}
		return true
	})
	return out, true
}

func delegatedItems(f *phpsrc.File, c phpsrc.ClassLike, operand ast.Expr) ([][]string, bool) {
	call, ok := ast.As[ast.StaticCall](operand)
	if !ok {
		return nil, false
	}
	class := f.Class(call.Class())
	if !phpsrc.IsRelativeClass(class) && !strings.EqualFold(class, c.Name) {
		return nil, false
	}
	return yieldedItems(f, c, f.Identifier(call.Name()))
}

func stringsIn(f *phpsrc.File, e ast.Expr) []string {
	var out []string
	ast.Walk(e, func(n ast.Node) bool {
		lit, ok := ast.As[ast.Literal](n)
		if !ok {
			return true
		}
		if s, ok := f.String(lit.Expr()); ok {
			out = append(out, s)
		}
		return false
	})
	return out
}

func arrayItems(f *phpsrc.File, c phpsrc.ClassLike, property string) ([][]string, bool) {
	value, ok := f.Property(c, property)
	if !ok {
		return nil, false
	}
	arr, ok := ast.As[ast.Array](value)
	if !ok {
		return nil, false
	}
	out := make([][]string, 0, arr.Items().Len())
	for _, it := range arr.Items().All() {
		out = append(out, stringsIn(f, it.Value()))
	}
	return out, true
}
