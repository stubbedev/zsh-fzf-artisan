package console

import (
	"strings"

	"github.com/stubbedev/phpkit/token"
)

const (
	OptionPrefix       = "--"
	ShortcutPrefix     = "-"
	ValueSeparator     = "="
	EndOfOptions       = "--"
	NamespaceSeparator = ":"
	HelpCommand        = "help"
	ListCommand        = "list"
	TestCommand        = "test"
	InternalPrefix     = "_"

	OptionFilter       = "filter"
	OptionGroup        = "group"
	OptionExcludeGroup = "exclude-group"
	OptionTestsuite    = "testsuite"

	ClassInputArgument = "InputArgument"
	ClassInputOption   = "InputOption"
	InputValueRequired = "VALUE_REQUIRED"
	InputValueOptional = "VALUE_OPTIONAL"
	ParamName          = "name"
	ParamMode          = "mode"
	AttrArgument       = `Symfony\Component\Console\Attribute\Argument`
	AttrOption         = `Symfony\Component\Console\Attribute\Option`
	MethodAddArgument  = "addargument"
	MethodAddOption    = "addoption"
	MethodGetOption    = "getoption"

	kindArgumentName = "argument"
	kindOptionName   = "option"

	kebabSeparator = token.CharMinus
	snakeSeparator = token.CharUnderscore
	lowerCaseShift = token.CharLowerA - token.CharUpperA
)

type Argument struct {
	Name        string
	Description string
	Required    bool
	Array       bool
}

type Option struct {
	Name          string
	Shortcuts     []string
	Description   string
	Default       string
	AcceptValue   bool
	ValueRequired bool
	Multiple      bool
}

type Command struct {
	Name        string
	Description string
	Aliases     []string
	Hidden      bool
	Arguments   []Argument
	Options     []Option
}

type Kind uint8

const (
	KindArgument Kind = iota
	KindOption
)

var kindNames = [...]string{KindArgument: kindArgumentName, KindOption: kindOptionName}

func (k Kind) String() string { return kindNames[k] }

func ParseKind(name string) (Kind, bool) {
	for k, n := range kindNames {
		if n == name {
			return Kind(k), true
		}
	}
	return 0, false
}

type Ref struct {
	Kind Kind
	Name string
}

func (c *Command) Option(name string) (*Option, bool) {
	for i := range c.Options {
		if c.Options[i].Name == name {
			return &c.Options[i], true
		}
	}
	return nil, false
}

func (o *Option) Flag() string { return OptionPrefix + o.Name }

func (o *Option) Flags() []string {
	flags := make([]string, 0, 1+len(o.Shortcuts))
	flags = append(flags, o.Flag())
	for _, s := range o.Shortcuts {
		flags = append(flags, ShortcutPrefix+s)
	}
	return flags
}

func Kebab(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r >= token.CharUpperA && r <= token.CharUpperZ {
			if i > 0 {
				b.WriteByte(kebabSeparator)
			}
			b.WriteRune(r + lowerCaseShift)
			continue
		}
		if r == snakeSeparator {
			b.WriteByte(kebabSeparator)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func MapValues(words []string, f func(string) string) []string {
	out := make([]string, len(words))
	options := true
	for i, w := range words {
		switch {
		case options && w == EndOfOptions:
			out[i], options = w, false
		case options && strings.HasPrefix(w, ShortcutPrefix):
			out[i] = w
			if name, value, ok := strings.Cut(w, ValueSeparator); ok {
				out[i] = name + ValueSeparator + f(value)
			}
		default:
			out[i] = f(w)
		}
	}
	return out
}
