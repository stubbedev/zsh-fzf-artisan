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

	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	EnvBinary = "_ARTISAN_PHP_BIN"
	Default   = "php"

	listCommand    = "list"
	jsonFormat     = "--format=json"
	completeCmd    = "_complete"
	noInteraction  = "--no-interaction"
	bashShell      = "-sbash"
	apiVersion     = "-a1"
	currentFlag    = "-c"
	inputFlag      = "--input="
	errRun         = "running %s %s: %w"
	errEmptyOutput = "running %s %s: no output"
)

var ErrNoOutput = errors.New("php produced no output")

type Runner interface {
	Run(ctx context.Context, p project.Project, args ...string) ([]byte, error)
}

type Exec struct{ Binary string }

func (e Exec) Run(ctx context.Context, p project.Project, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, e.Binary, append([]string{p.Artisan}, args...)...)
	cmd.Dir = p.Dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf(errRun, e.Binary, strings.Join(args, " "), err)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf(errEmptyOutput+": %w", e.Binary, strings.Join(args, " "), ErrNoOutput)
	}
	return out, nil
}

func List(ctx context.Context, r Runner, p project.Project) ([]byte, error) {
	return r.Run(ctx, p, listCommand, jsonFormat)
}

func Complete(ctx context.Context, r Runner, p project.Project, words []string, current int) ([]string, error) {
	args := make([]string, 0, 5+len(words))
	args = append(args, completeCmd, noInteraction, bashShell, apiVersion, currentFlag+strconv.Itoa(max(current-1, 0)))
	for _, w := range words {
		args = append(args, inputFlag+w)
	}
	out, err := r.Run(ctx, p, args...)
	if err != nil {
		return nil, err
	}
	var values []string
	for len(out) > 0 {
		line, rest, _ := bytes.Cut(out, []byte{'\n'})
		out = rest
		value, _, _ := bytes.Cut(line, []byte{'\t'})
		v := strings.TrimSpace(string(value))
		if v != "" && !slices.Contains(values, v) {
			values = append(values, v)
		}
	}
	return values, nil
}
