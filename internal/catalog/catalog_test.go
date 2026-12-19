package catalog_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

func build(t *testing.T) []byte {
	t.Helper()
	dir, err := filepath.Abs("testdata/project")
	if err != nil {
		t.Fatal(err)
	}
	a, err := autoload.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	p := project.Project{Dir: dir, Artisan: filepath.Join(dir, project.ArtisanFile)}
	c, err := catalog.Build(catalog.Inputs{Project: p, Packages: packages, Locator: a})
	if err != nil {
		t.Fatal(err)
	}
	return c.Encode()
}

func TestBuild(t *testing.T) {
	t.Parallel()

	data := build(t)
	tests := []struct {
		command string
		kind    console.Kind
		name    string
		want    []string
	}{
		{"cache:clear", console.KindArgument, "store", []string{"array", "redis"}},
		{"make:controller", console.KindOption, "model", []string{"Invoice", "User"}},
		{"make:controller", console.KindOption, "parent", []string{"Invoice", "User"}},
		{"db:seed", console.KindOption, "class", []string{"DatabaseSeeder"}},
		{"migrate:fresh", console.KindOption, "seeder", []string{"DatabaseSeeder"}},
		{"vendor:publish", console.KindOption, "provider", []string{`Acme\Pkg\AcmeServiceProvider`, `App\Providers\AppServiceProvider`}},
		{"vendor:publish", console.KindOption, "tag", []string{"acme-config", "acme-migrations", "app-assets", "migrations"}},
		{"queue:work", console.KindArgument, "connection", []string{"redis", "database"}},
		{"db", console.KindArgument, "connection", []string{"sqlite", "mysql"}},
		{"migrate", console.KindOption, "database", []string{"sqlite", "mysql"}},
		{"storage:link", console.KindOption, "disk", []string{"local", "s3"}},
		{"make:policy", console.KindOption, "guard", []string{"web", "api"}},
		{"auth:clear-resets", console.KindArgument, "name", []string{"users"}},
		{"queue:work", console.KindOption, "queue", []string{"default", "jobs"}},
		{"queue:monitor", console.KindArgument, "queues", []string{"default", "jobs"}},
		{"test", console.KindOption, "filter", []string{
			"ThingTest", "adds numbers", "itUsesAttribute", "itUsesDocblock", "itUsesFqcnAttribute", "math",
			"subtracts numbers", "testClassic", "testOne", "testTwo",
		}},
		{"test", console.KindOption, "group", []string{"integration", "legacy", "slow"}},
		{"test", console.KindOption, "testsuite", []string{"Feature", "Unit"}},
		{"migrate", console.KindOption, "path", []string{"database/migrations/2024_01_01_000000_create_users_table.php"}},
		{"db:table", console.KindArgument, "table", []string{"orders", "users"}},
		{"route:list", console.KindOption, "name", []string{"admin.dashboard", "home"}},
		{"route:list", console.KindOption, "path", []string{"admin/dashboard", "admin/users"}},
		{"route:list", console.KindOption, "method", []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"}},
		{"app:sync", console.KindOption, "env", []string{"local", "production"}},
		{"make:listener", console.KindOption, "event", []string{"UserRegistered"}},
		{"config:publish", console.KindArgument, "name", []string{"app", "broadcasting"}},
		{"completion", console.KindArgument, "shell", []string{"bash", "fish", "zsh"}},
		{"make:model", console.KindOption, "path", nil},
		{"backup:run", console.KindOption, "only-to-disk", []string{"local", "s3"}},
		{"queue:work", console.KindOption, "default-queue", []string{"default", "jobs"}},
		{"migrate", console.KindOption, "schema-path", nil},
		{"app:sync", console.KindOption, "class", nil},
	}
	for _, tc := range tests {
		var got []string
		if set, ok := catalog.For(tc.command, console.Ref{Kind: tc.kind, Name: tc.name}); ok {
			got = catalog.Values(data, set)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s %s %s = %q, want %q", tc.command, tc.kind, tc.name, got, tc.want)
		}
	}

	config, _ := catalog.For("config:show", console.Ref{Kind: console.KindArgument, Name: "config"})
	keys := catalog.Values(data, config)
	for _, k := range []string{"cache", "cache.default", "cache.stores", "cache.stores.redis", "cache.stores.redis.connection"} {
		if !slices.Contains(keys, k) {
			t.Errorf("config keys %q lack %q", keys, k)
		}
	}
}
