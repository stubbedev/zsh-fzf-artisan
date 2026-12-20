package phpsrc

import (
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
)

func Workers(n int) int { return min(runtime.GOMAXPROCS(0), n) }

func Each(n int, do func(worker, i int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for w := range Workers(n) {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				do(w, i)
			}
		})
	}
	wg.Wait()
}

func InspectAll[T any](paths []string, fresh func() T, use func(T, *File)) ([]T, error) {
	states := make([]T, Workers(len(paths)))
	for w := range states {
		states[w] = fresh()
	}
	errs := make([]error, len(paths))
	Each(len(paths), func(w, i int) { errs[i] = Inspect(paths[i], func(f *File) { use(states[w], f) }) })
	return states, errors.Join(errs...)
}
