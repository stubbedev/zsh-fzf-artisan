package complete

import (
	"bytes"
	"fmt"

	"github.com/stubbedev/php-parser-go/token"
)

type Matching uint8

const (
	MatchAll Matching = iota
	MatchPrefix
	MatchSubsequence
)

const (
	matchAllName         = ""
	matchPrefixName      = "prefix"
	matchSubsequenceName = "subsequence"

	foldedSeparator = token.CharMinus
	foldedSnake     = token.CharUnderscore
	foldCaseShift   = token.CharLowerA - token.CharUpperA

	errMatching = "unknown matching %q, want %q or %q"
)

var matchingNames = [...]string{MatchAll: matchAllName, MatchPrefix: matchPrefixName, MatchSubsequence: matchSubsequenceName}

func (m Matching) String() string { return matchingNames[m] }

func ParseMatching(name string) (Matching, error) {
	for m := range Matching(len(matchingNames)) {
		if m.String() == name {
			return m, nil
		}
	}
	return MatchAll, fmt.Errorf(errMatching, name, matchPrefixName, matchSubsequenceName)
}

type Filter struct {
	Matching Matching
	Typed    string
}

func (f Filter) Apply(out []byte) []byte {
	if f.Matching == MatchAll || f.Typed == token.TextNone {
		return out
	}
	title, body, _ := bytes.Cut(out, []byte{token.CharNewline})
	if bytes.HasPrefix(body, []byte(filesDirective)) {
		return out
	}
	kept := make([]byte, 0, len(title)+1)
	kept = append(kept, title...)
	kept = append(kept, token.CharNewline)
	typed := []byte(f.Typed)
	for len(body) > 0 {
		line, rest, _ := bytes.Cut(body, []byte{token.CharNewline})
		body = rest
		value, _, _ := bytes.Cut(line, []byte{token.CharTab})
		if f.matches(value, typed) {
			kept = append(kept, line...)
			kept = append(kept, token.CharNewline)
		}
	}
	return kept
}

func (f Filter) matches(value, typed []byte) bool {
	if f.Matching == MatchPrefix {
		return bytes.HasPrefix(value, typed)
	}
	for _, c := range value {
		if len(typed) == 0 {
			break
		}
		if fold(c) == fold(typed[0]) {
			typed = typed[1:]
		}
	}
	return len(typed) == 0
}

func fold(c byte) byte {
	switch {
	case c >= token.CharUpperA && c <= token.CharUpperZ:
		return c + foldCaseShift
	case c == foldedSnake:
		return foldedSeparator
	}
	return c
}
