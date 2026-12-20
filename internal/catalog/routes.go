package catalog

import (
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	routeGet               = "get"
	routePost              = "post"
	routePut               = "put"
	routePatch             = "patch"
	routeDelete            = "delete"
	routeOptions           = "options"
	routeAny               = "any"
	routeView              = "view"
	routeRedirect          = "redirect"
	routePermanentRedirect = "permanentredirect"
	routeResource          = "resource"
	routeAPIResource       = "apiresource"
	routeSingleton         = "singleton"
	routeAPISingleton      = "apisingleton"
	routeMatch             = "match"
	routeName              = "name"
	routeAs                = "as"
	routeGroup             = "group"
	routePrefix            = "prefix"
	nameParam              = "name"
	prefixParam            = "prefix"
	routesParam            = "routes"
	uriParam               = "uri"
	uriSeparator           = "/"
	routeNameSeparator     = "."
	routeMatchURI          = 1
	methodsParam           = "methods"
	methodAny              = "ANY"
	methodSeparator        = string(rune(token.CharVerticalBar))
)

var routeVerbs = map[string][]string{
	routeGet: {methodGet}, routePost: {methodPost}, routePut: {methodPut}, routePatch: {methodPatch},
	routeDelete: {methodDelete}, routeOptions: {methodOptions}, routeAny: {methodAny}, routeView: {methodGet},
	routeRedirect: {methodAny}, routePermanentRedirect: {methodAny}, routeResource: nil, routeAPIResource: nil,
	routeSingleton: nil, routeAPISingleton: nil,
}

type route struct {
	name    string
	methods []string
	uri     string
	hasURI  bool
}

type routeScan struct {
	f      *phpsrc.File
	routes *[]route
}

func (r routeScan) stmt(n ast.Node, namePrefix, uriPrefix string) {
	switch n.Kind() {
	case ast.KindExprStmt:
		r.chain(ast.Narrow[ast.ExprStmt](n).Expr(), namePrefix, uriPrefix)
	case ast.KindBlock:
		for _, s := range ast.Narrow[ast.Block](n).Stmts().All() {
			r.stmt(s.Node(), namePrefix, uriPrefix)
		}
	}
}

type link struct {
	method string
	args   ast.ArgList
}

func (r routeScan) links(e ast.Expr) []link {
	var out []link
	for {
		switch e.Kind() {
		case ast.KindMethodCall:
			c := ast.Narrow[ast.MethodCall](e)
			out = append(out, link{strings.ToLower(r.f.Identifier(c.Name())), c.Args()})
			e = c.Object()
			continue
		case ast.KindStaticCall:
			c := ast.Narrow[ast.StaticCall](e)
			out = append(out, link{strings.ToLower(r.f.Identifier(c.Name())), c.Args()})
		}
		return out
	}
}

func (r routeScan) chain(e ast.Expr, namePrefix, uriPrefix string) {
	var name, prefix, uri string
	var methods []string
	hasName, hasURI := false, false
	var group ast.Expr
	for _, l := range r.links(e) {
		switch l.method {
		case routeName, routeAs:
			if s, ok := r.f.String(r.f.Arg(l.args, 0, nameParam)); ok {
				name, hasName = s, true
			}
		case routePrefix:
			prefix, _ = r.f.String(r.f.Arg(l.args, 0, prefixParam))
		case routeGroup:
			group = r.f.Arg(l.args, 0, routesParam)
		case routeMatch:
			uri, hasURI = r.f.String(r.f.Arg(l.args, routeMatchURI, uriParam))
			methods = r.matched(r.f.Arg(l.args, 0, methodsParam))
		default:
			if verbMethods, ok := routeVerbs[l.method]; ok {
				uri, hasURI = r.f.String(r.f.Arg(l.args, 0, uriParam))
				methods = verbMethods
			}
		}
	}
	if !group.IsNil() {
		if c, ok := ast.As[ast.Closure](group); ok {
			nextURI := joinURI(uriPrefix, prefix)
			for _, s := range c.Body().Stmts().All() {
				r.stmt(s.Node(), namePrefix+name, nextURI)
			}
		}
		return
	}
	if !hasName && !hasURI {
		return
	}
	rt := route{methods: withHead(methods), hasURI: hasURI}
	if hasName {
		rt.name = namePrefix + name
	}
	if hasURI {
		rt.uri = joinURI(uriPrefix, uri)
	}
	*r.routes = append(*r.routes, rt)
}

func (r routeScan) matched(e ast.Expr) []string {
	arr, ok := ast.As[ast.Array](e)
	if !ok {
		return nil
	}
	var out []string
	for _, it := range arr.Items().All() {
		if s, ok := r.f.String(it.Value()); ok {
			out = append(out, strings.ToUpper(s))
		}
	}
	return out
}

func withHead(methods []string) []string {
	if !slices.Contains(methods, methodGet) || slices.Contains(methods, methodHead) {
		return methods
	}
	return append(slices.Clip(methods), methodHead)
}

func (rt route) describe() string {
	methods := strings.Join(rt.methods, methodSeparator)
	if !rt.hasURI {
		return methods
	}
	uri := rt.uri
	if uri == token.TextNone {
		uri = uriSeparator
	}
	if methods == token.TextNone {
		return uri
	}
	return methods + textSpace + uri
}

func (b *builder) routes(dir, consoleRoutes string) ([]complete.Candidate, []complete.Candidate) {
	var routes []route
	project.WalkPHP(dir, func(path string) {
		if path == consoleRoutes {
			return
		}
		b.parse(path, func(f *phpsrc.File) {
			r := routeScan{f: f, routes: &routes}
			for s := range f.Tree.Program().TopLevel() {
				r.stmt(s.Node(), token.TextNone, token.TextNone)
			}
		})
	})
	names := map[string]string{}
	uris := grouped{}
	for _, rt := range routes {
		if _, seen := names[rt.name]; !seen && !strings.HasSuffix(rt.name, routeNameSeparator) {
			names[rt.name] = rt.describe()
		}
		uris.add(rt.uri, rt.name)
	}
	return candidates(names), candidates(uris.joined())
}

func joinURI(prefix, uri string) string {
	prefix = strings.Trim(prefix, uriSeparator)
	uri = strings.Trim(uri, uriSeparator)
	switch {
	case prefix == token.TextNone:
		return uri
	case uri == token.TextNone:
		return prefix
	}
	return prefix + uriSeparator + uri
}
