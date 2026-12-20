package complete_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
)

func TestScanPriorWords(t *testing.T) {
	t.Parallel()

	takesValue := func(w string) bool { return w == "--mode" || w == "-m" || w == "--queue" }
	tests := []struct {
		name           string
		prior          []string
		filled         int
		positionalOnly bool
	}{
		{"plain positionals", []string{"github", "web"}, 2, false},
		{"empty word is not a positional", []string{"github", ""}, 1, false},
		{"value option consumes next word", []string{"--mode", "fast", "source"}, 1, false},
		{"inline value consumes nothing", []string{"--mode=fast", "source"}, 1, false},
		{"flag consumes nothing", []string{"--force", "source"}, 1, false},
		{"double dash switches to positionals", []string{"--", "-x", "value"}, 2, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			filled, positionalOnly := complete.ScanPriorWords(tc.prior, takesValue)
			if filled != tc.filled || positionalOnly != tc.positionalOnly {
				t.Errorf("ScanPriorWords(%q) = %d, %v; want %d, %v", tc.prior, filled, positionalOnly, tc.filled, tc.positionalOnly)
			}
		})
	}
}

func TestOptionUsed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		prior []string
		flags []string
		want  bool
	}{
		{[]string{"--mode"}, []string{"--mode", "-m"}, true},
		{[]string{"-m"}, []string{"--mode", "-m"}, true},
		{[]string{"--mode=fast"}, []string{"--mode", "-m"}, true},
		{[]string{"-m=fast"}, []string{"--mode", "-m"}, true},
		{[]string{"--modeless"}, []string{"--mode", "-m"}, false},
		{[]string{"source"}, []string{"--mode", "-m"}, false},
		{[]string{"source"}, []string{"--force", ""}, false},
		{[]string{"-b=x"}, []string{"--all", "-a", "-b"}, true},
		{[]string{"-c"}, []string{"--all", "-a", "-b"}, false},
	}
	for _, tc := range tests {
		if got := complete.OptionUsed(tc.prior, tc.flags); got != tc.want {
			t.Errorf("OptionUsed(%q, %q) = %v, want %v", tc.prior, tc.flags, got, tc.want)
		}
	}
}

type fakeValues struct {
	static map[console.Ref][]string
	native map[string][]string
}

func (f fakeValues) Static(ref console.Ref) []string { return f.static[ref] }
func (f fakeValues) Native(key string) []string      { return f.native[key] }

var syncCommand = console.Command{
	Name: "app:sync",
	Arguments: []console.Argument{
		{Name: "command", Required: true},
		{Name: "source", Required: true},
		{Name: "target"},
		{Name: "rest", Array: true},
	},
	Options: []console.Option{
		{Name: "mode", Shortcuts: []string{"m"}, Description: "Mode", AcceptValue: true, ValueRequired: true, Default: "fast"},
		{Name: "path", Description: "Paths", AcceptValue: true, Multiple: true},
		{Name: "file", Description: "A file", AcceptValue: true, ValueRequired: true},
		{Name: "force", Description: "Force"},
		{Name: "level", Description: "A level", AcceptValue: true, ValueRequired: true},
	},
}

var syncValues = fakeValues{
	static: map[console.Ref][]string{
		{Kind: console.KindArgument, Name: "source"}: {"github", "gitlab"},
		{Kind: console.KindOption, Name: "mode"}:     {"fast", "slow"},
		{Kind: console.KindOption, Name: "path"}:     {"a.php", "b.php"},
	},
	native: map[string][]string{"arg:target": {"runtime"}},
}

