package console

import (
	"bytes"
	"iter"
	"strings"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	recordCommand  = 'C'
	recordArgument = 'A'
	recordOption   = 'O'

	fieldSeparator  = snapshot.FieldSeparator
	recordSeparator = snapshot.RecordSeparator
	listSeparator   = "|"

	flagHidden        = 'h'
	flagRequired      = 'r'
	flagArray         = 'a'
	flagAcceptValue   = 'v'
	flagValueRequired = 'V'
	flagMultiple      = 'm'
)

func Encode(commands []Command) []byte {
	var b bytes.Buffer
	for i := range commands {
		c := &commands[i]
		writeRecord(&b, recordCommand, c.Name, flags(flag(c.Hidden, flagHidden)), strings.Join(c.Aliases, listSeparator), c.Description)
		for _, a := range c.Arguments {
			writeRecord(&b, recordArgument, a.Name, flags(flag(a.Required, flagRequired), flag(a.Array, flagArray)), a.Description)
		}
		for _, o := range c.Options {
			writeRecord(&b, recordOption, o.Name, flags(flag(o.AcceptValue, flagAcceptValue), flag(o.ValueRequired, flagValueRequired), flag(o.Multiple, flagMultiple)), strings.Join(o.Shortcuts, listSeparator), o.Default, o.Description)
		}
	}
	return b.Bytes()
}

func writeRecord(b *bytes.Buffer, kind byte, fields ...string) {
	b.WriteByte(kind)
	for _, f := range fields {
		b.WriteByte(fieldSeparator)
		b.WriteString(f)
	}
	b.WriteByte(recordSeparator)
}

func flag(set bool, c byte) byte {
	if set {
		return c
	}
	return 0
}

func flags(set ...byte) string {
	var buf [8]byte
	out := buf[:0]
	for _, c := range set {
		if c != 0 {
			out = append(out, c)
		}
	}
	return string(out)
}

func Decode(data []byte) []Command {
	var commands []Command
	for line := range lines(data) {
		fields := splitFields(line)
		switch line[0] {
		case recordCommand:
			commands = append(commands, decodeCommand(fields))
		case recordArgument:
			if len(commands) > 0 {
				c := &commands[len(commands)-1]
				c.Arguments = append(c.Arguments, decodeArgument(fields))
			}
		case recordOption:
			if len(commands) > 0 {
				c := &commands[len(commands)-1]
				c.Options = append(c.Options, decodeOption(fields))
			}
		}
	}
	return commands
}

func Lookup(data []byte, name string) (Command, bool) {
	var found Command
	in := false
	for line := range lines(data) {
		switch line[0] {
		case recordCommand:
			if in {
				return found, true
			}
			if commandNamed(line, name) {
				found, in = decodeCommand(splitFields(line)), true
			}
		case recordArgument:
			if in {
				found.Arguments = append(found.Arguments, decodeArgument(splitFields(line)))
			}
		case recordOption:
			if in {
				found.Options = append(found.Options, decodeOption(splitFields(line)))
			}
		}
	}
	return found, in
}

func commandNamed(line []byte, name string) bool {
	if string(field(line, 0)) == name {
		return true
	}
	for alias := range bytes.SplitSeq(field(line, 2), []byte(listSeparator)) {
		if string(alias) == name {
			return true
		}
	}
	return false
}

func field(line []byte, i int) []byte {
	rest := line
	for range i + 1 {
		j := bytes.IndexByte(rest, fieldSeparator)
		if j < 0 {
			return nil
		}
		rest = rest[j+1:]
	}
	if j := bytes.IndexByte(rest, fieldSeparator); j >= 0 {
		return rest[:j]
	}
	return rest
}

func lines(data []byte) iter.Seq[[]byte] {
	return func(yield func([]byte) bool) {
		for len(data) > 0 {
			i := bytes.IndexByte(data, recordSeparator)
			var line []byte
			if i < 0 {
				line, data = data, nil
			} else {
				line, data = data[:i], data[i+1:]
			}
			if len(line) > 0 && !yield(line) {
				return
			}
		}
	}
}

type fieldList struct {
	all [6]string
	n   int
}

func splitFields(line []byte) fieldList {
	var f fieldList
	rest := line
	if i := bytes.IndexByte(rest, fieldSeparator); i >= 0 {
		rest = rest[i+1:]
	} else {
		return f
	}
	for f.n < len(f.all) {
		i := bytes.IndexByte(rest, fieldSeparator)
		if i < 0 || f.n == len(f.all)-1 {
			f.all[f.n] = string(rest)
			f.n++
			break
		}
		f.all[f.n] = string(rest[:i])
		f.n++
		rest = rest[i+1:]
	}
	return f
}

func (f *fieldList) at(i int) string {
	if i < f.n {
		return f.all[i]
	}
	return token.TextNone
}

func split(s string) []string {
	if s == token.TextNone {
		return nil
	}
	return strings.Split(s, listSeparator)
}

func decodeCommand(f fieldList) Command {
	fl := f.at(1)
	return Command{
		Name:        f.at(0),
		Hidden:      strings.IndexByte(fl, flagHidden) >= 0,
		Aliases:     split(f.at(2)),
		Description: f.at(3),
	}
}

func decodeArgument(f fieldList) Argument {
	fl := f.at(1)
	return Argument{
		Name:        f.at(0),
		Required:    strings.IndexByte(fl, flagRequired) >= 0,
		Array:       strings.IndexByte(fl, flagArray) >= 0,
		Description: f.at(2),
	}
}

func decodeOption(f fieldList) Option {
	fl := f.at(1)
	return Option{
		Name:          f.at(0),
		AcceptValue:   strings.IndexByte(fl, flagAcceptValue) >= 0,
		ValueRequired: strings.IndexByte(fl, flagValueRequired) >= 0,
		Multiple:      strings.IndexByte(fl, flagMultiple) >= 0,
		Shortcuts:     split(f.at(2)),
		Default:       f.at(3),
		Description:   f.at(4),
	}
}
