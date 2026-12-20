package literals_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
)

const (
	moduleRoot   = "../.."
	goExtension  = ".go"
	hiddenPrefix = "."
	errParse     = "parsing %s: %v"
	errLiteral   = "%s: literal %s outside a const declaration"
)

func TestLiteralsOnlyInConstDeclarations(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(moduleRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != moduleRoot && (strings.HasPrefix(d.Name(), hiddenPrefix) || d.Name() == casefile.Dir) {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != goExtension {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
		if err != nil {
			t.Errorf(errParse, path, err)
			return nil
		}
		for _, lit := range outsideConsts(f) {
			t.Errorf(errLiteral, fset.Position(lit.Pos()), lit.Value)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func outsideConsts(f *ast.File) []*ast.BasicLit {
	allowed := map[*ast.BasicLit]bool{}
	var found []*ast.BasicLit
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GenDecl:
			if n.Tok == token.CONST || n.Tok == token.IMPORT {
				return false
			}
		case *ast.Field:
			if n.Tag != nil {
				allowed[n.Tag] = true
			}
		case *ast.BasicLit:
			if (n.Kind == token.STRING || n.Kind == token.CHAR) && !allowed[n] {
				found = append(found, n)
			}
		}
		return true
	})
	return found
}
