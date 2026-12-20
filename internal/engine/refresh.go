package engine

import (
	"context"
	"errors"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

func (s *session) values(memo *cache.Memo) error {
	sources, err := s.loadSources()
	if err != nil {
		return err
	}
	ws, err := s.workspace()
	if err != nil {
		return err
	}
	start := s.e.cfg.Now()
	out := extract.ExtractAll(ws.lib, sources, memo)
	if err := s.abortOnAutoload(); err != nil {
		return err
	}
	if err := s.write(cache.SuffixValuesMemo, memo.Encode()); err != nil {
		return err
	}
	s.snap.Values = out
	s.snap.ValuesAt = start.UnixNano()
	return nil
}

type built struct {
	data []byte
	memo []byte
	at   time.Time
	err  error
}

func (s *session) startCatalog(start time.Time) (<-chan built, error) {
	ws, err := s.workspace()
	if err != nil {
		return nil, err
	}
	done := make(chan built, 1)
	in := catalog.Inputs{Project: s.project, Packages: ws.packages, Locator: ws.autoload, Walker: s.walker()}
	path := s.cache.Path(cache.SuffixCatalogMemo)
	go func() {
		memo, memoErr := cache.OpenMemo(path, start, cache.Context{})
		c, err := catalog.Build(in, memo)
		done <- built{data: c.Encode(), memo: memo.Encode(), at: start, err: errors.Join(memoErr, err)}
	}()
	return done, nil
}

func (s *session) finishCatalog(done <-chan built) {
	b := <-done
	s.warn(b.err)
	if s.ws.autoload.Err() != nil {
		return
	}
	s.warn(s.write(cache.SuffixCatalogMemo, b.memo))
	s.snap.Catalog = b.data
	s.snap.CatalogAt = b.at.UnixNano()
}

func (e *Engine) Refresh(cwd string) error { return e.refresh(cwd, waitLock, complete.Request{}) }

func (e *Engine) RefreshIfIdle(cwd string, req complete.Request) error {
	return e.refresh(cwd, tryLock, req)
}

func (e *Engine) refresh(cwd string, acquire acquire, req complete.Request) error {
	s, err := e.session(cwd)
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
	err = s.refreshLocked(req)
	return errors.Join(err, unlock(), e.cfg.Cache.Prune(e.cfg.Now()), s.closeWarnings())
}

func (s *session) refreshLocked(req complete.Request) error {
	if err := s.load(); err != nil {
		return err
	}
	defer func() { s.warn(s.saveListings()) }()
	changed, err := s.refresh(req)
	if err == nil && s.ws != nil {
		err = s.abortOnAutoload()
	}
	if err != nil || !changed {
		return err
	}
	return s.save()
}

func (s *session) refresh(req complete.Request) (bool, error) {
	now := s.e.cfg.Now()
	catalogStale := !s.snap.HasCatalog() ||
		freshness.CatalogSources(s.project, s.composerLayout(), s.walker()).UnixNano() > s.snap.CatalogAt ||
		s.readsTests(req) && freshness.TestSources(s.project, s.walker()).UnixNano() > s.snap.CatalogAt
	var catalogDone <-chan built
	if catalogStale {
		done, err := s.startCatalog(now)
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
	want := s.runtimeWanted(now, defsStale, catalogStale)
	if want != 0 {
		collected := s.startRuntime(want)
		defer s.finishRuntime(want, collected)
	}
	valuesMemo := s.openMemo(cache.SuffixValuesMemo, now, s.autoloadContext())
	valuesStale := defsStale || !s.snap.HasValues() || !valuesMemo.Fresh(s.walker().Stamp)
	if valuesStale {
		if err := s.values(valuesMemo); err != nil {
			return false, err
		}
	}
	return defsStale || valuesStale || catalogStale || want != 0, nil
}

func (s *session) readsTests(req complete.Request) bool {
	if len(req.Words) == 0 {
		return true
	}
	cmd, found := console.Lookup(s.snap.Defs, req.Line(complete.NewApplication(s.snap.Globals)).Command)
	return found && catalog.ReadsTests(cmd.Name)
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
	return freshness.EnvChanged(s.snap.Env, s.e.cfg.LookupEnv) ||
		freshness.CommandSources(s.project, s.composerLayout(), s.walker()).Stale(s.snap.DefsAt, s.snap.ConsoleDirs)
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
	result, err := s.discover(now)
	if err != nil {
		return err
	}
	list := <-listed
	if list.err == nil {
		commands, err := console.DecodeList(list.data)
		if err == nil && len(commands) > 0 {
			s.setDefs(commands, result, snapshot.OriginPHP, now)
			return nil
		}
		list.err = err
	}
	s.warn(list.err)
	s.setDefs(result.Commands, result, snapshot.OriginStatic, now)
	return nil
}
