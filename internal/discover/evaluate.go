package discover

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

const (
	methodConfigure = "configure"

	methodSetName        = "setname"
	methodSetDescription = "setdescription"
	methodSetHidden      = "sethidden"
	methodSetAliases     = "setaliases"
	methodSetDefault     = "setdefault"

	fnClassUses = "class_uses_recursive"
	fnTap       = "tap"
	fnApp       = "app"

	methodGetNamespace = "getnamespace"
	propLaravel        = "laravel"

	paramObject   = "object"
	paramValue    = "value"
	paramCallback = "callback"

	keySeparator = "\x00"

	maxCallDepth = 16
	maxDeref     = 8
)

type tristate uint8

const (
	unknown tristate = iota
	yes
	no
)

func (t tristate) not() tristate {
	switch t {
	case yes:
		return no
	case no:
		return yes
	}
	return unknown
}

func known(b bool) tristate {
	if b {
		return yes
	}
	return no
}

type traitHit struct {
	f  *phpsrc.File
	m  ast.Method
	ok bool
}

type traitCache map[string]traitHit

type codebase struct {
	lib       *phpsrc.Library
	traits    traitCache
	namespace field[string]
}

type evaluator struct {
	code       codebase
	levels     []level
	own        int
	types      map[string]bool
	traits     map[string]bool
	def        *definition
	active     map[string]bool
	resolving  map[string]bool
	configured bool
}

type frame struct {
	owner int
	f     *phpsrc.File
	binds map[string]value
	depth int
}

func newEvaluator(code codebase, levels []level, own int, def *definition) *evaluator {
	return &evaluator{
		code: code, levels: levels, own: own, def: def,
		types: map[string]bool{}, traits: map[string]bool{}, active: map[string]bool{}, resolving: map[string]bool{},
	}
}

func evaluate(code codebase, levels []level, own int, def *definition) {
	e := newEvaluator(code, levels, own, def)
	for _, l := range levels {
		e.addType(l.class.Name)
		for _, i := range l.class.Implements {
			e.addInterface(i)
		}
		for _, t := range l.class.Traits {
			e.addTrait(t)
		}
	}
	if !def.signature.set {
		if args, ok := items(e, methodGetArguments, argumentFrom); ok {
			def.arguments.offer(args, true)
		}
		if opts, ok := items(e, methodGetOptions, optionFrom); ok {
			def.options.offer(slices.Concat(opts...), true)
		}
	}
	e.call(0, phpsrc.Constructor, 0)
	if !e.configured {
		e.call(0, methodConfigure, 0)
	}
}

func items[T any](e *evaluator, method string, from func(params) (T, bool)) ([]T, bool) {
	owner, f, m, ok := e.find(0, method)
	if !ok || owner >= e.own {
		return nil, false
	}
	fr := frame{owner: owner, f: f, binds: map[string]value{}}
	out := []T{}
	for _, ret := range phpsrc.Returns(m.Body().Node()) {
		arr, ok := ast.As[ast.Array](e.deref(fr, value{f, ret}).e)
		if !ok {
			continue
		}
		for _, it := range arr.Items().All() {
			var p params
			switch v := it.Value(); v.Kind() {
			case ast.KindNew:
				p = e.params(fr, ast.Narrow[ast.New](v).Args())
			case ast.KindArray:
				p = e.arrayParams(fr, ast.Narrow[ast.Array](v))
			default:
				continue
			}
			if item, ok := from(p); ok {
				out = append(out, item)
			}
		}
	}
	return out, true
}

func (e *evaluator) addType(fqn string) { e.types[strings.ToLower(fqn)] = true }

func (e *evaluator) addInterface(fqn string) {
	key := strings.ToLower(fqn)
	if e.types[key] {
		return
	}
	e.types[key] = true
	if _, c, ok := e.code.lib.Class(fqn); ok {
		for _, parent := range c.Implements {
			e.addInterface(parent)
		}
	}
}

func (e *evaluator) addTrait(fqn string) {
	key := strings.ToLower(fqn)
	if e.traits[key] {
		return
	}
	e.traits[key] = true
	if _, c, ok := e.code.lib.Class(fqn); ok {
		for _, t := range c.Traits {
			e.addTrait(t)
		}
	}
}

