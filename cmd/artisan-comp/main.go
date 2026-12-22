//go:debug containermaxprocs=0
//go:debug updatemaxprocs=0
//go:debug decoratemappings=0
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stubbedev/phpkit/composer"
	"github.com/stubbedev/phpkit/token"

	artisan "github.com/stubbedev/zsh-fzf-artisan"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/engine"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	usage = "usage: artisan-comp complete|refresh-if-idle --cwd DIR --current N -- WORDS... | describe|invocation --cwd DIR -- WORDS... | refresh|doctor --cwd DIR | version"

	commandInvocation = "invocation"
	wordTerminator    = byte(0)

	exitUsage = 2

	errCommand    = "%w: unknown command %q"
	errArgument   = "%w: %s does not take %q"
	errFlagValue  = "%w: %s needs a value"
	errCurrent    = "%w: %s %q is not a number: %v"
	errMatch      = "reading %s: %v\n"
	errInvocation = "writing the artisan command line of %s: %w"

	wordSeparator = string(rune(token.CharSpace))
)

type flags uint8

const (
	takesCwd flags = 1 << iota
	takesCurrent
	takesWords
)

var (
	flagOf = map[string]flags{engine.FlagCwd: takesCwd, engine.FlagCurrent: takesCurrent, engine.FlagWords: takesWords}
	takes  = map[string]flags{
		engine.CommandComplete:      takesCwd | takesCurrent | takesWords,
		engine.CommandRefreshIfIdle: takesCwd | takesCurrent | takesWords,
		engine.CommandDescribe:      takesCwd | takesWords,
		commandInvocation:           takesCwd | takesWords,
		engine.CommandRefresh:       takesCwd,
		engine.CommandDoctor:        takesCwd,
		engine.CommandVersion:       0,
	}
)

type invocation struct {
	command string
	cwd     string
	current int
	words   []string
}

var errUsage = errors.New(usage)

func parse(args []string) (invocation, error) {
	if len(args) == 0 {
		return invocation{}, errUsage
	}
	inv := invocation{command: args[0]}
	accepted, known := takes[inv.command]
	if !known {
		return invocation{}, fmt.Errorf(errCommand, errUsage, inv.command)
	}
	for i := 1; i < len(args); i++ {
		flag := args[i]
		if accepted&flagOf[flag] == 0 {
			return invocation{}, fmt.Errorf(errArgument, errUsage, inv.command, flag)
		}
		if flag == engine.FlagWords {
			inv.words = args[i+1:]
			return inv, nil
		}
		if i+1 == len(args) {
			return invocation{}, fmt.Errorf(errFlagValue, errUsage, flag)
		}
		i++
		if flag == engine.FlagCwd {
			inv.cwd = args[i]
			continue
		}
		current, err := strconv.Atoi(args[i])
		if err != nil {
			return invocation{}, fmt.Errorf(errCurrent, errUsage, flag, args[i], err)
		}
		inv.current = current
	}
	return inv, nil
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	inv, err := parse(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitUsage
	}
	if inv.command == engine.CommandVersion {
		fmt.Println(artisan.Version())
		return 0
	}
	if inv.cwd == token.TextNone {
		if inv.cwd, err = os.Getwd(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	env := hostenv.New(composer.OSHost(), os.Environ())
	phpEnv := php.Env{Vars: env, LookPath: exec.LookPath}
	if inv.command == commandInvocation {
		return report(writeInvocation(phpEnv, inv.cwd, inv.words, os.Stdout))
	}
	dir, err := cache.Resolve(env.Lookup)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	native, err := engine.ParseNative(env.Lookup(engine.EnvNative))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	e := engine.New(engine.Config{
		Cache:   dir,
		Version: artisan.Version(),
		PHP:     php.Configured{Env: phpEnv},
		Native:  native,
		Now:     time.Now,
		Spawn:   spawn,
		Warn:    func(err error) { fmt.Fprintln(os.Stderr, err) },
		Env:     env,
	})
	req := complete.Request{Words: inv.words, Current: inv.current, Filter: filter(env)}
	switch inv.command {
	case engine.CommandComplete:
		return report(e.Complete(inv.cwd, req, os.Stdout))
	case engine.CommandRefresh:
		return report(e.Refresh(inv.cwd))
	case engine.CommandRefreshIfIdle:
		return report(e.RefreshIfIdle(inv.cwd, req))
	case engine.CommandDescribe:
		return report(e.Describe(inv.cwd, strings.Join(inv.words, wordSeparator), os.Stdout))
	case engine.CommandDoctor:
		locate := func(p project.Project) (php.Resolved, error) { return php.Locate(phpEnv, p) }
		e.Doctor(inv.cwd, engine.DoctorInfo{PHP: locate}, os.Stdout)
	default:
		fmt.Fprintln(os.Stderr, usage)
		return exitUsage
	}
	return 0
}

func writeInvocation(env php.Env, cwd string, args []string, w io.Writer) error {
	dir, err := project.Resolve(cwd)
	if err != nil {
		return err
	}
	p, err := project.Find(dir)
	if err != nil {
		return err
	}
	r, err := php.Locate(env, p)
	if err != nil {
		return err
	}
	args = console.MapValues(args, func(word string) string { return p.RootRelative(dir, word, exists) })
	var out []byte
	for _, word := range slices.Concat([]string{p.Dir}, r.Exec.Argv(p.Dir), args) {
		out = append(append(out, word...), wordTerminator)
	}
	if _, err := w.Write(out); err != nil {
		return fmt.Errorf(errInvocation, p.Dir, err)
	}
	return nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func filter(env hostenv.Env) complete.Filter {
	name, _ := env.Lookup(engine.EnvMatch)
	matching, err := complete.ParseMatching(name)
	if err != nil {
		fmt.Fprintf(os.Stderr, errMatch, engine.EnvMatch, err)
	}
	word, _ := env.Lookup(engine.EnvWord)
	return complete.Filter{Matching: matching, Typed: word}
}

func report(err error) int {
	if err == nil {
		return 0
	}
	fmt.Fprintln(os.Stderr, err)
	return 1
}

func spawn(args []string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
