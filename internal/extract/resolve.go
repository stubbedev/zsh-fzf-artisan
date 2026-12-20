package extract

import (
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

type ctx struct {
	file     *phpsrc.File
	class    phpsrc.ClassLike
	hasClass bool
	local    bool
}

const (
	maxLineage = 8

	propValue = "value"
	propName  = "name"

	methodCases = "cases"
	paramKey    = "key"
	paramName   = "name"
	strFacade   = "Str"

	fnArrayKeys    = "array_keys"
	fnArrayFlip    = "array_flip"
	fnArrayMerge   = "array_merge"
	fnArrayColumn  = "array_column"
	fnArrayMap     = "array_map"
	fnExplode      = "explode"
	fnArrayFilter  = "array_filter"
	fnArrayValues  = "array_values"
	fnArrayUnique  = "array_unique"
	fnArrayReverse = "array_reverse"
	fnLtrim        = "ltrim"
	fnRtrim        = "rtrim"
	fnMbStrToLower = "mb_strtolower"
	fnMbStrToUpper = "mb_strtoupper"
	fnStrval       = "strval"
	fnStr          = "str"
	fnCollect      = "collect"
	fnPregSplit    = "preg_split"
	fnStrGetCsv    = "str_getcsv"

	methodLower        = "lower"
	methodUpper        = "upper"
	methodTrim         = "trim"
	methodLtrim        = "ltrim"
	methodRtrim        = "rtrim"
	methodSquish       = "squish"
	methodToString     = "tostring"
	methodValue        = "value"
	methodExplode      = "explode"
	methodSplit        = "split"
	methodMap          = "map"
	methodFilter       = "filter"
	methodReject       = "reject"
	methodUnique       = "unique"
	methodValues       = "values"
	methodAll          = "all"
	methodToArray      = "toarray"
	methodEach         = "each"
	methodOf           = "of"
	methodUcfirst      = "ucfirst"
	methodLcfirst      = "lcfirst"
	methodSort         = "sort"
	methodSortDesc     = "sortdesc"
	methodPluck        = "pluck"
	methodKeys         = "keys"
	methodMerge        = "merge"
	methodGetArguments = "getarguments"
	methodGetOptions   = "getoptions"

	paramValue     = "value"
	paramValues    = "values"
	paramArray     = "array"
	paramType      = "type"
	paramCallback  = "callback"
	paramColumnKey = "column_key"
	paramSeparator = "separator"

	guardKeys = token.TextDoubleColon + "keys" + token.TextDoubleColon
)

var passthroughFunctions = map[string]int{
	phpsrc.FnTrim: 0, fnLtrim: 0, fnRtrim: 0, phpsrc.FnStrToLower: 0, phpsrc.FnStrToUpper: 0, fnMbStrToLower: 0,
	fnMbStrToUpper: 0, fnStrval: 0, phpsrc.FnUcfirst: 0, phpsrc.FnLcfirst: 0, fnStr: 0, fnCollect: 0,
	fnExplode: 1, fnPregSplit: 1, fnArrayMap: 1, fnArrayFilter: 0, fnArrayValues: 0,
	fnArrayUnique: 0, fnArrayReverse: 0, fnStrGetCsv: 0,
}

var passthroughMethods = map[string]bool{
	methodLower: true, methodUpper: true, methodTrim: true, methodLtrim: true, methodRtrim: true, methodSquish: true,
	methodToString: true, methodValue: true, methodExplode: true, methodSplit: true, methodMap: true, methodFilter: true,
	methodReject: true, methodUnique: true, methodValues: true, methodAll: true, methodToArray: true, methodEach: true,
}

var passthroughStatic = map[string]bool{
	methodLower: true, methodUpper: true, methodTrim: true, methodSquish: true, methodOf: true, methodUcfirst: true, methodLcfirst: true,
}

var identityChain = map[string]bool{
	methodToArray: true, methodAll: true, methodValues: true, methodUnique: true, methodSort: true, methodSortDesc: true,
	fnCollect: true, fnArrayValues: true, fnArrayUnique: true, fnArrayFilter: true, fnArrayReverse: true,
}

func lower(s string) string { return strings.ToLower(s) }

func (a *analysis) ref(e ast.Expr) (console.Ref, bool) {
	f := a.file
	switch e.Kind() {
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](e)
		name := lower(f.Identifier(call.Name()))
		var kind console.Kind
		switch name {
		case methodArgument, methodGetArgument:
			kind = console.KindArgument
		case methodOption, console.MethodGetOption:
			kind = console.KindOption
		default:
			if passthroughMethods[name] {
				return a.ref(call.Object())
			}
			return console.Ref{}, false
		}
		if (name == methodArgument || name == methodOption) && !f.IsThis(call.Object()) {
			return console.Ref{}, false
		}
		param := paramName
		if name == methodArgument || name == methodOption {
			param = paramKey
		}
		value, ok := f.String(f.Arg(call.Args(), 0, param))
		return console.Ref{Kind: kind, Name: value}, ok && value != token.TextNone
	case ast.KindStaticCall:
		call := ast.Narrow[ast.StaticCall](e)
		if lexer.LastSegment(f.Class(call.Class())) == strFacade && passthroughStatic[lower(f.Identifier(call.Name()))] {
			return a.ref(f.Arg(call.Args(), 0, paramValue))
		}
	case ast.KindVariable:
		if b, ok := a.lookup(f.Text(e.Node())); ok && b.hasRef {
			return b.ref, true
		}
	case ast.KindBinary:
		b := ast.Narrow[ast.Binary](e)
		if b.Op() == token.Coalesce {
			return a.ref(b.Left())
		}
	case ast.KindCast:
		return a.ref(ast.Narrow[ast.Cast](e).Operand())
	case ast.KindTernary:
		t := ast.Narrow[ast.Ternary](e)
		if !t.Then().IsNil() {
			if r, ok := a.ref(t.Then()); ok {
				return r, true
			}
		}
		if r, ok := a.ref(t.Else()); ok {
			return r, true
		}
		if t.Then().IsNil() {
			return a.ref(t.Cond())
		}
	case ast.KindCall:
		call := ast.Narrow[ast.Call](e)
		if i, ok := passthroughFunctions[f.Function(call)]; ok {
			return a.ref(f.Arg(call.Args(), i, token.TextNone))
		}
	case ast.KindArrayDimFetch:
		dim := ast.Narrow[ast.ArrayDimFetch](e)
		kind, ok := a.allOf(dim.Array())
		if !ok {
			return console.Ref{}, false
		}
		name, ok := f.String(dim.Dim())
		return console.Ref{Kind: kind, Name: name}, ok && name != token.TextNone
	}
	return console.Ref{}, false
}

