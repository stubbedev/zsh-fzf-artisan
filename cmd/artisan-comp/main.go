//go:debug containermaxprocs=0
//go:debug updatemaxprocs=0
//go:debug decoratemappings=0
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stubbedev/php-parser-go/token"

	artisan "github.com/stubbedev/zsh-fzf-artisan"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/engine"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
)

const (
	usage = "usage: artisan-comp complete|describe|doctor|version --cwd DIR [--current N] [-- WORDS...]"

	exitUsage = 2

	errFlagValue = "%w: %s needs a value"
	errCurrent   = "%w: %s %q is not a number: %v"

	nativeOne  = "1"
	nativeTrue = token.TextTrue
	nativeYes  = "yes"

	wordSeparator = string(rune(token.CharSpace))
)

var nativeOn = []string{nativeOne, nativeTrue, nativeYes}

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
	for i := 1; i < len(args); i++ {
		flag := args[i]
		if flag == engine.FlagWords {
			inv.words = args[i+1:]
			return inv, nil
		}
		if flag != engine.FlagCwd && flag != engine.FlagCurrent {
			continue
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
	dir, err := cache.Resolve(os.LookupEnv)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	phpBinary := php.Default
	if v, ok := os.LookupEnv(php.EnvBinary); ok && v != token.TextNone {
		phpBinary = v
	}
	native := false
	if v, ok := os.LookupEnv(engine.EnvNative); ok {
		for _, on := range nativeOn {
			native = native || v == on
		}
	}
	e := engine.New(engine.Config{
		Cache:     dir,
		Version:   artisan.Version(),
		PHP:       php.Exec{Binary: phpBinary},
		Native:    native,
		Now:       time.Now,
		Spawn:     spawn,
		Warn:      func(err error) { fmt.Fprintln(os.Stderr, err) },
		LookupEnv: os.LookupEnv,
	})
	req := complete.Request{Words: inv.words, Current: inv.current}
	switch inv.command {
	case engine.CommandComplete:
		return report(e.Complete(inv.cwd, req, os.Stdout))
	case engine.CommandRefresh:
		return report(e.Refresh(inv.cwd))
	case engine.CommandRefreshIfIdle:
		return report(e.RefreshIfIdle(inv.cwd))
	case engine.CommandDescribe:
		return report(e.Describe(inv.cwd, strings.Join(inv.words, wordSeparator), os.Stdout))
	case engine.CommandDoctor:
		e.Doctor(inv.cwd, engine.DoctorInfo{PHP: phpBinary, PHPOK: phpResolves(phpBinary), Native: native}, os.Stdout)
	default:
		fmt.Fprintln(os.Stderr, usage)
		return exitUsage
	}
	return 0
}

func report(err error) int {
	if err == nil {
		return 0
	}
	fmt.Fprintln(os.Stderr, err)
	return 1
}

func phpResolves(binary string) bool {
	if strings.ContainsRune(binary, filepath.Separator) {
		info, err := os.Stat(binary)
		return err == nil && info.Mode().IsRegular()
	}
	_, err := exec.LookPath(binary)
	return err == nil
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
