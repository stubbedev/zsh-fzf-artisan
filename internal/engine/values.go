package engine

import (
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	nativeTTL     = 60 * time.Second
	nativeTimeout = 20 * time.Second

	argCommandName  = "command_name"
	argNamespace    = "namespace"
	globalNamespace = "_global"
)

type valueSource struct {
	s       *session
	command string
	req     complete.Request
	values  []byte
}

func (v *valueSource) Static(ref console.Ref) []string {
	if names, ok := v.commandNames(ref); ok {
		return names
	}
	values := v.s.snap.Values
	if !v.s.snap.HasValues() {
		values = v.values
	}
	out := extract.Lookup(values, v.command, ref)
	set, ok := catalog.For(v.command, ref)
	if !ok {
		return out
	}
	known := v.catalogValues(set)
	if len(out) == 0 {
		return known
	}
	seen := make(map[string]struct{}, len(out))
	for _, value := range out {
		seen[value] = struct{}{}
	}
	for _, value := range known {
		if _, dup := seen[value]; !dup {
			out = append(out, value)
		}
	}
	return out
}

func (v *valueSource) catalogValues(set catalog.Set) []string {
	if v.s.snap.HasCatalog() {
		return catalog.Values(v.s.snap.Catalog, set)
	}
	ws, err := v.s.workspace()
	if err != nil {
		v.s.warn(err)
		return nil
	}
	values, err := catalog.BuildSet(catalog.Inputs{Project: v.s.project, Packages: ws.packages, Locator: ws.autoload}, set)
	v.s.warn(err)
	return values
}

func (v *valueSource) commandNames(ref console.Ref) ([]string, bool) {
	if ref.Kind != console.KindArgument {
		return nil, false
	}
	switch {
	case ref.Name == argCommandName && (v.command == console.HelpCommand || v.command == console.ListCommand):
		return complete.Names(v.s.snap.Commands), true
	case ref.Name == argNamespace && v.command == console.ListCommand:
		return append([]string{globalNamespace}, complete.Namespaces(v.s.snap.Commands)...), true
	}
	return nil, false
}

func (v *valueSource) Native(key string) []string {
	e := v.s.e
	if !e.cfg.Native {
		return nil
	}
	path := v.s.cache.NativePath(v.command, key)
	if t, ok := cache.ModTime(path); ok && e.cfg.Now().Sub(t) < nativeTTL {
		if data, err := os.ReadFile(path); err == nil {
			var cached []string
			for record := range snapshot.Records(data) {
				cached = append(cached, string(record))
			}
			return cached
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), nativeTimeout)
	defer cancel()
	values, err := php.Complete(ctx, e.cfg.PHP, v.s.project, v.req.Words, v.req.Current)
	if err != nil {
		v.s.warn(err)
		return nil
	}
	values = slices.DeleteFunc(values, func(s string) bool { return strings.HasPrefix(s, console.ShortcutPrefix) })
	var b []byte
	for _, value := range values {
		b = append(b, value...)
		b = append(b, snapshot.RecordSeparator)
	}
	v.s.warn(e.cfg.Cache.Ensure())
	v.s.warn(cache.WriteAtomic(path, b))
	return values
}
