package discover_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/golden"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	projectDir   = "testdata/project"
	commandsFile = "testdata/commands.json"

	applicationDir      = "testdata/application"
	applicationCommands = "testdata/application_commands.json"
	sourcesFile         = "sources"
	sourceFields        = 3
	processEnvCases     = "process_env.cases"
	processEnvFields    = 2
	processEnvCommands  = "testdata/process_env_commands" + golden.Extension
	processEnvConsulted = "testdata/process_env_consulted" + golden.Extension

	errCommands = "commands:\n%+v\nwant:\n%+v"
	errSources  = "sources:\n%v\nwant:\n%v"
)

func discoverFixture(t *testing.T, rel string, vars map[string]string) (string, discover.Result) {
	t.Helper()
	dir, err := filepath.Abs(rel)
	if err != nil {
		t.Fatal(err)
	}
	p, err := project.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	env := hostenvtest.Isolated(t, vars)
	c, err := p.Composer(env.Composer())
	if err != nil {
		t.Fatal(err)
	}
	a := autoload.New(p.Dir, env.Composer(), &cache.Memo{})
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	lib := phpsrc.NewLibrary(a)
	defer lib.Close()
	got, err := discover.Discover(discover.Inputs{Project: p, Composer: c, Packages: packages, Library: lib, Walker: walk.New(&cache.Memo{}), LookupEnv: env.Lookup})
	if err != nil {
		t.Fatal(err)
	}
	return dir, got
}

func decodeList(t *testing.T, path string) []console.Command {
	t.Helper()
	list, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	commands, err := console.DecodeList(list)
	if err != nil {
		t.Fatal(err)
	}
	return commands
}

func TestDiscoverApplicationOptions(t *testing.T) {
	t.Parallel()

	_, got := discoverFixture(t, applicationDir, nil)
	if want := decodeList(t, applicationCommands); !reflect.DeepEqual(got.Commands, want) {
		t.Errorf(errCommands, got.Commands, want)
	}
}

func TestDiscover(t *testing.T) {
	t.Parallel()

	dir, got := discoverFixture(t, projectDir, nil)
	want := decodeList(t, commandsFile)
	for i := range want {
		want[i].Options = console.WithGlobals(want[i].Options, console.GlobalOptions)
	}
	if !reflect.DeepEqual(got.Commands, want) {
		t.Errorf(errCommands, got.Commands, want)
	}

	wantSources := map[string][]extract.Source{}
	for _, c := range casefile.Fixed(t, sourcesFile, sourceFields) {
		name, rel, command := c[0], c[1], c[2]
		wantSources[name] = append(wantSources[name], extract.Source{Path: filepath.Join(dir, rel), Command: command})
	}
	if !reflect.DeepEqual(got.Sources, wantSources) {
		t.Errorf(errSources, got.Sources, wantSources)
	}
}

func lines(list []string) string {
	var b strings.Builder
	for _, s := range list {
		b.WriteString(s)
		b.WriteString(token.TextNewline)
	}
	return b.String()
}

func TestDiscoverPrefersProcessEnvironmentOverDotenv(t *testing.T) {
	t.Parallel()

	env := map[string]string{}
	for _, c := range casefile.Fixed(t, processEnvCases, processEnvFields) {
		env[c[0]] = c[1]
	}
	_, got := discoverFixture(t, applicationDir, env)
	names := make([]string, len(got.Commands))
	for i, c := range got.Commands {
		names[i] = c.Name
	}
	golden.Check(t, processEnvCommands, lines(names))
	golden.Check(t, processEnvConsulted, lines(got.Env))
}
