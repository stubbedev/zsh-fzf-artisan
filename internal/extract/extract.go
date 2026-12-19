package extract

import (
	"maps"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

type Source struct {
	Path    string
	Command string
}

const (
	methodArgument      = "argument"
	methodOption        = "option"
	methodArguments     = "arguments"
	methodOptions       = "options"
	methodGetArgument   = "getargument"
	methodGetOption     = "getoption"
	methodPromptMissing = "promptformissingargumentsusing"

	artisanFacade  = "Artisan"
	artisanCommand = "command"

	attrArgument = `Symfony\Component\Console\Attribute\Argument`
	attrOption   = `Symfony\Component\Console\Attribute\Option`
	attrName     = "name"
)

func Extract(lib *phpsrc.Library, sources []Source) Values {
	out := Values{}
	var queue []delegation
	for _, src := range sources {
		f, err := lib.Open(src.Path)
		if err != nil {
			continue
		}
		a := &analysis{lib: lib, file: f, out: out, methodParams: map[string][]binding{}, pending: map[ast.NodeID]scope{}}
		root := f.Tree.Program().Node()
		if src.Command != "" {
			closure, sig, ok := a.closureCommand(src.Command)
			if !ok {
				continue
			}
			a.closureSignature = sig
			root = closure.Node()
		}
		a.run(root)
		queue = append(queue, a.delegations...)
	}
	done := map[string]bool{}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		if done[d.key()] {
			continue
		}
		done[d.key()] = true
		queue = append(queue, delegate(lib, d, out)...)
	}
	return out
}

func (a *analysis) run(root ast.Node) {
	for _, collect := range [2]bool{false, true} {
		a.collect = collect
		a.scopes = []*scope{newScope(nil)}
		a.visit(root)
	}
}

type binding struct {
	ref    console.Ref
	hasRef bool
	all    console.Kind
	hasAll bool
	value  *lazyValue
	class  string
}

type source uint8

const (
	valuesOf source = iota
	keysOf
)

type lazyValue struct {
	at       ctx
	expr     ast.Expr
	from     source
	set      []string
	keys     []string
	setDone  bool
	keysDone bool
}

func (a *analysis) lazy(expr ast.Expr, from source) *lazyValue {
	if expr.IsNil() {
		return nil
	}
	if v := a.file.Variable(expr); v != "" {
		b, _ := a.lookup(v)
		if from == valuesOf {
			return b.value
		}
		return nil
	}
	return &lazyValue{at: a.here(), expr: expr, from: from}
}

func (a *analysis) setOf(b binding) []string {
	v := b.value
	if v == nil {
		return nil
	}
	if !v.setDone {
		v.setDone = true
		if v.from == valuesOf {
			v.set = a.strings(v.at, v.expr)
		} else {
			v.set = a.keys(v.at, v.expr)
		}
	}
	return v.set
}

func (a *analysis) keysOf(b binding) []string {
	v := b.value
	if v == nil || v.from != valuesOf {
		return nil
	}
	if !v.keysDone {
		v.keysDone = true
		v.keys = a.keys(v.at, v.expr)
	}
	return v.keys
}

type scope struct {
	vars   map[string]binding
	parent *scope
}

func newScope(parent *scope) *scope { return &scope{vars: map[string]binding{}, parent: parent} }

type analysis struct {
	lib              *phpsrc.Library
	file             *phpsrc.File
	class            phpsrc.ClassLike
	hasClass         bool
	out              Values
	collect          bool
	scopes           []*scope
	methodParams     map[string][]binding
	pending          map[ast.NodeID]scope
	closureSignature console.Command
	resolving        map[string]bool
	depth            int
	delegations      []delegation
	concreteClass    string
}

func (a *analysis) self() string {
	if a.concreteClass != "" {
		return a.concreteClass
	}
	if a.hasClass {
		return a.class.Name
	}
	return ""
}

func (a *analysis) elsewhere(method string) bool {
	if !a.hasClass {
		return false
	}
	if a.depth > 0 {
		return true
	}
	_, ok := a.file.Method(a.class, method)
	return !ok
}

