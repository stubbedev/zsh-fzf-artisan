package console

import (
	"strings"
	"unicode"
)

const (
	tokenOpen          = '{'
	tokenClose         = '}'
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
		token := strings.TrimSpace(rest[open+1 : open+1+end])
		rest = rest[open+1+end+1:]
		if token == "" {
			continue
		}
		if name, ok := strings.CutPrefix(token, OptionPrefix); ok {
			cmd.Options = append(cmd.Options, parseOptionToken(strings.TrimLeft(name, ShortcutPrefix)))
			continue
		}
		cmd.Arguments = append(cmd.Arguments, parseArgumentToken(token))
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

func splitDescription(token string) (string, string) {
	for i := 1; i+1 < len(token); i++ {
		if token[i:i+1] == descriptionMarker && isSpace(token[i-1]) && isSpace(token[i+1]) {
			return strings.TrimRightFunc(token[:i], unicode.IsSpace), Clean(strings.TrimSpace(token[i+1:]))
		}
	}
	return token, ""
}

func isSpace(b byte) bool { return unicode.IsSpace(rune(b)) }

func parseArgumentToken(token string) Argument {
	token, desc := splitDescription(token)
	a := Argument{Description: desc}
	switch {
	case strings.HasSuffix(token, optionalMarker+arrayMarker):
		a.Name, a.Array = strings.Trim(token, optionalMarker+arrayMarker), true
	case strings.HasSuffix(token, arrayMarker):
		a.Name, a.Array, a.Required = strings.Trim(token, arrayMarker), true, true
	case strings.HasSuffix(token, optionalMarker):
		a.Name = strings.Trim(token, optionalMarker)
	case strings.Contains(token, defaultMarker):
		name, _, _ := strings.Cut(token, defaultMarker)
		a.Name, a.Array = name, strings.Contains(token, arrayDefaultMarker)
	default:
		a.Name, a.Required = token, true
	}
	return a
}

func parseOptionToken(token string) Option {
	token, desc := splitDescription(token)
	o := Option{Description: desc}
	if short, long, ok := strings.Cut(token, shortcutMarker); ok {
		o.Shortcuts = SplitShortcuts(strings.TrimSpace(short))
		token = strings.TrimSpace(long)
	}
	switch {
	case strings.HasSuffix(token, defaultMarker):
		o.Name, o.AcceptValue = strings.TrimRight(token, defaultMarker), true
	case strings.HasSuffix(token, arrayDefaultMarker):
		o.Name, o.AcceptValue, o.Multiple = strings.TrimSuffix(token, arrayDefaultMarker), true, true
	case strings.Contains(token, arrayDefaultMarker):
		name, _, _ := strings.Cut(token, arrayDefaultMarker)
		o.Name, o.AcceptValue, o.Multiple = name, true, true
	case strings.Contains(token, defaultMarker):
		name, def, _ := strings.Cut(token, defaultMarker)
		o.Name, o.AcceptValue, o.Default = name, true, def
	default:
		o.Name = token
	}
	return o
}
