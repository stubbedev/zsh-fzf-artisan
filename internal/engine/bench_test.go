package engine_test

import (
	"errors"
	"io"
	"os"
	"testing"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/casefile"
	"github.com/stubbedev/zsh-fzf-artisan/internal/engine"
	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv/hostenvtest"
)

const (
	benchAppEnv  = "ARTISAN_BENCH_APP"
	benchCases   = "bench.cases"
	benchVersion = "bench"
	noPHP        = "no php"

	errRefreshOnlyPHP = "Refresh error = %v, want only the php failure"
)

var errNoPHP = errors.New(noPHP)

func benchEngine(b *testing.B, dir cache.Dir) *engine.Engine {
	b.Helper()
	return engine.New(engine.Config{
		Cache:   dir,
		Version: benchVersion,
		PHP:     &fakePHP{err: errNoPHP},
		Now:     time.Now,
		Spawn:   func([]string) error { return nil },
		Warn:    func(err error) { b.Fatal(err) },
		Env:     hostenvtest.Isolated(b, nil),
	})
}

func BenchmarkRefreshCold(b *testing.B) {
	app, _ := benchApp(b)
	b.ReportAllocs()
	for b.Loop() {
		e := benchEngine(b, cache.Dir(b.TempDir()))
		refresh(b, e, app)
	}
}

func BenchmarkCompleteCold(b *testing.B) {
	app, external := benchApp(b)
	request := requests(b)
	for _, c := range casefile.Fixed(b, benchCases, 3) {
		req := request(c[benchColumn(external)])
		b.Run(c[0], func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				e := benchEngine(b, cache.Dir(b.TempDir()))
				if err := e.Complete(app, req, io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkFirstTabThenRefresh(b *testing.B) {
	app, external := benchApp(b)
	req := requests(b)(casefile.Fixed(b, benchCases, 3)[0][benchColumn(external)])
	b.ReportAllocs()
	for b.Loop() {
		e := benchEngine(b, cache.Dir(b.TempDir()))
		if err := e.Complete(app, req, io.Discard); err != nil {
			b.Fatal(err)
		}
		refresh(b, e, app)
	}
}

func BenchmarkCompleteWarm(b *testing.B) {
	app, external := benchApp(b)
	e := benchEngine(b, cache.Dir(b.TempDir()))
	refresh(b, e, app)
	request := requests(b)
	for _, c := range casefile.Fixed(b, benchCases, 3) {
		req := request(c[benchColumn(external)])
		b.Run(c[0], func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := e.Complete(app, req, io.Discard); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func benchApp(b *testing.B) (string, bool) {
	b.Helper()
	if dir, ok := os.LookupEnv(benchAppEnv); ok {
		return dir, true
	}
	return fixtureProject(b), false
}

func benchColumn(external bool) int {
	if external {
		return 2
	}
	return 1
}

func refresh(b *testing.B, e *engine.Engine, app string) {
	b.Helper()
	if err := e.Refresh(app); !errors.Is(err, errNoPHP) {
		b.Fatalf(errRefreshOnlyPHP, err)
	}
}
