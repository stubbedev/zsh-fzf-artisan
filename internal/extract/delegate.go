package extract

import (
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

const (
	maxDelegation = 2

	fnApp       = "app"
	fnResolve   = "resolve"
	methodMake  = "make"
	methodMakeW = "makewith"

	paramAbstract = "abstract"
)

type delegation struct {
	class  string
	method string
	params []console.Ref
	set    []bool
	depth  int
}

func (d delegation) key() string {
	var b strings.Builder
	b.WriteString(strings.ToLower(d.class))
	b.WriteByte(0)
	b.WriteString(d.method)
	for i, r := range d.params {
		b.WriteByte(0)
		if d.set[i] {
			b.WriteString(r.Kind.String())
			b.WriteByte(token.CharColon)
			b.WriteString(r.Name)
		}
	}
	return b.String()
}

func (a *analysis) recordDelegation(class, method string, args ast.ArgList) {
	if a.collect || a.depth >= maxDelegation || class == token.TextNone || method == token.TextNone {
		return
	}
	d := delegation{class: class, method: strings.ToLower(method), depth: a.depth}
	found := false
	for i, arg := range phpsrc.Args(args) {
		if !arg.Name().IsNil() || arg.Unpack() {
			break
		}
		for len(d.params) <= i {
			d.params = append(d.params, console.Ref{})
			d.set = append(d.set, false)
		}
		if r, ok := a.ref(arg.Value()); ok {
			d.params[i], d.set[i], found = r, true, true
		}
	}
	if found {
		a.delegations = append(a.delegations, d)
	}
}

func (a *analysis) receiverClass(e ast.Expr) string {
	f := a.file
	switch e.Kind() {
	case ast.KindNew:
		return a.concrete(f.Class(ast.Narrow[ast.New](e).Class()))
	case ast.KindCall:
		call := ast.Narrow[ast.Call](e)
		switch f.Function(call) {
		case fnApp, fnResolve:
			return a.classArg(f.Arg(call.Args(), 0, paramAbstract))
		}
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](e)
		switch strings.ToLower(f.Identifier(call.Name())) {
		case methodMake, methodMakeW:
			return a.classArg(f.Arg(call.Args(), 0, paramAbstract))
		}
	case ast.KindStaticCall:
		call := ast.Narrow[ast.StaticCall](e)
		switch strings.ToLower(f.Identifier(call.Name())) {
		case methodMake, methodMakeW:
			return a.classArg(f.Arg(call.Args(), 0, paramAbstract))
		}
	case ast.KindPropertyFetch:
		fetch := ast.Narrow[ast.PropertyFetch](e)
		if f.IsThis(fetch.Object()) {
			return a.propertyClass(f.Identifier(fetch.Name()))
		}
	case ast.KindVariable:
		if b, ok := a.lookup(f.Text(e.Node())); ok {
			return b.class
		}
	}
	return token.TextNone
}

func (a *analysis) concrete(name string) string {
	if name == token.TextNone || phpsrc.IsRelativeClass(name) {
		return token.TextNone
	}
	return name
}

func (a *analysis) classArg(e ast.Expr) string {
	fetch, ok := ast.As[ast.ClassConstFetch](e)
	if !ok || a.file.Identifier(fetch.Name()) != phpsrc.ClassKeyword {
		return token.TextNone
	}
	return a.concrete(a.file.Class(fetch.Class()))
}

func (a *analysis) typeClass(t ast.Type) string {
	if nullable, ok := ast.As[ast.NullableType](t); ok {
		t = nullable.Inner()
	}
	named, ok := ast.As[ast.NamedType](t)
	if !ok {
		return token.TextNone
	}
	r, ok := a.file.Lookup(named.Name().Node())
	if !ok {
		return token.TextNone
	}
	return r.Name
}

func (a *analysis) propertyClass(name string) string {
	if !a.hasClass {
		return token.TextNone
	}
	want := phpsrc.VariablePrefix + name
	for _, m := range a.class.Members.All() {
		switch m.Kind() {
		case ast.KindProperty:
			p := ast.Narrow[ast.Property](m)
			for _, item := range p.Items().All() {
				if a.file.Text(item.Var().Node()) == want {
					return a.typeClass(p.Type())
				}
			}
		case ast.KindMethod:
			method := ast.Narrow[ast.Method](m)
			if !strings.EqualFold(a.file.Text(method.Name().Node()), phpsrc.Constructor) {
				continue
			}
			for _, p := range method.Params().All() {
				if p.Modifiers().Len() > 0 && a.file.Text(p.Var().Node()) == want {
					return a.typeClass(p.Type())
				}
			}
		}
	}
	return token.TextNone
}

func delegate(lib *phpsrc.Library, d delegation, out Values) []delegation {
	file, cls, ok := lib.Class(d.class)
	if !ok {
		return nil
	}
	sub := &analysis{lib: lib, out: out, depth: d.depth + 1, pending: map[ast.NodeID]scope{}}
	var owner ctx
	var method ast.Method
	sub.lineage(ctx{file: file, class: cls, hasClass: true}, func(k ctx) bool {
		if m, ok := k.file.Method(k.class, d.method); ok {
			owner, method = k, m
			return false
		}
		return true
	})
	if method.IsNil() {
		return nil
	}
	params := make([]binding, len(d.params))
	for i, r := range d.params {
		params[i] = binding{ref: r, hasRef: d.set[i]}
	}
	sub.file, sub.class, sub.hasClass, sub.concreteClass = owner.file, owner.class, true, d.class
	sub.methodParams = map[string][]binding{d.method: params}
	sub.run(method.Node())
	return sub.delegations
}
