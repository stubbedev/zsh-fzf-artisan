package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

func (s *session) values() error {
	sources, err := s.loadSources()
	if err != nil {
		return err
	}
	ws, err := s.workspace()
	if err != nil {
		return err
	}
	start := s.e.cfg.Now()
	lib := ws.lib
	lib.ResetDeps()
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []byte
	for _, name := range names {
		out = extract.Extract(lib, sources[name]).AppendEncoded(out, name)
	}
	if err := cache.WriteAtomic(s.cache.Path(cache.SuffixDeps), freshness.Stamp(lib.Deps())); err != nil {
		return err
	}
	s.snap.Values = out
	s.snap.ValuesAt = start.UnixNano()
	return nil
}

type built struct {
	data []byte
	at   time.Time
	err  error
}

func (s *session) startCatalog() (<-chan built, error) {
	ws, err := s.workspace()
	if err != nil {
		return nil, err
	}
	done := make(chan built, 1)
	in := catalog.Inputs{Project: s.project, Packages: ws.packages, Locator: ws.autoload}
	now := s.e.cfg.Now
	go func() {
		start := now()
		c, err := catalog.Build(in)
		done <- built{data: c.Encode(), at: start, err: err}
	}()
	return done, nil
}

func (s *session) finishCatalog(done <-chan built) {
	b := <-done
	s.warn(b.err)
	s.snap.Catalog = b.data
	s.snap.CatalogAt = b.at.UnixNano()
}

func (e *Engine) Refresh(cwd string) error { return e.refresh(cwd, waitLock) }

func (e *Engine) RefreshIfIdle(cwd string) error { return e.refresh(cwd, tryLock) }

func (e *Engine) refresh(cwd string, acquire acquire) error {
	s, err := e.open(cwd)
	if err != nil {
		return err
	}
	if err := e.cfg.Cache.Ensure(); err != nil {
		return errors.Join(err, s.closeWarnings())
	}
	unlock, held, err := acquire(s.cache.Path(cache.SuffixLock))
	if err != nil || !held {
		return errors.Join(err, s.closeWarnings())
	}
	err = s.refreshLocked()
	return errors.Join(err, unlock(), e.cfg.Cache.Prune(e.cfg.Now()), s.closeWarnings())
}

func (s *session) refreshLocked() error {
	if err := s.reopen(); err != nil {
		return err
	}
	changed, err := s.refresh()
	if err != nil || !changed {
		return err
	}
	return s.save()
}

func (s *session) reopen() error {
	data, err := os.ReadFile(s.cache.Path(cache.SuffixSnapshot))
	if errors.Is(err, fs.ErrNotExist) {
		s.snap = snapshot.Snapshot{}
		return nil
	}
	if err != nil {
		return fmt.Errorf(errLoad, s.cache.Path(cache.SuffixSnapshot), err)
	}
	snap, err := snapshot.Decode(data)
	if err != nil {
		s.warn(fmt.Errorf(errLoad, s.cache.Path(cache.SuffixSnapshot), err))
	}
	s.snap = snap
	return nil
}

func (s *session) refresh() (bool, error) {
	now := s.e.cfg.Now()
	catalogNewest, err := freshness.CatalogSources(s.project, s.e.cfg.LookupEnv)
	s.warn(err)
	catalogStale := !s.snap.HasCatalog() || catalogNewest.UnixNano() > s.snap.CatalogAt
	var catalogDone <-chan built
	if catalogStale {
		done, err := s.startCatalog()
		if err != nil {
			return false, err
		}
		catalogDone = done
		defer s.finishCatalog(catalogDone)
	}
	defsStale := s.defsStale(now)
	if defsStale {
		if err := s.fullDefs(now); err != nil {
			return false, err
		}
	}
	valuesStale := defsStale || !s.snap.HasValues() || s.depsChanged()
	if valuesStale {
		if err := s.values(); err != nil {
			return false, err
		}
	}
	return defsStale || valuesStale || catalogStale, nil
}

func (s *session) defsStale(now time.Time) bool {
	switch {
	case !s.snap.HasDefs(), s.snap.Origin == snapshot.OriginProvisional:
		return true
	case s.snap.Origin == snapshot.OriginStatic && now.Sub(time.Unix(0, s.snap.DefsAt)) > staticRetry:
		return true
	}
	newest, err := freshness.CommandSources(s.project, s.e.cfg.LookupEnv)
	s.warn(err)
	return newest.UnixNano() > s.snap.DefsAt
}

func (s *session) depsChanged() bool {
	data, err := os.ReadFile(s.cache.Path(cache.SuffixDeps))
	return err != nil || freshness.Changed(data)
}

func (s *session) fullDefs(now time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	listed := make(chan built, 1)
	runner, p := s.e.cfg.PHP, s.project
	go func() {
		out, err := php.List(ctx, runner, p)
		listed <- built{data: out, err: err}
	}()
	result, err := s.discover()
	if err != nil {
		return err
	}
	if err := s.saveSources(result.Sources); err != nil {
		return err
	}
	list := <-listed
	if list.err == nil {
		commands, err := console.DecodeList(list.data)
		if err == nil && len(commands) > 0 {
			s.setDefs(commands, snapshot.OriginPHP, now)
			return nil
		}
		list.err = err
	}
	s.warn(list.err)
	s.setDefs(result.Commands, snapshot.OriginStatic, now)
	return nil
}
