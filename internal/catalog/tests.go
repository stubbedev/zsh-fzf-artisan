package catalog

import (
	"encoding/xml"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/phpkit/ast"
	"github.com/stubbedev/phpkit/lexer"
	"github.com/stubbedev/phpkit/phpdoc"
	"github.com/stubbedev/phpkit/token"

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
	pestUses         = "uses"
	pestPest         = "pest"
	pestGroup        = "group"
	pestIn           = "in"
	descriptionParam = "description"
	nounTest         = "test"
	nounTests        = "tests"
	nounFile         = "file"
	nounFiles        = "files"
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

type scopedGroups struct {
	groups  []string
	targets []string
}

func (s scopedGroups) covers(group, path string) bool {
	return slices.Contains(s.groups, group) && slices.ContainsFunc(s.targets, func(target string) bool { return within(target, path) })
}

func within(target, path string) bool {
	for p := path; ; p = filepath.Dir(p) {
		if ok, err := filepath.Match(target, p); err == nil && ok {
			return true
		}
		if filepath.Dir(p) == p {
			return false
		}
	}
}

type testFacts struct {
	names     []string
	groups    []groupCount
	pestTests int
	carried   map[string]int
	scoped    []scopedGroups
}

var testCodec = factCodec[testFacts]{scan: scanTests, read: readTests}

func scanTests(f *phpsrc.File, enc *cache.Encoder) {
	t := testFile{f: f, groups: map[string]int{}, carried: map[string]int{}}
	t.scan()
	slices.Sort(t.names)
	enc.Strings(slices.Compact(t.names))
	encodeCounts(enc, t.groups)
	enc.Int(t.pestTests)
	encodeCounts(enc, t.carried)
	enc.Int(len(t.scoped))
	for _, s := range t.scoped {
		enc.Strings(s.groups)
		enc.Strings(s.targets)
	}
}

func encodeCounts(enc *cache.Encoder, counts map[string]int) {
	keys := slices.Sorted(maps.Keys(counts))
	enc.Int(len(keys))
	for _, k := range keys {
		enc.String(k)
		enc.Int(counts[k])
	}
}

func decodeCounts(dec *cache.Decoder) []groupCount {
	out := make([]groupCount, dec.Len())
	for i := range out {
		out[i] = groupCount{dec.String(), dec.Int()}
	}
	return out
}

func readTests(dec *cache.Decoder) testFacts {
	facts := testFacts{names: dec.Strings(), groups: decodeCounts(dec), pestTests: dec.Int(), carried: map[string]int{}}
	for _, c := range decodeCounts(dec) {
		facts.carried[c.group] = c.tests
	}
	facts.scoped = make([]scopedGroups, dec.Len())
	for i := range facts.scoped {
		facts.scoped[i] = scopedGroups{groups: dec.Strings(), targets: dec.Strings()}
	}
	return facts
}

func (b *builder) testNamesAndGroups(p project.Project) ([]complete.Candidate, []complete.Candidate) {
	var declared []declaredTest
	var scoped []scopedGroups
	counts := map[string]int{}
	files := memoized(b, memoTests, b.walker.Tree(p.Path(project.TestsDir)).Files(), testCodec)
	for _, file := range files {
		rel := relative(p.Dir, file.path)
		for _, name := range file.facts.names {
			declared = append(declared, declaredTest{name, rel})
		}
		for _, g := range file.facts.groups {
			counts[g.group] += g.tests
		}
		scoped = append(scoped, file.facts.scoped...)
	}
	var scopedNames []string
	for _, s := range scoped {
		scopedNames = union(scopedNames, s.groups)
	}
	for _, g := range scopedNames {
		n := counts[g]
		for _, file := range files {
			if slices.ContainsFunc(scoped, func(s scopedGroups) bool { return s.covers(g, file.path) }) {
				n += file.facts.pestTests - file.facts.carried[g]
			}
		}
		counts[g] = n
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
			description = counted(n, nounFile, nounFiles)
		}
		tests = append(tests, complete.Candidate{Value: first.name, Description: description})
		declared = declared[n:]
	}
	groups := make([]complete.Candidate, 0, len(counts))
	for _, group := range slices.Sorted(maps.Keys(counts)) {
		c := complete.Candidate{Value: group}
		if n := counts[group]; n > 0 {
			c.Description = counted(n, nounTest, nounTests)
		}
		groups = append(groups, c)
	}
	return tests, groups
}

