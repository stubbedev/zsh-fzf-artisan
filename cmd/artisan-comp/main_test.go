package main

import (
	"errors"
	"testing"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
)

const (
	parseCases   = "parse.cases"
	outcomeOK    = "ok"
	outcomeUsage = "usage"

	errParse = "parse(%q) = %+v, %v; want %s %q %q %d"
)

func TestParse(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Read(t, parseCases) {
		outcome, command, cwd, current, args := c[0], c[1], c[2], casefile.Int(t, c[3]), c[4:]
		inv, err := parse(args)
		failed := outcome == outcomeUsage && !errors.Is(err, errUsage)
		failed = failed || outcome == outcomeOK && (err != nil || inv.command != command || inv.cwd != cwd || inv.current != current)
		if failed {
			t.Errorf(errParse, args, inv, err, outcome, command, cwd, current)
		}
	}
}
