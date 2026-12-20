package complete_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/golden"
)

const (
	casesExtension     = ".cases"
	argsDir            = "args"
	valuesDir          = "values"
	listingDir         = "listing"
	commandsFile       = "commands.json"
	sourceStatic       = "static"
	sourceNative       = "native"
	scanPriorCases     = "scan_prior_words.cases"
	valueFlagsCases    = "value_flags.cases"
	optionUsedCases    = "option_used.cases"
	argsCases          = "args.cases"
	applicationCases   = "application_args.cases"
	appListingCases    = "application_listing.cases"
	appFlagsCases      = "application_flags.cases"
	lineCases          = "line.cases"
	lineGolden         = "line"
	commandsGolden     = "commands"
	namespaceCases     = "namespace.cases"
	pathLikeCases      = "path_like.cases"
	filterCases        = "filter.cases"
	filterDir          = "filter"
	matchingErrorCases = "matching_errors.cases"

	lineFormat = "%s: %#v at command %v\n"

	descriptionSeparator = string(rune(token.CharTab))

	errScanPrior   = "ScanPriorWords(%q) = %d, %v; want %d, %v"
	errOptionUsed  = "OptionUsed(%q, %q) = %v, want %v"
	errMissing     = "missing %q in:\n%s"
	errPathLike    = "PathLike(%q) = %v, want %v"
	errNoCommand   = "no command %q in %s"
	errValueKind   = "%s: unknown value kind %q"
	errValueSource = "%s: unknown value source %q"
	errDecode      = "decoding %s: %v"
	errMatching    = "ParseMatching(%q) = %v, want an error"
)

func TestScanPriorWords(t *testing.T) {
	t.Parallel()

	valueFlags := casefile.Strings(t, valueFlagsCases)
	takesValue := func(w string) bool { return slices.Contains(valueFlags, w) }
	for _, c := range casefile.Read(t, scanPriorCases) {
		t.Run(c[0], func(t *testing.T) {
			t.Parallel()

			wantFilled, wantPositionalOnly, prior := casefile.Int(t, c[1]), casefile.Bool(t, c[2]), c[3:]
			filled, positionalOnly := complete.ScanPriorWords(prior, takesValue)
			if filled != wantFilled || positionalOnly != wantPositionalOnly {
				t.Errorf(errScanPrior, prior, filled, positionalOnly, wantFilled, wantPositionalOnly)
			}
		})
	}
}

func TestOptionUsed(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Read(t, optionUsedCases) {
		want, prior, flags := casefile.Bool(t, c[0]), c[1:2], c[2:]
		if got := complete.OptionUsed(prior, flags); got != want {
			t.Errorf(errOptionUsed, prior, flags, got, want)
		}
	}
}

type fakeValues struct {
	static map[console.Ref][]complete.Candidate
	native map[console.Ref][]complete.Candidate
}

func (f fakeValues) Static(ref console.Ref) []complete.Candidate { return f.static[ref] }

func (f fakeValues) Native(ref console.Ref) []complete.Candidate { return f.native[ref] }

func candidates(fields []string) []complete.Candidate {
	out := make([]complete.Candidate, len(fields))
	for i, field := range fields {
		out[i].Value, out[i].Description, _ = strings.Cut(field, descriptionSeparator)
	}
	return out
}

func readValues(tb testing.TB, name string) fakeValues {
	tb.Helper()
	path := filepath.Join(valuesDir, name+casesExtension)
	values := fakeValues{static: map[console.Ref][]complete.Candidate{}, native: map[console.Ref][]complete.Candidate{}}
	sources := map[string]map[console.Ref][]complete.Candidate{sourceStatic: values.static, sourceNative: values.native}
	for _, c := range casefile.Read(tb, path) {
		source, ok := sources[c[0]]
		if !ok {
			tb.Fatalf(errValueSource, path, c[0])
		}
		kind, ok := console.ParseKind(c[1])
		if !ok {
			tb.Fatalf(errValueKind, path, c[1])
		}
		source[console.Ref{Kind: kind, Name: c[2]}] = candidates(c[3:])
	}
	return values
}

