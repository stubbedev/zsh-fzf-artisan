package discover

import (
	"fmt"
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

	attrSignature   = `Illuminate\Console\Attributes\Signature`
	attrDescription = `Illuminate\Console\Attributes\Description`
	attrHidden      = `Illuminate\Console\Attributes\Hidden`
	attrAliases     = `Illuminate\Console\Attributes\Aliases`

	methodGetArguments = "getArguments"
	methodInvoke       = "__invoke"

	attrArgument     = `Symfony\Component\Console\Attribute\Argument`
	attrOption       = `Symfony\Component\Console\Attribute\Option`
	methodGetOptions = "getOptions"

	classInputArgument = "InputArgument"
	classInputOption   = "InputOption"

	argRequired = 1
	argIsArray  = 4

	optValueRequired = 2
	optValueOptional = 4
	optIsArray       = 8
	optNegatable     = 16
	optHidden        = 64

	negationPrefix = "no-"
	negationText   = `Negate the "--%s" option`
	aliasSeparator = "|"
	trueText       = "true"

	fnEnv        = "env"
	classEnv     = "Env"
	methodEnvGet = "get"
)

var modeConstants = map[string]map[string]int{
	classInputArgument: {"REQUIRED": 1, "OPTIONAL": 2, "IS_ARRAY": 4},
	classInputOption: {
		"VALUE_NONE": 1, "VALUE_REQUIRED": 2, "VALUE_OPTIONAL": 4, "VALUE_IS_ARRAY": 8, "VALUE_NEGATABLE": 16,
		"DEPRECATED": 32, "HIDDEN": 64,
	},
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
	defaults    map[string]string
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
	if attr, ok := f.Attribute(c.Attrs, attrSignature); ok {
		d.signature.offer(f.String(f.Arg(attr.Args(), 0, propSignature)))
		d.aliases.offer(stringList(f, f.Arg(attr.Args(), 1, propAliases)))
	}
	if attr, ok := f.Attribute(c.Attrs, attrDescription); ok {
		d.description.offer(f.String(f.Arg(attr.Args(), 0, propDescription)))
	}
	if _, ok := f.Attribute(c.Attrs, attrHidden); ok {
		d.hidden.offer(true, true)
	}
	if attr, ok := f.Attribute(c.Attrs, attrAliases); ok {
		d.aliases.offer(stringList(f, f.Arg(attr.Args(), 0, propAliases)))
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
	if m, ok := f.Method(c, methodInvoke); ok {
		d.invokable(f, m)
	}
}

func (d *definition) invokable(f *phpsrc.File, m ast.Method) {
	for _, p := range m.Params().All() {
		typ, nullable := paramType(f, p.Type())
		variadic, hasDefault := p.Variadic(), !p.Default().IsNil()
		name := console.Kebab(strings.TrimPrefix(f.Text(p.Var().Node()), phpsrc.VariablePrefix))
		if attr, ok := f.Attribute(p.Attrs(), attrArgument); ok {
			args := attr.Args()
			if s, ok := f.String(f.Arg(args, 1, propName)); ok && s != "" {
				name = s
			}
			desc, _ := f.String(f.Arg(args, 0, propDescription))
			d.added = append(d.added, console.Argument{
				Name: name, Description: console.Clean(desc),
				Required: !hasDefault && !nullable && !variadic, Array: typ == token.TextArray || variadic,
			})
			continue
		}
		attr, ok := f.Attribute(p.Attrs(), attrOption)
		if !ok {
			continue
		}
		args := attr.Args()
		if s, ok := f.String(f.Arg(args, 1, propName)); ok && s != "" {
			name = s
		}
		desc, _ := f.String(f.Arg(args, 0, propDescription))
		o := console.Option{Name: name, Description: console.Clean(desc)}
		if s, ok := f.String(f.Arg(args, 2, "shortcut")); ok {
			o.Shortcuts = console.SplitShortcuts(s)
		}
		switch {
		case typ == token.TextBool:
			d.addedOpts = append(d.addedOpts, o)
			if b, known := boolValue(f, p.Default()); !known || b {
				d.addedOpts = append(d.addedOpts, console.Option{Name: negationPrefix + name, Description: fmt.Sprintf(negationText, name)})
			}
			continue
		case typ == token.TextArray || variadic:
			o.AcceptValue, o.ValueRequired, o.Multiple = true, true, true
		default:
			o.AcceptValue, o.ValueRequired = true, true
			o.Default = defaultText(value{f, p.Default()})
		}
		d.addedOpts = append(d.addedOpts, o)
	}
}

func paramType(f *phpsrc.File, t ast.Type) (string, bool) {
	nullable := false
	if n, ok := ast.As[ast.NullableType](t); ok {
		t, nullable = n.Inner(), true
	}
	named, ok := ast.As[ast.NamedType](t)
	if !ok {
		return "", nullable
	}
	return strings.ToLower(f.Text(named.Name().Node())), nullable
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

type value struct {
	f *phpsrc.File
	e ast.Expr
}

type params interface {
	at(position int, name string) value
	text(v value) (string, bool)
}

func mode(v value) (int, bool) {
	f, e := v.f, v.e
	if e.IsNil() {
		return 0, false
	}
	switch e.Kind() {
	case ast.KindLiteral:
		n, err := strconv.Atoi(f.Text(e.Node()))
		return n, err == nil
	case ast.KindClassConstFetch:
		fetch := ast.Narrow[ast.ClassConstFetch](e)
		n, ok := modeConstants[phpsrc.ShortName(f.Class(fetch.Class()))][f.Identifier(fetch.Name())]
		return n, ok
	case ast.KindBinary:
		b := ast.Narrow[ast.Binary](e)
		l, lok := mode(value{f, b.Left()})
		r, rok := mode(value{f, b.Right()})
		return l | r, lok && rok
	}
	return 0, false
}

func defaultText(v value) string {
	if s, ok := v.f.Scalar(v.e); ok {
		return console.Clean(s)
	}
	if b, ok := boolValue(v.f, v.e); ok && b {
		return trueText
	}
	if fallback, ok := envDefault(v); ok {
		return defaultText(fallback)
	}
	return ""
}

func envDefault(v value) (value, bool) {
	switch v.e.Kind() {
	case ast.KindCall:
		call := ast.Narrow[ast.Call](v.e)
		if v.f.Function(call) == fnEnv {
			return value{v.f, v.f.Arg(call.Args(), 1, "default")}, true
		}
	case ast.KindStaticCall:
		call := ast.Narrow[ast.StaticCall](v.e)
		if phpsrc.ShortName(v.f.Class(call.Class())) == classEnv && strings.EqualFold(v.f.Identifier(call.Name()), methodEnvGet) {
			return value{v.f, v.f.Arg(call.Args(), 1, "default")}, true
		}
	}
	return value{}, false
}

func argumentFrom(p params) (console.Argument, bool) {
	name, ok := p.text(p.at(0, propName))
	if !ok || name == "" {
		return console.Argument{}, false
	}
	m, _ := mode(p.at(1, "mode"))
	desc, _ := p.text(p.at(2, propDescription))
	return console.Argument{Name: name, Required: m&argRequired != 0, Array: m&argIsArray != 0, Description: console.Clean(desc)}, true
}

func optionFrom(p params) ([]console.Option, bool) {
	name, ok := p.text(p.at(0, propName))
	name = strings.TrimPrefix(name, console.OptionPrefix)
	if !ok || name == "" {
		return nil, false
	}
	var shortcuts []string
	shortcut := p.at(1, "shortcut")
	if s, ok := p.text(shortcut); ok {
		shortcuts = console.SplitShortcuts(s)
	} else if list, ok := stringList(shortcut.f, shortcut.e); ok {
		for _, s := range list {
			shortcuts = append(shortcuts, console.SplitShortcuts(s)...)
		}
	}
	m, _ := mode(p.at(2, "mode"))
	if m&optHidden != 0 {
		return nil, true
	}
	desc, _ := p.text(p.at(3, propDescription))
	o := console.Option{
		Name:          name,
		Shortcuts:     shortcuts,
		Description:   console.Clean(desc),
		AcceptValue:   m&(optValueRequired|optValueOptional) != 0,
		ValueRequired: m&optValueRequired != 0,
		Multiple:      m&optIsArray != 0,
		Default:       defaultText(p.at(4, "default")),
	}
	out := []console.Option{o}
	if m&optNegatable != 0 {
		out = append(out, console.Option{Name: negationPrefix + name, Description: fmt.Sprintf(negationText, name)})
	}
	return out, true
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
	for name, def := range d.defaults {
		if o, ok := cmd.Option(name); ok {
			o.Default = def
		}
	}
	return cmd, true
}
