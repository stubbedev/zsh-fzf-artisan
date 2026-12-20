package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

func (s *session) values(autoloads []string) error {
	sources, err := s.loadSources()
	if err != nil {
		return err
	}
	ws, err := s.workspace()
	if err != nil {
		return err
	}
	start := s.e.cfg.Now()
	memo := s.openMemo(cache.SuffixValuesMemo, start, autoloads)
	out := extract.ExtractAll(ws.lib, sources, memo)
	if err := cache.WriteAtomic(s.cache.Path(cache.SuffixValuesMemo), memo.Encode()); err != nil {
		return err
	}
	s.snap.Values = out
	s.snap.ValuesAt = start.UnixNano()
	return nil
}

func (s *session) openMemo(suffix string, start time.Time, autoloads []string) *cache.Memo {
	memo, err := cache.OpenMemo(s.cache.Path(suffix), start, autoloads)
	s.warn(err)
	return memo
}

type built struct {
	data []byte
	memo []byte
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
	now, path := s.e.cfg.Now, s.cache.Path(cache.SuffixCatalogMemo)
	go func() {
		start := now()
		memo, memoErr := cache.OpenMemo(path, start, nil)
		c, err := catalog.Build(in, memo)
		done <- built{data: c.Encode(), memo: memo.Encode(), at: start, err: errors.Join(memoErr, err)}
	}()
	return done, nil
}

func (s *session) finishCatalog(done <-chan built) {
	b := <-done
	s.warn(b.err)
	s.warn(cache.WriteAtomic(s.cache.Path(cache.SuffixCatalogMemo), b.memo))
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
	s.snap = s.decode(data)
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
	autoloads, err := freshness.AutoloadSources(s.project, s.e.cfg.LookupEnv)
	s.warn(err)
	defsStale := s.defsStale(now)
	if defsStale {
		if err := s.fullDefs(now, autoloads); err != nil {
			return false, err
		}
	}
	want := s.runtimeWanted(now, defsStale, catalogStale)
	if want != 0 {
		collected := s.startRuntime(want)
		defer s.finishRuntime(want, collected)
	}
	valuesStale := defsStale || !s.snap.HasValues() || !s.valuesFresh(autoloads)
	if valuesStale {
		if err := s.values(autoloads); err != nil {
			return false, err
		}
	}
	return defsStale || valuesStale || catalogStale || want != 0, nil
}

func (s *session) runtimeWanted(now time.Time, defsStale, catalogStale bool) php.Want {
	if s.snap.Origin != snapshot.OriginPHP {
		return 0
	}
	var want php.Want
	if defsStale || !s.snap.HasRuntime() || s.snap.RuntimeAt < s.snap.DefsAt {
		want |= php.WantValues
	}
	if catalogStale || !s.snap.HasMigrations() || now.Sub(time.Unix(0, s.snap.MigrationsAt)) > migrationsTTL {
		want |= php.WantMigrations
	}
	return want
}

type collected struct {
	runtime php.Runtime
	at      time.Time
}

func (s *session) startRuntime(want php.Want) <-chan collected {
	done := make(chan collected, 1)
	runner, p, now := s.e.cfg.PHP, s.project, s.e.cfg.Now
	go func() {
		start := now()
		done <- collected{runtime: php.Collect(context.Background(), runner, p, want), at: start}
	}()
	return done
}

func (s *session) finishRuntime(want php.Want, done <-chan collected) {
	c := <-done
	if want&php.WantValues != 0 {
		s.snap.Runtime = c.runtime.Values
		s.snap.RuntimeAt = c.at.UnixNano()
	}
	if want&php.WantMigrations != 0 {
		s.snap.Migrations = c.runtime.Migrations
		s.snap.MigrationsAt = c.at.UnixNano()
	}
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

func (s *session) valuesFresh(autoloads []string) bool {
	fresh, err := cache.MemoFresh(s.cache.Path(cache.SuffixValuesMemo), autoloads)
	s.warn(err)
	return fresh
}

func (s *session) fullDefs(now time.Time, autoloads []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	listed := make(chan built, 1)
	runner, p := s.e.cfg.PHP, s.project
	go func() {
		out, err := php.List(ctx, runner, p)
		listed <- built{data: out, err: err}
	}()
	result, err := s.discoverChanged(now, autoloads)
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

func (s *session) discoverChanged(start time.Time, autoloads []string) (discover.Result, error) {
	ws, err := s.workspace()
	if err != nil {
		return discover.Result{}, err
	}
	memo := s.openMemo(cache.SuffixCommandsMemo, start, autoloads)
	result, err := discover.Discover(discover.Inputs{Project: s.project, Packages: ws.packages, Library: ws.lib, Memo: memo})
	s.warn(err)
	return result, cache.WriteAtomic(s.cache.Path(cache.SuffixCommandsMemo), memo.Encode())
}
