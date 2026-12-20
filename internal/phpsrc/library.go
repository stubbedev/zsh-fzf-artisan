package phpsrc

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"
)

type Locator interface {
	Locate(fqn string) string
}

type classEntry struct {
	path  string
	file  *File
	class ClassLike
	ok    bool
}

type Library struct {
	locator Locator
	files   map[string]*File
	classes map[string]classEntry
	deps    map[string]struct{}
}

func NewLibrary(locator Locator) *Library {
	return &Library{locator: locator, files: map[string]*File{}, classes: map[string]classEntry{}, deps: map[string]struct{}{}}
}

func (l *Library) Open(path string) (*File, error) {
	l.deps[path] = struct{}{}
	if f, ok := l.files[path]; ok {
		return f, nil
	}
	f, err := openFile(path)
	if err != nil {
		return nil, err
	}
	l.files[path] = f
	return f, nil
}

func (l *Library) Add(f *File) {
	if _, ok := l.files[f.Path]; !ok {
		l.files[f.Path] = f
	}
}

func (l *Library) Class(fqn string) (*File, ClassLike, bool) {
	key := strings.ToLower(lexer.TrimLeadingSeparator(fqn))
	e, ok := l.classes[key]
	if !ok {
		e = l.load(fqn)
		l.classes[key] = e
	}
	if e.path != token.TextNone {
		l.deps[e.path] = struct{}{}
	}
	return e.file, e.class, e.ok
}

func (l *Library) load(fqn string) classEntry {
	path := l.locator.Locate(fqn)
	if path == token.TextNone {
		return classEntry{}
	}
	f, err := l.Open(path)
	if err != nil {
		return classEntry{path: path}
	}
	c, ok := f.Find(fqn)
	return classEntry{path: path, file: f, class: c, ok: ok}
}

func (l *Library) Locate(fqn string) string { return l.locator.Locate(fqn) }

func (l *Library) ResetDeps() { clear(l.deps) }

func (l *Library) Deps() []string { return slices.Sorted(maps.Keys(l.deps)) }

func (l *Library) Close() error {
	errs := make([]error, 0, len(l.files))
	for _, f := range l.files {
		errs = append(errs, f.Close())
	}
	clear(l.files)
	return errors.Join(errs...)
}