func (a *analysis) here() ctx {
	return ctx{file: a.file, class: a.class, hasClass: a.hasClass, local: true}
}

func (a *analysis) current() *scope { return a.scopes[len(a.scopes)-1] }

func (a *analysis) lookup(name string) (binding, bool) {
	for s := a.current(); s != nil; s = s.parent {
		if b, ok := s.vars[name]; ok {
			return b, true
		}
	}
	return binding{}, false
}

func (a *analysis) push(s *scope) { a.scopes = append(a.scopes, s) }

func (a *analysis) pop() { a.scopes = a.scopes[:len(a.scopes)-1] }

func (a *analysis) visit(n ast.Node) {
	if n.IsNil() {
		return
	}
	switch n.Kind() {
	case ast.KindClassDecl, ast.KindEnumDecl, ast.KindTraitDecl, ast.KindInterfaceDecl:
		a.visitClass(n)
		return
	case ast.KindMethod:
		a.visitMethod(ast.Narrow[ast.Method](n))
		return
	case ast.KindFunctionDecl:
		a.push(newScope(nil))
		a.children(n)
		a.pop()
		return
	case ast.KindClosure:
		a.visitClosure(ast.Narrow[ast.Closure](n))
		return
	case ast.KindArrowFunction:
		fn := ast.Narrow[ast.ArrowFunction](n)
		s := newScope(a.current())
		a.bindPending(n.ID(), s)
		a.bindParams(fn.Params(), s)
		a.push(s)
		a.visit(fn.Body().Node())
		a.pop()
		return
	case ast.KindAssign:
		assign := ast.Narrow[ast.Assign](n)
		a.visit(assign.Value().Node())
		a.visit(assign.Target().Node())
		a.assign(assign)
		return
	case ast.KindForeach:
		loop := ast.Narrow[ast.Foreach](n)
		a.visit(loop.Subject().Node())
		a.bindForeach(loop)
		a.visit(loop.Body().Node())
		return
	case ast.KindCall:
		a.bindCallbacks(ast.Narrow[ast.Call](n))
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](n)
		a.recordMethodParams(call)
		a.bindMethodCallback(call)
		if !a.file.IsThis(call.Object()) {
			a.recordDelegation(a.receiverClass(call.Object()), a.file.Identifier(call.Name()), call.Args())
		} else if a.elsewhere(a.file.Identifier(call.Name())) {
			a.recordDelegation(a.self(), a.file.Identifier(call.Name()), call.Args())
		}
	case ast.KindStaticCall:
		call := ast.Narrow[ast.StaticCall](n)
		a.recordDelegation(a.concrete(a.file.Class(call.Class())), a.file.Identifier(call.Name()), call.Args())
	}
	if a.collect {
		a.inspect(n)
	}
	a.children(n)
}

func (a *analysis) children(n ast.Node) { ast.Children(n, a.visit) }

func (a *analysis) visitClass(n ast.Node) {
	c, ok := a.file.Find(a.declaredName(n))
	prev, prevOK := a.class, a.hasClass
	a.class, a.hasClass = c, ok
	a.children(n)
	a.class, a.hasClass = prev, prevOK
}

func (a *analysis) declaredName(n ast.Node) string {
	var id ast.Identifier
	switch n.Kind() {
	case ast.KindClassDecl:
		id = ast.Narrow[ast.ClassDecl](n).Name()
	case ast.KindEnumDecl:
		id = ast.Narrow[ast.EnumDecl](n).Name()
	case ast.KindTraitDecl:
		id = ast.Narrow[ast.TraitDecl](n).Name()
	case ast.KindInterfaceDecl:
		id = ast.Narrow[ast.InterfaceDecl](n).Name()
	}
	if id.IsNil() {
		return ""
	}
	return a.file.Declared(id)
}

