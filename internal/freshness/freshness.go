package freshness

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/autoload"
	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
	"github.com/stubbedev/zsh-fzf-artisan/internal/walk"
)

const (
	gitDir       = ".git"
	gitHead      = "HEAD"
	gitdirPrefix = "gitdir:"
)

var (
	commandFiles = []string{
		project.Manifest, autoload.Lockfile, project.ConsoleRoutes, project.BootstrapApp,
		project.BootstrapProviders, project.ConsoleKernel, discover.EnvFile,
	}
	commandDirs = []string{project.ConfigDir}
	catalogDirs = []string{
		project.ConfigDir, project.TestsDir, project.MigrationsDir, project.SeedersDir, project.ModelsDir, project.ProvidersDir, project.EventsDir, project.RoutesDir,
	}
	catalogFiles = project.PhpunitConfigs
)

type newest struct {
	nanos atomic.Int64
	walks sync.WaitGroup
	slots chan struct{}
}

func newNewest() *newest { return &newest{slots: make(chan struct{}, runtime.GOMAXPROCS(0))} }

func (n *newest) offer(t time.Time, ok bool) {
	if ok {
		n.offerNanos(t.UnixNano())
	}
}

func (n *newest) offerNanos(v int64) {
	for cur := n.nanos.Load(); v > cur; cur = n.nanos.Load() {
		if n.nanos.CompareAndSwap(cur, v) {
			return
		}
	}
}

func (n *newest) walk(visit func()) {
	select {
	case n.slots <- struct{}{}:
		n.walks.Go(func() {
			defer func() { <-n.slots }()
			visit()
		})
	default:
		visit()
	}
}

func (n *newest) result() time.Time {
	n.walks.Wait()
	if v := n.nanos.Load(); v != 0 {
		return time.Unix(0, v)
	}
	return time.Time{}
}

func (n *newest) file(path string) {
	change, err := cache.ChangeOf(path)
	if err != nil {
		n.offer(nearestDir(path))
		return
	}
	n.offerNanos(change.Newest())
}

func (n *newest) tree(w *walk.Walker, dir string) { n.offerNanos(w.Tree(dir).Newest()) }

func nearestDir(path string) (time.Time, bool) {
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if t, ok := modTime(dir); ok {
			return t, true
		}
		if filepath.Dir(dir) == dir {
			return time.Time{}, false
		}
	}
}

func modTime(path string) (time.Time, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

func installed(p project.Project, lookupEnv func(string) (string, bool)) (string, error) {
	vendor, err := p.Vendor(lookupEnv)
	return autoload.InstalledPath(vendor), err
}

func CommandSources(p project.Project, lookupEnv func(string) (string, bool), w *walk.Walker) (time.Time, error) {
	n := newNewest()
	n.file(p.Artisan)
	generatedFiles, vendorErr := generatedPaths(p, lookupEnv)
	for _, path := range generatedFiles {
		n.file(path)
	}
	for _, rel := range commandFiles {
		n.file(p.Path(rel))
	}
	for _, rel := range commandDirs {
		n.tree(w, p.Path(rel))
	}
	roots, err := p.SourceRoots()
	for _, dir := range w.ConsoleDirs(roots) {
		n.walk(func() { n.tree(w, dir) })
	}
	n.offer(gitHeadTime(p.Dir))
	return n.result(), errors.Join(vendorErr, err)
}

func CatalogSources(p project.Project, lookupEnv func(string) (string, bool), w *walk.Walker) (time.Time, error) {
	n := newNewest()
	installedJSON, err := installed(p, lookupEnv)
	n.file(installedJSON)
	for _, rel := range catalogDirs {
		n.tree(w, p.Path(rel))
	}
	for _, rel := range catalogFiles {
		n.file(p.Path(rel))
	}
	n.offer(modTime(p.Dir))
	n.offer(gitHeadTime(p.Dir))
	return n.result(), err
}

func gitHeadTime(dir string) (time.Time, bool) {
	dot := filepath.Join(dir, gitDir)
	info, err := os.Stat(dot)
	if err != nil {
		return time.Time{}, false
	}
	if info.IsDir() {
		return modTime(filepath.Join(dot, gitHead))
	}
	data, err := os.ReadFile(dot)
	if err != nil {
		return time.Time{}, false
	}
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(string(data)), gitdirPrefix)
	if !ok {
		return time.Time{}, false
	}
	gitdir = strings.TrimSpace(gitdir)
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(dir, gitdir)
	}
	return modTime(filepath.Join(gitdir, gitHead))
}

func AutoloadSources(p project.Project, lookupEnv func(string) (string, bool)) ([]string, error) {
	generatedFiles, err := generatedPaths(p, lookupEnv)
	return append([]string{p.Path(project.Manifest), p.Path(autoload.Lockfile)}, generatedFiles...), err
}

func generatedPaths(p project.Project, lookupEnv func(string) (string, bool)) ([]string, error) {
	vendor, err := p.Vendor(lookupEnv)
	return autoload.GeneratedPaths(vendor), err
}
