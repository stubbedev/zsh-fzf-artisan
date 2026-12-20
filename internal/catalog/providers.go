package catalog

import (
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	serviceProvider = "ServiceProvider.php"
	publishesMethod = "publishes"
	groupsParam     = "groups"
)

type providerFacts struct {
	classes []string
	tags    []string
}

var providerCodec = factCodec[providerFacts]{scan: scanProvider, read: readProvider}

func scanProvider(f *phpsrc.File, enc *cache.Encoder) {
	classes := f.ClassLikes()
	names := make([]string, len(classes))
	for i, c := range classes {
		names[i] = c.Name
	}
	enc.Strings(names)
	tags := map[string]struct{}{}
	publishTags(f, tags)
	enc.Strings(sorted(tags))
}

func readProvider(dec *cache.Decoder) providerFacts {
	return providerFacts{classes: dec.Strings(), tags: dec.Strings()}
}

func (b *builder) providersAndTags(in Inputs) ([]complete.Candidate, []complete.Candidate) {
	appDir := in.Project.Path(project.ProvidersDir)
	files := phpsrc.WalkTree(appDir).Files()
	providers := map[string]string{}
	for _, p := range in.Packages {
		for _, provider := range p.Providers {
			providers[lexer.TrimLeadingSeparator(provider)] = p.Name
			if path := in.Locator.Locate(provider); path != token.TextNone {
				files = append(files, cache.Dep{Path: path, Stamp: cache.StampOf(path)})
			}
		}
		if p.Name == autoload.FrameworkPackage {
			for _, f := range phpsrc.WalkTree(p.Dir).Files() {
				if strings.HasSuffix(f.Path, serviceProvider) {
					files = append(files, f)
				}
			}
		}
	}
	slices.SortFunc(files, func(a, b cache.Dep) int { return strings.Compare(a.Path, b.Path) })
	files = slices.CompactFunc(files, func(a, b cache.Dep) bool { return a.Path == b.Path })
	publishers := grouped{}
	for _, file := range memoized(b, memoProviders, files, providerCodec) {
		if strings.HasPrefix(file.path, appDir) {
			for _, class := range file.facts.classes {
				providers[class] = relative(in.Project.Dir, file.path)
			}
		}
		if len(file.facts.classes) == 0 {
			continue
		}
		for _, tag := range file.facts.tags {
			publishers.add(tag, file.facts.classes[0])
		}
	}
	return candidates(providers), candidates(publishers.joined())
}

func publishTags(f *phpsrc.File, out map[string]struct{}) {
	ast.Walk(f.Tree.Program().Node(), func(n ast.Node) bool {
		call, ok := ast.As[ast.MethodCall](n)
		if !ok {
			return true
		}
		name := strings.ToLower(f.Identifier(call.Name()))
		if !strings.HasPrefix(name, publishesMethod) {
			return true
		}
		groups := f.Arg(call.Args(), 1, groupsParam)
		if s, ok := f.String(groups); ok {
			out[s] = struct{}{}
		}
		if arr, ok := ast.As[ast.Array](groups); ok {
			for _, it := range arr.Items().All() {
				if s, ok := f.String(it.Value()); ok {
					out[s] = struct{}{}
				}
			}
		}
		return true
	})
}
