package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/tempdir"
)

const (
	parseCases   = "parse.cases"
	outcomeOK    = "ok"
	outcomeUsage = "usage"

	invocationCases = "invocation.cases"
	rewriteCases    = "rewrite.cases"
	rewriteFields   = 3
	rewriteProject  = "testdata/project"
	projectMarker   = "{project}"
	quoteMissing    = "'unclosed"

	errParse             = "parse(%q) = %+v, %v; want %s %q %q %d"
	errInvocationWords   = "writeInvocation with %s=%q printed %q, %v; want %q"
	errInvocationProblem = "writeInvocation %s = %v, want %v"
	errRewrite           = "writeInvocation in %s with %q printed %q, %v; want %q"
)

func TestParse(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Read(t, parseCases) {
		outcome, command, cwd, current, args := c[0], c[1], c[2], casefile.Int(t, c[3]), c[4:]
		inv, err := parse(args)
		failed := outcome == outcomeUsage && !errors.Is(err, errUsage)
		failed = failed || outcome == outcomeOK && (err != nil || inv.command != command || inv.cwd != cwd || inv.current != current)
		if failed {
			t.Errorf(errParse, args, inv, err, outcome, command, cwd, current)
		}
	}
}

func invocationEnv(t *testing.T, command string) php.Env {
	t.Helper()
	return php.Env{
		Vars:     hostenvtest.Isolated(t, map[string]string{php.EnvCommand: command}),
		LookPath: func(name string) (string, error) { return name, nil },
	}
}

func invocationProject(t *testing.T) (string, string) {
	t.Helper()
	dir := tempdir.Resolved(t)
	if err := os.WriteFile(filepath.Join(dir, project.ArtisanFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, project.AppDir)
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, sub
}

func printedWords(out string) ([]string, bool) {
	got, terminated := strings.CutSuffix(out, string(rune(wordTerminator)))
	return strings.Split(got, string(rune(wordTerminator))), terminated
}

func TestInvocationPrintsTheProjectAndTheResolvedCommand(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Read(t, invocationCases) {
		dir, sub := invocationProject(t)
		want := make([]string, len(c)-1)
		for i, w := range c[1:] {
			want[i] = strings.ReplaceAll(w, projectMarker, dir)
		}
		var out bytes.Buffer
		err := writeInvocation(invocationEnv(t, c[0]), sub, nil, &out)
		words, terminated := printedWords(out.String())
		if err != nil || !terminated || !slices.Equal(words, want) {
			t.Errorf(errInvocationWords, php.EnvCommand, c[0], out.String(), err, want)
		}
	}
}

func TestInvocationRewritesPathsTypedInASubdirectory(t *testing.T) {
	t.Parallel()

	root, err := project.Resolve(rewriteProject)
	if err != nil {
		t.Fatal(err)
	}
	prefix := slices.Concat([]string{root}, php.Exec{Binary: php.Default}.Argv(root))
	for _, c := range casefile.Fixed(t, rewriteCases, rewriteFields) {
		dir := filepath.Join(root, c[0])
		var out bytes.Buffer
		err := writeInvocation(invocationEnv(t, token.TextNone), dir, []string{c[1]}, &out)
		words, terminated := printedWords(out.String())
		if want := append(slices.Clone(prefix), c[2]); err != nil || !terminated || !slices.Equal(words, want) {
			t.Errorf(errRewrite, c[0], c[1], out.String(), err, want)
		}
	}
}

func TestInvocationFailsWithoutAProjectOrACommand(t *testing.T) {
	t.Parallel()

	_, sub := invocationProject(t)
	if err := writeInvocation(invocationEnv(t, quoteMissing), sub, nil, &bytes.Buffer{}); !errors.Is(err, php.ErrUnterminatedQuote) {
		t.Errorf(errInvocationProblem, php.EnvCommand, err, php.ErrUnterminatedQuote)
	}
	if err := writeInvocation(invocationEnv(t, token.TextNone), t.TempDir(), nil, &bytes.Buffer{}); !errors.Is(err, project.ErrNotFound) {
		t.Errorf(errInvocationProblem, project.ArtisanFile, err, project.ErrNotFound)
	}
}
