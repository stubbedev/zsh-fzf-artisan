package catalog

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/phpkit/token"
)

const (
	caseInsensitive  = "(?i)"
	wholeWordOpen    = "^(?:"
	wholeWordClose   = ")$"
	alternation      = "|"
	patternDelimiter = string(rune(token.CharSlash))
	braceOpen        = string(rune(token.CharLeftBrace))
	braceClose       = string(rune(token.CharRightBrace))

	highestBMPRune    = 0xFFFF
	asciiCaseDistance = token.CharLowerA - token.CharUpperA

	errDelimited = "reading the pluralisation rules: pattern %q carries its own delimiters"
	errPattern   = "compiling the pluralisation pattern %q: %w"
)

type transformation struct {
	pattern     *regexp.Regexp
	replacement string
}

type rulesetInflector struct {
	uninflected *regexp.Regexp
	irregular   map[string]string
	regular     []transformation
}

type pluralizer struct {
	uncountable []string
	inflector   rulesetInflector
}

func newPluralizer(t ruleTables) (pluralizer, error) {
	regular := make([]transformation, len(t[regularRules]))
	for i, rule := range t[regularRules] {
		if strings.HasPrefix(rule[0], patternDelimiter) {
			return pluralizer{}, fmt.Errorf(errDelimited, rule[0])
		}
		pattern, err := compile(caseInsensitive + rule[0])
		if err != nil {
			return pluralizer{}, err
		}
		regular[i] = transformation{pattern, expandable(rule[1])}
	}
	uninflected := make([]string, len(t[uninflectedRules]))
	for i, item := range t[uninflectedRules] {
		uninflected[i] = item[0]
	}
	whole, err := compile(caseInsensitive + wholeWordOpen + strings.Join(uninflected, alternation) + wholeWordClose)
	if err != nil {
		return pluralizer{}, err
	}
	irregular := make(map[string]string, len(t[irregularRules]))
	for _, pair := range t[irregularRules] {
		irregular[pair[0]] = pair[1]
	}
	uncountable := make([]string, len(t[uncountableRules]))
	for i, item := range t[uncountableRules] {
		uncountable[i] = item[0]
	}
	return pluralizer{uncountable, rulesetInflector{whole, irregular, regular}}, nil
}

func compile(pattern string) (*regexp.Regexp, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf(errPattern, pattern, err)
	}
	return re, nil
}

func expandable(php string) string {
	var b strings.Builder
	b.Grow(len(php))
	for i := 0; i < len(php); i++ {
		c := php[i]
		if c != token.CharBackslash && c != token.CharDollar {
			b.WriteByte(c)
			continue
		}
		group, width := digits(php[i+1:])
		if width == 0 && c == token.CharDollar {
			group, width = bracedDigits(php[i+1:])
		}
		if width == 0 {
			if c == token.CharDollar {
				b.WriteByte(c)
			}
			b.WriteByte(c)
			continue
		}
		b.WriteString(token.TextDollarOpenCurlyBraces)
		b.WriteString(group)
		b.WriteByte(token.CharRightBrace)
		i += width
	}
	return b.String()
}

func bracedDigits(s string) (string, int) {
	inner, ok := strings.CutPrefix(s, braceOpen)
	if !ok {
		return token.TextNone, 0
	}
	group, width := digits(inner)
	if width == 0 || !strings.HasPrefix(inner[width:], braceClose) {
		return token.TextNone, 0
	}
	return group, width + len(braceOpen) + len(braceClose)
}

func digits(s string) (string, int) {
	n := 0
	for n < len(s) && n < 2 && token.IsDigit(s[n]) {
		n++
	}
	return s[:n], n
}

func (r rulesetInflector) inflect(word string) string {
	if word == token.TextNone || r.uninflected.MatchString(word) {
		return word
	}
	lower := token.ToLowerASCII(word)
	if to, ok := r.irregular[lower]; ok {
		if lower[0] != word[0] {
			to = string(upperASCII(to[0])) + to[1:]
		}
		if to != word {
			return to
		}
	}
	for _, t := range r.regular {
		if t.pattern.MatchString(word) {
			return t.pattern.ReplaceAllString(word, t.replacement)
		}
	}
	return word
}

func (p pluralizer) plural(word string) string {
	if slices.Contains(p.uncountable, token.ToLowerASCII(word)) || !endsInWordRune(word) {
		return word
	}
	return matchCase(p.inflector.inflect(word), word)
}

func (p pluralizer) pluralStudly(studly string) string {
	last := lastStudlyWord(studly)
	return studly[:last] + p.plural(studly[last:])
}

func (p pluralizer) table(class string) string {
	return snakeCase(p.pluralStudly(class))
}

func lastStudlyWord(studly string) int {
	for i := len(studly) - 1; i > 0; i-- {
		if isUpperASCII(studly[i]) {
			return i
		}
	}
	return 0
}

func endsInWordRune(word string) bool {
	r, size := utf8.DecodeLastRuneInString(word)
	if r < utf8.RuneSelf {
		c := word[len(word)-1]
		return token.IsDigit(c) || isUpperASCII(c) || isLowerASCII(c)
	}
	return size > 1 && r <= highestBMPRune
}

func matchCase(value, comparison string) string {
	switch comparison {
	case strings.ToLower(comparison):
		return strings.ToLower(value)
	case strings.ToUpper(comparison):
		return strings.ToUpper(value)
	case ucfirst(comparison):
		return ucfirst(value)
	}
	return value
}

func ucfirst(s string) string {
	if s == token.TextNone {
		return s
	}
	return string(upperASCII(s[0])) + s[1:]
}

func isUpperASCII(c byte) bool { return c >= token.CharUpperA && c <= token.CharUpperZ }

func isLowerASCII(c byte) bool { return c >= token.CharLowerA && c <= token.CharLowerZ }

func upperASCII(c byte) byte {
	if isLowerASCII(c) {
		return c - asciiCaseDistance
	}
	return c
}

func snakeCase(studly string) string {
	var b strings.Builder
	b.Grow(len(studly) + len(studly)/4)
	for i := range len(studly) {
		if i > 0 && isUpperASCII(studly[i]) {
			b.WriteByte(token.CharUnderscore)
		}
		b.WriteByte(studly[i])
	}
	return strings.ToLower(b.String())
}
