package phpsrc

import (
	"fmt"
	"os"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/names"
	"github.com/stubbedev/php-parser-go/parser"
	"github.com/stubbedev/php-parser-go/token"
)

const (
	Extension = ".php"

	ClassKeyword   = "class"
	Constructor    = "__construct"
	VariablePrefix = "$"
	This           = VariablePrefix + "this"
	Self           = "self"
	Static         = "static"
	Parent         = "parent"

	namespaceSeparator = `\`

	errRead  = "reading %s: %w"
	errParse = "parsing %s: %w"
)

type File struct {
	Path    string
	Src     string
	Tree    *ast.File
	names   *names.Table
	methods map[string]map[string]ast.Method
}

func (f *File) Lookup(n ast.Node) (names.Resolved, bool) {
	if f.names == nil {
		f.names = names.Resolve(f.Tree, f.Src)
	}
	return f.names.Lookup(n.ID())
}

func Open(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf(errRead, path, err)
	}
	return Parse(path, string(data))
}

func Parse(path, src string) (*File, error) {
	tree, err := parser.Parse(src, token.Latest)
	if err != nil {
		return nil, fmt.Errorf(errParse, path, err)
	}
	return &File{Path: path, Src: src, Tree: tree}, nil
}

func (f *File) Close() error { return f.Tree.Close() }

func Inspect(path string, use func(*File)) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf(errRead, path, err)
	}
	src := string(data)
	if err := parser.Inspect(src, token.Latest, func(tree *ast.File) {
		use(&File{Path: path, Src: src, Tree: tree})
	}); err != nil {
		return fmt.Errorf(errParse, path, err)
	}
	return nil
}

func (f *File) Text(n ast.Node) string { return n.Span().Text(f.Src) }

func (f *File) String(e ast.Expr) (string, bool) {
	if e.IsNil() {
		return "", false
	}
	return ast.StringValue(e, f.Src)
}

func (f *File) Scalar(e ast.Expr) (string, bool) {
	if s, ok := f.String(e); ok {
		return s, true
	}
	lit, ok := ast.As[ast.Literal](e)
	if !ok || lit.Token() != token.IntegerLiteral {
		return "", false
	}
	return f.Text(lit.Node()), true
}

func (f *File) Identifier(e ast.Expr) string {
	id, ok := ast.As[ast.IdentifierExpr](e)
	if !ok {
		return ""
	}
	return f.Text(id.Node())
}

func (f *File) Variable(e ast.Expr) string {
	v, ok := ast.As[ast.Variable](e)
	if !ok {
		return ""
	}
	return f.Text(v.Node())
}

func (f *File) IsThis(e ast.Expr) bool { return f.Variable(e) == This }

func (f *File) Function(call ast.Call) string {
	fetch, ok := ast.As[ast.ConstFetch](call.Callee())
	if !ok {
		return ""
	}
	return strings.ToLower(lastSegment(f.Text(fetch.Name().Node())))
}

func (f *File) Class(e ast.Expr) string {
	fetch, ok := ast.As[ast.ConstFetch](e)
	if !ok {
		return ""
	}
	name := fetch.Name()
	if r, ok := f.Lookup(name.Node()); ok {
		return r.Name
	}
	return strings.ToLower(f.Text(name.Node()))
}

func (f *File) Declared(id ast.Identifier) string {
	if r, ok := f.Lookup(id.Node()); ok {
		return r.Name
	}
	return f.Text(id.Node())
}

func (f *File) Resolved(n ast.Name) string {
	if n.IsNil() {
		return ""
	}
	if r, ok := f.Lookup(n.Node()); ok {
		return r.Name
	}
	return lexer.TrimLeadingSeparator(f.Text(n.Node()))
}

func ShortName(fqn string) string { return lastSegment(fqn) }

func lastSegment(name string) string {
	if _, last, ok := strings.CutLast(name, namespaceSeparator); ok {
		return last
	}
	return name
}

func IsRelativeClass(name string) bool {
	return name == Self || name == Static || name == Parent
}

func Args(list ast.ArgList) []ast.Arg {
	if list.IsNil() {
		return nil
	}
	args := list.Args()
	out := make([]ast.Arg, 0, args.Len())
	for _, a := range args.All() {
		out = append(out, a)
	}
	return out
}

func (f *File) Arg(list ast.ArgList, position int, name string) ast.Expr {
	if list.IsNil() {
		return ast.Expr{}
	}
	positional := 0
	for _, a := range list.Args().All() {
		if !a.Name().IsNil() {
			if f.Text(a.Name().Node()) == name {
				return a.Value()
			}
			continue
		}
		if a.Unpack() {
			return ast.Expr{}
		}
		if positional == position {
			return a.Value()
		}
		positional++
	}
	return ast.Expr{}
}
