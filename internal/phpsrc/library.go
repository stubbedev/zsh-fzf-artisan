package phpsrc

import (
	"errors"
	"strings"
)

type Locator interface {
	Locate(fqn string) string
}

type classEntry struct {
	file  *File
	class ClassLike
	ok    bool
}

type Library struct {
	locator Locator
	files   map[string]*File
	classes map[string]classEntry
	deps    []string
}

func NewLibrary(locator Locator) *Library {
	return &Library{locator: locator, files: map[string]*File{}, classes: map[string]classEntry{}}
}

func (l *Library) Open(path string) (*File, error) {
	if f, ok := l.files[path]; ok {
		return f, nil
	}
	l.deps = append(l.deps, path)
	f, err := Open(path)
	if err != nil {
		return nil, err
	}
	l.files[path] = f
	return f, nil
}

func (l *Library) Class(fqn string) (*File, ClassLike, bool) {
	key := strings.ToLower(strings.TrimPrefix(fqn, namespaceSeparator))
	if e, ok := l.classes[key]; ok {
		return e.file, e.class, e.ok
	}
	e := l.load(fqn)
	l.classes[key] = e
	return e.file, e.class, e.ok
}

func (l *Library) load(fqn string) classEntry {
	path := l.locator.Locate(fqn)
	if path == "" {
		return classEntry{}
	}
	f, err := l.Open(path)
	if err != nil {
		return classEntry{}
	}
	c, ok := f.Find(fqn)
	return classEntry{file: f, class: c, ok: ok}
}

func (l *Library) Locate(fqn string) string { return l.locator.Locate(fqn) }

func (l *Library) Deps() []string { return l.deps }

func (l *Library) Close() error {
	errs := make([]error, 0, len(l.files))
	for _, f := range l.files {
		errs = append(errs, f.Close())
	}
	clear(l.files)
	return errors.Join(errs...)
}
