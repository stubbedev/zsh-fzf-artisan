package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	memory "github.com/stubbedev/memory-go"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	errLoad    = "reading snapshot %s: %w"
	errSources = "reading %s: %w"
)

type session struct {
	e         *Engine
	project   project.Project
	cache     cache.Project
	snap      snapshot.Snapshot
	release   func() error
	autoloads *cache.Context
	composer  *project.Composer
	ws        *workspace
	walk      *walk.Walker
	aborted   bool
	warnings  []error
}

type workspace struct {
	autoload *autoload.Autoload
	packages []autoload.Package
	lib      *phpsrc.Library
}

func (e *Engine) open(cwd string) (*session, error) {
	s, err := e.session(cwd)
	if err != nil {
		return nil, err
	}
	return s, s.load()
}

func (e *Engine) session(cwd string) (*session, error) {
	p, err := project.Find(cwd)
	if err != nil {
		return nil, err
	}
	return &session{e: e, project: p, cache: e.cfg.Cache.Project(p.Dir, e.cfg.Version), release: func() error { return nil }}, nil
}

func (s *session) load() error {
	path := s.cache.Path(cache.SuffixSnapshot)
	file, err := memory.OpenConstFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf(errLoad, path, err)
	}
	s.release = file.Close
	snap, err := snapshot.Decode(file.Bytes())
	if err != nil && !errors.Is(err, snapshot.ErrOutdated) {
		s.warn(fmt.Errorf(errLoad, path, err))
	}
	s.snap = snap
	return nil
}

func (s *session) warn(err error) {
	if err != nil {
		s.warnings = append(s.warnings, err)
	}
}

func (s *session) flushWarnings() {
	if err := s.closeWarnings(); err != nil {
		s.e.cfg.Warn(err)
	}
}

func (s *session) closeWarnings() error {
	s.close()
	return errors.Join(s.warnings...)
}

func (s *session) close() {
	if s.ws != nil {
		if !s.aborted {
			s.warn(s.ws.autoload.Err())
		}
		if data, changed := s.ws.autoload.Encode(); changed {
			s.warn(s.write(cache.SuffixAutoloadMemo, data))
		}
		s.warn(s.ws.lib.Close())
	}
	if s.walk != nil {
		s.warn(s.walk.Err())
	}
	s.warn(s.release())
	s.snap = snapshot.Snapshot{}
}

func (s *session) write(suffix string, data []byte) error {
	if err := s.e.cfg.Cache.Ensure(); err != nil {
		return err
	}
	return cache.WriteAtomic(s.cache.Path(suffix), data)
}

func (s *session) save() error { return s.write(cache.SuffixSnapshot, s.snap.Encode()) }

