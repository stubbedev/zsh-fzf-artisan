package engine

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	errUnknownCommand = "unknown command %q"

	EnvNative = "ARTISAN_COMP_NATIVE"
	EnvMatch  = "_ARTISAN_COMP_MATCH"
	EnvWord   = "_ARTISAN_COMP_WORD"

	doctorVersion     = "artisan-comp %s\n"
	doctorPHP         = "php:          %s (%s)%s\n"
	doctorRuntime     = "runtime:      %s, %d values\n"
	doctorMigrations  = "migrations:   %s, %d statuses\n"
	doctorProblem     = "  warning: %s\n"
	doctorNative      = "native:       %s\n"
	doctorCacheDir    = "cache dir:    %s\n"
	doctorNoProject   = "project:      NOT FOUND (%v)\n"
	doctorWarnings    = "warnings:     %v\n"
	doctorArtisan     = "artisan:      %s\n"
	doctorCacheKey    = "cache key:    %s\n"
	doctorDefinitions = "definitions:  %s, %d commands, from %s\n"
	doctorValues      = "values:       %s, %d extracted\n"
	doctorCatalog     = "catalog:      %s\n"
	doctorCatalogTag  = "  %s: %d\n"
	doctorRefreshed   = "refreshed:    %s\n"

	phpMissing     = "  MISSING: "
	nativeDisabled = "disabled"
	nativeEnabled  = "enabled (" + EnvNative + ")"
	ageMissing     = "missing"
	ageSuffix      = " old"
	refreshNever   = "never"
	refreshSuffix  = " ago"
)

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
	cmd, ok := s.command(name)
	if !ok {
		return errors.Join(fmt.Errorf(errUnknownCommand, name), s.closeWarnings())
	}
	if _, err := w.Write(complete.Describe(&cmd, console.DecodeOptions(s.snap.Globals))); err != nil {
		return errors.Join(err, s.closeWarnings())
	}
	s.flushWarnings()
	return nil
}

type DoctorInfo struct {
	PHP    func(project.Project) (php.Resolved, error)
	Native bool
}

func (e *Engine) Doctor(cwd string, info DoctorInfo, w io.Writer) {
	fmt.Fprintf(w, doctorVersion, e.cfg.Version)
	native := nativeDisabled
	if info.Native {
		native = nativeEnabled
	}
	fmt.Fprintf(w, doctorNative, native)
	fmt.Fprintf(w, doctorCacheDir, e.cfg.Cache)
	s, err := e.open(cwd)
	if err != nil {
		fmt.Fprintf(w, doctorNoProject, err)
		return
	}
	defer func() {
		if err := s.closeWarnings(); err != nil {
			fmt.Fprintf(w, doctorWarnings, err)
		}
	}()
	fmt.Fprintf(w, doctorArtisan, s.project.Artisan)
	resolved, err := info.PHP(s.project)
	missing := token.TextNone
	if err != nil {
		missing = phpMissing + err.Error()
	}
	fmt.Fprintf(w, doctorPHP, resolved.Exec, resolved.Source, missing)
	fmt.Fprintf(w, doctorCacheKey, s.cache.Key)
	now := e.cfg.Now()
	age := func(at int64) string {
		if at == 0 {
			return ageMissing
		}
		return now.Sub(time.Unix(0, at)).Truncate(time.Second).String() + ageSuffix
	}
	snap := &s.snap
	fmt.Fprintf(w, doctorDefinitions, age(snap.DefsAt), len(console.Decode(snap.Defs)), snap.Origin)
	fmt.Fprintf(w, doctorValues, age(snap.ValuesAt), extract.Count(snap.Values))
	fmt.Fprintf(w, doctorCatalog, age(snap.CatalogAt))
	counts := catalog.Counts(snap.Catalog)
	for _, tag := range slices.Sorted(maps.Keys(counts)) {
		fmt.Fprintf(w, doctorCatalogTag, tag, counts[tag])
	}
	fmt.Fprintf(w, doctorRuntime, age(snap.RuntimeAt), php.Count(snap.Runtime))
	problems(w, snap.Runtime)
	fmt.Fprintf(w, doctorMigrations, age(snap.MigrationsAt), php.Count(snap.Migrations))
	problems(w, snap.Migrations)
	refresh := refreshNever
	if t, ok := cache.ModTime(s.cache.Path(cache.SuffixRefresh)); ok {
		refresh = now.Sub(t).Truncate(time.Second).String() + refreshSuffix
	}
	fmt.Fprintf(w, doctorRefreshed, refresh)
}

func problems(w io.Writer, section []byte) {
	for _, p := range php.Problems(section) {
		fmt.Fprintf(w, doctorProblem, p)
	}
}
