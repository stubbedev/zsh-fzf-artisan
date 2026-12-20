package engine

import (
	"errors"
	"io"
	"strconv"
	"time"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
)

const (
	CommandComplete      = "complete"
	CommandDescribe      = "describe"
	CommandDoctor        = "doctor"
	CommandVersion       = "version"
	CommandRefresh       = "refresh"
	CommandRefreshIfIdle = "refresh-if-idle"
	FlagCwd              = "--cwd"
	FlagCurrent          = "--current"
	FlagWords            = "--"

	refreshInterval = 3 * time.Second
	staticRetry     = 5 * time.Minute
	listTimeout     = 60 * time.Second
	migrationsTTL   = time.Minute
)

type Spawner func(args []string) error

type Config struct {
	Cache     cache.Dir
	Version   string
	PHP       php.Runner
	Native    bool
	Now       func() time.Time
	Spawn     Spawner
	Warn      func(error)
	LookupEnv func(string) (string, bool)
}

type Engine struct{ cfg Config }

func New(cfg Config) *Engine { return &Engine{cfg: cfg} }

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
	line := req.Line()
	if line.AtCommand() {
		return s.snap.Commands, nil
	}
	if line.Command == token.TextNone {
		return complete.Args(line, &complete.Application, &valueSource{s: s, req: req}), nil
	}
	cmd, found := console.Lookup(s.snap.Defs, line.Command)
	if !found {
		return complete.Namespace(s.snap.Commands, line.Command), nil
	}
	vs := &valueSource{s: s, command: cmd.Name, req: req}
	if !s.snap.HasValues() {
		values, err := s.commandValues(cmd.Name)
		if err != nil {
			return nil, err
		}
		vs.values = values
	}
	return complete.Args(line, &cmd, vs), nil
}

func (e *Engine) maybeRefresh(s *session, cwd string, req complete.Request) error {
	stamp := s.cache.Path(cache.SuffixRefresh)
	now := e.cfg.Now()
	if t, ok := cache.ModTime(stamp); ok && now.Sub(t) < refreshInterval && now.Sub(t) >= 0 {
		return nil
	}
	if err := e.cfg.Cache.Ensure(); err != nil {
		return err
	}
	if err := cache.Touch(stamp, now); err != nil {
		return err
	}
	args := []string{CommandRefreshIfIdle, FlagCwd, cwd, FlagCurrent, strconv.Itoa(req.Current), FlagWords}
	return e.cfg.Spawn(append(args, req.Words...))
}