type testFile struct {
	f          *phpsrc.File
	doc        phpdoc.Doc
	names      []string
	groups     map[string]int
	pestTests  int
	carried    map[string]int
	fileGroups []string
	scoped     []scopedGroups
}

func (t *testFile) scan() {
	t.walk(t.f.Tree.Program().Node(), nil)
	for d := range t.f.Tree.Docs() {
		t.tagGroups(t.tags(d.Doc))
	}
	for _, g := range t.fileGroups {
		t.groups[g] += t.pestTests - t.carried[g]
		t.carried[g] = t.pestTests
	}
}

func (t *testFile) walk(n ast.Node, inherited []string) {
	ast.Walk(n, func(n ast.Node) bool {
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
		case ast.KindCall, ast.KindMethodCall:
			return !t.pest(n, inherited)
		}
		return true
	})
}

func (t *testFile) pest(n ast.Node, inherited []string) bool {
	root, chained, ok := chainRoot(n)
	if !ok {
		return false
	}
	var groups, targets []string
	for _, m := range chained {
		switch strings.ToLower(t.f.Identifier(m.Name())) {
		case pestGroup:
			groups = union(groups, t.stringArgs(m.Args()))
		case pestIn:
			for _, target := range t.stringArgs(m.Args()) {
				targets = append(targets, filepath.Join(filepath.Dir(t.f.Path), filepath.FromSlash(target)))
			}
		}
	}
	switch t.f.Function(root) {
	case pestIt, pestTest:
		if len(phpsrc.Args(root.Args())) == 0 {
			return false
		}
		t.declare(root)
		t.pestTests++
		for _, g := range union(inherited, groups) {
			t.groups[g]++
			t.carried[g]++
		}
	case pestDescribe:
		t.declare(root)
		t.walk(root.Args().Node(), union(inherited, groups))
	case pestUses, pestPest:
		if len(targets) == 0 {
			t.fileGroups = union(t.fileGroups, groups)
		} else {
			t.scoped = append(t.scoped, scopedGroups{groups, targets})
		}
	default:
		return false
	}
	for _, g := range groups {
		t.register(g)
	}
	return true
}

func chainRoot(n ast.Node) (ast.Call, []ast.MethodCall, bool) {
	var chained []ast.MethodCall
	for {
		switch n.Kind() {
		case ast.KindMethodCall:
			m := ast.Narrow[ast.MethodCall](n)
			chained = append(chained, m)
			n = m.Object().Node()
		case ast.KindCall:
			return ast.Narrow[ast.Call](n), chained, true
		default:
			return ast.Call{}, nil, false
		}
	}
}

func (t *testFile) declare(call ast.Call) {
	if desc, ok := t.f.String(t.f.Arg(call.Args(), 0, descriptionParam)); ok && desc != token.TextNone {
		t.names = append(t.names, desc)
	}
}

func (t *testFile) stringArgs(list ast.ArgList) []string {
	var out []string
	for _, a := range phpsrc.Args(list) {
		if s, ok := t.f.String(a.Value()); ok && s != token.TextNone {
			out = append(out, s)
		}
	}
	return out
}

func union(a, b []string) []string {
	out := slices.Clone(a)
	for _, s := range b {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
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
		for _, g := range union(inherited, own) {
			t.groups[g]++
		}
	}
}

func (t *testFile) isTest(name string, attrs ast.Nodes[ast.AttributeGroup], tags []phpdoc.Tag) bool {
	return (strings.HasPrefix(name, testMethodPrefix) && len(name) > len(testMethodPrefix)) ||
		hasAttribute(t.f, attrs, testAttribute) ||
		slices.ContainsFunc(tags, func(tag phpdoc.Tag) bool { return tag.Name.Text(t.f.Src) == testTag })
}

func (t *testFile) tagGroups(tags []phpdoc.Tag) []string {
	var out []string
	for _, tag := range tags {
		if tag.Name.Text(t.f.Src) == groupTag && tag.Description.End > tag.Description.Start {
			out = t.group(out, tag.Description.Text(t.f.Src))
		}
	}
	return out
}

func (t *testFile) groupsOf(attrs ast.Nodes[ast.AttributeGroup], tags []phpdoc.Tag) []string {
	out := t.tagGroups(tags)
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

func (t *testFile) register(group string) {
	if _, known := t.groups[group]; !known {
		t.groups[group] = 0
	}
}

func (t *testFile) group(groups []string, group string) []string {
	t.register(group)
	return union(groups, []string{group})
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