func readCommands(tb testing.TB, path string) []console.Command {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(casefile.Dir, path))
	if err != nil {
		tb.Fatal(err)
	}
	commands, err := console.DecodeList(data)
	if err != nil {
		tb.Fatalf(errDecode, path, err)
	}
	return commands
}

func findCommand(tb testing.TB, commands []console.Command, name string) *console.Command {
	tb.Helper()
	i := slices.IndexFunc(commands, func(c console.Command) bool { return c.Name == name })
	if i < 0 {
		tb.Fatalf(errNoCommand, name, commandsFile)
	}
	return &commands[i]
}

func application() *complete.Application {
	return complete.NewApplication(console.EncodeOptions(console.GlobalOptions))
}

func args(tb testing.TB, cmd *console.Command, values, current string, words []string) string {
	tb.Helper()
	line := complete.Request{Words: words, Current: casefile.Int(tb, current)}.Line(application())
	return string(complete.Args(line, cmd, readValues(tb, values)))
}

func goldenPath(parts ...string) string {
	return filepath.Join(casefile.Dir, filepath.Join(parts...)+golden.Extension)
}

func TestArgs(t *testing.T) {
	t.Parallel()

	commands := readCommands(t, commandsFile)
	for _, c := range casefile.Read(t, argsCases) {
		t.Run(c[0], func(t *testing.T) {
			t.Parallel()

			got := args(t, findCommand(t, commands, c[2]), c[1], c[3], c[4:])
			golden.Check(t, goldenPath(argsDir, c[0]), got)
		})
	}
}

func TestApplicationArgs(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Read(t, applicationCases) {
		t.Run(c[0], func(t *testing.T) {
			t.Parallel()

			golden.Check(t, goldenPath(argsDir, c[0]), args(t, application().Command(), c[1], c[2], c[3:]))
		})
	}
}

func TestArgsBeforeTheCommandOffersApplicationOptions(t *testing.T) {
	t.Parallel()

	flags := casefile.Strings(t, appFlagsCases)
	for _, c := range casefile.Read(t, appListingCases) {
		got := args(t, application().Command(), c[0], c[1], c[2:])
		for _, flag := range flags {
			if !strings.Contains(got, flag) {
				t.Errorf(errMissing, flag, got)
			}
		}
	}
}

func TestLine(t *testing.T) {
	t.Parallel()

	var got strings.Builder
	for _, c := range casefile.Read(t, lineCases) {
		app := application()
		line := complete.Request{Words: c[2:], Current: casefile.Int(t, c[1])}.Line(app)
		fmt.Fprintf(&got, lineFormat, c[0], line, line.AtCommand(app))
	}
	golden.Check(t, goldenPath(lineGolden), got.String())
}

func TestCommandsAndNamespace(t *testing.T) {
	t.Parallel()

	listing := complete.Commands(readCommands(t, filepath.Join(listingDir, commandsFile)))
	golden.Check(t, goldenPath(listingDir, commandsGolden), string(listing))
	for _, c := range casefile.Fixed(t, namespaceCases, 2) {
		golden.Check(t, goldenPath(listingDir, c[1]), string(complete.Namespace(listing, c[0])))
	}
}

func TestPathLike(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, pathLikeCases, 2) {
		if got, want := complete.PathLike(c[0]), casefile.Bool(t, c[1]); got != want {
			t.Errorf(errPathLike, c[0], got, want)
		}
	}
}

func TestFilter(t *testing.T) {
	t.Parallel()

	for _, c := range casefile.Fixed(t, filterCases, 4) {
		t.Run(c[0], func(t *testing.T) {
			t.Parallel()

			input, err := os.ReadFile(filepath.Join(casefile.Dir, filterDir, c[1]))
			if err != nil {
				t.Fatal(err)
			}
			matching, err := complete.ParseMatching(c[2])
			if err != nil {
				t.Fatal(err)
			}
			got := complete.Filter{Matching: matching, Typed: c[3]}.Apply(input)
			golden.Check(t, goldenPath(filterDir, c[0]), string(got))
		})
	}
}

func TestParseMatchingRejectsUnknownNames(t *testing.T) {
	t.Parallel()

	for _, name := range casefile.Strings(t, matchingErrorCases) {
		if m, err := complete.ParseMatching(name); err == nil {
			t.Errorf(errMatching, name, m)
		}
	}
}
