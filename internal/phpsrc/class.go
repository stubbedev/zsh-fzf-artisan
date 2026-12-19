package phpsrc

import (
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"
)

type ClassLike struct {
	Name     string
	Extends  string
	Abstract bool
	Enum     bool
	Attrs    ast.Nodes[ast.AttributeGroup]
	Members  ast.Nodes[ast.Member]
}

func (f *File) ClassLikes() []ClassLike {
	var out []ClassLike
	for s := range f.Tree.Program().TopLevel() {
		if c, ok := f.classLike(s.Node()); ok {
			out = append(out, c)
		}
	}
	return out
}

func (f *File) classLike(n ast.Node) (ClassLike, bool) {
	switch n.Kind() {
	case ast.KindClassDecl:
		c := ast.Narrow[ast.ClassDecl](n)
		if c.Name().IsNil() {
			return ClassLike{}, false
		}
		abstract := false
		for _, m := range c.Modifiers().All() {
			abstract = abstract || m.Token() == token.Abstract
		}
		return ClassLike{Name: f.Declared(c.Name()), Extends: f.Resolved(c.Extends()), Abstract: abstract, Attrs: c.Attrs(), Members: c.Members()}, true
	case ast.KindInterfaceDecl:
		c := ast.Narrow[ast.InterfaceDecl](n)
		return ClassLike{Name: f.Declared(c.Name()), Abstract: true, Attrs: c.Attrs(), Members: c.Members()}, true
	case ast.KindTraitDecl:
		c := ast.Narrow[ast.TraitDecl](n)
		return ClassLike{Name: f.Declared(c.Name()), Abstract: true, Attrs: c.Attrs(), Members: c.Members()}, true
	case ast.KindEnumDecl:
		c := ast.Narrow[ast.EnumDecl](n)
		return ClassLike{Name: f.Declared(c.Name()), Enum: true, Attrs: c.Attrs(), Members: c.Members()}, true
	}
	return ClassLike{}, false
}

func (f *File) Find(fqn string) (ClassLike, bool) {
	fqn = strings.TrimPrefix(fqn, namespaceSeparator)
	for _, c := range f.ClassLikes() {
		if strings.EqualFold(c.Name, fqn) {
			return c, true
		}
	}
	return ClassLike{}, false
}

func (f *File) Constants(c ClassLike) map[string]ast.Expr {
	out := map[string]ast.Expr{}
	for _, m := range c.Members.All() {
		cc, ok := ast.As[ast.ClassConst](m)
		if !ok {
			continue
		}
		for _, item := range cc.Items().All() {
			out[f.Text(item.Name().Node())] = item.Value()
		}
	}
	return out
}

func (f *File) Property(c ClassLike, name string) (ast.Expr, bool) {
	want := VariablePrefix + name
	for _, m := range c.Members.All() {
		p, ok := ast.As[ast.Property](m)
		if !ok {
			continue
		}
		for _, item := range p.Items().All() {
			if f.Text(item.Var().Node()) == want {
				return item.Default(), !item.Default().IsNil()
			}
		}
	}
	return ast.Expr{}, false
}

func (f *File) Method(c ClassLike, name string) (ast.Method, bool) {
	for _, m := range c.Members.All() {
		method, ok := ast.As[ast.Method](m)
		if ok && strings.EqualFold(f.Text(method.Name().Node()), name) {
			return method, true
		}
	}
	return ast.Method{}, false
}

type EnumCase struct {
	Name   string
	Value  string
	Backed bool
}

func (f *File) EnumCases(c ClassLike) []EnumCase {
	var out []EnumCase
	for _, m := range c.Members.All() {
		ec, ok := ast.As[ast.EnumCase](m)
		if !ok {
			continue
		}
		value, backed := f.Scalar(ec.Value())
		out = append(out, EnumCase{Name: f.Text(ec.Name().Node()), Value: value, Backed: backed})
	}
	return out
}

func (f *File) Attribute(groups ast.Nodes[ast.AttributeGroup], fqn string) (ast.Attribute, bool) {
	for _, g := range groups.All() {
		for _, a := range g.Attrs().All() {
			if strings.EqualFold(f.Resolved(a.Name()), fqn) {
				return a, true
			}
		}
	}
	return ast.Attribute{}, false
}

func Returns(body ast.Node) []ast.Expr {
	if body.IsNil() {
		return nil
	}
	var found []ast.Expr
	ast.Walk(body, func(n ast.Node) bool {
		switch n.Kind() {
		case ast.KindClosure, ast.KindArrowFunction, ast.KindClassDecl:
			return n.ID() == body.ID()
		case ast.KindReturn:
			if v := ast.Narrow[ast.Return](n).Value(); !v.IsNil() {
				found = append(found, v)
			}
			return false
		}
		return true
	})
	return found
}
