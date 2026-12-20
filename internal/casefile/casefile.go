package casefile

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	Dir         = "testdata"
	commentMark = "#"
	fieldSpace  = " \t"
	doubleQuote = '"'
	backQuote   = '`'
	errRead     = "reading cases from %s: %v"
	errField    = "%s:%d: %q: %v"
	errFieldsOf = "%s: case %d has %d fields, want %d"
	errValue    = "reading case field %q: %v"
	errJSON     = "reading JSON cases from %s: %v"
)

func Read(tb testing.TB, name string) [][]string {
	tb.Helper()
	path := filepath.Join(Dir, name)
	f, err := os.OpenInRoot(Dir, name)
	if err != nil {
		tb.Fatalf(errRead, path, err)
	}
	defer f.Close()
	var cases [][]string
	lines := bufio.NewScanner(f)
	for n := 1; lines.Scan(); n++ {
		line := lines.Text()
		if trimmed := strings.TrimLeft(line, fieldSpace); len(trimmed) == 0 || strings.HasPrefix(trimmed, commentMark) {
			continue
		}
		fields, err := splitFields(line)
		if err != nil {
			tb.Fatalf(errField, path, n, line, err)
		}
		cases = append(cases, fields)
	}
	if err := lines.Err(); err != nil {
		tb.Fatalf(errRead, path, err)
	}
	return cases
}

func Fixed(tb testing.TB, name string, fields int) [][]string {
	tb.Helper()
	cases := Read(tb, name)
	for i, c := range cases {
		if len(c) != fields {
			tb.Fatalf(errFieldsOf, name, i, len(c), fields)
		}
	}
	return cases
}

func Strings(tb testing.TB, name string) []string {
	tb.Helper()
	cases := Fixed(tb, name, 1)
	out := make([]string, len(cases))
	for i, c := range cases {
		out[i] = c[0]
	}
	return out
}

func splitFields(line string) ([]string, error) {
	var fields []string
	for line = strings.TrimLeft(line, fieldSpace); len(line) > 0; line = strings.TrimLeft(line, fieldSpace) {
		if line[0] != doubleQuote && line[0] != backQuote {
			end := strings.IndexAny(line, fieldSpace)
			if end < 0 {
				end = len(line)
			}
			fields = append(fields, line[:end])
			line = line[end:]
			continue
		}
		quoted, err := strconv.QuotedPrefix(line)
		if err != nil {
			return nil, err
		}
		field, err := strconv.Unquote(quoted)
		if err != nil {
			return nil, err
		}
		fields = append(fields, field)
		line = line[len(quoted):]
	}
	return fields, nil
}

func Int(tb testing.TB, field string) int {
	tb.Helper()
	n, err := strconv.Atoi(field)
	if err != nil {
		tb.Fatalf(errValue, field, err)
	}
	return n
}

func Bool(tb testing.TB, field string) bool {
	tb.Helper()
	b, err := strconv.ParseBool(field)
	if err != nil {
		tb.Fatalf(errValue, field, err)
	}
	return b
}

func JSON[T any](tb testing.TB, name string) T {
	tb.Helper()
	var v T
	data, err := os.ReadFile(filepath.Join(Dir, name))
	if err == nil {
		err = json.Unmarshal(data, &v)
	}
	if err != nil {
		tb.Fatalf(errJSON, name, err)
	}
	return v
}
