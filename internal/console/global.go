package console

import (
	"fmt"
	"slices"
)

const (
	OptionHelp          = "help"
	OptionSilent        = "silent"
	OptionQuiet         = "quiet"
	OptionVerbose       = "verbose"
	OptionVersion       = "version"
	OptionAnsi          = "ansi"
	OptionNoInteraction = "no-interaction"
	OptionEnv           = "env"

	shortcutHelp          = "h"
	shortcutQuiet         = "q"
	shortcutVerbose       = "v"
	shortcutMoreVerbose   = "vv"
	shortcutDebug         = "vvv"
	shortcutVersion       = "V"
	shortcutNoInteraction = "n"

	descriptionHelp          = "Display help for the given command. When no command is given display help for the <info>list</info> command"
	descriptionSilent        = "Do not output any message"
	descriptionQuiet         = "Only errors are displayed. All other output is suppressed"
	descriptionVerbose       = "Increase the verbosity of messages: 1 for normal output, 2 for more verbose output and 3 for debug"
	descriptionVersion       = "Display this application version"
	descriptionAnsi          = "Force (or disable --no-ansi) ANSI output"
	descriptionNoInteraction = "Do not ask any interactive question"
	descriptionEnv           = "The environment the command should run under"

	negationPrefix = "no-"
	negationText   = `Negate the "--%s" option`
)

func Negation(name string) Option {
	return Option{Name: negationPrefix + name, Description: fmt.Sprintf(negationText, name)}
}

var GlobalOptions = []Option{
	{Name: OptionHelp, Shortcuts: []string{shortcutHelp}, Description: descriptionHelp},
	{Name: OptionSilent, Description: descriptionSilent},
	{Name: OptionQuiet, Shortcuts: []string{shortcutQuiet}, Description: descriptionQuiet},
	{Name: OptionVerbose, Shortcuts: []string{shortcutVerbose, shortcutMoreVerbose, shortcutDebug}, Description: descriptionVerbose},
	{Name: OptionVersion, Shortcuts: []string{shortcutVersion}, Description: descriptionVersion},
	{Name: OptionAnsi, Description: descriptionAnsi},
	Negation(OptionAnsi),
	{Name: OptionNoInteraction, Shortcuts: []string{shortcutNoInteraction}, Description: descriptionNoInteraction},
	{Name: OptionEnv, AcceptValue: true, Description: descriptionEnv},
}

func WithGlobals(options, globals []Option) []Option {
	out := slices.Clone(options)
	for _, g := range globals {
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
