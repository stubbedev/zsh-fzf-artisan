package catalog

import (
	"encoding/xml"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/phpdoc"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	errPhpunit = "reading the test suites of %s: %w"
)

const (
	testMethodPrefix = "test"
	testTag          = "test"
	groupTag         = "group"
	testAttribute    = "test"
	groupAttribute   = "group"
	pestIt           = "it"
	pestTest         = "test"
	pestDescribe     = "describe"
	descriptionParam = "description"
)

type testScan struct{ tests, groups map[string]struct{} }

func (b *builder) testNamesAndGroups(dir string) ([]string, []string) {
	var paths []string
	project.WalkPHP(dir, func(path string) { paths = append(paths, path) })
	scans, err := phpsrc.InspectAll(paths,
		func() testScan { return testScan{map[string]struct{}{}, map[string]struct{}{}} },
		func(scan testScan, f *phpsrc.File) { scanTests(f, scan.tests, scan.groups) })
	b.note(err)
	tests, groups := map[string]struct{}{}, map[string]struct{}{}
	for _, scan := range scans {
		maps.Copy(tests, scan.tests)
		maps.Copy(groups, scan.groups)
	}
	return sorted(tests), sorted(groups)
}

func scanTests(f *phpsrc.File, tests, groups map[string]struct{}) {
	var doc phpdoc.Doc
	for d := range f.Tree.Docs() {
		doc.Parse(f.Src, d.Doc)
		for _, tag := range doc.Tags {
			if tag.Name.Text(f.Src) == groupTag && tag.Description.End > tag.Description.Start {
				groups[tag.Description.Text(f.Src)] = struct{}{}
			}
		}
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
			if (strings.HasPrefix(name, testMethodPrefix) && len(name) > len(testMethodPrefix)) ||
				hasAttribute(f, m.Attrs(), testAttribute) ||
				hasTag(f.Src, &doc, m.Doc(), testTag) {
				tests[name] = struct{}{}
			}
		case ast.KindCall:
			call := ast.Narrow[ast.Call](n)
			switch f.Function(call) {
			case pestIt, pestTest, pestDescribe:
				if desc, ok := f.String(f.Arg(call.Args(), 0, descriptionParam)); ok && desc != token.TextNone {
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
			if strings.EqualFold(lexer.LastSegment(f.Text(a.Name().Node())), short) {
				return true
			}
		}
	}
	return false
}

func groupAttributes(f *phpsrc.File, groups ast.Nodes[ast.AttributeGroup], out map[string]struct{}) {
	for _, g := range groups.All() {
		for _, a := range g.Attrs().All() {
			if !strings.EqualFold(lexer.LastSegment(f.Text(a.Name().Node())), groupAttribute) || a.Args().IsNil() {
				continue
			}
			for _, arg := range a.Args().Args().All() {
				if s, ok := f.String(arg.Value()); ok && s != token.TextNone {
					out[s] = struct{}{}
				}
			}
		}
	}
}

func hasTag(src string, doc *phpdoc.Doc, comment ast.Span, name string) bool {
	if comment.End <= comment.Start {
		return false
	}
	doc.Parse(src, comment)
	return slices.ContainsFunc(doc.Tags, func(t phpdoc.Tag) bool { return t.Name.Text(src) == name })
}

type phpunitConfig struct {
	Suites []struct {
		Name string `xml:"name,attr"`
	} `xml:"testsuites>testsuite"`
}

func (b *builder) testsuiteNames(dir string) []string {
	set := map[string]struct{}{}
	for _, name := range project.PhpunitConfigs {
		path := filepath.Join(dir, name)
		data, ok := b.read(path)
		if !ok {
			continue
		}
		var config phpunitConfig
		if err := xml.Unmarshal(data, &config); err != nil {
			b.note(fmt.Errorf(errPhpunit, path, err))
			continue
		}
		for _, suite := range config.Suites {
			if suite.Name != token.TextNone {
				set[suite.Name] = struct{}{}
			}
		}
	}
	return sorted(set)
}
