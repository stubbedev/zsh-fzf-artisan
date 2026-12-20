package console

import (
	"fmt"
	"slices"
)

const (
	negationPrefix = "no-"
	negationText   = `Negate the "--%s" option`
	optionAnsi     = "ansi"
)

func Negation(name string) Option {
	return Option{Name: negationPrefix + name, Description: fmt.Sprintf(negationText, name)}
}

var GlobalOptions = []Option{
	{Name: "help", Shortcuts: []string{"h"}, Description: "Display help for the given command. When no command is given display help for the <info>list</info> command"},
	{Name: "silent", Description: "Do not output any message"},
	{Name: "quiet", Shortcuts: []string{"q"}, Description: "Only errors are displayed. All other output is suppressed"},
	{Name: "verbose", Shortcuts: []string{"v", "vv", "vvv"}, Description: "Increase the verbosity of messages: 1 for normal output, 2 for more verbose output and 3 for debug"},
	{Name: "version", Shortcuts: []string{"V"}, Description: "Display this application version"},
	{Name: optionAnsi, Description: "Force (or disable --no-ansi) ANSI output"},
	Negation(optionAnsi),
	{Name: "no-interaction", Shortcuts: []string{"n"}, Description: "Do not ask any interactive question"},
	{Name: "env", AcceptValue: true, Description: "The environment the command should run under"},
}

func WithGlobals(options []Option) []Option {
	out := slices.Clone(options)
	for _, g := range GlobalOptions {
		if i := slices.IndexFunc(out, func(o Option) bool { return o.Name == g.Name }); i >= 0 {
			out[i] = g
			continue
		}
		out = append(out, g)
	}
	return out
}

func IsGlobal(name string) bool {
	return slices.ContainsFunc(GlobalOptions, func(o Option) bool { return o.Name == name })
}
