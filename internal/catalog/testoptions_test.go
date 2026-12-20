package catalog_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/golden"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	runnersDir         = "testdata/runners"
	testOptionsGolden  = "test_options" + golden.Extension
	testOptionsDecoded = "test_options_decoded" + golden.Extension
	optionFormat       = "%+v\n"
)

func TestOptionsOfTheInstalledTestRunners(t *testing.T) {
	t.Parallel()

	dir, err := filepath.Abs(runnersDir)
	if err != nil {
		t.Fatal(err)
	}
	a, err := autoload.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	packages, err := a.Packages()
	if err != nil {
		t.Fatal(err)
	}
	in := catalog.Inputs{Project: project.Project{Dir: dir}, Packages: packages, Locator: a}
	values, err := catalog.BuildSet(in, catalog.TestOptions)
	if err != nil {
		t.Fatal(err)
	}
	var c catalog.Catalog
	c[catalog.TestOptions] = values
	golden.Check(t, filepath.Join(casefile.Dir, testOptionsGolden), string(c.Encode()))
	var decoded strings.Builder
	for _, o := range catalog.Options(catalog.Values(c.Encode(), catalog.TestOptions)) {
		fmt.Fprintf(&decoded, optionFormat, o)
	}
	golden.Check(t, filepath.Join(casefile.Dir, testOptionsDecoded), decoded.String())
}
