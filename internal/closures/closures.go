package closures

import (
	"strings"

	"github.com/stubbedev/php-parser-go/ast"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

const (
	facade   = "Artisan"
	method   = "command"
	purpose  = "purpose"
	describe = "describe"

	paramSignature   = "signature"
	paramCallback    = "callback"
	paramDescription = "description"
)

type Command struct {
	Definition console.Command
	Closure    ast.Closure
}

func Commands(f *phpsrc.File) []Command {
	var out []Command
	ast.Walk(f.Tree.Program().Node(), func(n ast.Node) bool {
		e, ok := ast.As[ast.Expr](n)
		if !ok {
			return true
		}
		cmd, ok := chain(f, e)
		if !ok {
			return true
		}
		out = append(out, cmd)
		return false
	})
	return out
}

func Find(f *phpsrc.File, name string) (Command, bool) {
	for _, c := range Commands(f) {
		if c.Definition.Name == name {
			return c, true
		}
	}
	return Command{}, false
}

func chain(f *phpsrc.File, e ast.Expr) (Command, bool) {
	description := token.TextNone
	for {
		switch e.Kind() {
		case ast.KindMethodCall:
			call := ast.Narrow[ast.MethodCall](e)
			switch strings.ToLower(f.Identifier(call.Name())) {
			case purpose, describe:
				if s, ok := f.String(f.Arg(call.Args(), 0, paramDescription)); ok && description == token.TextNone {
					description = s
				}
			}
			e = call.Object()
			continue
		case ast.KindStaticCall:
			call := ast.Narrow[ast.StaticCall](e)
			if lexer.LastSegment(f.Class(call.Class())) != facade || !strings.EqualFold(f.Identifier(call.Name()), method) {
				return Command{}, false
			}
			signature, ok := f.String(f.Arg(call.Args(), 0, paramSignature))
			if !ok {
				return Command{}, false
			}
			def := console.ParseSignature(signature)
			def.Description = console.Clean(description)
			closure, _ := ast.As[ast.Closure](f.Arg(call.Args(), 1, paramCallback))
			return Command{Definition: def, Closure: closure}, def.Name != token.TextNone
		}
		return Command{}, false
	}
}
