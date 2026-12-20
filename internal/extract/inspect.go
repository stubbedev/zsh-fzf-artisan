package extract

import (
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

const (
	fnArraySearch    = "array_search"
	fnArrayKeyExists = "array_key_exists"
	fnKeyExists      = "key_exists"
	fnImplode        = "implode"
	fnSelect         = "select"
	fnMultiselect    = "multiselect"
	fnSuggest        = "suggest"

	methodFrom     = "from"
	methodTryFrom  = "tryfrom"
	methodContains = "contains"
	methodHas      = "has"
	methodGet      = "get"
	methodExists   = "exists"
	methodIn       = "in"
	methodEnum     = "enum"

	methodChoice            = "choice"
	methodAnticipate        = "anticipate"
	methodAskWithCompletion = "askwithcompletion"

	methodMustSuggestOption   = "mustsuggestoptionvaluesfor"
	methodMustSuggestArgument = "mustsuggestargumentvaluesfor"
	methodSuggestValues       = "suggestvalues"
	methodSuggestValue        = "suggestvalue"

	classArr             = "Arr"
	classRule            = "Rule"
	classIn              = "In"
	classEnum            = "Enum"
	inputOptionSuggest   = 5
	inputArgSuggest      = 4
	paramSuggestedValues = "suggestedValues"
	paramOptions         = "options"
	promptOptionsIndex   = 1
	ruleSeparator        = "|"
	ruleListSeparator    = ","
	ruleInPrefix         = "in:"
	choiceMethodChoices  = "choices"
)

var promptMethods = map[string]bool{methodChoice: true, methodAnticipate: true, methodAskWithCompletion: true}

var promptFunctions = map[string]bool{fnSelect: true, fnMultiselect: true, fnSuggest: true}

func isEquality(op token.Kind) bool {
	return op == token.IsEqual || op == token.IsNotEqual || op == token.IsIdentical || op == token.IsNotIdentical
}

func (a *analysis) emit(r console.Ref, values []string) {
	a.out.Add(r, values...)
}

func (a *analysis) inspect(n ast.Node) {
	f := a.file
	here := a.here()
	switch n.Kind() {
	case ast.KindBinary:
		b := ast.Narrow[ast.Binary](n)
		switch {
		case isEquality(b.Op()):
			if r, ok := a.ref(b.Left()); ok {
				a.emit(r, a.scalars(here, b.Right()))
			} else if r, ok := a.ref(b.Right()); ok {
				a.emit(r, a.scalars(here, b.Left()))
			}
		case b.Op() == token.Coalesce:
			if r, ok := a.ref(b.Left()); ok {
				a.emit(r, a.promptValues(here, b.Right()))
			}
		}
	case ast.KindTernary:
		t := ast.Narrow[ast.Ternary](n)
		if t.Then().IsNil() {
			if r, ok := a.ref(t.Cond()); ok {
				a.emit(r, a.promptValues(here, t.Else()))
			}
		}
	case ast.KindCall:
		call := ast.Narrow[ast.Call](n)
		switch f.Function(call) {
		case phpsrc.FnInArray, fnArraySearch:
			if r, ok := a.ref(f.Arg(call.Args(), 0, phpsrc.ParamNeedle)); ok {
				a.emit(r, a.strings(here, f.Arg(call.Args(), 1, phpsrc.ParamHaystack)))
			}
		case fnArrayKeyExists, fnKeyExists:
			if r, ok := a.ref(f.Arg(call.Args(), 0, paramKey)); ok {
				a.emit(r, a.keys(here, f.Arg(call.Args(), 1, paramArray)))
			}
		}
	case ast.KindStaticCall:
		a.inspectStaticCall(here, ast.Narrow[ast.StaticCall](n))
	case ast.KindMethodCall:
		a.inspectMethodCall(here, ast.Narrow[ast.MethodCall](n))
	case ast.KindNew:
		a.inspectNew(here, ast.Narrow[ast.New](n))
	case ast.KindArrayDimFetch:
		dim := ast.Narrow[ast.ArrayDimFetch](n)
		if r, ok := a.ref(dim.Dim()); ok {
			a.emit(r, a.keys(here, dim.Array()))
		}
	case ast.KindMatch:
		m := ast.Narrow[ast.Match](n)
		if r, ok := a.ref(m.Subject()); ok {
			for _, arm := range m.Arms().All() {
				for _, cond := range arm.Conds().All() {
					a.emit(r, a.scalars(here, cond))
				}
			}
		}
	case ast.KindSwitch:
		s := ast.Narrow[ast.Switch](n)
		if r, ok := a.ref(s.Subject()); ok {
			for _, c := range s.Cases().All() {
				a.emit(r, a.scalars(here, c.Cond()))
			}
		}
	case ast.KindIf:
		a.inspectSuggest(here, ast.Narrow[ast.If](n))
	case ast.KindArray:
		for _, item := range ast.Narrow[ast.Array](n).Items().All() {
			field, ok := f.String(item.Key())
			if !ok || field == token.TextNone {
				continue
			}
			values := a.ruleValues(here, item.Value())
			a.emit(console.Ref{Kind: console.KindArgument, Name: field}, values)
			a.emit(console.Ref{Kind: console.KindOption, Name: field}, values)
		}
	}
}

func (a *analysis) inspectStaticCall(c ctx, call ast.StaticCall) {
	f := c.file
	method := lower(f.Identifier(call.Name()))
	switch {
	case method == methodFrom || method == methodTryFrom:
		r, ok := a.ref(f.Arg(call.Args(), 0, paramValue))
		if !ok {
			return
		}
		if enum, ok := a.classOf(c, call.Class()); ok {
			a.emit(r, a.enumValues(enum, fieldValue))
		}
	case lexer.LastSegment(f.Class(call.Class())) == classArr && (method == methodGet || method == methodHas || method == methodExists):
		if r, ok := a.ref(f.Arg(call.Args(), 1, paramKey)); ok {
			a.emit(r, a.keys(c, f.Arg(call.Args(), 0, paramArray)))
		}
	}
}

func (a *analysis) inspectMethodCall(c ctx, call ast.MethodCall) {
	f := c.file
	switch lower(f.Identifier(call.Name())) {
	case methodContains:
		if r, ok := a.ref(f.Arg(call.Args(), 0, paramKey)); ok {
			a.emit(r, a.strings(c, call.Object()))
		}
	case methodHas, methodGet:
		if r, ok := a.ref(f.Arg(call.Args(), 0, paramKey)); ok {
			a.emit(r, a.keys(c, call.Object()))
		}
	case console.MethodAddOption:
		a.suggested(c, console.KindOption, call.Args(), inputOptionSuggest)
	case console.MethodAddArgument:
		a.suggested(c, console.KindArgument, call.Args(), inputArgSuggest)
	}
}

func (a *analysis) inspectNew(c ctx, n ast.New) {
	switch lexer.LastSegment(c.file.Class(n.Class())) {
	case console.ClassInputOption:
		a.suggested(c, console.KindOption, n.Args(), inputOptionSuggest)
	case console.ClassInputArgument:
		a.suggested(c, console.KindArgument, n.Args(), inputArgSuggest)
	}
}

func (a *analysis) suggested(c ctx, kind console.Kind, args ast.ArgList, at int) {
	name, ok := c.file.String(c.file.Arg(args, 0, paramName))
	if !ok || name == token.TextNone {
		return
	}
	a.emit(console.Ref{Kind: kind, Name: name}, a.strings(c, c.file.Arg(args, at, paramSuggestedValues)))
}

func (a *analysis) inspectSuggest(c ctx, stmt ast.If) {
	call, ok := ast.As[ast.MethodCall](stmt.Cond())
	if !ok {
		return
	}
	var kind console.Kind
	switch lower(c.file.Identifier(call.Name())) {
	case methodMustSuggestOption:
		kind = console.KindOption
	case methodMustSuggestArgument:
		kind = console.KindArgument
	default:
		return
	}
	name, ok := c.file.String(c.file.Arg(call.Args(), 0, paramName))
	if !ok {
		return
	}
	r := console.Ref{Kind: kind, Name: name}
	ast.Walk(stmt.Then().Node(), func(n ast.Node) bool {
		s, ok := ast.As[ast.MethodCall](n)
		if !ok {
			return true
		}
		switch lower(c.file.Identifier(s.Name())) {
		case methodSuggestValues:
			a.emit(r, a.strings(c, c.file.Arg(s.Args(), 0, paramValues)))
		case methodSuggestValue:
			a.emit(r, a.scalars(c, c.file.Arg(s.Args(), 0, paramValue)))
		}
		return true
	})
}

func (a *analysis) promptValues(c ctx, e ast.Expr) []string {
	f := c.file
	switch e.Kind() {
	case ast.KindMethodCall:
		call := ast.Narrow[ast.MethodCall](e)
		if promptMethods[lower(f.Identifier(call.Name()))] {
			return a.promptOptions(c, f.Arg(call.Args(), promptOptionsIndex, choiceMethodChoices))
		}
	case ast.KindCall:
		call := ast.Narrow[ast.Call](e)
		if promptFunctions[f.Function(call)] {
			return a.promptOptions(c, f.Arg(call.Args(), promptOptionsIndex, paramOptions))
		}
	}
	return nil
}

func (a *analysis) promptOptions(c ctx, e ast.Expr) []string {
	arr, ok := ast.As[ast.Array](e)
	if !ok {
		return a.strings(c, e)
	}
	var out []string
	for _, item := range arr.Items().All() {
		if !item.Key().IsNil() {
			out = append(out, a.scalars(c, item.Key())...)
			continue
		}
		out = append(out, a.scalars(c, item.Value())...)
	}
	return out
}

func (a *analysis) promptForMissing(body ast.Block) {
	here := a.here()
	for _, ret := range phpsrc.Returns(body.Node()) {
		arr, ok := ast.As[ast.Array](ret)
		if !ok {
			continue
		}
		for _, item := range arr.Items().All() {
			name, ok := a.file.String(item.Key())
			if !ok {
				continue
			}
			r := console.Ref{Kind: console.KindArgument, Name: name}
			switch v := item.Value(); v.Kind() {
			case ast.KindArrowFunction:
				a.emit(r, a.promptValues(here, ast.Narrow[ast.ArrowFunction](v).Body()))
			case ast.KindClosure:
				for _, e := range phpsrc.Returns(ast.Narrow[ast.Closure](v).Body().Node()) {
					a.emit(r, a.promptValues(here, e))
				}
			}
		}
	}
}

func (a *analysis) ruleValues(c ctx, e ast.Expr) []string {
	f := c.file
	if s, ok := f.String(e); ok {
		return parseInRule(s)
	}
	switch e.Kind() {
	case ast.KindArray:
		var out []string
		for _, item := range ast.Narrow[ast.Array](e).Items().All() {
			out = append(out, a.ruleValues(c, item.Value())...)
		}
		return out
	case ast.KindStaticCall:
		call := ast.Narrow[ast.StaticCall](e)
		if lexer.LastSegment(f.Class(call.Class())) != classRule {
			return nil
		}
		switch lower(f.Identifier(call.Name())) {
		case methodIn:
			var out []string
			for _, arg := range phpsrc.Args(call.Args()) {
				out = append(out, a.strings(c, arg.Value())...)
			}
			return out
		case methodEnum:
			return a.enumOfClassArg(c, f.Arg(call.Args(), 0, paramType))
		}
	case ast.KindNew:
		n := ast.Narrow[ast.New](e)
		switch lexer.LastSegment(f.Class(n.Class())) {
		case classIn:
			return a.strings(c, f.Arg(n.Args(), 0, paramValues))
		case classEnum:
			return a.enumOfClassArg(c, f.Arg(n.Args(), 0, paramType))
		}
	case ast.KindBinary:
		b := ast.Narrow[ast.Binary](e)
		prefix, ok := f.String(b.Left())
		call, isCall := ast.As[ast.Call](b.Right())
		if !ok || !isCall || !strings.HasSuffix(prefix, ruleInPrefix) || f.Function(call) != fnImplode {
			return nil
		}
		return a.strings(c, f.Arg(call.Args(), 1, paramArray))
	}
	return nil
}

func (a *analysis) enumOfClassArg(c ctx, e ast.Expr) []string {
	fetch, ok := ast.As[ast.ClassConstFetch](e)
	if !ok || c.file.Identifier(fetch.Name()) != phpsrc.ClassKeyword {
		return nil
	}
	enum, ok := a.classOf(c, fetch.Class())
	if !ok {
		return nil
	}
	return a.enumValues(enum, fieldValue)
}

func parseInRule(rule string) []string {
	for segment := range strings.SplitSeq(rule, ruleSeparator) {
		list, ok := strings.CutPrefix(segment, ruleInPrefix)
		if !ok {
			continue
		}
		var out []string
		for v := range strings.SplitSeq(list, ruleListSeparator) {
			if v = strings.TrimSpace(v); v != token.TextNone {
				out = append(out, v)
			}
		}
		return out
	}
	return nil
}