var allMethods = map[string]console.Kind{
	methodArgument: console.KindArgument, methodArguments: console.KindArgument, methodGetArguments: console.KindArgument,
	methodOption: console.KindOption, methodOptions: console.KindOption, methodGetOptions: console.KindOption,
}

func (a *analysis) allOf(e ast.Expr) (console.Kind, bool) {
	f := a.file
	switch e.Kind() {
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](e)
		name := lower(f.Identifier(call.Name()))
		kind, ok := allMethods[name]
		if !ok || call.Args().Args().Len() > 0 {
			return 0, false
		}
		if (name == methodArgument || name == methodOption || name == methodArguments || name == methodOptions) && !f.IsThis(call.Object()) {
			return 0, false
		}
		return kind, true
	case ast.KindVariable:
		if b, ok := a.lookup(f.Text(e.Node())); ok && b.hasAll {
			return b.all, true
		}
	}
	return 0, false
}

func (a *analysis) classOf(c ctx, class ast.Expr) (ctx, bool) {
	name := c.file.Class(class)
	switch name {
	case token.TextNone:
		return ctx{}, false
	case phpsrc.Self, phpsrc.Static:
		return ctx{file: c.file, class: c.class, hasClass: c.hasClass, local: c.local}, c.hasClass
	case phpsrc.Parent:
		if !c.hasClass || c.class.Extends == token.TextNone {
			return ctx{}, false
		}
		name = c.class.Extends
	}
	return a.classNamed(c.file, name)
}

func (a *analysis) classNamed(from *phpsrc.File, fqn string) (ctx, bool) {
	if cls, ok := from.Find(fqn); ok {
		return ctx{file: from, class: cls, hasClass: true}, true
	}
	file, cls, ok := a.lib.Class(fqn)
	if !ok {
		return ctx{}, false
	}
	return ctx{file: file, class: cls, hasClass: true}, true
}

func (a *analysis) lineage(c ctx, visit func(ctx) bool) {
	for range maxLineage {
		if !c.hasClass || !visit(c) || c.class.Extends == token.TextNone {
			return
		}
		next, ok := a.classNamed(c.file, c.class.Extends)
		if !ok {
			return
		}
		c = next
	}
}

