package php

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	EnvBinary       = "_ARTISAN_PHP_BIN"
	Default         = "php"
	CompleteCommand = "_complete"

	jsonFormat     = "--format=json"
	noInteraction  = "--no-interaction"
	bashShell      = "-sbash"
	apiVersion     = "-a1"
	currentFlag    = "-c"
	inputFlag      = "--input="
	errRun         = "running %s %s: %w"
	errEmptyOutput = "running %s %s: no output: %w"
	errNoOutput    = "php produced no output"
	argSeparator   = string(rune(token.CharSpace))
)

var ErrNoOutput = errors.New(errNoOutput)

type Runner interface {
	Run(ctx context.Context, p project.Project, args ...string) ([]byte, error)
}

type Exec struct{ Binary string }

func (e Exec) Run(ctx context.Context, p project.Project, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, e.Binary, append([]string{p.Artisan}, args...)...)
	cmd.Dir = p.Dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf(errRun, e.Binary, strings.Join(args, argSeparator), err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf(errEmptyOutput, e.Binary, strings.Join(args, argSeparator), ErrNoOutput)
	}
	return out, nil
}

func List(ctx context.Context, r Runner, p project.Project) ([]byte, error) {
	return r.Run(ctx, p, console.ListCommand, jsonFormat)
}

func Complete(ctx context.Context, r Runner, p project.Project, words []string, current int) ([]string, error) {
	args := make([]string, 0, 5+len(words))
	args = append(args, CompleteCommand, noInteraction, bashShell, apiVersion, currentFlag+strconv.Itoa(max(current-1, 0)))
	for _, w := range words {
		args = append(args, inputFlag+w)
	}
	out, err := r.Run(ctx, p, args...)
	if err != nil {
		return nil, err
	}
	var values []string
	for len(out) > 0 {
		line, rest, _ := bytes.Cut(out, []byte{token.CharNewline})
		out = rest
		value, _, _ := bytes.Cut(line, []byte{token.CharTab})
		v := strings.TrimSpace(string(value))
		if v != token.TextNone && !slices.Contains(values, v) {
			values = append(values, v)
		}
	}
	return values, nil
}
