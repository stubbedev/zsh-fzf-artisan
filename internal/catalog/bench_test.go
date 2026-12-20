package catalog_test

import (
	"strconv"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
)

const (
	benchPrefixCases = "bench_prefixes.cases"
	benchPrefixes    = 2
)

func BenchmarkValuesLargeSet(b *testing.B) {
	prefixes := casefile.Fixed(b, benchPrefixCases, benchPrefixes)[0]
	testPrefix, keyPrefix := prefixes[0], prefixes[1]
	var c catalog.Catalog
	for i := range 22000 {
		c[catalog.Tests] = append(c[catalog.Tests], complete.Candidate{Value: testPrefix + strconv.Itoa(i)})
		c[catalog.ConfigKeys] = append(c[catalog.ConfigKeys], complete.Candidate{Value: keyPrefix + strconv.Itoa(i%2000)})
	}
	data := c.Encode()
	b.ReportAllocs()
	for b.Loop() {
		if got := catalog.Values(data, catalog.Tests); len(got) != 22000 {
			b.Fatal(len(got))
		}
	}
}
