package complete_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
)

const (
	wordSeparator = "\x00"

	errFuzzCurrent  = "Request{%q, %d}.Line().Current = %q, want %q"
	errFuzzCommand  = "Request{%q, %d}.Line().Command = %q is not a word before the cursor"
	errFuzzPrevious = "Request{%q, %d}.Line().Previous = %q, want empty or the last prior word of %q"
	errFuzzArgs     = "Args(%q, %d) for %q = %q, want newline-terminated lines"
)

func fuzzRequest(words string, current int) complete.Request {
	return complete.Request{Words: strings.Split(words, wordSeparator), Current: current}
}

func addLineSeeds(f *testing.F) {
	for _, c := range casefile.Read(f, lineCases) {
		f.Add(strings.Join(c[2:], wordSeparator), casefile.Int(f, c[1]))
	}
	for _, c := range casefile.Read(f, argsCases) {
		f.Add(strings.Join(c[4:], wordSeparator), casefile.Int(f, c[3]))
	}
}

func FuzzLine(f *testing.F) {
	addLineSeeds(f)
	f.Fuzz(func(t *testing.T, words string, current int) {
		r := fuzzRequest(words, current)
		app := application()
		l := r.Line(app)
		l.AtCommand(app)
		want := token.TextNone
		if current > 1 && current <= len(r.Words) {
			want = r.Words[current-1]
		}
		if l.Current != want {
			t.Fatalf(errFuzzCurrent, r.Words, current, l.Current, want)
		}
		before := r.Words[1:max(1, min(current-1, len(r.Words)))]
		if l.Command != token.TextNone && !slices.Contains(before, l.Command) {
			t.Fatalf(errFuzzCommand, r.Words, current, l.Command)
		}
		if l.Previous != token.TextNone && l.Previous != l.Prior[len(l.Prior)-1] {
			t.Fatalf(errFuzzPrevious, r.Words, current, l.Previous, l.Prior)
		}
	})
}

func FuzzArgs(f *testing.F) {
	addLineSeeds(f)
	commands := readCommands(f, commandsFile)
	values := readValues(f, casefile.Read(f, argsCases)[0][1])
	targets := []*console.Command{application().Command()}
	for i := range commands {
		targets = append(targets, &commands[i])
	}
	f.Fuzz(func(t *testing.T, words string, current int) {
		line := fuzzRequest(words, current).Line(application())
		for _, cmd := range targets {
			out := string(complete.Args(line, cmd, values))
			if !strings.HasSuffix(out, token.TextNewline) {
				t.Fatalf(errFuzzArgs, words, current, cmd.Name, out)
			}
		}
	})
}
