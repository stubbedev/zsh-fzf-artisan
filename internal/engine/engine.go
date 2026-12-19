package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/freshness"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	RefreshInterval = 3 * time.Second
	StaticRetry     = 5 * time.Minute
	NativeTTL       = 60 * time.Second
	ListTimeout     = 60 * time.Second
	NativeTimeout   = 20 * time.Second

	errNoCommand = "no command word to complete arguments for"
	errLoad      = "reading snapshot %s: %w"
	errSources   = "reading %s: %w"
)

type Spawner func(args []string) error

type Config struct {
	Cache   cache.Dir
	Version string
	PHP     php.Runner
	Native  bool
	Now     func() time.Time
	Spawn   Spawner
	Warn    func(error)
}

type Engine struct{ cfg Config }

func New(cfg Config) *Engine { return &Engine{cfg: cfg} }

type session struct {
	e        *Engine
	project  project.Project
	cache    cache.Project
	snap     snapshot.Snapshot
	release  func() error
	ws       *workspace
	warnings []error
}

func (s *session) warn(err error) {
	if err != nil {
		s.warnings = append(s.warnings, err)
	}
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
		if snap, err := snapshot.Decode(data); err == nil {
			s.snap = snap
		}
	}
	return s, nil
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

func (s *session) close() {
	if s.ws != nil {
		s.warn(s.ws.lib.Close())
	}
	s.warn(s.release())
	s.snap = snapshot.Snapshot{}
}

