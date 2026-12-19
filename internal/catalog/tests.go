package catalog

import (
	"strings"

	"github.com/stubbedev/php-parser-go/ast"

	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	testMethodPrefix = "test"
	testTag          = "@test"
	groupTag         = "@group"
	testAttribute    = "test"
	groupAttribute   = "group"
	pestIt           = "it"
	pestTest         = "test"
	pestDescribe     = "describe"
)

func (b *builder) testNamesAndGroups(dir string) ([]string, []string) {
	tests := map[string]struct{}{}
	groups := map[string]struct{}{}
	project.WalkPHP(dir, func(path string) {
		b.parse(path, func(f *phpsrc.File) { scanTests(f, tests, groups) })
	})
	return sorted(tests), sorted(groups)
}

func scanTests(f *phpsrc.File, tests, groups map[string]struct{}) {
	for d := range f.Tree.Docs() {
		groupTags(d.Doc.Text(f.Src), groups)
	}
	ast.Walk(f.Tree.Program().Node(), func(n ast.Node) bool {
		switch n.Kind() {
		case ast.KindClassDecl:
			c := ast.Narrow[ast.ClassDecl](n)
			if !c.Name().IsNil() {
				tests[f.Text(c.Name().Node())] = struct{}{}
			}
			groupAttributes(f, c.Attrs(), groups)
		case ast.KindMethod:
			m := ast.Narrow[ast.Method](n)
			groupAttributes(f, m.Attrs(), groups)
			name := f.Text(m.Name().Node())
			doc := m.Doc()
			if (strings.HasPrefix(name, testMethodPrefix) && len(name) > len(testMethodPrefix)) ||
				hasAttribute(f, m.Attrs(), testAttribute) ||
				(doc.End > doc.Start && hasTestTag(doc.Text(f.Src))) {
				tests[name] = struct{}{}
			}
		case ast.KindCall:
			call := ast.Narrow[ast.Call](n)
			switch f.Function(call) {
			case pestIt, pestTest, pestDescribe:
				if desc, ok := f.String(f.Arg(call.Args(), 0, "description")); ok && desc != "" {
					tests[desc] = struct{}{}
				}
			}
		}
		return true
	})
}

func hasAttribute(f *phpsrc.File, groups ast.Nodes[ast.AttributeGroup], short string) bool {
	for _, g := range groups.All() {
		for _, a := range g.Attrs().All() {
			if strings.EqualFold(phpsrc.ShortName(f.Text(a.Name().Node())), short) {
				return true
			}
		}
	}
	return false
}

func groupAttributes(f *phpsrc.File, groups ast.Nodes[ast.AttributeGroup], out map[string]struct{}) {
	for _, g := range groups.All() {
		for _, a := range g.Attrs().All() {
			if !strings.EqualFold(phpsrc.ShortName(f.Text(a.Name().Node())), groupAttribute) || a.Args().IsNil() {
				continue
			}
			for _, arg := range a.Args().Args().All() {
				if s, ok := f.String(arg.Value()); ok && s != "" {
					out[s] = struct{}{}
				}
			}
		}
	}
}

func hasTestTag(doc string) bool {
	for {
		i := strings.Index(doc, testTag)
		if i < 0 {
			return false
		}
		doc = doc[i+len(testTag):]
		if doc == "" || doc[0] == ' ' || doc[0] == '\t' || doc[0] == '\n' || doc[0] == '\r' || doc[0] == '*' || doc[0] == '}' {
			return true
		}
	}
}

func groupTags(doc string, out map[string]struct{}) {
	for {
		i := strings.Index(doc, groupTag)
		if i < 0 {
			return
		}
		doc = doc[i+len(groupTag):]
		if doc == "" || (doc[0] != ' ' && doc[0] != '\t') {
			continue
		}
		rest := strings.TrimLeft(doc, " \t")
		end := strings.IndexAny(rest, " \t\r\n*}")
		if end < 0 {
			end = len(rest)
		}
		if end > 0 {
			out[rest[:end]] = struct{}{}
		}
	}
}
