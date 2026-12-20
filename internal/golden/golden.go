package golden

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stubbedev/php-parser-go/token"
)

const (
	Extension   = ".golden"
	updateFlag  = "update"
	updateUsage = "rewrite the golden files from the current output"
	fileMode    = 0o600
	errMismatch = "output differs from %s:\n%s"
	diffLine    = "line %d:\n got %s\nwant %s\n"
	diffLength  = "got %d lines, want %d\n"
)

var update = flag.Bool(updateFlag, false, updateUsage)

func Updating() bool { return *update }

func Check(tb testing.TB, path, got string) {
	tb.Helper()
	if *update {
		if err := os.WriteFile(path, []byte(got), fileMode); err != nil {
			tb.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		tb.Fatal(err)
	}
	if got != string(want) {
		tb.Errorf(errMismatch, path, Diff(got, string(want)))
	}
}

func Diff(got, want string) string {
	g, w := strings.Split(got, token.TextNewline), strings.Split(want, token.TextNewline)
	var b strings.Builder
	for i := range min(len(g), len(w)) {
		if g[i] != w[i] {
			fmt.Fprintf(&b, diffLine, i+1, g[i], w[i])
		}
	}
	if len(g) != len(w) {
		fmt.Fprintf(&b, diffLength, len(g), len(w))
	}
	return b.String()
}