func (a *analysis) constant(c ctx, name string) (ctx, ast.Expr, bool) {
	var found ast.Expr
	var at ctx
	a.lineage(c, func(k ctx) bool {
		if e, ok := k.file.Constants(k.class)[name]; ok {
			found, at = e, k
			return false
		}
		return true
	})
	at.local = false
	return at, found, !found.IsNil()
}

func (a *analysis) property(c ctx, name string) (ctx, ast.Expr, bool) {
	var found ast.Expr
	var at ctx
	a.lineage(c, func(k ctx) bool {
		if e, ok := k.file.Property(k.class, name); ok {
			found, at = e, k
			return false
		}
		return true
	})
	at.local = false
	return at, found, !found.IsNil()
}

func (a *analysis) returns(c ctx, method string) ([]ast.Expr, ctx) {
	var out []ast.Expr
	var at ctx
	a.lineage(c, func(k ctx) bool {
		m, ok := k.file.Method(k.class, method)
		if !ok {
			return true
		}
		out, at = phpsrc.Returns(m.Body().Node()), k
		return false
	})
	at.local = false
	return out, at
}

func (a *analysis) guarded(key string, eval func() []string) []string {
	if a.resolving == nil {
		a.resolving = map[string]bool{}
	}
	if a.resolving[key] {
		return nil
	}
	a.resolving[key] = true
	defer delete(a.resolving, key)
	return eval()
}

func (a *analysis) methodValues(c ctx, method string, eval func(ctx, ast.Expr) []string) []string {
	return a.guarded(c.file.Path+token.TextDoubleColon+c.class.Name+token.TextDoubleColon+method, func() []string {
		exprs, at := a.returns(c, method)
		var out []string
		for _, e := range exprs {
			out = append(out, eval(at, e)...)
		}
		return out
	})
}

func (a *analysis) enumCase(c ctx, e ast.Expr) (phpsrc.EnumCase, bool) {
	fetch, ok := ast.As[ast.ClassConstFetch](e)
	if !ok {
		return phpsrc.EnumCase{}, false
	}
	enum, ok := a.classOf(c, fetch.Class())
	if !ok || !enum.class.Enum {
		return phpsrc.EnumCase{}, false
	}
	name := c.file.Identifier(fetch.Name())
	for _, ec := range enum.file.EnumCases(enum.class) {
		if ec.Name == name {
			return ec, true
		}
	}
	return phpsrc.EnumCase{}, false
}

func (a *analysis) scalars(c ctx, e ast.Expr) []string {
	if e.IsNil() {
		return nil
	}
	if s, ok := c.file.Scalar(e); ok {
		return []string{s}
	}
	switch e.Kind() {
	case ast.KindClassConstFetch:
		fetch := ast.Narrow[ast.ClassConstFetch](e)
		name := c.file.Identifier(fetch.Name())
		owner, ok := a.classOf(c, fetch.Class())
		if !ok {
			return nil
		}
		if name == phpsrc.ClassKeyword {
			return nil
		}
		at, value, ok := a.constant(owner, name)
		if !ok {
			return nil
		}
		return a.guarded(at.file.Path+token.TextDoubleColon+name, func() []string { return a.strings(at, value) })
	case ast.KindPropertyFetch:
		fetch := ast.Narrow[ast.PropertyFetch](e)
		ec, ok := a.enumCase(c, fetch.Object())
		if !ok {
			return nil
		}
		switch c.file.Identifier(fetch.Name()) {
		case propValue:
			if ec.Backed {
				return []string{ec.Value}
			}
		case propName:
			return []string{ec.Name}
		}
	}
	return nil
}

type enumField uint8

const (
	fieldValue enumField = iota
	fieldName
)

func fieldOf(s string, fallback enumField) enumField {
	switch s {
	case propName:
		return fieldName
	case propValue:
		return fieldValue
	}
	return fallback
}

func (a *analysis) enumValues(c ctx, field enumField) []string {
	if !c.hasClass || !c.class.Enum {
		return nil
	}
	var out []string
	for _, ec := range c.file.EnumCases(c.class) {
		switch {
		case field == fieldName:
			out = append(out, ec.Name)
		case ec.Backed:
			out = append(out, ec.Value)
		}
	}
	return out
}

func (a *analysis) callbackField(c ctx, fn ast.Expr, fallback enumField) enumField {
	var body ast.Expr
	switch fn.Kind() {
	case ast.KindArrowFunction:
		body = ast.Narrow[ast.ArrowFunction](fn).Body()
	case ast.KindClosure:
		if r := phpsrc.Returns(ast.Narrow[ast.Closure](fn).Body().Node()); len(r) > 0 {
			body = r[0]
		}
	}
	fetch, ok := ast.As[ast.PropertyFetch](body)
	if !ok {
		return fallback
	}
	return fieldOf(c.file.Identifier(fetch.Name()), fallback)
}

