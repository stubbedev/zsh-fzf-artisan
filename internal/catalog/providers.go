package catalog

import (
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	serviceProvider = "ServiceProvider.php"
	publishesMethod = "publishes"
	groupsParam     = "groups"
)

type providerScan struct {
	providers map[string]string
	tags      grouped
}

func (b *builder) providersAndTags(in Inputs) ([]complete.Candidate, []complete.Candidate) {
	appDir := in.Project.Path(project.ProvidersDir)
	var paths []string
	project.WalkPHP(appDir, func(path string) { paths = append(paths, path) })
	providers := map[string]string{}
	for _, p := range in.Packages {
		for _, provider := range p.Providers {
			providers[lexer.TrimLeadingSeparator(provider)] = p.Name
			if path := in.Locator.Locate(provider); path != token.TextNone {
				paths = append(paths, path)
			}
		}
		if p.Name == autoload.FrameworkPackage {
			project.WalkPHP(p.Dir, func(path string) {
				if strings.HasSuffix(path, serviceProvider) {
					paths = append(paths, path)
				}
			})
		}
	}
	slices.Sort(paths)
	scans, err := phpsrc.InspectAll(slices.Compact(paths),
		func() providerScan { return providerScan{map[string]string{}, grouped{}} },
		func(scan providerScan, f *phpsrc.File) {
			classes := f.ClassLikes()
			if strings.HasPrefix(f.Path, appDir) {
				for _, c := range classes {
					scan.providers[c.Name] = relative(in.Project.Dir, f.Path)
				}
			}
			if len(classes) > 0 {
				publishTags(f, classes[0].Name, scan.tags)
			}
		})
	b.note(err)
	publishers := grouped{}
	for _, scan := range scans {
		maps.Copy(providers, scan.providers)
		for tag, classes := range scan.tags {
			for class := range classes {
				publishers.add(tag, class)
			}
		}
	}
	return candidates(providers), candidates(publishers.joined())
}

func publishTags(f *phpsrc.File, provider string, out grouped) {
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
			out.add(s, provider)
		}
		if arr, ok := ast.As[ast.Array](groups); ok {
			for _, it := range arr.Items().All() {
				if s, ok := f.String(it.Value()); ok {
					out.add(s, provider)
				}
			}
		}
		return true
	})
}
