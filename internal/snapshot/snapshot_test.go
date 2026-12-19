package snapshot_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

func TestRoundTrip(t *testing.T) {
	t.Parallel()

	s := snapshot.Snapshot{
		Origin: snapshot.OriginPHP, DefsAt: 1, ValuesAt: 2, CatalogAt: 3,
		Commands: []byte("Artisan Command\na\t\n"), Defs: []byte("C\ta\n"), Values: nil, Catalog: []byte("# catalog\n"),
	}
	got, err := snapshot.Decode(s.Encode())
	if err != nil {
		t.Fatal(err)
	}
	got.Values = nil
	if !reflect.DeepEqual(got, s) {
		t.Errorf("Decode(Encode) = %+v, want %+v", got, s)
	}
}

func TestDecodeRejectsCorruptData(t *testing.T) {
	t.Parallel()

	valid := (&snapshot.Snapshot{Defs: []byte("C\ta\n")}).Encode()
	for _, data := range [][]byte{nil, []byte("nonsense\n"), valid[:len(valid)-1], []byte("artisan-comp-snapshot-2 9 0 0 0 0 0 0 0\n")} {
		if _, err := snapshot.Decode(data); !errors.Is(err, snapshot.ErrCorrupt) {
			t.Errorf("Decode(%q) error = %v, want ErrCorrupt", data, err)
		}
	}
}
