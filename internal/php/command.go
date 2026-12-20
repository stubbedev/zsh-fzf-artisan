package php

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	EnvBinary     = "_ARTISAN_PHP_BIN"
	EnvCommand    = "ARTISAN_PHP_COMMAND"
	EnvProjectDir = "ARTISAN_PHP_PROJECT_DIR"

	SailScript = "bin/sail"
	docker     = "docker"

	sourceDefaultName = "default"
	sourceSailName    = "Sail: vendor/bin/sail, no php on PATH"

	shellSpecials = " \t\n'\"\\$`;&|<>()*?[]{}~#!"

	errSplit      = "splitting %s=%q: %w"
	errQuote      = "unterminated quote"
	errEscape     = "backslash at the end"
	errNoWords    = "no words"
	errSailVendor = "locating vendor/bin/sail: %w"
	errLocate     = "locating %s: %w"
)

var (
	ErrUnterminatedQuote = errors.New(errQuote)
	ErrTrailingEscape    = errors.New(errEscape)
	ErrNoWords           = errors.New(errNoWords)
)

type Source uint8

const (
	SourceDefault Source = iota
	SourceBinary
	SourceCommand
	SourceSail
)

var sourceNames = [...]string{SourceDefault: sourceDefaultName, SourceBinary: EnvBinary, SourceCommand: EnvCommand, SourceSail: sourceSailName}

func (s Source) String() string { return sourceNames[s] }

type Env struct {
	Vars     hostenv.Env
	LookPath func(string) (string, error)
}

func (env Env) value(name string) (string, bool) {
	v, ok := env.Vars.Lookup(name)
	return v, ok && v != token.TextNone
}

type Resolved struct {
	Exec   Exec
	Source Source
}

func Resolve(env Env, p project.Project) (Resolved, error) {
	r, err := resolveCommand(env, p)
	if err != nil {
		return Resolved{}, err
	}
	if dir, ok := env.value(EnvProjectDir); ok {
		r.Exec.Root = dir
	}
	return r, nil
}

func resolveCommand(env Env, p project.Project) (Resolved, error) {
	if line, ok := env.value(EnvCommand); ok {
		words, err := Split(line)
		if err != nil {
			return Resolved{}, fmt.Errorf(errSplit, EnvCommand, line, err)
		}
		return Resolved{Exec: Exec{Binary: words[0], Args: words[1:]}, Source: SourceCommand}, nil
	}
	if binary, ok := env.value(EnvBinary); ok {
		return Resolved{Exec: Exec{Binary: binary}, Source: SourceBinary}, nil
	}
	sail, ok, err := detectSail(env, p)
	if err != nil {
		return Resolved{}, err
	}
	if ok {
		return Resolved{Exec: Exec{Binary: sail, Args: []string{Default}}, Source: SourceSail}, nil
	}
	return Resolved{Exec: Exec{Binary: Default}, Source: SourceDefault}, nil
}

func detectSail(env Env, p project.Project) (string, bool, error) {
	if _, err := env.LookPath(Default); err == nil {
		return token.TextNone, false, nil
	}
	if _, err := env.LookPath(docker); err != nil {
		return token.TextNone, false, nil
	}
	c, err := p.Composer(env.Vars.Composer())
	if err != nil {
		return token.TextNone, false, fmt.Errorf(errSailVendor, err)
	}
	sail := filepath.Join(c.Vendor, filepath.FromSlash(SailScript))
	if _, err := env.LookPath(sail); err != nil {
		return token.TextNone, false, nil
	}
	return sail, true, nil
}

func Locate(env Env, p project.Project) (Resolved, error) {
	r, err := Resolve(env, p)
	if err != nil {
		return r, err
	}
	if _, err := env.LookPath(r.Exec.Program(p.Dir)); err != nil {
		return r, fmt.Errorf(errLocate, r.Exec.Binary, err)
	}
	return r, nil
}

type Configured struct{ Env Env }

func (c Configured) Artisan(ctx context.Context, p project.Project, args ...string) ([]byte, error) {
	r, err := Resolve(c.Env, p)
	if err != nil {
		return nil, err
	}
	return r.Exec.Artisan(ctx, p, args...)
}

func (c Configured) Script(ctx context.Context, p project.Project, script []byte, args ...string) ([]byte, error) {
	r, err := Resolve(c.Env, p)
	if err != nil {
		return nil, err
	}
	return r.Exec.Script(ctx, p, script, args...)
}

func Split(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	inWord := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch c {
		case token.CharSpace, token.CharTab, token.CharNewline:
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
			continue
		case token.CharBackslash:
			if i+1 == len(line) {
				return nil, ErrTrailingEscape
			}
			i++
			if line[i] != token.CharNewline {
				word.WriteByte(line[i])
			}
		case token.CharSingleQuote:
			end := strings.IndexByte(line[i+1:], token.CharSingleQuote)
			if end < 0 {
				return nil, ErrUnterminatedQuote
			}
			word.WriteString(line[i+1 : i+1+end])
			i += 1 + end
		case token.CharDoubleQuote:
			n, err := doubleQuoted(line[i+1:], &word)
			if err != nil {
				return nil, err
			}
			i += 1 + n
		default:
			word.WriteByte(c)
		}
		inWord = true
	}
	if inWord {
		words = append(words, word.String())
	}
	if len(words) == 0 {
		return nil, ErrNoWords
	}
	return words, nil
}

func doubleQuoted(rest string, word *strings.Builder) (int, error) {
	for i := 0; i < len(rest); i++ {
		switch c := rest[i]; {
		case c == token.CharDoubleQuote:
			return i, nil
		case c == token.CharBackslash && i+1 < len(rest) && escapableInDoubleQuotes(rest[i+1]):
			i++
			if rest[i] != token.CharNewline {
				word.WriteByte(rest[i])
			}
		default:
			word.WriteByte(c)
		}
	}
	return 0, ErrUnterminatedQuote
}

func escapableInDoubleQuotes(c byte) bool {
	switch c {
	case token.CharDollar, token.CharBacktick, token.CharDoubleQuote, token.CharBackslash, token.CharNewline:
		return true
	}
	return false
}

func Join(words []string) string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = quote(w)
	}
	return strings.Join(quoted, argSeparator)
}

func quote(word string) string {
	if word != token.TextNone && !strings.ContainsAny(word, shellSpecials) {
		return word
	}
	single := string(rune(token.CharSingleQuote))
	escaped := single + string(rune(token.CharBackslash)) + single + single
	return single + strings.ReplaceAll(word, single, escaped) + single
}