func (a *analysis) enumChain(c ctx, e ast.Expr, field enumField) []string {
	f := c.file
	switch e.Kind() {
	case ast.KindStaticCall:
		call := ast.Narrow[ast.StaticCall](e)
		if lower(f.Identifier(call.Name())) != methodCases {
			return nil
		}
		enum, ok := a.classOf(c, call.Class())
		if !ok {
			return nil
		}
		return a.enumValues(enum, field)
	case ast.KindCall:
		call := ast.Narrow[ast.Call](e)
		fn := f.Function(call)
		switch {
		case fn == fnArrayColumn:
			column, _ := f.String(f.Arg(call.Args(), 1, paramColumnKey))
			return a.enumChain(c, f.Arg(call.Args(), 0, paramArray), fieldOf(column, field))
		case fn == fnArrayMap:
			return a.enumChain(c, f.Arg(call.Args(), 1, paramArray), a.callbackField(c, f.Arg(call.Args(), 0, paramCallback), field))
		case identityChain[fn]:
			return a.enumChain(c, f.Arg(call.Args(), 0, token.TextNone), field)
		}
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](e)
		switch name := lower(f.Identifier(call.Name())); {
		case identityChain[name]:
			return a.enumChain(c, call.Object(), field)
		case name == methodPluck:
			column, _ := f.String(f.Arg(call.Args(), 0, token.TextNone))
			return a.enumChain(c, call.Object(), fieldOf(column, fieldValue))
		case name == methodMap:
			return a.enumChain(c, call.Object(), a.callbackField(c, f.Arg(call.Args(), 0, token.TextNone), field))
		}
	}
	return nil
}

func (a *analysis) strings(c ctx, e ast.Expr) []string {
	if e.IsNil() {
		return nil
	}
	f := c.file
	switch e.Kind() {
	case ast.KindArray:
		var out []string
		for _, item := range ast.Narrow[ast.Array](e).Items().All() {
			if item.Unpack() {
				out = append(out, a.strings(c, item.Value())...)
				continue
			}
			out = append(out, a.scalars(c, item.Value())...)
		}
		return out
	case ast.KindVariable:
		if !c.local {
			return nil
		}
		b, _ := a.lookup(f.Text(e.Node()))
		return a.setOf(b)
	case ast.KindPropertyFetch:
		fetch := ast.Narrow[ast.PropertyFetch](e)
		if f.IsThis(fetch.Object()) {
			at, value, ok := a.property(c, f.Identifier(fetch.Name()))
			if !ok {
				return nil
			}
			return a.guarded(at.file.Path+token.TextDoubleColon+phpsrc.VariablePrefix+f.Identifier(fetch.Name()), func() []string { return a.strings(at, value) })
		}
	case ast.KindStaticPropertyFetch:
		fetch := ast.Narrow[ast.StaticPropertyFetch](e)
		owner, ok := a.classOf(c, fetch.Class())
		if !ok {
			return nil
		}
		name := strings.TrimPrefix(f.Text(fetch.Name().Node()), phpsrc.VariablePrefix)
		at, value, ok := a.property(owner, name)
		if !ok {
			return nil
		}
		return a.guarded(at.file.Path+token.TextDoubleColon+phpsrc.VariablePrefix+name, func() []string { return a.strings(at, value) })
	case ast.KindArrowFunction:
		return a.strings(c, ast.Narrow[ast.ArrowFunction](e).Body())
	case ast.KindClosure:
		var out []string
		for _, ret := range phpsrc.Returns(ast.Narrow[ast.Closure](e).Body().Node()) {
			out = append(out, a.strings(c, ret)...)
		}
		return out
	case ast.KindCall:
		if v := a.enumChain(c, e, fieldValue); len(v) > 0 {
			return v
		}
		call := ast.Narrow[ast.Call](e)
		switch fn := f.Function(call); {
		case fn == fnArrayKeys:
			return a.keys(c, f.Arg(call.Args(), 0, paramArray))
		case fn == fnArrayFlip:
			return a.keys(c, f.Arg(call.Args(), 0, paramArray))
		case fn == fnArrayMerge:
			var out []string
			for _, arg := range phpsrc.Args(call.Args()) {
				out = append(out, a.strings(c, arg.Value())...)
			}
			return out
		case fn == fnExplode:
			sep, ok1 := f.String(f.Arg(call.Args(), 0, paramSeparator))
			list, ok2 := f.String(f.Arg(call.Args(), 1, phpsrc.ParamString))
			if !ok1 || !ok2 || sep == token.TextNone {
				return nil
			}
			return strings.Split(list, sep)
		case identityChain[fn]:
			return a.strings(c, f.Arg(call.Args(), 0, token.TextNone))
		}
	case ast.KindStaticCall:
		if v := a.enumChain(c, e, fieldValue); len(v) > 0 {
			return v
		}
		call := ast.Narrow[ast.StaticCall](e)
		owner, ok := a.classOf(c, call.Class())
		if !ok {
			return nil
		}
		return a.methodValues(owner, f.Identifier(call.Name()), a.strings)
	case ast.KindMethodCall:
		if v := a.enumChain(c, e, fieldValue); len(v) > 0 {
			return v
		}
		call := ast.Narrow[ast.MethodCall](e)
		name := lower(f.Identifier(call.Name()))
		switch {
		case identityChain[name]:
			return a.strings(c, call.Object())
		case name == methodKeys:
			return a.keys(c, call.Object())
		case name == methodMerge:
			return append(a.strings(c, call.Object()), a.strings(c, f.Arg(call.Args(), 0, token.TextNone))...)
		case f.IsThis(call.Object()) && c.hasClass:
			return a.methodValues(c, f.Identifier(call.Name()), a.strings)
		}
	}
	return a.scalars(c, e)
}

