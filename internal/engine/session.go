package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	errLoad    = "reading snapshot %s: %w"
	errSources = "reading %s: %w"
)

type session struct {
	e        *Engine
	project  project.Project
	cache    cache.Project
	snap     snapshot.Snapshot
	release  func() error
	ws       *workspace
	warnings []error
}

type workspace struct {
	autoload *autoload.Autoload
	packages []autoload.Package
	lib      *phpsrc.Library
}

func (e *Engine) open(cwd string) (*session, error) {
	p, err := project.Find(cwd)
	if err != nil {
		return nil, err
	}
	s := &session{e: e, project: p, cache: e.cfg.Cache.Project(p.Dir, e.cfg.Version)}
	data, release, err := mapFile(s.cache.Path(cache.SuffixSnapshot))
	s.release = release
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf(errLoad, s.cache.Path(cache.SuffixSnapshot), err)
	default:
		s.snap = s.decode(data)
	}
	return s, nil
}

func (s *session) decode(data []byte) snapshot.Snapshot {
	snap, err := snapshot.Decode(data)
	if err != nil && !errors.Is(err, snapshot.ErrOutdated) {
		s.warn(fmt.Errorf(errLoad, s.cache.Path(cache.SuffixSnapshot), err))
	}
	return snap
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
		s.warn(s.ws.lib.Close())
	}
	s.warn(s.release())
	s.snap = snapshot.Snapshot{}
}

func (s *session) save() error {
	if err := s.e.cfg.Cache.Ensure(); err != nil {
		return err
	}
	return cache.WriteAtomic(s.cache.Path(cache.SuffixSnapshot), s.snap.Encode())
}

func (s *session) saveIfAbsent() error {
	if _, err := os.Stat(s.cache.Path(cache.SuffixSnapshot)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.save()
}

func (s *session) workspace() (*workspace, error) {
	if s.ws != nil {
		return s.ws, nil
	}
	a, err := autoload.Load(s.project.Dir)
	if err != nil {
		return nil, err
	}
	packages, err := a.Packages()
	if err != nil {
		return nil, err
	}
	s.ws = &workspace{autoload: a, packages: packages, lib: phpsrc.NewLibrary(a)}
	return s.ws, nil
}

func (s *session) discover() (discover.Result, error) {
	ws, err := s.workspace()
	if err != nil {
		return discover.Result{}, err
	}
	result, err := discover.Discover(discover.Inputs{Project: s.project, Packages: ws.packages, Library: ws.lib})
	s.warn(err)
	return result, nil
}

func (s *session) staticDefs() error {
	result, err := s.discover()
	if err != nil {
		return err
	}
	if err := s.saveSources(result.Sources); err != nil {
		return err
	}
	s.setDefs(result.Commands, snapshot.OriginProvisional, s.e.cfg.Now())
	return nil
}

func (s *session) setDefs(commands []console.Command, origin snapshot.Origin, at time.Time) {
	s.snap.Origin = origin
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
		return catalog.Values(s.snap.Catalog, set)
	}
	ws, err := s.workspace()
	if err != nil {
		s.warn(err)
		return nil
	}
	values, err := catalog.BuildSet(catalog.Inputs{Project: s.project, Packages: ws.packages, Locator: ws.autoload}, set)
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
	return extract.Extract(ws.lib, sources[command]).AppendEncoded(nil, command), nil
}

func (s *session) saveSources(sources map[string][]extract.Source) error {
	if err := s.e.cfg.Cache.Ensure(); err != nil {
		return err
	}
	return cache.WriteAtomic(s.cache.Path(cache.SuffixSources), extract.EncodeSources(sources))
}

func (s *session) loadSources() (map[string][]extract.Source, error) {
	path := s.cache.Path(cache.SuffixSources)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		result, err := s.discover()
		if err != nil {
			return nil, err
		}
		return result.Sources, s.saveSources(result.Sources)
	}
	if err != nil {
		return nil, fmt.Errorf(errSources, path, err)
	}
	return extract.DecodeSources(data), nil
}
