package extract_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	sourcesSeed = "fuzz_sources.txt"
	valuesSeed  = "fuzz_values.txt"
	seedKind    = uint8(console.KindArgument)

	errFuzzSeed    = "reading seed %s: %v"
	errFuzzSources = "DecodeSources(EncodeSources(DecodeSources(%q))) = %v, want %v"
	errFuzzLookup  = "Lookup(%q, %q, %+v) = %q, want %q"
)

func readSeed(f *testing.F, name string) []byte {
	f.Helper()
	data, err := os.ReadFile(filepath.Join(casefile.Dir, name))
	if err != nil {
		f.Fatalf(errFuzzSeed, name, err)
	}
	return data
}

func FuzzDecodeSources(f *testing.F) {
	f.Add(readSeed(f, sourcesSeed))
	f.Fuzz(func(t *testing.T, data []byte) {
		sources := extract.DecodeSources(data)
		if again := extract.DecodeSources(extract.EncodeSources(sources)); !reflect.DeepEqual(again, sources) {
			t.Fatalf(errFuzzSources, data, again, sources)
		}
	})
}

func FuzzLookup(f *testing.F) {
	data := readSeed(f, valuesSeed)
	f.Add(data, testCommand, testCommand, seedKind, testCommand)
	f.Fuzz(func(t *testing.T, data []byte, command, name string, kind uint8, value string) {
		ref := console.Ref{Kind: console.Kind(kind % uint8(console.KindOption+1)), Name: name}
		existing := extract.Lookup(data, command, ref)
		if strings.ContainsAny(command+name, snapshot.FieldBreaks) {
			return
		}
		added := extract.Values{}
		added.Add(ref, value)
		combined := append(slices.Concat(data, []byte{snapshot.RecordSeparator}), added.AppendEncoded(nil, command)...)
		want := slices.Concat(existing, added[ref])
		if got := extract.Lookup(combined, command, ref); !slices.Equal(got, want) {
			t.Fatalf(errFuzzLookup, combined, command, ref, got, want)
		}
	})
}
