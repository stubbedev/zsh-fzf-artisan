package catalog

import (
	"strings"

	"github.com/stubbedev/php-parser-go/ast"

	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

var routeVerbs = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true, "delete": true, "options": true, "any": true,
	"view": true, "redirect": true, "permanentredirect": true, "resource": true, "apiresource": true,
	"singleton": true, "apisingleton": true,
}

const (
	routeMatch    = "match"
	routeName     = "name"
	routeAs       = "as"
	routeGroup    = "group"
	routePrefix   = "prefix"
	uriSeparator  = "/"
	routeMatchURI = 1
)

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
			if s, ok := r.f.String(r.f.Arg(l.args, 0, "name")); ok {
				name, hasName = s, true
			}
		case l.method == routePrefix:
			prefix, _ = r.f.String(r.f.Arg(l.args, 0, "prefix"))
		case l.method == routeGroup:
			group = r.f.Arg(l.args, 0, "routes")
		case l.method == routeMatch:
			uri, hasURI = r.f.String(r.f.Arg(l.args, routeMatchURI, "uri"))
		case routeVerbs[l.method]:
			uri, hasURI = r.f.String(r.f.Arg(l.args, 0, "uri"))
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
	if hasName && namePrefix+name != "" {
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
	case prefix == "":
		return uri
	case uri == "":
		return prefix
	}
	return prefix + uriSeparator + uri
}
