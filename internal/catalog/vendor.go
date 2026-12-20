package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	completionScripts = "Resources"
	completionPrefix  = "completion."
	descriptorHelper  = "Helper/DescriptorHelper.php"
	registerMethod    = "register"
	formatParam       = "format"
)

func frameworkConfigs(packages []autoload.Package) []string {
	for _, p := range packages {
		if p.Name != autoload.FrameworkPackage {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(p.Dir, project.ConfigDir))
		if err != nil {
			return nil
		}
		var out []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), phpsrc.Extension) {
				out = append(out, strings.TrimSuffix(e.Name(), phpsrc.Extension))
			}
		}
		return out
	}
	return nil
}

func completionShells(packages []autoload.Package) []string {
	for _, p := range packages {
		if p.Name != autoload.ConsolePackage {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(p.Dir, completionScripts))
		if err != nil {
			return nil
		}
		var out []string
		for _, e := range entries {
			if shell, ok := strings.CutPrefix(e.Name(), completionPrefix); ok && !e.IsDir() {
				out = append(out, shell)
			}
		}
		return out
	}
	return nil
}

func (b *builder) descriptorFormats(packages []autoload.Package) []string {
	i := slices.IndexFunc(packages, func(p autoload.Package) bool { return p.Name == autoload.ConsolePackage })
	if i < 0 {
		return nil
	}
	set := map[string]struct{}{}
	b.parse(filepath.Join(packages[i].Dir, descriptorHelper), func(f *phpsrc.File) {
		callStrings(f, methodCallArgument(registerMethod, formatParam), set)
	})
	return sorted(set)
}
