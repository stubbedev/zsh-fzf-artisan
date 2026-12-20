package complete

import (
	"bytes"
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
)

const (
	titleCommand   = "Artisan Command"
	titleNamespace = "Artisan Namespace"
	titleArgs      = "Artisan Args"
	titlePrefix    = "Artisan "
	multiPrefix    = "MULTI\t"
	filesDirective = "__ARTISAN_FILES__"

	nativeArgumentPrefix = "arg:"
	commandArgument      = "command"

	segmentPath      = "path"
	segmentPaths     = "paths"
	segmentFile      = "file"
	segmentFiles     = "files"
	segmentDir       = "dir"
	segmentDirectory = "directory"

	descriptionFilter       = "Filter which tests to run (phpunit)"
	descriptionGroup        = "Only run tests from the specified group(s) (phpunit)"
	descriptionExcludeGroup = "Exclude tests from the specified group(s) (phpunit)"
	descriptionTestsuite    = "Only run tests from the specified test suite (phpunit)"

	hintOptional   = " [optional value]"
	hintRepeatable = " [repeatable]"
	hintDefault    = " (default: "
	hintClose      = ")"
	valueFor       = "value for --"
	argValueOpen   = "<"
	argNameClose   = ">"
	argValueClose  = argNameClose + " value"

	shortcutListOpen      = token.TextLeftParen
	shortcutListSeparator = "|"
	shortcutListClose     = ") "
)

var pathSegments = []string{segmentPath, segmentPaths, segmentFile, segmentFiles, segmentDir, segmentDirectory}

var testPassthrough = []console.Option{
	{Name: console.OptionFilter, Description: descriptionFilter, AcceptValue: true, ValueRequired: true},
	{Name: console.OptionGroup, Description: descriptionGroup, AcceptValue: true, ValueRequired: true},
	{Name: console.OptionExcludeGroup, Description: descriptionExcludeGroup, AcceptValue: true, ValueRequired: true},
	{Name: console.OptionTestsuite, Description: descriptionTestsuite, AcceptValue: true, ValueRequired: true},
}

type Request struct {
	Words   []string
	Current int
}

type Line struct {
	Command  string
	Prior    []string
	Previous string
	Current  string
}

var (
	Application      = console.Command{Options: console.GlobalOptions}
	applicationFlags = valueFlags(&Application)
)

func (r Request) Line() Line {
	end := min(max(r.Current-1, 1), len(r.Words))
	var l Line
	if r.Current-1 < len(r.Words) && r.Current > 1 {
		l.Current = r.Words[r.Current-1]
	}
	command := -1
	for i := 1; i < end; i++ {
		w := r.Words[i]
		switch {
		case w == console.EndOfOptions:
			l.Prior = append(l.Prior, w)
			if i+1 < end {
				command = i + 1
			}
		case strings.HasPrefix(w, console.ShortcutPrefix):
			l.Prior = append(l.Prior, w)
			if applicationFlags.has(w) && i+1 < end && !strings.HasPrefix(r.Words[i+1], console.ShortcutPrefix) {
				i++
				l.Prior = append(l.Prior, r.Words[i])
			}
			continue
		default:
			command = i
		}
		break
	}
	if command < 0 {
		if n := len(l.Prior); n > 0 {
			l.Previous = l.Prior[n-1]
		}
		return l
	}
	l.Command = r.Words[command]
	l.Prior = append(l.Prior, r.Words[command+1:end]...)
	if command+1 < end {
		l.Previous = r.Words[end-1]
	}
	return l
}

func (l Line) AtCommand() bool {
	return l.Command == token.TextNone && !strings.HasPrefix(l.Current, console.ShortcutPrefix) && !applicationFlags.has(l.Previous)
}

type flagOptions map[string]*console.Option

func (f flagOptions) has(flag string) bool {
	_, ok := f[flag]
	return ok
}

func valueFlags(cmd *console.Command) flagOptions {
	options := withPassthrough(cmd)
	out := flagOptions{}
	for i := range options {
		o := &options[i]
		if !o.AcceptValue {
			continue
		}
		for _, flag := range o.Flags() {
			out[flag] = o
		}
	}
	return out
}

type Candidate struct {
	Value       string
	Description string
}

