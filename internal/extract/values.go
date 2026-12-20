package extract

import (
	"bytes"
	"slices"
	"strings"
	"unicode"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

type Values map[console.Ref][]string

func (v Values) Add(ref console.Ref, values ...string) {
	for _, value := range values {
		if !strings.ContainsFunc(value, isWordRune) || strings.ContainsAny(value, snapshot.FieldBreaks) {
			continue
		}
		if !slices.Contains(v[ref], value) {
			v[ref] = append(v[ref], value)
		}
	}
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func (v Values) Refs() []console.Ref {
	refs := make([]console.Ref, 0, len(v))
	for r := range v {
		refs = append(refs, r)
	}
	slices.SortFunc(refs, func(a, b console.Ref) int {
		if a.Kind != b.Kind {
			return int(a.Kind) - int(b.Kind)
		}
		return strings.Compare(a.Name, b.Name)
	})
	return refs
}

const (
	codecSeparator = string(rune(snapshot.FieldSeparator))
	codecNewline   = string(rune(snapshot.RecordSeparator))
)

func (v Values) AppendEncoded(b []byte, command string) []byte {
	for _, r := range v.Refs() {
		for _, value := range v[r] {
			b = append(b, command...)
			b = append(b, codecSeparator...)
			b = append(b, r.Kind.String()...)
			b = append(b, codecSeparator...)
			b = append(b, r.Name...)
			b = append(b, codecSeparator...)
			b = append(b, value...)
			b = append(b, codecNewline...)
		}
	}
	return b
}

func Lookup(data []byte, command string, want console.Ref) []string {
	var out []string
	prefix := []byte(command + codecSeparator + want.Kind.String() + codecSeparator + want.Name + codecSeparator)
	for {
		i := bytes.Index(data, prefix)
		if i < 0 {
			return out
		}
		if i > 0 && data[i-1] != codecNewline[0] {
			data = data[i+1:]
			continue
		}
		rest := data[i+len(prefix):]
		value, after, _ := bytes.Cut(rest, []byte(codecNewline))
		out = append(out, string(value))
		data = after
	}
}

func Count(data []byte) int { return bytes.Count(data, []byte(codecNewline)) }
