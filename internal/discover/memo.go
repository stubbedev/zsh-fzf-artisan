package discover

import (
	"errors"
	"fmt"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
)

const (
	memoCommands cache.MemoTable = iota

	errFound      = "decoding the memoized commands of %s: %w"
	errFoundCount = "%d commands, %d source lists"
)

type found struct {
	cmd     console.Command
	sources []extract.Source
}

type memoized struct {
	deps []cache.Dep
	data string
}

func (d *discoverer) candidates(paths []string) ([][]found, error) {
	out := make([][]found, len(paths))
	records := make([]memoized, len(paths))
	var missing []string
	var at []int
	var errs []error
	for i, path := range paths {
		if e, ok := d.memo.Lookup(memoCommands, path); ok && e.Fresh(d.stamps.Of) {
			commands, err := decodeFound(e.Data())
			if err == nil {
				out[i], records[i] = commands, memoized{e.Deps(), e.Data()}
				continue
			}
			errs = append(errs, fmt.Errorf(errFound, path, err))
		}
		missing, at = append(missing, path), append(at, i)
	}
	files, err := parseCandidates(missing)
	errs = append(errs, err)
	for j, f := range files {
		if f == nil {
			continue
		}
		i := at[j]
		d.in.Library.Add(f)
		d.in.Library.ResetDeps()
		data := encodeFound(d.classes(f))
		commands, err := decodeFound(data)
		if err != nil {
			errs = append(errs, fmt.Errorf(errFound, f.Path, err))
			continue
		}
		out[i], records[i] = commands, memoized{d.deps(f.Path), data}
	}
	for i, r := range records {
		if r.deps != nil {
			d.memo.Add(memoCommands, paths[i], r.deps, r.data)
		}
	}
	return out, errors.Join(errs...)
}

func (d *discoverer) deps(path string) []cache.Dep {
	read := d.in.Library.Deps()
	out := make([]cache.Dep, 0, len(read)+1)
	out = append(out, cache.Dep{Path: path, Stamp: d.stamps.Of(path)})
	for _, p := range read {
		if p != path {
			out = append(out, cache.Dep{Path: p, Stamp: d.stamps.Of(p)})
		}
	}
	return out
}

func encodeFound(commands []found) string {
	var enc cache.Encoder
	list := make([]console.Command, len(commands))
	for i, c := range commands {
		list[i] = c.cmd
	}
	enc.String(string(console.Encode(list)))
	enc.Int(len(commands))
	for _, c := range commands {
		enc.Int(len(c.sources))
		for _, src := range c.sources {
			enc.String(src.Path)
			enc.String(src.Command)
		}
	}
	return string(enc.Bytes())
}

func decodeFound(data string) ([]found, error) {
	dec := cache.NewDecoder(data)
	commands := console.Decode([]byte(dec.String()))
	n := dec.Len()
	if n != len(commands) {
		return nil, errors.Join(fmt.Errorf(errFoundCount, len(commands), n), dec.End())
	}
	out := make([]found, n)
	for i := range out {
		sources := make([]extract.Source, dec.Len())
		for j := range sources {
			sources[j] = extract.Source{Path: dec.String(), Command: dec.String()}
		}
		out[i] = found{commands[i], sources}
	}
	return out, dec.End()
}
