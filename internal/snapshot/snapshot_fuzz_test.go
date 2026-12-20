package snapshot_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	errFuzzError     = "Decode(%q) error = %v, want ErrCorrupt"
	errFuzzReencode  = "Decode(Encode(%+v)) error = %v"
	errFuzzRoundTrip = "Decode(Encode(Decode(%q))) = %+v, want %+v"
)

func FuzzDecode(f *testing.F) {
	for _, c := range casefile.Fixed(f, roundTripCases, roundTripFields) {
		s := roundTripSnapshot(c)
		f.Add(s.Encode())
	}
	for _, c := range casefile.Strings(f, corruptCases) {
		f.Add([]byte(c))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := snapshot.Decode(data)
		if err != nil {
			if !errors.Is(err, snapshot.ErrCorrupt) {
				t.Fatalf(errFuzzError, data, err)
			}
			return
		}
		again, err := snapshot.Decode(s.Encode())
		if err != nil {
			t.Fatalf(errFuzzReencode, s, err)
		}
		if !reflect.DeepEqual(again, s) {
			t.Fatalf(errFuzzRoundTrip, data, again, s)
		}
	})
}