func (a *analysis) visitMethod(m ast.Method) {
	s := newScope(nil)
	name := strings.ToLower(a.file.Text(m.Name().Node()))
	bound := a.methodParams[name]
	for i, p := range m.Params().All() {
		var b binding
		if i < len(bound) {
			b = bound[i]
		}
		b.class = a.typeClass(p.Type())
		s.vars[a.file.Text(p.Var().Node())] = b
	}
	a.bindAttributedParams(m.Params(), s)
	a.push(s)
	if a.collect && name == methodPromptMissing {
		a.promptForMissing(m.Body())
	}
	a.visit(m.Body().Node())
	a.pop()
}

func (a *analysis) visitClosure(c ast.Closure) {
	s := newScope(nil)
	for _, u := range c.Uses().All() {
		name := a.file.Text(u.Var().Node())
		if b, ok := a.lookup(name); ok {
			s.vars[name] = b
		}
	}
	a.bindPending(c.Node().ID(), s)
	a.bindParams(c.Params(), s)
	a.push(s)
	a.visit(c.Body().Node())
	a.pop()
}

func (a *analysis) bindPending(id ast.NodeID, s *scope) {
	p, ok := a.pending[id]
	if !ok {
		return
	}
	maps.Copy(s.vars, p.vars)
}

func (a *analysis) bindParams(params ast.Nodes[ast.Param], s *scope) {
	a.bindAttributedParams(params, s)
	sig := a.closureSignature
	if sig.Name == "" || len(a.scopes) != 1 {
		return
	}
	for _, p := range params.All() {
		name := strings.TrimPrefix(a.file.Text(p.Var().Node()), phpsrc.VariablePrefix)
		for _, arg := range sig.Arguments {
			if arg.Name == name {
				s.vars[phpsrc.VariablePrefix+name] = binding{ref: console.Ref{Kind: console.KindArgument, Name: name}, hasRef: true}
			}
		}
		for _, opt := range sig.Options {
			if opt.Name == name {
				s.vars[phpsrc.VariablePrefix+name] = binding{ref: console.Ref{Kind: console.KindOption, Name: name}, hasRef: true}
			}
		}
	}
}

func (a *analysis) bindAttributedParams(params ast.Nodes[ast.Param], s *scope) {
	for _, p := range params.All() {
		kind := console.KindArgument
		attr, ok := a.file.Attribute(p.Attrs(), attrArgument)
		if !ok {
			attr, ok = a.file.Attribute(p.Attrs(), attrOption)
			kind = console.KindOption
		}
		if !ok {
			continue
		}
		variable := a.file.Text(p.Var().Node())
		name := kebab(strings.TrimPrefix(variable, phpsrc.VariablePrefix))
		if v, ok := a.file.String(a.file.Arg(attr.Args(), 0, attrName)); ok && v != "" {
			name = v
		}
		s.vars[variable] = binding{ref: console.Ref{Kind: kind, Name: name}, hasRef: true}
	}
}

