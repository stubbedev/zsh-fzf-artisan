package discover

import (
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

const (
	propSignature          = "signature"
	propName               = "name"
	propDescription        = "description"
	propHidden             = "hidden"
	propAliases            = "aliases"
	propDefaultName        = "defaultName"
	propDefaultDescription = "defaultDescription"

	methodGetArguments = "getArguments"
	methodGetOptions   = "getOptions"
	methodConfigure    = "configure"
	methodConstruct    = "__construct"

	callSetName        = "setname"
	callSetDescription = "setdescription"
	callSetHidden      = "sethidden"
	callSetAliases     = "setaliases"
	callAddArgument    = "addargument"
	callAddOption      = "addoption"

	classInputArgument = "InputArgument"
	classInputOption   = "InputOption"

	argRequired = 1
	argIsArray  = 4

	optValueRequired = 2
	optValueOptional = 4
	optIsArray       = 8
	optNegatable     = 16

	negationPrefix = "no-"
	aliasSeparator = "|"
	trueText       = "true"
)

var modeConstants = map[string]map[string]int{
	classInputArgument: {"REQUIRED": 1, "OPTIONAL": 2, "IS_ARRAY": 4},
	classInputOption:   {"VALUE_NONE": 1, "VALUE_REQUIRED": 2, "VALUE_OPTIONAL": 4, "VALUE_IS_ARRAY": 8, "VALUE_NEGATABLE": 16},
}

type field[T any] struct {
	value T
	set   bool
}

func (f *field[T]) offer(v T, ok bool) {
	if ok && !f.set {
		f.value, f.set = v, true
	}
}

type definition struct {
	signature   field[string]
	name        field[string]
	attrName    field[string]
	description field[string]
	hidden      field[bool]
	aliases     field[[]string]
	arguments   field[[]console.Argument]
	options     field[[]console.Option]
	added       []console.Argument
	addedOpts   []console.Option
}

func (d *definition) named() bool {
	return d.signature.set || d.name.set || d.attrName.set
}

func (d *definition) read(f *phpsrc.File, c phpsrc.ClassLike) {
	if attr, ok := f.Attribute(c.Attrs, asCommand); ok {
		args := attr.Args()
		d.attrName.offer(f.String(f.Arg(args, 0, propName)))
		d.description.offer(f.String(f.Arg(args, 1, propDescription)))
		d.aliases.offer(stringList(f, f.Arg(args, 2, propAliases)))
		d.hidden.offer(boolValue(f, f.Arg(args, 3, propHidden)))
	}
	d.signature.offer(stringProperty(f, c, propSignature))
	d.name.offer(stringProperty(f, c, propName))
	d.name.offer(stringProperty(f, c, propDefaultName))
	d.description.offer(stringProperty(f, c, propDescription))
	d.description.offer(stringProperty(f, c, propDefaultDescription))
	if e, ok := f.Property(c, propHidden); ok {
		d.hidden.offer(boolValue(f, e))
	}
	if e, ok := f.Property(c, propAliases); ok {
		d.aliases.offer(stringList(f, e))
	}
	if m, ok := f.Method(c, methodGetArguments); ok {
		d.arguments.offer(arrayArguments(f, m), true)
	}
	if m, ok := f.Method(c, methodGetOptions); ok {
		d.options.offer(arrayOptions(f, m), true)
	}
	for _, name := range []string{methodConfigure, methodConstruct} {
		if m, ok := f.Method(c, name); ok {
			d.fluent(f, m)
		}
	}
}

func stringProperty(f *phpsrc.File, c phpsrc.ClassLike, name string) (string, bool) {
	e, ok := f.Property(c, name)
	if !ok {
		return "", false
	}
	return f.String(e)
}

func boolValue(f *phpsrc.File, e ast.Expr) (bool, bool) {
	fetch, ok := ast.As[ast.ConstFetch](e)
	if !ok {
		return false, false
	}
	switch strings.ToLower(f.Text(fetch.Name().Node())) {
	case token.TextTrue:
		return true, true
	case token.TextFalse:
		return false, true
	}
	return false, false
}

func stringList(f *phpsrc.File, e ast.Expr) ([]string, bool) {
	arr, ok := ast.As[ast.Array](e)
	if !ok {
		return nil, false
	}
	var out []string
	for _, it := range arr.Items().All() {
		if s, ok := f.String(it.Value()); ok {
			out = append(out, s)
		}
	}
	return out, true
}

func (d *definition) fluent(f *phpsrc.File, m ast.Method) {
	ast.Walk(m.Body().Node(), func(n ast.Node) bool {
		switch n.Kind() {
		case ast.KindMethodCall:
			call := ast.Narrow[ast.MethodCall](n)
			args := call.Args()
			switch strings.ToLower(f.Identifier(call.Name())) {
			case callSetName:
				d.name.offer(f.String(f.Arg(args, 0, propName)))
			case callSetDescription:
				d.description.offer(f.String(f.Arg(args, 0, propDescription)))
			case callSetHidden:
				hidden := f.Arg(args, 0, propHidden)
				if hidden.IsNil() {
					d.hidden.offer(true, true)
				} else {
					d.hidden.offer(boolValue(f, hidden))
				}
			case callSetAliases:
				d.aliases.offer(stringList(f, f.Arg(args, 0, propAliases)))
			case callAddArgument:
				if a, ok := argumentFrom(f, callParams(f, args)); ok {
					d.added = append(d.added, a)
				}
			case callAddOption:
				if o, ok := optionFrom(f, callParams(f, args)); ok {
					d.addedOpts = append(d.addedOpts, o...)
				}
			}
		case ast.KindNew:
			n := ast.Narrow[ast.New](n)
			switch phpsrc.ShortName(f.Class(n.Class())) {
			case classInputArgument:
				if a, ok := argumentFrom(f, callParams(f, n.Args())); ok {
					d.added = append(d.added, a)
				}
			case classInputOption:
				if o, ok := optionFrom(f, callParams(f, n.Args())); ok {
					d.addedOpts = append(d.addedOpts, o...)
				}
			}
			return false
		}
		return true
	})
}

func mode(f *phpsrc.File, e ast.Expr) (int, bool) {
	if e.IsNil() {
		return 0, false
	}
	switch e.Kind() {
	case ast.KindLiteral:
		v, err := strconv.Atoi(f.Text(e.Node()))
		return v, err == nil
	case ast.KindClassConstFetch:
		fetch := ast.Narrow[ast.ClassConstFetch](e)
		v, ok := modeConstants[phpsrc.ShortName(f.Class(fetch.Class()))][f.Identifier(fetch.Name())]
		return v, ok
	case ast.KindBinary:
		b := ast.Narrow[ast.Binary](e)
		l, lok := mode(f, b.Left())
		r, rok := mode(f, b.Right())
		return l | r, lok && rok
	}
	return 0, false
}

func defaultText(f *phpsrc.File, e ast.Expr) string {
	if s, ok := f.Scalar(e); ok {
		return console.Clean(s)
	}
	if v, ok := boolValue(f, e); ok && v {
		return trueText
	}
	return ""
}

type params func(position int, name string) ast.Expr

func callParams(f *phpsrc.File, args ast.ArgList) params {
	return func(position int, name string) ast.Expr { return f.Arg(args, position, name) }
}

func arrayParams(arr ast.Array) params {
	return func(position int, _ string) ast.Expr {
		items := arr.Items()
		if position >= items.Len() || !items.At(position).Key().IsNil() {
			return ast.Expr{}
		}
		return items.At(position).Value()
	}
}

func argumentFrom(f *phpsrc.File, at params) (console.Argument, bool) {
	name, ok := f.String(at(0, propName))
	if !ok || name == "" {
		return console.Argument{}, false
	}
	m, _ := mode(f, at(1, "mode"))
	desc, _ := f.String(at(2, propDescription))
	return console.Argument{Name: name, Required: m&argRequired != 0, Array: m&argIsArray != 0, Description: console.Clean(desc)}, true
}

func optionFrom(f *phpsrc.File, at params) ([]console.Option, bool) {
	name, ok := f.String(at(0, propName))
	name = strings.TrimPrefix(name, console.OptionPrefix)
	if !ok || name == "" {
		return nil, false
	}
	var shortcuts []string
	shortcut := at(1, "shortcut")
	if s, ok := f.String(shortcut); ok {
		shortcuts = console.SplitShortcuts(s)
	} else if list, ok := stringList(f, shortcut); ok {
		for _, s := range list {
			shortcuts = append(shortcuts, console.SplitShortcuts(s)...)
		}
	}
	m, _ := mode(f, at(2, "mode"))
	desc, _ := f.String(at(3, propDescription))
	o := console.Option{
		Name:          name,
		Shortcuts:     shortcuts,
		Description:   console.Clean(desc),
		AcceptValue:   m&(optValueRequired|optValueOptional) != 0,
		ValueRequired: m&optValueRequired != 0,
		Multiple:      m&optIsArray != 0,
		Default:       defaultText(f, at(4, "default")),
	}
	out := []console.Option{o}
	if m&optNegatable != 0 {
		out = append(out, console.Option{Name: negationPrefix + name, Description: "Negate the \"--" + name + "\" option"})
	}
	return out, true
}

func arrayArguments(f *phpsrc.File, m ast.Method) []console.Argument {
	var out []console.Argument
	for _, ret := range phpsrc.Returns(m.Body().Node()) {
		arr, ok := ast.As[ast.Array](ret)
		if !ok {
			continue
		}
		for _, it := range arr.Items().All() {
			if a, ok := argumentFromItem(f, it.Value()); ok {
				out = append(out, a)
			}
		}
	}
	return out
}

func arrayOptions(f *phpsrc.File, m ast.Method) []console.Option {
	var out []console.Option
	for _, ret := range phpsrc.Returns(m.Body().Node()) {
		arr, ok := ast.As[ast.Array](ret)
		if !ok {
			continue
		}
		for _, it := range arr.Items().All() {
			if o, ok := optionFromItem(f, it.Value()); ok {
				out = append(out, o...)
			}
		}
	}
	return out
}

func argumentFromItem(f *phpsrc.File, e ast.Expr) (console.Argument, bool) {
	switch e.Kind() {
	case ast.KindNew:
		return argumentFrom(f, callParams(f, ast.Narrow[ast.New](e).Args()))
	case ast.KindArray:
		return argumentFrom(f, arrayParams(ast.Narrow[ast.Array](e)))
	}
	return console.Argument{}, false
}

func optionFromItem(f *phpsrc.File, e ast.Expr) ([]console.Option, bool) {
	switch e.Kind() {
	case ast.KindNew:
		return optionFrom(f, callParams(f, ast.Narrow[ast.New](e).Args()))
	case ast.KindArray:
		return optionFrom(f, arrayParams(ast.Narrow[ast.Array](e)))
	}
	return nil, false
}

func (d *definition) command() (console.Command, bool) {
	var cmd console.Command
	switch {
	case d.signature.set:
		cmd = console.ParseSignature(d.signature.value)
	case d.name.set:
		cmd.Name = d.name.value
	case d.attrName.set:
		cmd.Name = d.attrName.value
	}
	if !d.signature.set {
		cmd.Arguments = d.arguments.value
		cmd.Options = d.options.value
	}
	names := strings.Split(cmd.Name, aliasSeparator)
	cmd.Hidden = names[0] == ""
	if cmd.Hidden {
		names = names[1:]
	}
	if len(names) == 0 || names[0] == "" {
		return console.Command{}, false
	}
	cmd.Name = names[0]
	cmd.Aliases = slices.Concat(names[1:], d.aliases.value)
	cmd.Hidden = cmd.Hidden || d.hidden.value
	cmd.Description = console.Clean(d.description.value)
	for _, a := range d.added {
		if !slices.ContainsFunc(cmd.Arguments, func(x console.Argument) bool { return x.Name == a.Name }) {
			cmd.Arguments = append(cmd.Arguments, a)
		}
	}
	for _, o := range d.addedOpts {
		if _, exists := cmd.Option(o.Name); !exists {
			cmd.Options = append(cmd.Options, o)
		}
	}
	return cmd, true
}
