package discover

import (
	"fmt"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
)

const (
	laravelApplication    = `Illuminate\Console\Application`
	methodInputDefinition = "getDefaultInputDefinition"

	errApplicationRead    = "reading the global options from %s: %w"
	errApplicationClass   = "reading the global options: %s declares no class %s"
	errApplicationOptions = "reading the global options: %s::%s in %s defines no options"
)

func (d *discoverer) globals() ([]console.Option, error) {
	path := d.in.Library.Locate(laravelApplication)
	if path == token.TextNone {
		return console.GlobalOptions, nil
	}
	f, err := d.in.Library.Open(path)
	if err != nil {
		return console.GlobalOptions, fmt.Errorf(errApplicationRead, path, err)
	}
	c, ok := f.Find(laravelApplication)
	if !ok {
		return console.GlobalOptions, fmt.Errorf(errApplicationClass, path, laravelApplication)
	}
	levels, _, _ := d.lineage(f, c)
	def := definition{}
	newEvaluator(d.code, levels, len(levels), &def).call(0, methodInputDefinition, 0)
	if len(def.addedOpts) == 0 {
		return console.GlobalOptions, fmt.Errorf(errApplicationOptions, laravelApplication, methodInputDefinition, path)
	}
	return def.addedOpts, nil
}