func (e *evaluator) find(from int, name string) (int, *phpsrc.File, ast.Method, bool) {
	for i := from; i < len(e.levels); i++ {
		l := e.levels[i]
		if m, ok := l.file.Method(l.class, name); ok {
			return i, l.file, m, true
		}
		for _, t := range l.class.Traits {
			if hit := e.traitMethod(t, name, 0); hit.ok {
				return i, hit.f, hit.m, true
			}
		}
	}
	return 0, nil, ast.Method{}, false
}

func (e *evaluator) traitMethod(trait, name string, depth int) traitHit {
	key := strings.ToLower(trait) + keySeparator + strings.ToLower(name)
	if hit, ok := e.code.traits[key]; ok {
		return hit
	}
	var hit traitHit
	if f, c, ok := e.code.lib.Class(trait); ok && depth < maxLineage {
		if m, ok := f.Method(c, name); ok {
			hit = traitHit{f, m, true}
		} else {
			for _, t := range c.Traits {
				if hit = e.traitMethod(t, name, depth+1); hit.ok {
					break
				}
			}
		}
	}
	e.code.traits[key] = hit
	return hit
}

func (e *evaluator) call(from int, name string, depth int) {
	if depth > maxCallDepth {
		return
	}
	owner, f, m, ok := e.find(from, name)
	if !ok {
		return
	}
	key := f.Path + keySeparator + strings.ToLower(name)
	if e.active[key] {
		return
	}
	e.active[key] = true
	defer delete(e.active, key)
	if strings.EqualFold(name, methodConfigure) {
		e.configured = true
	}
	e.walk(frame{owner: owner, f: f, binds: map[string]value{}, depth: depth}, m.Body().Node())
}

func (e *evaluator) walk(fr frame, n ast.Node) {
	if n.IsNil() {
		return
	}
	switch n.Kind() {
	case ast.KindClosure, ast.KindArrowFunction, ast.KindClassDecl, ast.KindFunctionDecl:
		return
	case ast.KindIf:
		e.ifStmt(fr, ast.Narrow[ast.If](n))
		return
	case ast.KindForeach:
		e.foreach(fr, ast.Narrow[ast.Foreach](n))
		return
	}
	ast.Children(n, func(c ast.Node) { e.walk(fr, c) })
	switch n.Kind() {
	case ast.KindAssign:
		e.assign(fr, ast.Narrow[ast.Assign](n))
	case ast.KindNew:
		e.newExpr(fr, ast.Narrow[ast.New](n))
	case ast.KindCall:
		e.functionCall(fr, ast.Narrow[ast.Call](n))
	case ast.KindMethodCall:
		e.methodCall(fr, ast.Narrow[ast.MethodCall](n))
	case ast.KindStaticCall:
		e.staticCall(fr, ast.Narrow[ast.StaticCall](n))
	}
}

func (e *evaluator) assign(fr frame, a ast.Assign) {
	if name := fr.f.Variable(a.Target()); name != token.TextNone && a.Op() == token.Equals {
		fr.binds[name] = value{fr.f, a.Value()}
	}
}

func (e *evaluator) functionCall(fr frame, call ast.Call) {
	f := fr.f
	if f.Function(call) == fnTap {
		e.invoke(fr, f.Arg(call.Args(), 1, paramCallback), value{f, f.Arg(call.Args(), 0, paramValue)})
	}
}

func (e *evaluator) invoke(fr frame, fn ast.Expr, args ...value) {
	inner := fr
	var params ast.Nodes[ast.Param]
	var body ast.Node
	switch fn.Kind() {
	case ast.KindClosure:
		c := ast.Narrow[ast.Closure](fn)
		params, body = c.Params(), c.Body().Node()
		inner.binds = map[string]value{}
		for _, u := range c.Uses().All() {
			name := fr.f.Text(u.Var().Node())
			if v, ok := fr.binds[name]; ok {
				inner.binds[name] = v
			}
		}
	case ast.KindArrowFunction:
		a := ast.Narrow[ast.ArrowFunction](fn)
		params, body = a.Params(), a.Body().Node()
		inner.binds = maps.Clone(fr.binds)
	default:
		return
	}
	for i, p := range params.All() {
		if i < len(args) {
			inner.binds[fr.f.Text(p.Var().Node())] = args[i]
		}
	}
	e.walk(inner, body)
}

