package console_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
)

const (
	errFuzzRead          = "reading seed %s: %v"
	errFuzzDecode        = "Decode(Encode(Decode(%q))):\n%+v\nwant:\n%+v"
	errFuzzLookup        = "Lookup(%q, %q) = %+v, %v; want %+v, %v"
	errFuzzListRoundTrip = "Decode(Encode(DecodeList(%q))):\n%+v\nwant:\n%+v"
	errFuzzSigRoundTrip  = "Decode(Encode(ParseSignature(%q))):\n%+v\nwant:\n%+v"
)

func readSeed(f *testing.F, name string) []byte {
	f.Helper()
	data, err := os.ReadFile(filepath.Join(casefile.Dir, name))
	if err != nil {
		f.Fatalf(errFuzzRead, name, err)
	}
	return data
}

func roundTrips(commands []console.Command) ([]console.Command, bool) {
	again := console.Decode(console.Encode(commands))
	return again, slices.EqualFunc(again, commands, func(a, b console.Command) bool { return reflect.DeepEqual(a, b) })
}

func lookupByDecode(commands []console.Command, name string) (console.Command, bool) {
	i := slices.IndexFunc(commands, func(c console.Command) bool {
		return c.Name == name || slices.Contains(c.Aliases, name)
	})
	if i < 0 {
		return console.Command{}, false
	}
	return commands[i], true
}

func FuzzDecode(f *testing.F) {
	commands, err := console.DecodeList(readSeed(f, listInput))
	if err != nil {
		f.Fatal(err)
	}
	encoded := console.Encode(commands)
	for _, c := range casefile.Fixed(f, lookupCases, 2) {
		f.Add(encoded, c[0])
	}
	for _, name := range casefile.Strings(f, lookupMissing) {
		f.Add(encoded, name)
	}
	f.Fuzz(func(t *testing.T, data []byte, name string) {
		commands := console.Decode(data)
		if again, ok := roundTrips(commands); !ok {
			t.Fatalf(errFuzzDecode, data, again, commands)
		}
		got, ok := console.Lookup(data, name)
		want, wantOK := lookupByDecode(commands, name)
		if ok != wantOK || !reflect.DeepEqual(got, want) {
			t.Fatalf(errFuzzLookup, data, name, got, ok, want, wantOK)
		}
	})
}

func FuzzDecodeList(f *testing.F) {
	f.Add(readSeed(f, listInput))
	f.Fuzz(func(t *testing.T, data []byte) {
		commands, err := console.DecodeList(data)
		if err != nil {
			return
		}
		if again, ok := roundTrips(commands); !ok {
			t.Fatalf(errFuzzListRoundTrip, data, again, commands)
		}
	})
}

func FuzzParseSignature(f *testing.F) {
	for _, tc := range casefile.JSON[[]signatureCase](f, signatureCases) {
		f.Add(tc.Signature)
	}
	f.Fuzz(func(t *testing.T, signature string) {
		commands := []console.Command{console.ParseSignature(signature)}
		if again, ok := roundTrips(commands); !ok {
			t.Fatalf(errFuzzSigRoundTrip, signature, again, commands)
		}
	})
}