func TestArgs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		words   []string
		current int
		want    string
	}{
		{
			name:    "positional values and options",
			words:   []string{"artisan", "app:sync", ""},
			current: 3,
			want: "Artisan Args\ngithub\t<source> value\ngitlab\t<source> value\n" +
				"--mode=\t(-m) Mode (default: fast)\n-m=\tMode (default: fast)\n" +
				"--path=\tPaths [optional value] [repeatable]\n--file=\tA file\n--force\tForce\n--level=\tA level\n",
		},
		{
			name:    "filled positional asks the native bridge for the next one",
			words:   []string{"artisan", "app:sync", "github", "--force", ""},
			current: 5,
			want: "Artisan Args\nruntime\t<target> value\n" +
				"--mode=\t(-m) Mode (default: fast)\n-m=\tMode (default: fast)\n" +
				"--path=\tPaths [optional value] [repeatable]\n--file=\tA file\n--level=\tA level\n",
		},
		{
			name:    "inline option value",
			words:   []string{"artisan", "app:sync", "--mode="},
			current: 3,
			want:    "Artisan --mode\n--mode=fast\tvalue for --mode\n--mode=slow\tvalue for --mode\n",
		},
		{
			name:    "shortcut inline value",
			words:   []string{"artisan", "app:sync", "-m=s"},
			current: 3,
			want:    "Artisan -m\n-m=fast\tvalue for --mode\n-m=slow\tvalue for --mode\n",
		},
		{
			name:    "repeatable option allows multi-select",
			words:   []string{"artisan", "app:sync", "--path="},
			current: 3,
			want:    "MULTI\tArtisan --path\n--path=a.php\tvalue for --path\n--path=b.php\tvalue for --path\n",
		},
		{
			name:    "space-separated option value",
			words:   []string{"artisan", "app:sync", "--mode", ""},
			current: 4,
			want:    "Artisan --mode\nfast\tvalue for --mode\nslow\tvalue for --mode\n",
		},
		{
			name:    "path-shaped option without values completes files",
			words:   []string{"artisan", "app:sync", "--file="},
			current: 3,
			want:    "Artisan --file\n__ARTISAN_FILES__\n",
		},
		{
			name:    "inline value of an option with no known values offers nothing",
			words:   []string{"artisan", "app:sync", "--level="},
			current: 3,
			want:    "Artisan --level\n",
		},
		{
			name:    "separate value of an option with no known values offers nothing",
			words:   []string{"artisan", "app:sync", "--level", ""},
			current: 4,
			want:    "Artisan --level\n",
		},
		{
			name:    "after a double dash only positionals",
			words:   []string{"artisan", "app:sync", "--", ""},
			current: 4,
			want:    "Artisan Args\ngithub\t<source> value\ngitlab\t<source> value\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := string(complete.Args(complete.Request{Words: tc.words, Current: tc.current}.Line(), &syncCommand, syncValues))
			if got != tc.want {
				t.Errorf("Args(%q):\n%s\nwant:\n%s", tc.words, got, tc.want)
			}
		})
	}
}

func TestLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		words     []string
		current   int
		want      complete.Line
		atCommand bool
	}{
		{"command word", []string{"artisan", "mig"}, 2, complete.Line{Current: "mig"}, true},
		{"after the command", []string{"artisan", "migrate", "--force", ""}, 4, complete.Line{Command: "migrate", Prior: []string{"--force"}, Previous: "--force"}, false},
		{"global flag before the command", []string{"artisan", "-v", "mig"}, 3, complete.Line{Prior: []string{"-v"}, Previous: "-v", Current: "mig"}, true},
		{"global value before the command", []string{"artisan", "--env", "local", "mig"}, 4, complete.Line{Prior: []string{"--env", "local"}, Previous: "local", Current: "mig"}, true},
		{"global value being typed", []string{"artisan", "--env", ""}, 3, complete.Line{Prior: []string{"--env"}, Previous: "--env"}, false},
		{"global option being typed", []string{"artisan", "--"}, 2, complete.Line{Current: "--"}, false},
		{"leading globals join the prior words", []string{"artisan", "--env=local", "-n", "migrate", "x", ""}, 6, complete.Line{Command: "migrate", Prior: []string{"--env=local", "-n", "x"}, Previous: "x"}, false},
		{"double dash makes the next word the command", []string{"artisan", "--", "migrate", ""}, 4, complete.Line{Command: "migrate", Prior: []string{"--"}}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := complete.Request{Words: tc.words, Current: tc.current}.Line()
			if !reflect.DeepEqual(got, tc.want) || got.AtCommand() != tc.atCommand {
				t.Errorf("Line(%q) = %+v (at command %v), want %+v (%v)", tc.words, got, got.AtCommand(), tc.want, tc.atCommand)
			}
		})
	}
}