func (e *evaluator) ifStmt(fr frame, s ast.If) {
	branches := []struct {
		cond ast.Expr
		body ast.Stmt
	}{{s.Cond(), s.Then()}}
	for _, ei := range s.ElseIfs().All() {
		branches = append(branches, struct {
			cond ast.Expr
			body ast.Stmt
		}{ei.Cond(), ei.Body()})
	}
	for _, b := range branches {
		switch e.cond(fr, b.cond) {
		case yes:
			e.walk(fr, b.body.Node())
			return
		case unknown:
			e.walk(fr, b.body.Node())
		}
	}
	e.walk(fr, s.Else().Node())
}

func (e *evaluator) foreach(fr frame, loop ast.Foreach) {
	subject := e.deref(fr, value{fr.f, loop.Subject()})
	arr, ok := ast.As[ast.Array](subject.e)
	if !ok {
		e.walk(fr, loop.Body().Node())
		return
	}
	keyVar, valueVar := fr.f.Variable(loop.Key()), fr.f.Variable(loop.Value())
	for _, it := range arr.Items().All() {
		inner := fr
		inner.binds = maps.Clone(fr.binds)
		if keyVar != token.TextNone {
			inner.binds[keyVar] = value{subject.f, it.Key()}
		}
		if valueVar != token.TextNone {
			inner.binds[valueVar] = value{subject.f, it.Value()}
		}
		e.walk(inner, loop.Body().Node())
	}
}

func (e *evaluator) cond(fr frame, x ast.Expr) tristate {
	f := fr.f
	switch x.Kind() {
	case ast.KindUnary:
		u := ast.Narrow[ast.Unary](x)
		if u.Op() == token.Bang {
			return e.cond(fr, u.Operand()).not()
		}
	case ast.KindInstanceOf:
		in := ast.Narrow[ast.InstanceOf](x)
		if f.IsThis(in.Operand()) {
			return known(e.types[strings.ToLower(f.Class(in.Class()))])
		}
	case ast.KindIsset:
		vars := ast.Narrow[ast.Isset](x).Vars()
		if vars.Len() != 1 {
			return unknown
		}
		dim, ok := ast.As[ast.ArrayDimFetch](vars.At(0))
		if !ok || !e.usesOfThis(fr, dim.Array()) {
			return unknown
		}
		if name, ok := e.text(fr, value{f, dim.Dim()}); ok {
			return known(e.traits[strings.ToLower(name)])
		}
	case ast.KindCall:
		call := ast.Narrow[ast.Call](x)
		if f.Function(call) != phpsrc.FnInArray || !e.usesOfThis(fr, f.Arg(call.Args(), 1, phpsrc.ParamHaystack)) {
			return unknown
		}
		if name, ok := e.text(fr, value{f, f.Arg(call.Args(), 0, phpsrc.ParamNeedle)}); ok {
			return known(e.traits[strings.ToLower(name)])
		}
	}
	return unknown
}

func (e *evaluator) usesOfThis(fr frame, x ast.Expr) bool {
	call, ok := ast.As[ast.Call](x)
	return ok && fr.f.Function(call) == fnClassUses && fr.f.IsThis(fr.f.Arg(call.Args(), 0, paramObject))
}

func (e *evaluator) methodCall(fr frame, call ast.MethodCall) {
	f := fr.f
	p := e.params(fr, call.Args())
	name := strings.ToLower(f.Identifier(call.Name()))
	if fr.owner >= e.own {
		switch name {
		case methodSetName, methodSetDescription, methodSetHidden, methodSetAliases:
			return
		}
	}
	switch name {
	case methodSetDefault:
		e.setDefault(fr, call)
	case methodSetName:
		e.def.name.offer(p.text(p.at(0, propName)))
	case methodSetDescription:
		e.def.description.offer(p.text(p.at(0, propDescription)))
	case methodSetHidden:
		hidden := p.at(0, propHidden)
		if hidden.e.IsNil() {
			e.def.hidden.offer(true, true)
		} else {
			e.def.hidden.offer(boolValue(hidden.f, hidden.e))
		}
	case methodSetAliases:
		aliases := p.at(0, propAliases)
		e.def.aliases.offer(stringList(aliases.f, aliases.e))
	case console.MethodAddArgument:
		if a, ok := argumentFrom(p); ok {
			e.def.added = append(e.def.added, a)
		}
	case console.MethodAddOption:
		if o, ok := optionFrom(p); ok {
			e.def.addedOpts = append(e.def.addedOpts, o...)
		}
	default:
		if f.IsThis(call.Object()) {
			e.call(0, name, fr.depth+1)
		}
	}
}

