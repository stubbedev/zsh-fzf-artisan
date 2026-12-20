package catalog

import (
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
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
)

var routeVerbs = map[string]bool{
	routeGet: true, routePost: true, routePut: true, routePatch: true, routeDelete: true, routeOptions: true, routeAny: true,
	routeView: true, routeRedirect: true, routePermanentRedirect: true, routeResource: true, routeAPIResource: true,
	routeSingleton: true, routeAPISingleton: true,
}

type routeScan struct {
	f     *phpsrc.File
	names map[string]struct{}
	uris  map[string]struct{}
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
	hasName, hasURI := false, false
	var group ast.Expr
	for _, l := range r.links(e) {
		switch {
		case l.method == routeName || l.method == routeAs:
			if s, ok := r.f.String(r.f.Arg(l.args, 0, nameParam)); ok {
				name, hasName = s, true
			}
		case l.method == routePrefix:
			prefix, _ = r.f.String(r.f.Arg(l.args, 0, prefixParam))
		case l.method == routeGroup:
			group = r.f.Arg(l.args, 0, routesParam)
		case l.method == routeMatch:
			uri, hasURI = r.f.String(r.f.Arg(l.args, routeMatchURI, uriParam))
		case routeVerbs[l.method]:
			uri, hasURI = r.f.String(r.f.Arg(l.args, 0, uriParam))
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
	if hasName && namePrefix+name != token.TextNone {
		r.names[namePrefix+name] = struct{}{}
	}
	if hasURI {
		r.uris[joinURI(uriPrefix, uri)] = struct{}{}
	}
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