func Plain(values []string) []Candidate {
	out := make([]Candidate, len(values))
	for i, v := range values {
		out[i].Value = v
	}
	return out
}

func (c Candidate) describedOr(hint string) string {
	if c.Description != token.TextNone {
		return c.Description
	}
	return hint
}

type Values interface {
	Static(ref console.Ref) []Candidate
	Native(key string) []Candidate
}

func Commands(commands []console.Command) []byte {
	var b bytes.Buffer
	b.WriteString(titleCommand)
	b.WriteByte(token.CharNewline)
	for i := range commands {
		c := &commands[i]
		if c.Name == token.TextNone || c.Hidden || strings.HasPrefix(c.Name, console.InternalPrefix) {
			continue
		}
		b.WriteString(c.Name)
		b.WriteByte(token.CharTab)
		b.WriteString(c.Description)
		b.WriteByte(token.CharNewline)
	}
	return b.Bytes()
}

func Names(listing []byte) []string {
	var out []string
	_, body, _ := bytes.Cut(listing, []byte{token.CharNewline})
	for len(body) > 0 {
		line, rest, _ := bytes.Cut(body, []byte{token.CharNewline})
		body = rest
		name, _, _ := bytes.Cut(line, []byte{token.CharTab})
		out = append(out, string(name))
	}
	return out
}

func Namespaces(listing []byte) []string {
	var out []string
	for _, name := range Names(listing) {
		if ns, _, ok := strings.Cut(name, console.NamespaceSeparator); ok && !slices.Contains(out, ns) {
			out = append(out, ns)
		}
	}
	return out
}

func Namespace(listing []byte, namespace string) []byte {
	prefix := []byte(namespace + console.NamespaceSeparator)
	var b bytes.Buffer
	_, body, _ := bytes.Cut(listing, []byte{token.CharNewline})
	for len(body) > 0 {
		line, rest, _ := bytes.Cut(body, []byte{token.CharNewline})
		body = rest
		if bytes.HasPrefix(line, prefix) {
			if b.Len() == 0 {
				b.WriteString(titleNamespace)
				b.WriteByte(token.CharNewline)
			}
			b.Write(line)
			b.WriteByte(token.CharNewline)
		}
	}
	return b.Bytes()
}

func PathLike(key string) bool {
	for _, segment := range strings.FieldsFunc(key, func(r rune) bool { return r == token.CharMinus || r == token.CharUnderscore }) {
		if slices.Contains(pathSegments, segment) {
			return true
		}
	}
	return false
}

func Hints(o *console.Option) string {
	var b strings.Builder
	if o.AcceptValue && !o.ValueRequired {
		b.WriteString(hintOptional)
	}
	if o.Multiple {
		b.WriteString(hintRepeatable)
	}
	if o.Default != token.TextNone {
		b.WriteString(hintDefault)
		b.WriteString(o.Default)
		b.WriteString(hintClose)
	}
	return b.String()
}

func ScanPriorWords(prior []string, takesValue func(string) bool) (int, bool) {
	separator := slices.Index(prior, console.EndOfOptions)
	filled := 0
	consumed := false
	for i, w := range prior {
		if consumed {
			consumed = false
			continue
		}
		afterSeparator := separator >= 0 && i > separator
		if !afterSeparator && strings.HasPrefix(w, console.ShortcutPrefix) {
			consumed = takesValue(w)
			continue
		}
		if w != token.TextNone && w != console.EndOfOptions {
			filled++
		}
	}
	return filled, separator >= 0
}

func OptionUsed(prior []string, flags []string) bool {
	for _, w := range prior {
		for _, flag := range flags {
			if flag == token.TextNone {
				continue
			}
			if w == flag || (strings.HasPrefix(w, flag) && strings.HasPrefix(w[len(flag):], console.ValueSeparator)) {
				return true
			}
		}
	}
	return false
}

func withPassthrough(cmd *console.Command) []console.Option {
	if cmd.Name != console.TestCommand {
		return cmd.Options
	}
	options := slices.Clip(cmd.Options)
	for _, o := range testPassthrough {
		if _, exists := cmd.Option(o.Name); !exists {
			options = append(options, o)
		}
	}
	return options
}

type line struct{ b bytes.Buffer }

