package php_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/golden"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	splitCases       = "split.cases"
	splitErrorCases  = "split_errors.cases"
	joinCases        = "join.cases"
	resolveCases     = "resolve.json"
	collectCases     = "collect.json"
	lookupCases      = "lookup.cases"
	liveCases        = "live.cases"
	liveFields       = 5
	runtimeLive      = "runtime_live.cases"
	runtimeLiveWords = 4
	runtimeProject   = "runtime"
	countCases       = "count.cases"
	countFields      = 2
	argvScript       = "argv.sh"
	scriptGolden     = "script_argv"
	artisanGolden    = "artisan_argv"
	commandGolden    = "command_line_argv"
	commandLine      = "command_line.cases"
	scriptInput      = "<?php echo 1;"
	listArg          = "list"
	valuesArg        = "--values"
	containerRoot    = "/srv/app"
	vendorBin        = "vendor/bin"
	vendorMarker     = "{vendor}"
	projectMarker    = "{project}"
	binDir           = "/usr/bin/"
	scriptMode       = 0o700
	wantValues       = "values"
	wantMigrations   = "migrations"
	candidateJoin    = "="
	errorQuote       = "quote"
	errorEscape      = "escape"
	errorEmpty       = "empty"
	lookupFixedWords = 4
	scriptMarker     = "{argv}"

	errSplit     = "Split(%q) = %q, want %q"
	errSplitErr  = "Split(%q) error = %v, want %v"
	errJoin      = "Join(%q) = %q, want %q"
	errResolve   = "%s: Resolve = %+v, %v; want words %q, artisan %q, source %q"
	errArgv      = "%s: Argv = %q, want %q"
	errCollect   = "%s: %s = %q, want %q"
	errCalls     = "%s: calls = %q, want %q"
	errLookup    = "LookupValues(%q, %s, %v) = %v, want %v"
	errLive      = "Live(%q, %s, %v) = %v, want %v"
	errCount     = "Count(%q) = %d, want %d"
	errProblems  = "runtime collection problems: %q"
	errWantName  = "unknown want %q"
	errKindName  = "unknown kind %q"
	errErrorName = "unknown error %q"
)

var splitErrors = map[string]error{errorQuote: php.ErrUnterminatedQuote, errorEscape: php.ErrTrailingEscape, errorEmpty: php.ErrNoWords}

func TestSplit(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Read(t, splitCases) {
		got, err := php.Split(c[0])
		if err != nil || !slices.Equal(got, c[1:]) {
			t.Errorf(errSplit, c[0], got, c[1:])
		}
	}
	for _, c := range casefile.Fixed(t, splitErrorCases, 2) {
		want, ok := splitErrors[c[1]]
		if !ok {
			t.Fatalf(errErrorName, c[1])
		}
		if _, err := php.Split(c[0]); !errors.Is(err, want) {
			t.Errorf(errSplitErr, c[0], err, want)
		}
	}
}

func TestJoinQuotesForAShell(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Read(t, joinCases) {
		words, want := c[:len(c)-1], c[len(c)-1]
		if got := php.Join(words); got != want {
			t.Errorf(errJoin, words, got, want)
		}
		if back, err := php.Split(want); err != nil || !slices.Equal(back, words) {
			t.Errorf(errSplit, want, back, words)
		}
	}
}

type resolveCase struct {
	Name    string            `json:"name"`
	Env     map[string]string `json:"env"`
	Path    []string          `json:"path"`
	Sail    bool              `json:"sail"`
	Words   []string          `json:"words"`
	Artisan string            `json:"artisan"`
	Source  string            `json:"source"`
	Argv    []string          `json:"argv"`
}

func TestResolve(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.JSON[[]resolveCase](t, resolveCases) {
		p := project.Project{Dir: t.TempDir()}
		vendor := p.Path(vendorBin)
		if c.Sail {
			if err := os.MkdirAll(vendor, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(vendor, filepath.Base(php.SailScript)), nil, scriptMode); err != nil {
				t.Fatal(err)
			}
		}
		env := php.Env{
			Vars: hostenvtest.Isolated(t, c.Env),
			LookPath: func(name string) (string, error) {
				if filepath.IsAbs(name) {
					_, err := os.Stat(name)
					return name, err
				}
				if slices.Contains(c.Path, name) {
					return binDir + name, nil
				}
				return token.TextNone, os.ErrNotExist
			},
		}
		markers := strings.NewReplacer(vendorMarker, p.Path(project.VendorDir), projectMarker, p.Dir)
		want := make([]string, len(c.Words))
		for i, w := range c.Words {
			want[i] = markers.Replace(w)
		}
		wantArgv := make([]string, len(c.Argv))
		for i, w := range c.Argv {
			wantArgv[i] = markers.Replace(w)
		}
		r, err := php.Resolve(env, p)
		wantString := php.Join(append(slices.Clone(want), c.Artisan))
		if err != nil || !slices.Equal(r.Exec.Words(), want) || r.Exec.String() != wantString || r.Source.String() != c.Source {
			t.Errorf(errResolve, c.Name, r, err, want, c.Artisan, c.Source)
		}
		if got := r.Exec.Argv(p.Dir); !slices.Equal(got, wantArgv) {
			t.Errorf(errArgv, c.Name, got, wantArgv)
		}
	}
}

