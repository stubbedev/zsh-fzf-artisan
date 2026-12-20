package catalog

import (
	"errors"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
)

const NumSets = numSets

func Tag(s Set) string { return s.tag() }

func TableNamer(in Inputs) (func(class string) string, bool, error) {
	b := &builder{memo: &cache.Memo{}, walker: in.Walker}
	p, ok := b.pluralizer(in)
	return p.table, ok, errors.Join(b.errs...)
}
