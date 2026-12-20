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
	roundTripFields = 8
	corruptCases    = "corrupt.cases"
	outdatedCases   = "outdated.cases"

	errRoundTrip = "Decode(Encode) = %+v, want %+v"
	errCorrupt   = "Decode(%q) error = %v, want ErrCorrupt"
	errOutdated  = "Decode(%q) error = %v, want ErrOutdated"
)

func roundTripSnapshot(c []string) snapshot.Snapshot {
	return snapshot.Snapshot{
		Origin: snapshot.OriginPHP, DefsAt: 1, ValuesAt: 2, CatalogAt: 3, RuntimeAt: 4, MigrationsAt: 5,
		Commands: []byte(c[0]), Defs: []byte(c[1]), Catalog: []byte(c[2]), Runtime: []byte(c[3]), Migrations: []byte(c[4]), Globals: []byte(c[5]), ConsoleDirs: []byte(c[6]), Env: []byte(c[7]),
	}
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	s := roundTripSnapshot(casefile.Fixed(t, roundTripCases, roundTripFields)[0])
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

	defs := roundTripSnapshot(casefile.Fixed(t, roundTripCases, roundTripFields)[0]).Defs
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

func TestDecodeReportsOtherVersionsAsOutdated(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Strings(t, outdatedCases) {
		if _, err := snapshot.Decode([]byte(c)); !errors.Is(err, snapshot.ErrOutdated) || !errors.Is(err, snapshot.ErrCorrupt) {
			t.Errorf(errOutdated, c, err)
		}
	}
}