func (e *evaluator) staticCall(fr frame, call ast.StaticCall) {
	name := fr.f.Identifier(call.Name())
	switch fr.f.Class(call.Class()) {
	case phpsrc.Parent:
		e.call(fr.owner+1, name, fr.depth+1)
	case phpsrc.Self:
		e.call(fr.owner, name, fr.depth+1)
	case phpsrc.Static:
		e.call(0, name, fr.depth+1)
	}
}

func (e *evaluator) newExpr(fr frame, n ast.New) {
	p := e.params(fr, n.Args())
	switch lexer.LastSegment(fr.f.Class(n.Class())) {
	case console.ClassInputArgument:
		if a, ok := argumentFrom(p); ok {
			e.def.added = append(e.def.added, a)
		}
	case console.ClassInputOption:
		if o, ok := optionFrom(p); ok {
			e.def.addedOpts = append(e.def.addedOpts, o...)
		}
	}
}

func (e *evaluator) setDefault(fr frame, call ast.MethodCall) {
	f := fr.f
	target, ok := ast.As[ast.MethodCall](call.Object())
	if !ok || strings.ToLower(f.Identifier(target.Name())) != console.MethodGetOption {
		return
	}
	option, ok := e.text(fr, value{f, f.Arg(target.Args(), 0, propName)})
	if !ok {
		return
	}
	if e.def.defaults == nil {
		e.def.defaults = map[string]string{}
	}
	e.def.defaults[option] = defaultText(e.deref(fr, value{f, f.Arg(call.Args(), 0, phpsrc.ParamDefault)}))
}

type arrayBound struct {
	boundParams
	arr ast.Array
}

func (e *evaluator) arrayParams(fr frame, arr ast.Array) arrayBound {
	return arrayBound{boundParams{e: e, fr: fr}, arr}
}

func (p arrayBound) at(position int, _ string) value {
	items := p.arr.Items()
	if position >= items.Len() || !items.At(position).Key().IsNil() {
		return value{}
	}
	return p.e.deref(p.fr, value{p.fr.f, items.At(position).Value()})
}

type boundParams struct {
	e    *evaluator
	fr   frame
	args ast.ArgList
}

func (e *evaluator) params(fr frame, args ast.ArgList) boundParams {
	return boundParams{e: e, fr: fr, args: args}
}

func (p boundParams) at(position int, name string) value {
	return p.e.deref(p.fr, value{p.fr.f, p.fr.f.Arg(p.args, position, name)})
}

func (p boundParams) text(v value) (string, bool) { return p.e.text(p.fr, v) }

func (e *evaluator) deref(fr frame, v value) value {
	for range maxDeref {
		switch v.e.Kind() {
		case ast.KindVariable:
			bound, ok := fr.binds[v.f.Text(v.e.Node())]
			if !ok || v.f != fr.f {
				return v
			}
			v = bound
		case ast.KindPropertyFetch:
			fetch := ast.Narrow[ast.PropertyFetch](v.e)
			if !v.f.IsThis(fetch.Object()) {
				return v
			}
			prop, ok := e.property(v.f.Identifier(fetch.Name()))
			if !ok {
				return v
			}
			v = prop
		default:
			return v
		}
	}
	return v
}

func (e *evaluator) property(name string) (value, bool) {
	for _, l := range e.levels {
		if x, ok := constructed(l.file, l.class, name); ok {
			return value{l.file, x}, true
		}
		if x, ok := l.file.Property(l.class, name); ok {
			return value{l.file, x}, true
		}
	}
	return value{}, false
}

