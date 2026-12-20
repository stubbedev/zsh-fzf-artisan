package complete

import (
	"bytes"
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
)

const (
	describeUsage     = "Usage:"
	describeArguments = "Arguments:"
	describeOptions   = "Options:"
	describeAliases   = "Aliases: "
	describeIndent    = "  "
	optionsMarker     = " [options]"
	optionalOpen      = "["
	optionalClose     = "]"
	arrayMarker       = "..."
	requiredMarker    = " (required)"
	valuePlaceholder  = "=VALUE"
	optionalValue     = "[=VALUE]"
	describeSeparator = " - "
	describeListJoin  = ", "
)

func Describe(cmd *console.Command, globals []console.Option) []byte {
	var b bytes.Buffer
	b.WriteString(cmd.Name)
	if cmd.Description != token.TextNone {
		b.WriteString(describeSeparator)
		b.WriteString(cmd.Description)
	}
	b.WriteByte(token.CharNewline)
	if len(cmd.Aliases) > 0 {
		b.WriteString(describeAliases)
		b.WriteString(strings.Join(cmd.Aliases, describeListJoin))
		b.WriteByte(token.CharNewline)
	}
	b.WriteByte(token.CharNewline)
	b.WriteString(describeUsage)
	b.WriteByte(token.CharNewline)
	b.WriteString(describeIndent)
	b.WriteString(cmd.Name)
	options := ownOptions(cmd.Options, globals)
	if len(options) > 0 {
		b.WriteString(optionsMarker)
	}
	for _, a := range cmd.Arguments {
		if a.Name == commandArgument {
			continue
		}
		b.WriteByte(token.CharSpace)
		usage := argValueOpen + a.Name + argNameClose
		if a.Array {
			usage += arrayMarker
		}
		if !a.Required {
			usage = optionalOpen + usage + optionalClose
		}
		b.WriteString(usage)
	}
	b.WriteByte(token.CharNewline)
	if len(cmd.Arguments) > 0 {
		b.WriteByte(token.CharNewline)
		b.WriteString(describeArguments)
		b.WriteByte(token.CharNewline)
		for _, a := range cmd.Arguments {
			if a.Name == commandArgument {
				continue
			}
			b.WriteString(describeIndent)
			b.WriteString(a.Name)
			if a.Required {
				b.WriteString(requiredMarker)
			}
			if a.Description != token.TextNone {
				b.WriteString(describeIndent)
				b.WriteString(a.Description)
			}
			b.WriteByte(token.CharNewline)
		}
	}
	if len(options) > 0 {
		b.WriteByte(token.CharNewline)
		b.WriteString(describeOptions)
		b.WriteByte(token.CharNewline)
		for _, o := range options {
			b.WriteString(describeIndent)
			b.WriteString(strings.Join(o.Flags(), describeListJoin))
			switch {
			case o.AcceptValue && o.ValueRequired:
				b.WriteString(valuePlaceholder)
			case o.AcceptValue:
				b.WriteString(optionalValue)
			}
			if desc := o.Description + Hints(&o); desc != token.TextNone {
				b.WriteString(describeIndent)
				b.WriteString(desc)
			}
			b.WriteByte(token.CharNewline)
		}
	}
	return b.Bytes()
}

func ownOptions(options, globals []console.Option) []console.Option {
	var out []console.Option
	for _, o := range options {
		if !slices.ContainsFunc(globals, func(g console.Option) bool { return g.Name == o.Name }) {
			out = append(out, o)
		}
	}
	return out
}
