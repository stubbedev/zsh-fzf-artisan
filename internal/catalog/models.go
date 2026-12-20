package catalog

import (
	"maps"
	"slices"

	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const tableProperty = "table"

type modelClass struct {
	extends  string
	table    string
	concrete bool
}

func (b *builder) models(p project.Project) []complete.Candidate {
	var paths []string
	project.WalkPHP(p.Path(project.ModelsDir), func(path string) { paths = append(paths, path) })
	scans, err := phpsrc.InspectAll(paths,
		func() map[string]modelClass { return map[string]modelClass{} },
		func(classes map[string]modelClass, f *phpsrc.File) {
			for _, c := range f.ClassLikes() {
				if c.Enum {
					continue
				}
				m := modelClass{extends: c.Extends, concrete: !c.Abstract}
				if table, ok := f.Property(c, tableProperty); ok {
					m.table, _ = f.String(table)
				}
				classes[c.Name] = m
			}
		})
	b.note(err)
	classes := map[string]modelClass{}
	for _, scan := range scans {
		maps.Copy(classes, scan)
	}
	tables := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(classes)) {
		short := lexer.LastSegment(name)
		if _, seen := tables[short]; classes[name].concrete && !seen {
			tables[short] = tableFor(classes, name)
		}
	}
	return candidates(tables)
}

func tableFor(classes map[string]modelClass, name string) string {
	class := name
	for range len(classes) {
		c, ok := classes[class]
		if !ok {
			break
		}
		if c.table != token.TextNone {
			return c.table
		}
		class = c.extends
	}
	return tableOf(lexer.LastSegment(name))
}