func constructed(f *phpsrc.File, c phpsrc.ClassLike, name string) (ast.Expr, bool) {
	m, ok := f.Method(c, phpsrc.Constructor)
	if !ok || m.Body().IsNil() {
		return ast.Expr{}, false
	}
	var found ast.Expr
	assigned := false
	for _, s := range m.Body().Stmts().All() {
		stmt, ok := ast.As[ast.ExprStmt](s)
		if !ok {
			continue
		}
		a, ok := ast.As[ast.Assign](stmt.Expr())
		if !ok || a.Op() != token.Equals {
			continue
		}
		fetch, ok := ast.As[ast.PropertyFetch](a.Target())
		if !ok || !f.IsThis(fetch.Object()) || f.Identifier(fetch.Name()) != name {
			continue
		}
		found, assigned = a.Value(), !readsLocals(f, a.Value())
	}
	return found, assigned
}

func readsLocals(f *phpsrc.File, x ast.Expr) bool {
	reads := false
	ast.Walk(x, func(n ast.Node) bool {
		if v, ok := ast.As[ast.Variable](n); ok && !f.IsThis(v.Expr()) {
			reads = true
		}
		return !reads
	})
	return reads
}

func (e *evaluator) text(fr frame, v value) (string, bool) {
	if v.e.Kind() == ast.KindVariable {
		name := v.f.Text(v.e.Node())
		if e.resolving[name] {
			return token.TextNone, false
		}
		e.resolving[name] = true
		defer delete(e.resolving, name)
	}
	v = e.deref(fr, v)
	if v.e.IsNil() {
		return token.TextNone, false
	}
	if s, ok := v.f.Scalar(v.e); ok {
		return s, true
	}
	switch v.e.Kind() {
	case ast.KindInterpolatedString:
		var b strings.Builder
		for _, part := range ast.Narrow[ast.InterpolatedString](v.e).Parts().All() {
			if part.Kind() == ast.KindStringPart {
				b.WriteString(v.f.Text(part.Node()))
				continue
			}
			s, ok := e.text(fr, value{v.f, part})
			if !ok {
				return token.TextNone, false
			}
			b.WriteString(s)
		}
		return b.String(), true
	case ast.KindBinary:
		bin := ast.Narrow[ast.Binary](v.e)
		if bin.Op() != token.Dot {
			return token.TextNone, false
		}
		l, lok := e.text(fr, value{v.f, bin.Left()})
		r, rok := e.text(fr, value{v.f, bin.Right()})
		return l + r, lok && rok
	case ast.KindMagicConst:
		if ast.Narrow[ast.MagicConst](v.e).Token() == token.DirConst {
			return filepath.Dir(v.f.Path), true
		}
	case ast.KindClassConstFetch:
		fetch := ast.Narrow[ast.ClassConstFetch](v.e)
		if v.f.Identifier(fetch.Name()) == phpsrc.ClassKeyword {
			name := v.f.Class(fetch.Class())
			return name, !phpsrc.IsRelativeClass(name)
		}
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](v.e)
		if strings.ToLower(v.f.Identifier(call.Name())) == methodGetNamespace && isApplication(v.f, call.Object()) {
			return e.code.namespace.value, e.code.namespace.set
		}
	case ast.KindCall:
		call := ast.Narrow[ast.Call](v.e)
		transform, ok := stringFunctions[v.f.Function(call)]
		if !ok {
			return token.TextNone, false
		}
		s, ok := e.text(fr, value{v.f, v.f.Arg(call.Args(), 0, phpsrc.ParamString)})
		return transform(s), ok
	}
	return token.TextNone, false
}

var stringFunctions = map[string]func(string) string{
	phpsrc.FnStrToLower: strings.ToLower,
	phpsrc.FnStrToUpper: strings.ToUpper,
	phpsrc.FnTrim:       strings.TrimSpace,
	phpsrc.FnUcfirst: func(s string) string {
		if s == token.TextNone {
			return s
		}
		return strings.ToUpper(s[:1]) + s[1:]
	},
	phpsrc.FnLcfirst: func(s string) string {
		if s == token.TextNone {
			return s
		}
		return strings.ToLower(s[:1]) + s[1:]
	},
}

func isApplication(f *phpsrc.File, x ast.Expr) bool {
	switch x.Kind() {
	case ast.KindCall:
		call := ast.Narrow[ast.Call](x)
		return f.Function(call) == fnApp && len(phpsrc.Args(call.Args())) == 0
	case ast.KindPropertyFetch:
		fetch := ast.Narrow[ast.PropertyFetch](x)
		return f.IsThis(fetch.Object()) && f.Identifier(fetch.Name()) == propLaravel
	}
	return false
}
