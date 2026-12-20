package engine

import (
	"bytes"
	"context"
	"os"
	"path"
	"strings"
	"time"

	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/catalog"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/console"
	"github.com/stubbedev/zsh-fzf-artisan/internal/extract"
	"github.com/stubbedev/zsh-fzf-artisan/internal/php"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/snapshot"
)

const (
	nativeTTL     = 60 * time.Second
	nativeTimeout = 20 * time.Second

	argCommandName  = "command_name"
	argNamespace    = "namespace"
	globalNamespace = "_global"
	statusSeparator = ", "
)

type valueSource struct {
	s       *session
	command string
	req     complete.Request
	values  []byte
}

func (v *valueSource) Static(ref console.Ref) []complete.Candidate {
	if names, ok := v.commandNames(ref); ok {
		return names
	}
	values := v.s.snap.Values
	if !v.s.snap.HasValues() {
		values = v.values
	}
	out := complete.Plain(extract.Lookup(values, v.command, ref))
	if set, ok := catalog.For(v.command, ref); ok {
		out = merge(out, v.catalogValues(set))
	}
	return merge(out, php.LookupValues(v.s.snap.Runtime, v.command, ref))
}

func merge(out, more []complete.Candidate) []complete.Candidate {
	if len(out) == 0 {
		return more
	}
	if len(more) == 0 {
		return out
	}
	index := make(map[string]int, len(out)+len(more))
	for i, c := range out {
		index[c.Value] = i
	}
	for _, c := range more {
		i, dup := index[c.Value]
		switch {
		case !dup:
			index[c.Value] = len(out)
			out = append(out, c)
		case out[i].Description == token.TextNone:
			out[i].Description = c.Description
		}
	}
	return out
}

func (v *valueSource) catalogValues(set catalog.Set) []complete.Candidate {
	values := v.catalogSet(set)
	if set == catalog.Migrations {
		return withStatuses(values, php.MigrationStatuses(v.s.snap.Migrations))
	}
	return values
}

func withStatuses(migrations []complete.Candidate, statuses map[string]string) []complete.Candidate {
	if len(statuses) == 0 {
		return migrations
	}
	out := make([]complete.Candidate, len(migrations))
	for i, c := range migrations {
		status, ok := statuses[strings.TrimSuffix(path.Base(c.Value), phpsrc.Extension)]
		switch {
		case !ok:
		case c.Description == token.TextNone:
			c.Description = status
		default:
			c.Description += statusSeparator + status
		}
		out[i] = c
	}
	return out
}

func (v *valueSource) catalogSet(set catalog.Set) []complete.Candidate {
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

func (v *valueSource) commandNames(ref console.Ref) ([]complete.Candidate, bool) {
	if ref.Kind != console.KindArgument {
		return nil, false
	}
	switch {
	case ref.Name == argCommandName && (v.command == console.HelpCommand || v.command == console.ListCommand):
		return complete.Plain(complete.Names(v.s.snap.Commands)), true
	case ref.Name == argNamespace && v.command == console.ListCommand:
		return complete.Plain(append([]string{globalNamespace}, complete.Namespaces(v.s.snap.Commands)...)), true
	}
	return nil, false
}

func (v *valueSource) Native(key string) []complete.Candidate {
	e := v.s.e
	if !e.cfg.Native {
		return nil
	}
	file := v.s.cache.NativePath(v.command, key)
	if t, ok := cache.ModTime(file); ok && e.cfg.Now().Sub(t) < nativeTTL {
		if data, err := os.ReadFile(file); err == nil {
			return decodeNative(data)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), nativeTimeout)
	defer cancel()
	values, err := php.Complete(ctx, e.cfg.PHP, v.s.project, v.req.Words, v.req.Current)
	if err != nil {
		v.s.warn(err)
		return nil
	}
	var b []byte
	for _, c := range values {
		b = append(b, c.Value...)
		if c.Description != token.TextNone {
			b = append(b, snapshot.FieldSeparator)
			b = append(b, c.Description...)
		}
		b = append(b, snapshot.RecordSeparator)
	}
	v.s.warn(e.cfg.Cache.Ensure())
	v.s.warn(cache.WriteAtomic(file, b))
	return values
}

func decodeNative(data []byte) []complete.Candidate {
	var out []complete.Candidate
	for record := range snapshot.Records(data) {
		value, description, _ := bytes.Cut(record, []byte{snapshot.FieldSeparator})
		out = append(out, complete.Candidate{Value: string(value), Description: string(description)})
	}
	return out
}
