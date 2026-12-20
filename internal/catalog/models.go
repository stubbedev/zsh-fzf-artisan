package catalog

import (
	"maps"
	"slices"

	"github.com/stubbedev/phpkit/lexer"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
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

type namedModel struct {
	name string
	modelClass
}

var modelCodec = factCodec[[]namedModel]{scan: scanModels, read: readModels}

func scanModels(f *phpsrc.File, enc *cache.Encoder) {
	var models []namedModel
	for _, c := range f.ClassLikes() {
		if c.Enum {
			continue
		}
		m := namedModel{c.Name, modelClass{extends: c.Extends, concrete: !c.Abstract}}
		if table, ok := f.Property(c, tableProperty); ok {
			m.table, _ = f.String(table)
		}
		models = append(models, m)
	}
	enc.Int(len(models))
	for _, m := range models {
		enc.String(m.name)
		enc.String(m.extends)
		enc.String(m.table)
		enc.Bool(m.concrete)
	}
}

func readModels(dec *cache.Decoder) []namedModel {
	models := make([]namedModel, dec.Len())
	for i := range models {
		models[i] = namedModel{dec.String(), modelClass{extends: dec.String(), table: dec.String(), concrete: dec.Bool()}}
	}
	return models
}

func (b *builder) models(in Inputs) []complete.Candidate {
	classes := map[string]modelClass{}
	for _, file := range memoized(b, memoModels, b.walker.Tree(in.Project.Path(project.ModelsDir)).Files(), modelCodec) {
		for _, m := range file.facts {
			classes[m.name] = m.modelClass
		}
	}
	plurals, derives := b.pluralizer(in)
	tables := map[string]string{}
	for _, name := range slices.Sorted(maps.Keys(classes)) {
		short := lexer.LastSegment(name)
		if _, seen := tables[short]; !classes[name].concrete || seen {
			continue
		}
		table, declared := declaredTable(classes, name)
		if !declared && derives {
			table = plurals.table(short)
		}
		tables[short] = table
	}
	return candidates(tables)
}

func declaredTable(classes map[string]modelClass, name string) (string, bool) {
	class := name
	for range len(classes) {
		c, ok := classes[class]
		if !ok {
			break
		}
		if c.table != token.TextNone {
			return c.table, true
		}
		class = c.extends
	}
	return token.TextNone, false
}