func kebab(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r + ('a' - 'A'))
			continue
		}
		if r == '_' {
			b.WriteByte('-')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (a *analysis) assign(assign ast.Assign) {
	name := a.file.Variable(assign.Target())
	if name == "" || assign.Op() != token.Equals {
		return
	}
	value := assign.Value()
	here := a.here()
	prev, _ := a.lookup(name)
	b := binding{}
	if r, ok := a.ref(value); ok {
		b.ref, b.hasRef = r, true
	} else if prompt := a.promptValues(here, value); len(prompt) > 0 && prev.hasRef {
		if a.collect {
			a.out.Add(prev.ref, prompt...)
		}
		b.ref, b.hasRef = prev.ref, true
	}
	if kind, ok := a.allOf(value); ok {
		b.all, b.hasAll = kind, true
	}
	b.value = a.lazy(value, valuesOf)
	b.class = a.receiverClass(value)
	a.current().vars[name] = b
}

func (a *analysis) bindForeach(loop ast.Foreach) {
	name := a.file.Variable(loop.Value())
	if name == "" {
		return
	}
	b := binding{value: a.lazy(loop.Subject(), valuesOf)}
	if r, ok := a.ref(loop.Subject()); ok {
		b.ref, b.hasRef = r, true
	}
	a.current().vars[name] = b
	if key := a.file.Variable(loop.Key()); key != "" {
		a.current().vars[key] = binding{value: a.lazy(loop.Subject(), keysOf)}
	}
}

var callbackArgs = map[string][2]int{
	"array_map":    {0, 1},
	"array_filter": {1, 0},
	"array_walk":   {1, 0},
	"usort":        {1, 0},
}

func (a *analysis) bindCallbacks(call ast.Call) {
	pos, ok := callbackArgs[a.file.Function(call)]
	if !ok {
		return
	}
	fn := a.file.Arg(call.Args(), pos[0], "")
	list := a.file.Arg(call.Args(), pos[1], "")
	param, ok := a.firstParam(fn)
	if !ok {
		return
	}
	b := binding{value: a.lazy(list, valuesOf)}
	if r, ok := a.ref(list); ok {
		b.ref, b.hasRef = r, true
	}
	a.pending[fn.ID()] = scope{vars: map[string]binding{param: b}}
}

var callbackMethods = map[string]bool{"map": true, "filter": true, "reject": true, "each": true, "every": true, "first": true}

func (a *analysis) bindMethodCallback(call ast.MethodCall) {
	if !callbackMethods[strings.ToLower(a.file.Identifier(call.Name()))] {
		return
	}
	fn := a.file.Arg(call.Args(), 0, "callback")
	param, ok := a.firstParam(fn)
	if !ok {
		return
	}
	b := binding{value: a.lazy(call.Object(), valuesOf)}
	if r, ok := a.ref(call.Object()); ok {
		b.ref, b.hasRef = r, true
	}
	a.pending[fn.ID()] = scope{vars: map[string]binding{param: b}}
}

func (a *analysis) firstParam(e ast.Expr) (string, bool) {
	var params ast.Nodes[ast.Param]
	switch e.Kind() {
	case ast.KindClosure:
		params = ast.Narrow[ast.Closure](e).Params()
	case ast.KindArrowFunction:
		params = ast.Narrow[ast.ArrowFunction](e).Params()
	default:
		return "", false
	}
	if params.Len() == 0 {
		return "", false
	}
	return a.file.Text(params.At(0).Var().Node()), true
}

func (a *analysis) recordMethodParams(call ast.MethodCall) {
	if a.collect || !a.file.IsThis(call.Object()) {
		return
	}
	name := strings.ToLower(a.file.Identifier(call.Name()))
	if name == "" {
		return
	}
	args := phpsrc.Args(call.Args())
	bound := a.methodParams[name]
	for i, arg := range args {
		if !arg.Name().IsNil() || arg.Unpack() {
			break
		}
		r, ok := a.ref(arg.Value())
		if !ok {
			continue
		}
		for len(bound) <= i {
			bound = append(bound, binding{})
		}
		if !bound[i].hasRef {
			bound[i] = binding{ref: r, hasRef: true}
		}
	}
	if len(bound) > 0 {
		a.methodParams[name] = bound
	}
}

func (a *analysis) closureCommand(command string) (ast.Closure, console.Command, bool) {
	var found ast.Closure
	var sig console.Command
	ast.Walk(a.file.Tree.Program().Node(), func(n ast.Node) bool {
		if !found.IsNil() {
			return false
		}
		call, ok := ast.As[ast.StaticCall](n)
		if !ok || phpsrc.ShortName(a.file.Class(call.Class())) != artisanFacade || !strings.EqualFold(a.file.Identifier(call.Name()), artisanCommand) {
			return true
		}
		text, ok := a.file.String(a.file.Arg(call.Args(), 0, "signature"))
		if !ok {
			return true
		}
		parsed := console.ParseSignature(text)
		if parsed.Name != command {
			return true
		}
		if c, ok := ast.As[ast.Closure](a.file.Arg(call.Args(), 1, "callback")); ok {
			found, sig = c, parsed
		}
		return false
	})
	return found, sig, !found.IsNil()
}
