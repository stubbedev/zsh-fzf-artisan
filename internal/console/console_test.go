package console_test

import (
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
)

func listFixture(t *testing.T) []console.Command {
	t.Helper()
	data, err := os.ReadFile("testdata/list.json")
	if err != nil {
		t.Fatal(err)
	}
	commands, err := console.DecodeList(data)
	if err != nil {
		t.Fatal(err)
	}
	return commands
}

func TestDecodeList(t *testing.T) {
	t.Parallel()

	want := []console.Command{
		{
			Name:        "app:sync",
			Description: "Sync things",
			Aliases:     []string{"sync"},
			Arguments:   []console.Argument{{Name: "source", Description: "The source", Required: true}},
			Options: []console.Option{
				{Name: "mode", Shortcuts: []string{"m", "M"}, Description: "Mode", Default: "a b", AcceptValue: true},
				{Name: "force", Description: "Force"},
				{Name: "path", Description: "Paths", AcceptValue: true, ValueRequired: true, Multiple: true},
				{Name: "step", Description: "Step", Default: "5", AcceptValue: true, ValueRequired: true},
				{Name: "on", Description: "On", Default: "true", AcceptValue: true},
			},
		},
		{Name: "schedule:finish", Description: "Finish", Hidden: true},
	}
	if got := listFixture(t); !reflect.DeepEqual(got, want) {
		t.Errorf("DecodeList:\n%+v\nwant:\n%+v", got, want)
	}
}

func TestCodecRoundTrip(t *testing.T) {
	t.Parallel()

	commands := listFixture(t)
	data := console.Encode(commands)
	if got := console.Decode(data); !reflect.DeepEqual(got, commands) {
		t.Errorf("Decode(Encode):\n%+v\nwant:\n%+v", got, commands)
	}
	for name, want := range map[string]console.Command{"app:sync": commands[0], "sync": commands[0], "schedule:finish": commands[1]} {
		got, ok := console.Lookup(data, name)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("Lookup(%q) = %+v, %v; want %+v", name, got, ok, want)
		}
	}
	if _, ok := console.Lookup(data, "app"); ok {
		t.Error("Lookup matched a prefix")
	}
}

func TestParseSignature(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		signature string
		want      console.Command
	}{
		{
			name:      "arguments",
			signature: "mail:send {user} {when?} {ids*} {tags?*} {queue=default} {list=*a,b}",
			want: console.Command{Name: "mail:send", Arguments: []console.Argument{
				{Name: "user", Required: true},
				{Name: "when"},
				{Name: "ids", Required: true, Array: true},
				{Name: "tags", Array: true},
				{Name: "queue"},
				{Name: "list", Array: true},
			}},
		},
		{
			name:      "options",
			signature: "app:go {--force} {--mode=} {--Q|queue=default} {--id=*} {--tag=*x,y}",
			want: console.Command{Name: "app:go", Options: []console.Option{
				{Name: "force"},
				{Name: "mode", AcceptValue: true},
				{Name: "queue", Shortcuts: []string{"Q"}, AcceptValue: true, Default: "default"},
				{Name: "id", AcceptValue: true, Multiple: true},
				{Name: "tag", AcceptValue: true, Multiple: true},
			}},
		},
		{
			name: "descriptions over lines",
			signature: `app:sync
				{source : Where to sync from}
				{--m|mode=fast : How:fast or safe}`,
			want: console.Command{
				Name:      "app:sync",
				Arguments: []console.Argument{{Name: "source", Required: true, Description: "Where to sync from"}},
				Options:   []console.Option{{Name: "mode", Shortcuts: []string{"m"}, AcceptValue: true, Default: "fast", Description: "How:fast or safe"}},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := console.ParseSignature(tc.signature); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ParseSignature(%q):\n%+v\nwant:\n%+v", tc.signature, got, tc.want)
			}
		})
	}
}

func TestWithGlobals(t *testing.T) {
	t.Parallel()

	own := []console.Option{
		{Name: "key", AcceptValue: true},
		{Name: "env", Description: "The environment to be encrypted", AcceptValue: true},
		{Name: "force"},
	}
	got := console.WithGlobals(own)
	if len(got) != len(own)+len(console.GlobalOptions)-1 {
		t.Fatalf("WithGlobals kept %d options, want %d", len(got), len(own)+len(console.GlobalOptions)-1)
	}
	env := console.GlobalOptions[slices.IndexFunc(console.GlobalOptions, func(o console.Option) bool { return o.Name == "env" })]
	if !reflect.DeepEqual(got[1], env) {
		t.Errorf("a command's own --env = %+v, want the application's %+v in place", got[1], env)
	}
	if got[0].Name != "key" || got[2].Name != "force" || got[3].Name != console.GlobalOptions[0].Name {
		t.Errorf("order = %v, want own options first, then the remaining globals", got)
	}
	if own[1].Description != "The environment to be encrypted" {
		t.Errorf("WithGlobals modified its argument")
	}
}
