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

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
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
	nounTest         = "test"
	nounFile         = "file"
)

type declaredTest struct {
	name string
	file string
}

func compareDeclared(a, b declaredTest) int {
	if c := strings.Compare(a.name, b.name); c != 0 {
		return c
	}
	return strings.Compare(a.file, b.file)
}

type groupCount struct {
	group string
	tests int
}

type testFacts struct {
	names  []string
	groups []groupCount
}

var testCodec = factCodec[testFacts]{scan: scanTests, read: readTests}

func scanTests(f *phpsrc.File, enc *cache.Encoder) {
	t := testFile{f: f, groups: map[string]int{}}
	t.scan()
	slices.Sort(t.names)
	enc.Strings(slices.Compact(t.names))
	groups := slices.Sorted(maps.Keys(t.groups))
	enc.Int(len(groups))
	for _, g := range groups {
		enc.String(g)
		enc.Int(t.groups[g])
	}
}

func readTests(dec *cache.Decoder) testFacts {
	facts := testFacts{names: dec.Strings()}
	n := dec.Len()
	facts.groups = make([]groupCount, n)
	for i := range n {
		facts.groups[i] = groupCount{dec.String(), dec.Int()}
	}
	return facts
}

func (b *builder) testNamesAndGroups(p project.Project) ([]complete.Candidate, []complete.Candidate) {
	var declared []declaredTest
	counts := map[string]int{}
	for _, file := range memoized(b, memoTests, phpsrc.WalkTree(p.Path(project.TestsDir)).Files(), testCodec) {
		rel := relative(p.Dir, file.path)
		for _, name := range file.facts.names {
			declared = append(declared, declaredTest{name, rel})
		}
		for _, g := range file.facts.groups {
			counts[g.group] += g.tests
		}
	}
	slices.SortFunc(declared, compareDeclared)
	var tests []complete.Candidate
	for len(declared) > 0 {
		first := declared[0]
		n := 1
		for n < len(declared) && declared[n].name == first.name {
			n++
		}
		description := first.file
		if n > 1 {
			description = counted(n, nounFile)
		}
		tests = append(tests, complete.Candidate{Value: first.name, Description: description})
		declared = declared[n:]
	}
	groups := make([]complete.Candidate, 0, len(counts))
	for _, group := range slices.Sorted(maps.Keys(counts)) {
		c := complete.Candidate{Value: group}
		if n := counts[group]; n > 0 {
			c.Description = counted(n, nounTest)
		}
		groups = append(groups, c)
	}
	return tests, groups
}

type testFile struct {
	f      *phpsrc.File
	doc    phpdoc.Doc
	names  []string
	groups map[string]int
}

func (t *testFile) scan() {
	ast.Walk(t.f.Tree.Program().Node(), func(n ast.Node) bool {
		switch n.Kind() {
		case ast.KindClassDecl:
			c := ast.Narrow[ast.ClassDecl](n)
			if !c.Name().IsNil() {
				t.names = append(t.names, t.f.Text(c.Name().Node()))
			}
			t.members(c.Members(), t.groupsOf(c.Attrs(), t.tags(c.Doc())))
		case ast.KindTraitDecl:
			c := ast.Narrow[ast.TraitDecl](n)
			t.members(c.Members(), t.groupsOf(c.Attrs(), t.tags(c.Doc())))
		case ast.KindCall:
			call := ast.Narrow[ast.Call](n)
			switch t.f.Function(call) {
			case pestIt, pestTest, pestDescribe:
				if desc, ok := t.f.String(t.f.Arg(call.Args(), 0, descriptionParam)); ok && desc != token.TextNone {
					t.names = append(t.names, desc)
				}
			}
		}
		return true
	})
}

func (t *testFile) members(members ast.Nodes[ast.Member], inherited []string) {
	for _, member := range members.All() {
		m, ok := ast.As[ast.Method](member)
		if !ok {
			continue
		}
		tags := t.tags(m.Doc())
		own := t.groupsOf(m.Attrs(), tags)
		name := t.f.Text(m.Name().Node())
		if !t.isTest(name, m.Attrs(), tags) {
			continue
		}
		t.names = append(t.names, name)
		for _, g := range inherited {
			t.groups[g]++
		}
		for _, g := range own {
			if !slices.Contains(inherited, g) {
				t.groups[g]++
			}
		}
	}
}

func (t *testFile) isTest(name string, attrs ast.Nodes[ast.AttributeGroup], tags []phpdoc.Tag) bool {
	return (strings.HasPrefix(name, testMethodPrefix) && len(name) > len(testMethodPrefix)) ||
		hasAttribute(t.f, attrs, testAttribute) ||
		slices.ContainsFunc(tags, func(tag phpdoc.Tag) bool { return tag.Name.Text(t.f.Src) == testTag })
}

func (t *testFile) groupsOf(attrs ast.Nodes[ast.AttributeGroup], tags []phpdoc.Tag) []string {
	var out []string
	for _, tag := range tags {
		if tag.Name.Text(t.f.Src) == groupTag && tag.Description.End > tag.Description.Start {
			out = t.group(out, tag.Description.Text(t.f.Src))
		}
	}
	for i := range attrs.Len() {
		group := attrs.At(i).Attrs()
		for j := range group.Len() {
			a := group.At(j)
			if !strings.EqualFold(lexer.LastSegment(t.f.Text(a.Name().Node())), groupAttribute) || a.Args().IsNil() {
				continue
			}
			args := a.Args().Args()
			for k := range args.Len() {
				if s, ok := t.f.String(args.At(k).Value()); ok && s != token.TextNone {
					out = t.group(out, s)
				}
			}
		}
	}
	return out
}

func (t *testFile) group(groups []string, group string) []string {
	if _, known := t.groups[group]; !known {
		t.groups[group] = 0
	}
	if slices.Contains(groups, group) {
		return groups
	}
	return append(groups, group)
}

func (t *testFile) tags(comment ast.Span) []phpdoc.Tag {
	if comment.End <= comment.Start {
		return nil
	}
	t.doc.Parse(t.f.Src, comment)
	return t.doc.Tags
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
