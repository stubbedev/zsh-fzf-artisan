package discover

import (
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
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

	methodGetOptions = "getOptions"

	argRequired = 1
	argOptional = 2
	argIsArray  = 4

	optValueNone     = 1
	optValueRequired = 2
	optValueOptional = 4
	optIsArray       = 8
	optNegatable     = 16
	optDeprecated    = 32
	optHidden        = 64

	aliasSeparator = "|"

	classEnv     = "Env"
	methodEnvGet = "get"

	paramShortcut = "shortcut"
	paramMode     = "mode"

	modeRequired       = "REQUIRED"
	modeOptional       = "OPTIONAL"
	modeIsArray        = "IS_ARRAY"
	modeValueNone      = "VALUE_NONE"
	modeValueRequired  = "VALUE_REQUIRED"
	modeValueOptional  = "VALUE_OPTIONAL"
	modeValueIsArray   = "VALUE_IS_ARRAY"
	modeValueNegatable = "VALUE_NEGATABLE"
	modeDeprecated     = "DEPRECATED"
	modeHidden         = "HIDDEN"
)

var modeConstants = map[string]map[string]int{
	console.ClassInputArgument: {modeRequired: argRequired, modeOptional: argOptional, modeIsArray: argIsArray},
	console.ClassInputOption: {
		modeValueNone: optValueNone, modeValueRequired: optValueRequired, modeValueOptional: optValueOptional,
		modeValueIsArray: optIsArray, modeValueNegatable: optNegatable, modeDeprecated: optDeprecated, modeHidden: optHidden,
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
		if attr, ok := f.Attribute(p.Attrs(), console.AttrArgument); ok {
			args := attr.Args()
			if s, ok := f.String(f.Arg(args, 1, propName)); ok && s != token.TextNone {
				name = s
			}
			desc, _ := f.String(f.Arg(args, 0, propDescription))
			d.added = append(d.added, console.Argument{
				Name: name, Description: console.Clean(desc),
				Required: !hasDefault && !nullable && !variadic, Array: typ == token.TextArray || variadic,
			})
			continue
		}
		attr, ok := f.Attribute(p.Attrs(), console.AttrOption)
		if !ok {
			continue
		}
		args := attr.Args()
		if s, ok := f.String(f.Arg(args, 1, propName)); ok && s != token.TextNone {
			name = s
		}
		desc, _ := f.String(f.Arg(args, 0, propDescription))
		o := console.Option{Name: name, Description: console.Clean(desc)}
		if s, ok := f.String(f.Arg(args, 2, paramShortcut)); ok {
			o.Shortcuts = console.SplitShortcuts(s)
		}
		switch {
		case typ == token.TextBool:
			d.addedOpts = append(d.addedOpts, o)
			if b, known := boolValue(f, p.Default()); !known || b {
				d.addedOpts = append(d.addedOpts, console.Negation(name))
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
		return token.TextNone, nullable
	}
	return strings.ToLower(f.Text(named.Name().Node())), nullable
}

func stringProperty(f *phpsrc.File, c phpsrc.ClassLike, name string) (string, bool) {
	e, ok := f.Property(c, name)
	if !ok {
		return token.TextNone, false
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
		n, ok := modeConstants[lexer.LastSegment(f.Class(fetch.Class()))][f.Identifier(fetch.Name())]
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
		return token.TextTrue
	}
	if fallback, ok := envDefault(v); ok {
		return defaultText(fallback)
	}
	return token.TextNone
}

func envDefault(v value) (value, bool) {
	switch v.e.Kind() {
	case ast.KindCall:
		call := ast.Narrow[ast.Call](v.e)
		if v.f.Function(call) == phpsrc.FnEnv {
			return value{v.f, v.f.Arg(call.Args(), 1, phpsrc.ParamDefault)}, true
		}
	case ast.KindStaticCall:
		call := ast.Narrow[ast.StaticCall](v.e)
		if lexer.LastSegment(v.f.Class(call.Class())) == classEnv && strings.EqualFold(v.f.Identifier(call.Name()), methodEnvGet) {
			return value{v.f, v.f.Arg(call.Args(), 1, phpsrc.ParamDefault)}, true
		}
	}
	return value{}, false
}

func argumentFrom(p params) (console.Argument, bool) {
	name, ok := p.text(p.at(0, propName))
	if !ok || name == token.TextNone {
		return console.Argument{}, false
	}
	m, _ := mode(p.at(1, paramMode))
	desc, _ := p.text(p.at(2, propDescription))
	return console.Argument{Name: name, Required: m&argRequired != 0, Array: m&argIsArray != 0, Description: console.Clean(desc)}, true
}

func optionFrom(p params) ([]console.Option, bool) {
	name, ok := p.text(p.at(0, propName))
	name = strings.TrimPrefix(name, console.OptionPrefix)
	if !ok || name == token.TextNone {
		return nil, false
	}
	var shortcuts []string
	shortcut := p.at(1, paramShortcut)
	if s, ok := p.text(shortcut); ok {
		shortcuts = console.SplitShortcuts(s)
	} else if list, ok := stringList(shortcut.f, shortcut.e); ok {
		for _, s := range list {
			shortcuts = append(shortcuts, console.SplitShortcuts(s)...)
		}
	}
	m, _ := mode(p.at(2, paramMode))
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
		Default:       defaultText(p.at(4, phpsrc.ParamDefault)),
	}
	out := []console.Option{o}
	if m&optNegatable != 0 {
		out = append(out, console.Negation(name))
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
	cmd.Hidden = names[0] == token.TextNone
	if cmd.Hidden {
		names = names[1:]
	}
	if len(names) == 0 || names[0] == token.TextNone {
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
