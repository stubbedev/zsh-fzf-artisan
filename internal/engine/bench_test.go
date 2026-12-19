package engine_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/complete"
	"github.com/stubbedev/zsh-fzf-artisan/internal/engine"
)

const benchAppEnv = "ARTISAN_BENCH_APP"

var errNoPHP = errors.New("no php")

func benchApp(b *testing.B) string {
	b.Helper()
	if dir, ok := os.LookupEnv(benchAppEnv); ok {
		return dir
	}
	dir, err := filepath.Abs("testdata/project")
	if err != nil {
		b.Fatal(err)
	}
	return dir
}

func benchEngine(b *testing.B, dir cache.Dir) *engine.Engine {
	b.Helper()
	return engine.New(engine.Config{
		Cache:   dir,
		Version: "bench",
		PHP:     &fakePHP{err: errNoPHP},
		Now:     time.Now,
		Spawn:   func([]string) error { return nil },
		Warn:    func(err error) { b.Fatal(err) },
	})
}

func BenchmarkRefreshCold(b *testing.B) {
	app := benchApp(b)
	b.ReportAllocs()
	for b.Loop() {
		e := benchEngine(b, cache.Dir(b.TempDir()))
		refresh(b, e, app)
	}
}

func BenchmarkCompleteWarm(b *testing.B) {
	app := benchApp(b)
	e := benchEngine(b, cache.Dir(b.TempDir()))
	refresh(b, e, app)
	requests := map[string]complete.Request{
		"commands": {Words: []string{"artisan", ""}, Current: 2},
		"args":     {Words: []string{"artisan", "app:sync", ""}, Current: 3},
		"value":    {Words: []string{"artisan", "app:sync", "--store="}, Current: 3},
	}
	if _, ok := os.LookupEnv(benchAppEnv); ok {
		requests["args"] = complete.Request{Words: []string{"artisan", "make:controller", ""}, Current: 3}
		requests["value"] = complete.Request{Words: []string{"artisan", "config:show", ""}, Current: 3}
	}
	for name, req := range requests {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := e.Complete(app, req, io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func refresh(b *testing.B, e *engine.Engine, app string) {
	b.Helper()
	if err := e.Refresh(app); !errors.Is(err, errNoPHP) {
		b.Fatalf("Refresh error = %v, want only the php failure", err)
	}
}