func (a *analysis) keys(c ctx, e ast.Expr) []string {
	if e.IsNil() {
		return nil
	}
	f := c.file
	switch e.Kind() {
	case ast.KindArray:
		var out []string
		for _, item := range ast.Narrow[ast.Array](e).Items().All() {
			if item.Unpack() {
				out = append(out, a.keys(c, item.Value())...)
				continue
			}
			out = append(out, a.scalars(c, item.Key())...)
		}
		return out
	case ast.KindVariable:
		if !c.local {
			return nil
		}
		b, _ := a.lookup(f.Text(e.Node()))
		return a.keysOf(b)
	case ast.KindClassConstFetch:
		fetch := ast.Narrow[ast.ClassConstFetch](e)
		owner, ok := a.classOf(c, fetch.Class())
		if !ok {
			return nil
		}
		name := f.Identifier(fetch.Name())
		at, value, ok := a.constant(owner, name)
		if !ok {
			return nil
		}
		return a.guarded(at.file.Path+guardKeys+name, func() []string { return a.keys(at, value) })
	case ast.KindPropertyFetch:
		fetch := ast.Narrow[ast.PropertyFetch](e)
		if !f.IsThis(fetch.Object()) {
			return nil
		}
		name := f.Identifier(fetch.Name())
		at, value, ok := a.property(c, name)
		if !ok {
			return nil
		}
		return a.guarded(at.file.Path+guardKeys+phpsrc.VariablePrefix+name, func() []string { return a.keys(at, value) })
	case ast.KindStaticPropertyFetch:
		fetch := ast.Narrow[ast.StaticPropertyFetch](e)
		owner, ok := a.classOf(c, fetch.Class())
		if !ok {
			return nil
		}
		name := strings.TrimPrefix(f.Text(fetch.Name().Node()), phpsrc.VariablePrefix)
		at, value, ok := a.property(owner, name)
		if !ok {
			return nil
		}
		return a.guarded(at.file.Path+guardKeys+phpsrc.VariablePrefix+name, func() []string { return a.keys(at, value) })
	case ast.KindCall:
		call := ast.Narrow[ast.Call](e)
		switch fn := f.Function(call); {
		case fn == fnArrayFlip:
			return a.strings(c, f.Arg(call.Args(), 0, paramArray))
		case fn == fnArrayMerge:
			var out []string
			for _, arg := range phpsrc.Args(call.Args()) {
				out = append(out, a.keys(c, arg.Value())...)
			}
			return out
		case identityChain[fn]:
			return a.keys(c, f.Arg(call.Args(), 0, token.TextNone))
		}
	case ast.KindStaticCall:
		call := ast.Narrow[ast.StaticCall](e)
		owner, ok := a.classOf(c, call.Class())
		if !ok {
			return nil
		}
		return a.methodValues(owner, f.Identifier(call.Name()), a.keys)
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](e)
		name := lower(f.Identifier(call.Name()))
		switch {
		case identityChain[name]:
			return a.keys(c, call.Object())
		case f.IsThis(call.Object()) && c.hasClass:
			return a.methodValues(c, f.Identifier(call.Name()), a.keys)
		}
	}
	return nil
}
