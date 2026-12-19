package engine

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
)

const errUnknownCommand = "unknown command %q"

func (e *Engine) Describe(cwd, name string, w io.Writer) error {
	s, err := e.open(cwd)
	if err != nil {
		return err
	}
	if !s.snap.HasDefs() {
		if err := s.staticDefs(); err != nil {
			return errors.Join(err, s.closeWarnings())
		}
	}
	cmd, ok := console.Lookup(s.snap.Defs, name)
	if !ok {
		return errors.Join(fmt.Errorf(errUnknownCommand, name), s.closeWarnings())
	}
	if _, err := w.Write(complete.Describe(&cmd)); err != nil {
		return errors.Join(err, s.closeWarnings())
	}
	s.flushWarnings()
	return nil
}

type DoctorInfo struct {
	PHP    string
	PHPOK  bool
	Native bool
}

func (e *Engine) Doctor(cwd string, info DoctorInfo, w io.Writer) {
	fmt.Fprintf(w, "artisan-comp %s\n", e.cfg.Version)
	missing := ""
	if !info.PHPOK {
		missing = "  (MISSING)"
	}
	fmt.Fprintf(w, "php:          %s%s\n", info.PHP, missing)
	native := "disabled"
	if info.Native {
		native = "enabled (ARTISAN_COMP_NATIVE)"
	}
	fmt.Fprintf(w, "native:       %s\n", native)
	fmt.Fprintf(w, "cache dir:    %s\n", e.cfg.Cache)
	s, err := e.open(cwd)
	if err != nil {
		fmt.Fprintf(w, "project:      NOT FOUND (%v)\n", err)
		return
	}
	defer func() {
		if err := s.closeWarnings(); err != nil {
			fmt.Fprintf(w, "warnings:     %v\n", err)
		}
	}()
	fmt.Fprintf(w, "artisan:      %s\n", s.project.Artisan)
	fmt.Fprintf(w, "cache key:    %s\n", s.cache.Key)
	now := e.cfg.Now()
	age := func(at int64) string {
		if at == 0 {
			return "missing"
		}
		return now.Sub(time.Unix(0, at)).Truncate(time.Second).String() + " old"
	}
	snap := &s.snap
	fmt.Fprintf(w, "definitions:  %s, %d commands, from %s\n", age(snap.DefsAt), len(console.Decode(snap.Defs)), snap.Origin)
	fmt.Fprintf(w, "values:       %s, %d extracted\n", age(snap.ValuesAt), extract.Count(snap.Values))
	fmt.Fprintf(w, "catalog:      %s\n", age(snap.CatalogAt))
	counts := catalog.Counts(snap.Catalog)
	for _, tag := range slices.Sorted(maps.Keys(counts)) {
		fmt.Fprintf(w, "  %s: %d\n", tag, counts[tag])
	}
	refresh := "never"
	if t, ok := cache.ModTime(s.cache.Path(cache.SuffixRefresh)); ok {
		refresh = now.Sub(t).Truncate(time.Second).String() + " ago"
	}
	fmt.Fprintf(w, "refreshed:    %s\n", refresh)
}
