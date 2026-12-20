package catalog

import (
	"os"
	"strings"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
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
	set := map[string]struct{}{}
	for _, file := range memoized(b, memoTables, phpsrc.WalkTree(dir).Files(), createdTables) {
		for _, table := range file.facts {
			set[table] = struct{}{}
		}
	}
	return sorted(set)
}

var createdTables = factCodec[[]string]{
	scan: func(f *phpsrc.File, enc *cache.Encoder) {
		set := map[string]struct{}{}
		callStrings(f, staticCallArgument(schemaClass, createMethod, tableParam), set)
		enc.Strings(sorted(set))
	},
	read: (*cache.Decoder).Strings,
}