func TestExecRunsInTheProjectWithTheArtisanPathOfItsRoot(t *testing.T) {
	t.Parallel()

	script, err := filepath.Abs(filepath.Join(casefile.Dir, argvScript))
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := project.Project{Dir: dir}
	local := php.Exec{Binary: script}
	out, err := local.Artisan(t.Context(), p, listArg)
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, artisanGolden, strings.ReplaceAll(string(out), dir, vendorMarker))
	container := php.Exec{Binary: script, Args: []string{wantValues}, Root: containerRoot}
	out, err = container.Script(t.Context(), p, []byte(scriptInput), valuesArg)
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, scriptGolden, strings.ReplaceAll(string(out), dir, vendorMarker))
}

func TestCommandLineRunsPHPWithErrorsOnStderr(t *testing.T) {
	t.Parallel()

	script, err := filepath.Abs(filepath.Join(casefile.Dir, argvScript))
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	line := strings.ReplaceAll(casefile.Strings(t, commandLine)[0], scriptMarker, php.Join([]string{script}))
	env := php.Env{
		Vars:     hostenvtest.Isolated(t, map[string]string{php.EnvCommand: line}),
		LookPath: func(string) (string, error) { return token.TextNone, os.ErrNotExist },
	}
	out, err := php.Configured{Env: env}.Artisan(t.Context(), project.Project{Dir: dir}, listArg)
	if err != nil {
		t.Fatal(err)
	}
	checkGolden(t, commandGolden, strings.ReplaceAll(string(out), dir, vendorMarker))
}

type run struct {
	Out string `json:"out"`
	Err string `json:"err"`
}

type collectCase struct {
	Name       string     `json:"name"`
	Want       []string   `json:"want"`
	Runs       []run      `json:"runs"`
	Calls      [][]string `json:"calls"`
	Values     string     `json:"values"`
	Migrations string     `json:"migrations"`
}

type scripted struct {
	runs  []run
	calls [][]string
}

func (s *scripted) Artisan(context.Context, project.Project, ...string) ([]byte, error) {
	return nil, os.ErrInvalid
}

func (s *scripted) Script(_ context.Context, _ project.Project, _ []byte, args ...string) ([]byte, error) {
	s.calls = append(s.calls, args)
	r := s.runs[len(s.calls)-1]
	if r.Err != token.TextNone {
		return []byte(r.Out), errors.New(r.Err)
	}
	return []byte(r.Out), nil
}

var wants = map[string]php.Want{wantValues: php.WantValues, wantMigrations: php.WantMigrations}

func TestCollect(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.JSON[[]collectCase](t, collectCases) {
		var want php.Want
		for _, w := range c.Want {
			bit, ok := wants[w]
			if !ok {
				t.Fatalf(errWantName, w)
			}
			want |= bit
		}
		runner := &scripted{runs: c.Runs}
		rt := php.Collect(t.Context(), runner, project.Project{}, want)
		if !reflect.DeepEqual(runner.calls, c.Calls) {
			t.Errorf(errCalls, c.Name, runner.calls, c.Calls)
		}
		if string(rt.Values) != c.Values {
			t.Errorf(errCollect, c.Name, wantValues, rt.Values, c.Values)
		}
		if string(rt.Migrations) != c.Migrations {
			t.Errorf(errCollect, c.Name, wantMigrations, rt.Migrations, c.Migrations)
		}
	}
}

func caseRef(t *testing.T, kind, name string) console.Ref {
	t.Helper()
	k, ok := console.ParseKind(kind)
	if !ok {
		t.Fatalf(errKindName, kind)
	}
	return console.Ref{Kind: k, Name: name}
}

func TestLookupValues(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Read(t, lookupCases) {
		ref := caseRef(t, c[2], c[3])
		var want []complete.Candidate
		for _, pair := range c[lookupFixedWords:] {
			value, description, _ := strings.Cut(pair, candidateJoin)
			want = append(want, complete.Candidate{Value: value, Description: description})
		}
		if got := php.LookupValues([]byte(c[0]), c[1], ref); !reflect.DeepEqual(got, want) {
			t.Errorf(errLookup, c[0], c[1], ref, got, want)
		}
	}
}

func TestLive(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, liveCases, liveFields) {
		ref := caseRef(t, c[2], c[3])
		if got, want := php.Live([]byte(c[0]), c[1], ref), casefile.Bool(t, c[4]); got != want {
			t.Errorf(errLive, c[0], c[1], ref, got, want)
		}
	}
}

func TestRuntimeMarksLiveOnlyTheInputsACompleteOverrideAnswers(t *testing.T) {
	t.Parallel()

	dir, err := filepath.Abs(filepath.Join(casefile.Dir, runtimeProject))
	if err != nil {
		t.Fatal(err)
	}
	rt := php.Collect(t.Context(), php.Exec{Binary: php.Default}, project.Project{Dir: dir}, php.WantValues)
	if problems := php.Problems(rt.Values); len(problems) > 0 {
		t.Fatalf(errProblems, problems)
	}
	for _, c := range casefile.Fixed(t, runtimeLive, runtimeLiveWords) {
		ref := caseRef(t, c[1], c[2])
		if got, want := php.Live(rt.Values, c[0], ref), casefile.Bool(t, c[3]); got != want {
			t.Errorf(errLive, rt.Values, c[0], ref, got, want)
		}
	}
}

func TestCount(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, countCases, countFields) {
		if got, want := php.Count([]byte(c[0])), casefile.Int(t, c[1]); got != want {
			t.Errorf(errCount, c[0], got, want)
		}
	}
}

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	golden.Check(t, filepath.Join(casefile.Dir, name+golden.Extension), got)
}
