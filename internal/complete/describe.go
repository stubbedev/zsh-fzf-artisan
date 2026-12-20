package complete

import (
	"bytes"
	"strings"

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
)

func Describe(cmd *console.Command) []byte {
	var b bytes.Buffer
	b.WriteString(cmd.Name)
	if cmd.Description != "" {
		b.WriteString(" - ")
		b.WriteString(cmd.Description)
	}
	b.WriteByte(newline)
	if len(cmd.Aliases) > 0 {
		b.WriteString(describeAliases)
		b.WriteString(strings.Join(cmd.Aliases, ", "))
		b.WriteByte(newline)
	}
	b.WriteByte(newline)
	b.WriteString(describeUsage)
	b.WriteByte(newline)
	b.WriteString(describeIndent)
	b.WriteString(cmd.Name)
	options := visibleOptions(cmd)
	if len(options) > 0 {
		b.WriteString(optionsMarker)
	}
	for _, a := range cmd.Arguments {
		if a.Name == commandArgument {
			continue
		}
		b.WriteByte(' ')
		token := argValueOpen + a.Name + ">"
		if a.Array {
			token += arrayMarker
		}
		if !a.Required {
			token = optionalOpen + token + optionalClose
		}
		b.WriteString(token)
	}
	b.WriteByte(newline)
	if len(cmd.Arguments) > 0 {
		b.WriteByte(newline)
		b.WriteString(describeArguments)
		b.WriteByte(newline)
		for _, a := range cmd.Arguments {
			if a.Name == commandArgument {
				continue
			}
			b.WriteString(describeIndent)
			b.WriteString(a.Name)
			if a.Required {
				b.WriteString(requiredMarker)
			}
			if a.Description != "" {
				b.WriteString(describeIndent)
				b.WriteString(a.Description)
			}
			b.WriteByte(newline)
		}
	}
	if len(options) > 0 {
		b.WriteByte(newline)
		b.WriteString(describeOptions)
		b.WriteByte(newline)
		for _, o := range options {
			b.WriteString(describeIndent)
			b.WriteString(strings.Join(o.Flags(), ", "))
			switch {
			case o.AcceptValue && o.ValueRequired:
				b.WriteString(valuePlaceholder)
			case o.AcceptValue:
				b.WriteString(optionalValue)
			}
			if desc := o.Description + Hints(&o); desc != "" {
				b.WriteString(describeIndent)
				b.WriteString(desc)
			}
			b.WriteByte(newline)
		}
	}
	return b.Bytes()
}

func visibleOptions(cmd *console.Command) []console.Option {
	var out []console.Option
	for _, o := range withPassthrough(cmd) {
		if !console.IsGlobal(o.Name) {
			out = append(out, o)
		}
	}
	return out
}
