package catalog_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	numSets = uint8(len(catalog.Catalog{}))

	errFuzzBreak     = "Values(%q, %d) returned %+v containing a record separator"
	errFuzzRoundTrip = "Values(Encode(%+v), %d) = %+v, want %+v"
)

func encodable(c complete.Candidate) (complete.Candidate, bool) {
	if c.Value == token.TextNone || strings.ContainsAny(c.Value, snapshot.FieldBreaks) {
		return c, false
	}
	if strings.ContainsAny(c.Description, snapshot.FieldBreaks) {
		c.Description = token.TextNone
	}
	return c, true
}

func FuzzValues(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte, set uint8, value, description string) {
		s := catalog.Set(set % numSets)
		catalog.Counts(data)
		existing := catalog.Values(data, s)
		for _, c := range existing {
			if strings.ContainsRune(c.Value+c.Description, snapshot.RecordSeparator) {
				t.Fatalf(errFuzzBreak, data, s, c)
			}
		}
		var c catalog.Catalog
		c[s] = append(slices.Clip(existing), complete.Candidate{Value: value, Description: description})
		var want []complete.Candidate
		for _, candidate := range c[s] {
			if kept, ok := encodable(candidate); ok {
				want = append(want, kept)
			}
		}
		if got := catalog.Values(c.Encode(), s); !slices.Equal(got, want) {
			t.Fatalf(errFuzzRoundTrip, c[s], s, got, want)
		}
	})
}
