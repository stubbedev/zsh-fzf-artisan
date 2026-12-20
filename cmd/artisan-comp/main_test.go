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
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	parseCases   = "parse.cases"
	outcomeOK    = "ok"
	outcomeUsage = "usage"

	argvCases     = "argv.cases"
	projectMarker = "{project}"
	quoteMissing  = "'unclosed"

	errParse       = "parse(%q) = %+v, %v; want %s %q %q %d"
	errArgvWords   = "writeArgv with %s=%q printed %q, %v; want %q"
	errArgvProblem = "writeArgv %s = %v, want %v"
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

func argvEnv(command string) php.Env {
	return php.Env{
		LookupEnv: func(name string) (string, bool) { return command, name == php.EnvCommand },
		LookPath:  func(name string) (string, error) { return name, nil },
	}
}

func argvProject(t *testing.T) (string, string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, project.ArtisanFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, project.AppDir)
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, sub
}

func TestArgvPrintsTheProjectAndTheResolvedCommand(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Read(t, argvCases) {
		dir, sub := argvProject(t)
		want := make([]string, len(c)-1)
		for i, w := range c[1:] {
			want[i] = strings.ReplaceAll(w, projectMarker, dir)
		}
		var out bytes.Buffer
		err := writeArgv(argvEnv(c[0]), sub, &out)
		got, terminated := strings.CutSuffix(out.String(), string(rune(wordTerminator)))
		words := strings.Split(got, string(rune(wordTerminator)))
		if err != nil || !terminated || !slices.Equal(words, want) {
			t.Errorf(errArgvWords, php.EnvCommand, c[0], out.String(), err, want)
		}
	}
}

func TestArgvFailsWithoutAProjectOrACommand(t *testing.T) {
	t.Parallel()

	_, sub := argvProject(t)
	if err := writeArgv(argvEnv(quoteMissing), sub, &bytes.Buffer{}); !errors.Is(err, php.ErrUnterminatedQuote) {
		t.Errorf(errArgvProblem, php.EnvCommand, err, php.ErrUnterminatedQuote)
	}
	if err := writeArgv(argvEnv(token.TextNone), t.TempDir(), &bytes.Buffer{}); !errors.Is(err, project.ErrNotFound) {
		t.Errorf(errArgvProblem, project.ArtisanFile, err, project.ErrNotFound)
	}
}
