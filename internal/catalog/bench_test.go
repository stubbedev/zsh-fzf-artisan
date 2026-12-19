package catalog_test

import (
	"strconv"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
)

func BenchmarkValuesLargeSet(b *testing.B) {
	var c catalog.Catalog
	for i := range 22000 {
		c[catalog.Tests] = append(c[catalog.Tests], "it handles the case number "+strconv.Itoa(i))
		c[catalog.ConfigKeys] = append(c[catalog.ConfigKeys], "app.key"+strconv.Itoa(i%2000))
	}
	data := c.Encode()
	b.ReportAllocs()
	for b.Loop() {
		if got := catalog.Values(data, catalog.Tests); len(got) != 22000 {
			b.Fatal(len(got))
		}
	}
}
