package extract

import (
	"maps"
	"slices"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
)

const memoValues cache.MemoTable = iota

func ExtractAll(lib *phpsrc.Library, sources map[string][]Source, memo *cache.Memo) []byte {
	stamps := cache.Stamps{}
	var out []byte
	for _, name := range slices.Sorted(maps.Keys(sources)) {
		key := memoKey(name, sources[name])
		if e, ok := memo.Lookup(memoValues, key); ok && e.Fresh(stamps.Of) {
			memo.Add(memoValues, key, e.Deps(), e.Data())
			out = append(out, e.Data()...)
			continue
		}
		lib.ResetDeps()
		start := len(out)
		out = Extract(lib, sources[name]).AppendEncoded(out, name)
		read := lib.Deps()
		deps := make([]cache.Dep, len(read))
		for i, path := range read {
			deps[i] = cache.Dep{Path: path, Stamp: stamps.Of(path)}
		}
		memo.Add(memoValues, key, deps, string(out[start:]))
	}
	return out
}

func memoKey(name string, sources []Source) string {
	var enc cache.Encoder
	enc.String(name)
	for _, src := range sources {
		enc.String(src.Path)
		enc.String(src.Command)
	}
	return string(enc.Bytes())
}
