package discover_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

var env = console.Option{Name: "env", AcceptValue: true, Description: "The environment the command should run under"}

func TestDiscover(t *testing.T) {
	t.Parallel()

	dir, err := filepath.Abs("testdata/project")
	if err != nil {
		t.Fatal(err)
	}
	p, err := project.Find(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := autoload.Load(p.Dir)
	if err != nil {
		t.Fatal(err)
	}
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	lib := phpsrc.NewLibrary(a)
	defer lib.Close()
	got, err := discover.Discover(discover.Inputs{Project: p, Packages: packages, Library: lib})
	if err != nil {
		t.Fatal(err)
	}

	want := []console.Command{
		{
			Name: "acme:go", Aliases: []string{"acme:run"}, Description: "Go, acme",
			Arguments: []console.Argument{{Name: "target", Array: true, Description: "Targets"}},
			Options: []console.Option{
				{Name: "color", Shortcuts: []string{"c"}, Description: "Colour output"},
				{Name: "no-color", Description: `Negate the "--color" option`},
				env,
			},
		},
		{
			Name: "acme:invoke", Description: "Invokable",
			Arguments: []console.Argument{
				{Name: "user-name", Description: "Who to greet", Required: true},
				{Name: "title"},
				{Name: "tags", Array: true},
			},
			Options: []console.Option{
				{Name: "shout", Shortcuts: []string{"s"}, Description: "Shout it"},
				{Name: "color"},
				{Name: "no-color", Description: `Negate the "--color" option`},
				{Name: "repeat", Description: "Times", Default: "1", AcceptValue: true, ValueRequired: true},
				{Name: "only", AcceptValue: true, ValueRequired: true, Multiple: true},
				env,
			},
		},
		{Name: "acme:sweep", Options: []console.Option{env}},
		{
			Name: "billing:charge", Description: "Charge customers",
			Arguments: []console.Argument{{Name: "tier", Required: true, Description: "The tier"}},
			Options:   []console.Option{{Name: "dry-run"}, env},
		},
		{Name: "billing:invoice", Options: []console.Option{env}},
		{Name: "jobs:registered", Options: []console.Option{env}},
		{
			Name: "legacy:run", Description: "Run the legacy thing", Hidden: true,
			Arguments: []console.Argument{{Name: "name", Required: true, Description: "The name"}},
			Options: []console.Option{
				{Name: "queue", Shortcuts: []string{"Q"}, Description: "Queues", AcceptValue: true, Multiple: true},
				{Name: "force", Description: "Force it"},
				{Name: "limit", Shortcuts: []string{"l"}, Description: "Limit", Default: "10", AcceptValue: true, ValueRequired: true},
				env,
			},
		},
		{
			Name: "mail:send", Description: "Send a marketing email",
			Arguments: []console.Argument{{Name: "user", Required: true}},
			Options:   []console.Option{{Name: "queue", AcceptValue: true}, env},
		},
	}
	if !reflect.DeepEqual(got.Commands, want) {
		t.Errorf("commands:\n%+v\nwant:\n%+v", got.Commands, want)
	}

	path := func(rel string) string { return filepath.Join(dir, rel) }
	wantSources := map[string][]extract.Source{
		"acme:go":         {{Path: path("vendor/acme/pkg/src/Console/AcmeCommand.php")}},
		"acme:invoke":     {{Path: path("vendor/acme/pkg/src/Console/InvokableCommand.php")}},
		"acme:sweep":      {{Path: path("vendor/acme/pkg/src/Cli/Sweep.php")}},
		"billing:charge":  {{Path: path("app/Billing/Console/Commands/ChargeCommand.php")}},
		"billing:invoice": {{Path: path("Modules/Billing/Console/InvoiceCommand.php")}},
		"jobs:registered": {{Path: path("app/Jobs/RegisteredCommand.php")}},
		"legacy:run":      {{Path: path("app/Console/Commands/Legacy.php")}, {Path: path("app/Console/Commands/BaseLegacy.php")}},
		"mail:send":       {{Path: path("routes/console.php"), Command: "mail:send"}},
	}
	if !reflect.DeepEqual(got.Sources, wantSources) {
		t.Errorf("sources:\n%v\nwant:\n%v", got.Sources, wantSources)
	}
}
