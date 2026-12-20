package console_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
)

const (
	listInput         = "list.json"
	listWant          = "list_want.json"
	lookupCases       = "lookup.cases"
	lookupMissing     = "lookup_missing.cases"
	signatureCases    = "signatures.json"
	ownOptionsFixture = "own_options.json"
	sharedCases       = "shared_options.json"
	extendFixture     = "extend.json"
	mapValuesCases    = "map_values.cases"
	mapValuesFields   = 2
	kindCases         = "kinds.cases"
	kindFields        = 2

	errDecodeList    = "DecodeList:\n%+v\nwant:\n%+v"
	errRoundTrip     = "Decode(Encode):\n%+v\nwant:\n%+v"
	errLookup        = "Lookup(%q) = %+v, %v; want %+v"
	errLookupPrefix  = "Lookup(%q) matched a prefix"
	errParse         = "ParseSignature(%q):\n%+v\nwant:\n%+v"
	errGlobalsKept   = "WithGlobals kept %d options, want %d"
	errGlobalInPlace = "a command's own --env = %+v, want the application's %+v in place"
	errGlobalsOrder  = "order = %v, want own options first, then the remaining globals"
	errGlobalsMutate = "WithGlobals modified its argument: %+v, want %+v"
	errShared        = "%s: SharedOptions = %+v, want %+v"
	errExtend        = "Extend = %+v, want %+v"
	errExtendMutate  = "Extend modified its arguments: %+v, %+v"
	errOptionsCodec  = "DecodeOptions(EncodeOptions) = %+v, want %+v"
	errMapValues     = "MapValues(%q) = %q, want %q"
	errParseKind     = "ParseKind(%q) = %v, %v; want a kind named %[1]q: %v"
)

type sharedCase struct {
	Name     string
	Commands []console.Command
	Want     []console.Option
}

type extendCase struct {
	Own  []console.Option
	More []console.Option
	Want []console.Option
}

type signatureCase struct {
	Name      string
	Signature string
	Want      console.Command
}

func listFixture(t *testing.T) []console.Command {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(casefile.Dir, listInput))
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

	want := casefile.JSON[[]console.Command](t, listWant)
	if got := listFixture(t); !reflect.DeepEqual(got, want) {
		t.Errorf(errDecodeList, got, want)
	}
}

func TestCodecRoundTrip(t *testing.T) {
	t.Parallel()

	commands := listFixture(t)
	data := console.Encode(commands)
	if got := console.Decode(data); !reflect.DeepEqual(got, commands) {
		t.Errorf(errRoundTrip, got, commands)
	}
	for _, c := range casefile.Fixed(t, lookupCases, 2) {
		name, want := c[0], commands[casefile.Int(t, c[1])]
		got, ok := console.Lookup(data, name)
		if !ok || !reflect.DeepEqual(got, want) {
			t.Errorf(errLookup, name, got, ok, want)
		}
	}
	for _, name := range casefile.Strings(t, lookupMissing) {
		if _, ok := console.Lookup(data, name); ok {
			t.Errorf(errLookupPrefix, name)
		}
	}
}

func TestParseSignature(t *testing.T) {
	t.Parallel()

	for _, tc := range casefile.JSON[[]signatureCase](t, signatureCases) {
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()

			if got := console.ParseSignature(tc.Signature); !reflect.DeepEqual(got, tc.Want) {
				t.Errorf(errParse, tc.Signature, got, tc.Want)
			}
		})
	}
}

func TestWithGlobals(t *testing.T) {
	t.Parallel()

	own := casefile.JSON[[]console.Option](t, ownOptionsFixture)
	pristine := casefile.JSON[[]console.Option](t, ownOptionsFixture)
	got := console.WithGlobals(own, console.GlobalOptions)
	if len(got) != len(own)+len(console.GlobalOptions)-1 {
		t.Fatalf(errGlobalsKept, len(got), len(own)+len(console.GlobalOptions)-1)
	}
	env := console.GlobalOptions[slices.IndexFunc(console.GlobalOptions, func(o console.Option) bool { return o.Name == console.OptionEnv })]
	if !reflect.DeepEqual(got[1], env) {
		t.Errorf(errGlobalInPlace, got[1], env)
	}
	if got[0].Name != pristine[0].Name || got[2].Name != pristine[2].Name || got[3].Name != console.GlobalOptions[0].Name {
		t.Errorf(errGlobalsOrder, got)
	}
	if !reflect.DeepEqual(own, pristine) {
		t.Errorf(errGlobalsMutate, own, pristine)
	}
}

func TestSharedOptions(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.JSON[[]sharedCase](t, sharedCases) {
		if got := console.SharedOptions(c.Commands); !reflect.DeepEqual(got, c.Want) {
			t.Errorf(errShared, c.Name, got, c.Want)
		}
	}
}

func TestExtendKeepsOwnOptionsAndFlags(t *testing.T) {
	t.Parallel()

	c := casefile.JSON[extendCase](t, extendFixture)
	pristine := casefile.JSON[extendCase](t, extendFixture)
	if got := console.Extend(c.Own, c.More); !reflect.DeepEqual(got, c.Want) {
		t.Errorf(errExtend, got, c.Want)
	}
	if !reflect.DeepEqual(c.Own, pristine.Own) || !reflect.DeepEqual(c.More, pristine.More) {
		t.Errorf(errExtendMutate, c.Own, c.More)
	}
}

func TestOptionsCodecRoundTrip(t *testing.T) {
	t.Parallel()

	want := casefile.JSON[extendCase](t, extendFixture).More
	if got := console.DecodeOptions(console.EncodeOptions(want)); !reflect.DeepEqual(got, want) {
		t.Errorf(errOptionsCodec, got, want)
	}
}

func TestMapValuesLeavesOptionNamesAlone(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, mapValuesCases, mapValuesFields) {
		words, want := strings.Fields(c[0]), strings.Fields(c[1])
		if got := console.MapValues(words, strings.ToUpper); !slices.Equal(got, want) {
			t.Errorf(errMapValues, words, got, want)
		}
	}
}

func TestParseKind(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, kindCases, kindFields) {
		kind, ok := console.ParseKind(c[0])
		if want := casefile.Bool(t, c[1]); ok != want || ok && kind.String() != c[0] {
			t.Errorf(errParseKind, c[0], kind, ok, want)
		}
	}
}