type workspace struct {
	autoload *autoload.Autoload
	packages []autoload.Package
	lib      *phpsrc.Library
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

func (e *Engine) Complete(cwd string, req complete.Request, w io.Writer) error {
	s, err := e.open(cwd)
	if err != nil {
		return err
	}
	out, err := s.complete(req)
	if err == nil {
		_, err = w.Write(out)
	}
	if err != nil {
		return errors.Join(err, s.closeWarnings())
	}
	s.warn(e.maybeRefresh(s, cwd, req))
	s.flushWarnings()
	return nil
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

func (s *session) complete(req complete.Request) ([]byte, error) {
	dirty := false
	if !s.snap.HasDefs() {
		if err := s.staticDefs(); err != nil {
			return nil, err
		}
		dirty = true
	}
	defer func() {
		if dirty {
			s.warn(s.saveIfAbsent())
		}
	}()
	if req.Current <= 2 {
		return s.snap.Commands, nil
	}
	name := req.Command()
	if name == "" {
		return nil, errors.New(errNoCommand)
	}
	cmd, found := console.Lookup(s.snap.Defs, name)
	if !found {
		return complete.Namespace(s.snap.Commands, name), nil
	}
	vs := &valueSource{s: s, command: cmd.Name, req: req}
	if !s.snap.HasValues() {
		values, err := s.commandValues(cmd.Name)
		if err != nil {
			return nil, err
		}
		vs.values = values
	}
	return complete.Args(req, &cmd, vs), nil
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

type valueSource struct {
	s       *session
	command string
	req     complete.Request
	values  []byte
}

func (v *valueSource) catalogValues(set catalog.Set) []string {
	if v.s.snap.HasCatalog() {
		return catalog.Values(v.s.snap.Catalog, set)
	}
	ws, err := v.s.workspace()
	if err != nil {
		v.s.warn(err)
		return nil
	}
	values, err := catalog.BuildSet(catalog.Inputs{Project: v.s.project, Packages: ws.packages, Locator: ws.autoload}, set)
	v.s.warn(err)
	return values
}

func (v *valueSource) Static(ref console.Ref) []string {
	if names, ok := v.commandNames(ref); ok {
		return names
	}
	values := v.s.snap.Values
	if !v.s.snap.HasValues() {
		values = v.values
	}
	out := extract.Lookup(values, v.command, ref)
	set, ok := catalog.For(v.command, ref)
	if !ok {
		return out
	}
	known := v.catalogValues(set)
	if len(out) == 0 {
		return known
	}
	seen := make(map[string]struct{}, len(out))
	for _, value := range out {
		seen[value] = struct{}{}
	}
	for _, value := range known {
		if _, dup := seen[value]; !dup {
			out = append(out, value)
		}
	}
	return out
}

const (
	commandHelp     = "help"
	commandList     = "list"
	argCommandName  = "command_name"
	argNamespace    = "namespace"
	globalNamespace = "_global"
)

func (v *valueSource) commandNames(ref console.Ref) ([]string, bool) {
	if ref.Kind != console.KindArgument {
		return nil, false
	}
	switch {
	case ref.Name == argCommandName && (v.command == commandHelp || v.command == commandList):
		return complete.Names(v.s.snap.Commands), true
	case ref.Name == argNamespace && v.command == commandList:
		return append([]string{globalNamespace}, complete.Namespaces(v.s.snap.Commands)...), true
	}
	return nil, false
}

func (v *valueSource) Native(key string) []string {
	e := v.s.e
	if !e.cfg.Native {
		return nil
	}
	path := v.s.cache.NativePath(v.command, key)
	if t, ok := cache.ModTime(path); ok && e.cfg.Now().Sub(t) < NativeTTL {
		if data, err := os.ReadFile(path); err == nil {
			return lines(data)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), NativeTimeout)
	defer cancel()
	values, err := php.Complete(ctx, e.cfg.PHP, v.s.project, v.req.Words, v.req.Current)
	if err != nil {
		v.s.warn(err)
		return nil
	}
	values = slices.DeleteFunc(values, func(s string) bool { return strings.HasPrefix(s, console.ShortcutPrefix) })
	var b []byte
	for _, value := range values {
		b = append(b, value...)
		b = append(b, '\n')
	}
	v.s.warn(e.cfg.Cache.Ensure())
	v.s.warn(cache.WriteAtomic(path, b))
	return values
}

func lines(data []byte) []string {
	var out []string
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte{'\n'})
		data = rest
		if len(line) > 0 {
			out = append(out, string(line))
		}
	}
	return out
}

func (e *Engine) maybeRefresh(s *session, cwd string, req complete.Request) error {
	stamp := s.cache.Path(cache.SuffixRefresh)
	now := e.cfg.Now()
	if t, ok := cache.ModTime(stamp); ok && now.Sub(t) < RefreshInterval && now.Sub(t) >= 0 {
		return nil
	}
	if err := e.cfg.Cache.Ensure(); err != nil {
		return err
	}
	if err := cache.Touch(stamp, now); err != nil {
		return err
	}
	args := []string{CommandRefresh, FlagCwd, cwd, FlagCurrent, strconv.Itoa(req.Current), FlagWords}
	return e.cfg.Spawn(append(args, req.Words...))
}

const (
	CommandRefresh = "refresh"
	FlagCwd        = "--cwd"
	FlagCurrent    = "--current"
	FlagWords      = "--"
)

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
	s.snap.DefsAt = at.UnixNano()
}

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

func (e *Engine) Refresh(cwd string) error {
	s, err := e.open(cwd)
	if err != nil {
		return err
	}
	if err := e.cfg.Cache.Ensure(); err != nil {
		return errors.Join(err, s.closeWarnings())
	}
	unlock, err := lock(s.cache.Path(cache.SuffixLock))
	if err != nil {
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
		snap = snapshot.Snapshot{}
	}
	s.snap = snap
	return nil
}

func (s *session) refresh() (bool, error) {
	now := s.e.cfg.Now()
	catalogStale := !s.snap.HasCatalog() || freshness.CatalogSources(s.project).UnixNano() > s.snap.CatalogAt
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
	case s.snap.Origin == snapshot.OriginStatic && now.Sub(time.Unix(0, s.snap.DefsAt)) > StaticRetry:
		return true
	}
	newest, err := freshness.CommandSources(s.project)
	s.warn(err)
	return newest.UnixNano() > s.snap.DefsAt
}

func (s *session) depsChanged() bool {
	data, err := os.ReadFile(s.cache.Path(cache.SuffixDeps))
	return err != nil || freshness.Changed(data)
}

func (s *session) fullDefs(now time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), ListTimeout)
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