func TestArgsBeforeTheCommandOffersApplicationOptions(t *testing.T) {
	t.Parallel()

	values := fakeValues{static: map[console.Ref][]string{{Kind: console.KindOption, Name: "env"}: {"testing"}}}
	got := string(complete.Args(complete.Request{Words: []string{"artisan", "-"}, Current: 2}.Line(), &complete.Application, values))
	for _, flag := range []string{"\n--help\t", "\n-h\t", "\n-v\t", "\n-vv\t", "\n-vvv\t", "\n--no-ansi\t", "\n-n\t", "\n--env=\t"} {
		if !strings.Contains(got, flag) {
			t.Errorf("missing %q in:\n%s", flag, got)
		}
	}
	got = string(complete.Args(complete.Request{Words: []string{"artisan", "--env="}, Current: 2}.Line(), &complete.Application, values))
	if want := "Artisan --env\n--env=testing\tvalue for --env\n"; got != want {
		t.Errorf("--env= before the command:\n%s\nwant:\n%s", got, want)
	}
}

func TestArgsSynthesizesTestPassthrough(t *testing.T) {
	t.Parallel()

	cmd := console.Command{Name: "test", Options: []console.Option{{Name: "parallel", Description: "Parallel"}}}
	values := fakeValues{static: map[console.Ref][]string{{Kind: console.KindOption, Name: "filter"}: {"UserTest"}}}
	got := string(complete.Args(complete.Request{Words: []string{"artisan", "test", "--filter="}, Current: 3}.Line(), &cmd, values))
	if want := "Artisan --filter\n--filter=UserTest\tvalue for --filter\n"; got != want {
		t.Errorf("--filter values:\n%s\nwant:\n%s", got, want)
	}
	got = string(complete.Args(complete.Request{Words: []string{"artisan", "test", "--group=x", ""}, Current: 4}.Line(), &cmd, values))
	want := "Artisan Args\n--parallel\tParallel\n--filter=\tFilter which tests to run (phpunit)\n" +
		"--exclude-group=\tExclude tests from the specified group(s) (phpunit)\n" +
		"--testsuite=\tOnly run tests from the specified test suite (phpunit)\n"
	if got != want {
		t.Errorf("listing:\n%s\nwant:\n%s", got, want)
	}
}

func TestCommandsAndNamespace(t *testing.T) {
	t.Parallel()

	commands := []console.Command{
		{Name: "about", Description: "About"},
		{Name: "_complete", Description: "Internal"},
		{Name: "schedule:finish", Description: "Hidden", Hidden: true},
		{Name: "make:model", Description: "Model"},
		{Name: "make:seeder", Description: "Seeder"},
		{Name: "migrate", Description: "Migrate"},
	}
	listing := complete.Commands(commands)
	if want := "Artisan Command\nabout\tAbout\nmake:model\tModel\nmake:seeder\tSeeder\nmigrate\tMigrate\n"; string(listing) != want {
		t.Errorf("Commands:\n%s\nwant:\n%s", listing, want)
	}
	if got, want := string(complete.Namespace(listing, "make")), "Artisan Namespace\nmake:model\tModel\nmake:seeder\tSeeder\n"; got != want {
		t.Errorf("Namespace:\n%s\nwant:\n%s", got, want)
	}
	if got := complete.Namespace(listing, "nope"); len(got) != 0 {
		t.Errorf("Namespace(nope) = %q, want empty", got)
	}
}

func TestPathLike(t *testing.T) {
	t.Parallel()

	for key, want := range map[string]bool{"path": true, "schema-path": true, "env_file": true, "dir": true, "pathfinder": false, "mode": false} {
		if got := complete.PathLike(key); got != want {
			t.Errorf("PathLike(%q) = %v, want %v", key, got, want)
		}
	}
}