func (s *session) saveIfAbsent() error {
	if _, err := os.Stat(s.cache.Path(cache.SuffixSnapshot)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.save()
}

func (s *session) composerLayout() project.Composer {
	if s.composer == nil {
		c, err := s.project.Composer(s.e.cfg.Env.Composer())
		s.warn(err)
		s.composer = &c
	}
	return *s.composer
}

func (s *session) autoloadContext() cache.Context {
	if s.autoloads == nil {
		s.autoloads = &cache.Context{Files: freshness.AutoloadSources(s.composerLayout()), Env: autoload.Environment(s.e.cfg.Env)}
	}
	return *s.autoloads
}

func (s *session) openMemo(suffix string, start time.Time, context cache.Context) *cache.Memo {
	memo, err := cache.OpenMemo(s.cache.Path(suffix), start, context)
	s.warn(err)
	return memo
}

func (s *session) saveListings() error {
	if s.walk == nil {
		return nil
	}
	data, changed := s.walk.Encode(s.project.Owns)
	if !changed {
		return nil
	}
	return s.write(cache.SuffixWalkMemo, data)
}

func (s *session) walker() *walk.Walker {
	if s.walk == nil {
		s.walk = walk.New(s.openMemo(cache.SuffixWalkMemo, s.e.cfg.Now(), cache.Context{}))
	}
	return s.walk
}

func (s *session) workspace() (*workspace, error) {
	if s.ws != nil {
		return s.ws, nil
	}
	a := autoload.New(s.project.Dir, s.e.cfg.Env.Composer(), s.openMemo(cache.SuffixAutoloadMemo, s.e.cfg.Now(), s.autoloadContext()))
	packages, err := a.Packages()
	if err != nil {
		return nil, err
	}
	s.ws = &workspace{autoload: a, packages: packages, lib: phpsrc.NewLibrary(a)}
	return s.ws, nil
}

func (s *session) abortOnAutoload() error {
	err := s.ws.autoload.Err()
	s.aborted = s.aborted || err != nil
	return err
}

func (s *session) discover(start time.Time) (discover.Result, error) {
	ws, err := s.workspace()
	if err != nil {
		return discover.Result{}, err
	}
	memo := s.openMemo(cache.SuffixCommandsMemo, start, s.autoloadContext())
	result, err := discover.Discover(discover.Inputs{Project: s.project, Composer: s.composerLayout(), Packages: ws.packages, Library: ws.lib, Memo: memo, Walker: s.walker(), LookupEnv: s.e.cfg.Env.Lookup})
	s.warn(err)
	if err := s.abortOnAutoload(); err != nil {
		return discover.Result{}, err
	}
	if err := s.write(cache.SuffixCommandsMemo, memo.Encode()); err != nil {
		return discover.Result{}, err
	}
	return result, s.write(cache.SuffixSources, extract.EncodeSources(result.Sources))
}

func (s *session) staticDefs() error {
	now := s.e.cfg.Now()
	result, err := s.discover(now)
	if err != nil {
		return err
	}
	s.setDefs(result.Commands, result, snapshot.OriginProvisional, now)
	return nil
}

func (s *session) setDefs(commands []console.Command, discovered discover.Result, origin snapshot.Origin, at time.Time) {
	s.snap.Origin = origin
	s.snap.Watched = freshness.Watched(s.project, s.composerLayout(), discovered.ConsoleDirs)
	s.snap.Env = freshness.EncodeEnv(discovered.Env, s.e.cfg.Env)
	s.snap.Defs = console.Encode(commands)
	s.snap.Commands = complete.Commands(commands)
	s.snap.Globals = console.EncodeOptions(console.SharedOptions(commands))
	s.snap.DefsAt = at.UnixNano()
}

func (s *session) command(name string) (console.Command, bool) {
	cmd, ok := console.Lookup(s.snap.Defs, name)
	if ok && cmd.Name == console.TestCommand {
		cmd.Options = console.Extend(cmd.Options, catalog.Options(s.catalogSet(catalog.TestOptions)))
	}
	return cmd, ok
}

func (s *session) catalogSet(set catalog.Set) []complete.Candidate {
	if s.snap.HasCatalog() {
		values, err := catalog.Values(s.snap.Catalog, set)
		s.warn(err)
		return values
	}
	ws, err := s.workspace()
	if err != nil {
		s.warn(err)
		return nil
	}
	values, err := catalog.BuildSet(catalog.Inputs{Project: s.project, Packages: ws.packages, Locator: ws.autoload, Walker: s.walker()}, set)
	s.warn(err)
	return values
}

func (s *session) commandValues(command string) ([]byte, error) {
	sources, err := s.loadSources()
	if err != nil {
		return nil, err
	}
	ws, err := s.workspace()
	if err != nil {
		return nil, err
	}
	values := extract.Extract(ws.lib, sources[command]).AppendEncoded(nil, command)
	return values, s.abortOnAutoload()
}

func (s *session) loadSources() (map[string][]extract.Source, error) {
	path := s.cache.Path(cache.SuffixSources)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		result, err := s.discover(s.e.cfg.Now())
		return result.Sources, err
	}
	if err != nil {
		return nil, fmt.Errorf(errSources, path, err)
	}
	return extract.DecodeSources(data), nil
}
