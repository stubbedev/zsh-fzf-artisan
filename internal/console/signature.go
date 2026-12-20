package console

import (
	"strings"
	"unicode"

	"github.com/stubbedev/php-parser-go/token"
)

const (
	tokenOpen          = token.CharLeftBrace
	tokenClose         = token.CharRightBrace
	descriptionMarker  = ":"
	shortcutMarker     = "|"
	arrayMarker        = "*"
	optionalMarker     = "?"
	defaultMarker      = "="
	arrayDefaultMarker = "=*"
	defaultListSep     = ","
)

func ParseSignature(signature string) Command {
	cmd := Command{Name: signatureName(signature)}
	rest := signature
	for {
		open := strings.IndexByte(rest, tokenOpen)
		if open < 0 {
			break
		}
		end := strings.IndexByte(rest[open+1:], tokenClose)
		if end < 0 {
			break
		}
		tok := Clean(strings.TrimSpace(rest[open+1 : open+1+end]))
		rest = rest[open+1+end+1:]
		if tok == token.TextNone {
			continue
		}
		if name, ok := strings.CutPrefix(tok, OptionPrefix); ok {
			cmd.Options = append(cmd.Options, parseOptionToken(strings.TrimLeft(name, ShortcutPrefix)))
			continue
		}
		cmd.Arguments = append(cmd.Arguments, parseArgumentToken(tok))
	}
	return cmd
}

func signatureName(signature string) string {
	s := strings.TrimLeftFunc(signature, unicode.IsSpace)
	if i := strings.IndexFunc(s, unicode.IsSpace); i >= 0 {
		return s[:i]
	}
	return s
}

func splitDescription(tok string) (string, string) {
	for i := 1; i+1 < len(tok); i++ {
		if tok[i:i+1] == descriptionMarker && isSpace(tok[i-1]) && isSpace(tok[i+1]) {
			return strings.TrimRightFunc(tok[:i], unicode.IsSpace), strings.TrimSpace(tok[i+1:])
		}
	}
	return tok, token.TextNone
}

func isSpace(b byte) bool { return unicode.IsSpace(rune(b)) }

func parseArgumentToken(tok string) Argument {
	tok, desc := splitDescription(tok)
	a := Argument{Description: desc}
	switch {
	case strings.HasSuffix(tok, optionalMarker+arrayMarker):
		a.Name, a.Array = strings.Trim(tok, optionalMarker+arrayMarker), true
	case strings.HasSuffix(tok, arrayMarker):
		a.Name, a.Array, a.Required = strings.Trim(tok, arrayMarker), true, true
	case strings.HasSuffix(tok, optionalMarker):
		a.Name = strings.Trim(tok, optionalMarker)
	case strings.Contains(tok, defaultMarker):
		name, _, _ := strings.Cut(tok, defaultMarker)
		a.Name, a.Array = name, strings.Contains(tok, arrayDefaultMarker)
	default:
		a.Name, a.Required = tok, true
	}
	return a
}

func parseOptionToken(tok string) Option {
	tok, desc := splitDescription(tok)
	o := Option{Description: desc}
	if short, long, ok := strings.Cut(tok, shortcutMarker); ok {
		o.Shortcuts = SplitShortcuts(strings.TrimSpace(short))
		tok = strings.TrimSpace(long)
	}
	switch {
	case strings.HasSuffix(tok, defaultMarker):
		o.Name, o.AcceptValue = strings.TrimRight(tok, defaultMarker), true
	case strings.HasSuffix(tok, arrayDefaultMarker):
		o.Name, o.AcceptValue, o.Multiple = strings.TrimSuffix(tok, arrayDefaultMarker), true, true
	case strings.Contains(tok, arrayDefaultMarker):
		name, _, _ := strings.Cut(tok, arrayDefaultMarker)
		o.Name, o.AcceptValue, o.Multiple = name, true, true
	case strings.Contains(tok, defaultMarker):
		name, def, _ := strings.Cut(tok, defaultMarker)
		o.Name, o.AcceptValue, o.Default = name, true, def
	default:
		o.Name = tok
	}
	return o
}
