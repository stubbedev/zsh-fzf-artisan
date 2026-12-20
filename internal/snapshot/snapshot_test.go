package snapshot_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	roundTripCases  = "round_trip.cases"
	roundTripFields = 3
	corruptCases    = "corrupt.cases"

	errRoundTrip = "Decode(Encode) = %+v, want %+v"
	errCorrupt   = "Decode(%q) error = %v, want ErrCorrupt"
)

func roundTripSections(t *testing.T) (commands, defs, catalog []byte) {
	t.Helper()
	c := casefile.Fixed(t, roundTripCases, roundTripFields)[0]
	return []byte(c[0]), []byte(c[1]), []byte(c[2])
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	commands, defs, catalog := roundTripSections(t)
	s := snapshot.Snapshot{
		Origin: snapshot.OriginPHP, DefsAt: 1, ValuesAt: 2, CatalogAt: 3,
		Commands: commands, Defs: defs, Values: nil, Catalog: catalog,
	}
	got, err := snapshot.Decode(s.Encode())
	if err != nil {
		t.Fatal(err)
	}
	got.Values = nil
	if !reflect.DeepEqual(got, s) {
		t.Errorf(errRoundTrip, got, s)
	}
}

func TestDecodeRejectsCorruptData(t *testing.T) {
	t.Parallel()

	_, defs, _ := roundTripSections(t)
	valid := (&snapshot.Snapshot{Defs: defs}).Encode()
	corrupt := [][]byte{nil, valid[:len(valid)-1]}
	for _, c := range casefile.Strings(t, corruptCases) {
		corrupt = append(corrupt, []byte(c))
	}
	for _, data := range corrupt {
		if _, err := snapshot.Decode(data); !errors.Is(err, snapshot.ErrCorrupt) {
			t.Errorf(errCorrupt, data, err)
		}
	}
}