func (l *line) title(multi bool, title string) {
	if multi {
		l.b.WriteString(multiPrefix)
	}
	l.b.WriteString(title)
	l.b.WriteByte(token.CharNewline)
}

func (l *line) reserve(values []Candidate, perItem int) {
	n := len(values) * perItem
	for _, v := range values {
		n += len(v.Value) + len(v.Description)
	}
	l.b.Grow(n)
}

func (l *line) item(parts ...string) {
	for i, p := range parts {
		if i == len(parts)-1 && i > 0 {
			l.b.WriteByte(token.CharTab)
		}
		l.b.WriteString(p)
	}
	l.b.WriteByte(token.CharNewline)
}

func Args(l Line, cmd *console.Command, values Values) []byte {
	options := withPassthrough(cmd)
	byFlag := valueFlags(cmd)
	filled, positionalOnly := ScanPriorWords(l.Prior, byFlag.has)
	current := l.Current
	optionish := strings.HasPrefix(current, console.ShortcutPrefix)

	optionValues := func(o *console.Option) []Candidate {
		if v := values.Static(console.Ref{Kind: console.KindOption, Name: o.Name}); len(v) > 0 {
			return v
		}
		return values.Native(o.Name)
	}

	var out line
	if !positionalOnly {
		if flag, _, ok := strings.Cut(current, console.ValueSeparator); ok && optionish {
			if o, ok := byFlag[flag]; ok {
				vals := optionValues(o)
				switch {
				case len(vals) > 0:
					out.title(o.Multiple, titlePrefix+flag)
					out.reserve(vals, 2*len(flag)+len(valueFor)+len(o.Name)+3)
					for _, v := range vals {
						out.item(flag, console.ValueSeparator, v.Value, v.describedOr(valueFor+o.Name))
					}
				case PathLike(o.Name):
					out.title(false, titlePrefix+flag)
					out.item(filesDirective)
				default:
					out.title(false, titlePrefix+flag)
				}
				return out.b.Bytes()
			}
		}
		if o, ok := byFlag[l.Previous]; ok && !optionish {
			vals := optionValues(o)
			out.title(false, titlePrefix+o.Flag())
			switch {
			case len(vals) > 0:
				out.reserve(vals, len(valueFor)+len(o.Name)+2)
				for _, v := range vals {
					out.item(v.Value, v.describedOr(valueFor+o.Name))
				}
			case PathLike(o.Name):
				out.item(filesDirective)
			}
			return out.b.Bytes()
		}
	}

	out.title(false, titleArgs)
	position := 0
	emitted := false
	firstEmpty := token.TextNone
	for _, a := range cmd.Arguments {
		if a.Name == commandArgument {
			continue
		}
		alreadyFilled := position < filled && !a.Array
		position++
		if alreadyFilled {
			continue
		}
		vals := values.Static(console.Ref{Kind: console.KindArgument, Name: a.Name})
		if len(vals) == 0 && firstEmpty == token.TextNone {
			firstEmpty = a.Name
		}
		out.reserve(vals, len(argValueOpen)+len(a.Name)+len(argValueClose)+2)
		for _, v := range vals {
			emitted = true
			out.item(v.Value, v.describedOr(argValueOpen+a.Name+argValueClose))
		}
	}
	if !emitted && firstEmpty != token.TextNone && !optionish {
		for _, v := range values.Native(nativeArgumentPrefix + firstEmpty) {
			out.item(v.Value, v.describedOr(argValueOpen+firstEmpty+argValueClose))
		}
	}
	if positionalOnly {
		return out.b.Bytes()
	}
	for i := range options {
		o := &options[i]
		flags := o.Flags()
		if !o.Multiple && OptionUsed(l.Prior, flags) {
			continue
		}
		eq := token.TextNone
		if o.AcceptValue {
			eq = console.ValueSeparator
		}
		desc := o.Description + Hints(o)
		shortcutPrefix := token.TextNone
		if len(o.Shortcuts) > 0 {
			shortcutPrefix = shortcutListOpen + strings.Join(flags[1:], shortcutListSeparator) + shortcutListClose
		}
		out.item(flags[0], eq, shortcutPrefix+desc)
		for _, s := range flags[1:] {
			out.item(s, eq, desc)
		}
	}
	return out.b.Bytes()
}
