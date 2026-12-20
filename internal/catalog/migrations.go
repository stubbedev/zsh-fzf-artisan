package catalog

import (
	"maps"
	"os"
	"strings"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	schemaClass  = "Schema"
	createMethod = "create"
	tableParam   = "table"
)

func migrationPaths(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), phpsrc.Extension) {
			out = append(out, project.MigrationsDir+token.TextPathSeparator+e.Name())
		}
	}
	return out
}

func (b *builder) tableNames(dir string) []string {
	var paths []string
	project.WalkPHP(dir, func(path string) { paths = append(paths, path) })
	created := staticCallArgument(schemaClass, createMethod, tableParam)
	sets, err := phpsrc.InspectAll(paths,
		func() map[string]struct{} { return map[string]struct{}{} },
		func(set map[string]struct{}, f *phpsrc.File) { callStrings(f, created, set) })
	b.note(err)
	set := map[string]struct{}{}
	for _, s := range sets {
		maps.Copy(set, s)
	}
	return sorted(set)
}
