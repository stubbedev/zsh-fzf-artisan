package php

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	Default         = "php"
	CompleteCommand = "_complete"

	jsonFormat    = "--format=json"
	noInteraction = "--no-interaction"
	zshShell      = "-szsh"
	apiVersion    = "-a1"
	currentFlag   = "-c"
	inputFlag     = "--input="
	scriptArgs    = "--"
	iniFlag       = "-d"
	errorsStderr  = "display_errors=stderr"

	waitDelay = 5 * time.Second

	errRun         = "running %s: %w"
	errRunStderr   = "running %s: %w: %s"
	errEmptyOutput = "running %s: %w"
	errNoOutput    = "php produced no output"
	argSeparator   = string(rune(token.CharSpace))
)

var (
	ErrNoOutput = errors.New(errNoOutput)

	iniSettings = []string{iniFlag, errorsStderr}
)

type Runner interface {
	Artisan(ctx context.Context, p project.Project, args ...string) ([]byte, error)
	Script(ctx context.Context, p project.Project, script []byte, args ...string) ([]byte, error)
}

type Exec struct {
	Binary string
	Args   []string
	Root   string
}

func (e Exec) Program(dir string) string {
	if filepath.IsAbs(e.Binary) || !strings.ContainsRune(e.Binary, filepath.Separator) {
		return e.Binary
	}
	return filepath.Join(dir, e.Binary)
}

func (e Exec) artisan() string {
	if e.Root == token.TextNone {
		return project.ArtisanFile
	}
	return path.Join(e.Root, project.ArtisanFile)
}

func (e Exec) Words() []string { return append([]string{e.Binary}, e.Args...) }

func (e Exec) Argv(dir string) []string {
	return slices.Concat([]string{e.Program(dir)}, e.Args, []string{e.artisan()})
}

func (e Exec) String() string { return Join(append(e.Words(), e.artisan())) }

func (e Exec) Artisan(ctx context.Context, p project.Project, args ...string) ([]byte, error) {
	out, err := e.run(ctx, p, nil, append([]string{e.artisan()}, args...))
	if err == nil && len(out) == 0 {
		return nil, fmt.Errorf(errEmptyOutput, e.describe(args), ErrNoOutput)
	}
	return out, err
}

func (e Exec) Script(ctx context.Context, p project.Project, script []byte, args ...string) ([]byte, error) {
	return e.run(ctx, p, script, append([]string{scriptArgs, e.artisan()}, args...))
}

func (e Exec) run(ctx context.Context, p project.Project, stdin []byte, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, e.Program(p.Dir), slices.Concat(e.Args, iniSettings, args)...)
	cmd.Dir = p.Dir
	cmd.WaitDelay = waitDelay
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && len(bytes.TrimSpace(exit.Stderr)) > 0 {
		return out, fmt.Errorf(errRunStderr, e.describe(args), err, lastLine(exit.Stderr))
	}
	return out, fmt.Errorf(errRun, e.describe(args), err)
}

func (e Exec) describe(args []string) string {
	return Join(slices.Concat(e.Words(), iniSettings, args))
}

func lastLine(b []byte) string {
	b = bytes.TrimSpace(b)
	if i := bytes.LastIndexByte(b, token.CharNewline); i >= 0 {
		b = b[i+1:]
	}
	return string(b)
}

func List(ctx context.Context, r Runner, p project.Project) ([]byte, error) {
	return r.Artisan(ctx, p, console.ListCommand, jsonFormat)
}

func Complete(ctx context.Context, r Runner, p project.Project, words []string, current int) ([]complete.Candidate, error) {
	args := make([]string, 0, 5+len(words))
	args = append(args, CompleteCommand, noInteraction, zshShell, apiVersion, currentFlag+strconv.Itoa(max(current-1, 0)))
	for _, w := range words {
		args = append(args, inputFlag+w)
	}
	out, err := r.Artisan(ctx, p, args...)
	if err != nil {
		return nil, err
	}
	var values []complete.Candidate
	for len(out) > 0 {
		line, rest, _ := bytes.Cut(out, []byte{token.CharNewline})
		out = rest
		value, description, _ := bytes.Cut(line, []byte{token.CharTab})
		if !bytes.HasPrefix(value, []byte(console.ShortcutPrefix)) {
			values = appendSuggestion(values, string(bytes.TrimSpace(value)), string(bytes.TrimSpace(description)))
		}
	}
	return values, nil
}

func appendSuggestion(values []complete.Candidate, value, description string) []complete.Candidate {
	if value == token.TextNone || strings.ContainsAny(value, snapshot.FieldBreaks) {
		return values
	}
	if slices.ContainsFunc(values, func(c complete.Candidate) bool { return c.Value == value }) {
		return values
	}
	if strings.ContainsAny(description, snapshot.FieldBreaks) {
		description = token.TextNone
	}
	return append(values, complete.Candidate{Value: value, Description: description})
}
