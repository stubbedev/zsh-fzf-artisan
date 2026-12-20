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
	"github.com/stubbedev/zsh-fzf-artisan/internal/discover"
	"github.com/stubbedev/zsh-fzf-artisan/internal/phpsrc"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	gitDir       = ".git"
	gitHead      = "HEAD"
	gitdirPrefix = "gitdir:"

	autoloadPSR4     = "autoload_psr4.php"
	autoloadPSR0     = "autoload_namespaces.php"
	autoloadClassMap = "autoload_classmap.php"
)

var (
	commandFiles = []string{
		project.Manifest, autoload.Lockfile, project.ConsoleRoutes, project.BootstrapApp,
		project.BootstrapProviders, project.ConsoleKernel, discover.EnvFile,
	}
	commandDirs = []string{project.ConfigDir}
	generated   = []string{autoloadPSR4, autoloadPSR0, autoloadClassMap}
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
	nanos, err := changed(path)
	if err != nil {
		n.offer(nearestDir(path))
		return
	}
	n.offerNanos(nanos)
}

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

func CommandSources(p project.Project, lookupEnv func(string) (string, bool)) (time.Time, error) {
	n := newNewest()
	n.file(p.Artisan)
	installedJSON, vendorErr := installed(p, lookupEnv)
	n.file(installedJSON)
	for _, rel := range commandFiles {
		n.file(p.Path(rel))
	}
	for _, rel := range commandDirs {
		phpTree(p.Path(rel), n)
	}
	roots, err := p.SourceRoots()
	for _, root := range roots {
		consolePHP(root, n)
	}
	n.offer(gitHeadTime(p.Dir))
	return n.result(), errors.Join(vendorErr, err)
}

func CatalogSources(p project.Project, lookupEnv func(string) (string, bool)) (time.Time, error) {
	n := newNewest()
	installedJSON, err := installed(p, lookupEnv)
	n.file(installedJSON)
	for _, rel := range catalogDirs {
		phpTree(p.Path(rel), n)
	}
	for _, rel := range catalogFiles {
		n.file(p.Path(rel))
	}
	n.offer(modTime(p.Dir))
	n.offer(gitHeadTime(p.Dir))
	return n.result(), err
}

func consolePHP(dir string, n *newest) {
	for _, e := range phpsrc.ReadDir(dir) {
		if !e.IsDir() || project.Ignored(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if e.Name() == project.ConsoleDir {
			n.walk(func() { phpTree(path, n) })
			continue
		}
		n.walk(func() { consolePHP(path, n) })
	}
}

func phpTree(dir string, n *newest) { n.offerNanos(phpsrc.WalkTree(dir).Newest()) }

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
	installedJSON, err := installed(p, lookupEnv)
	out := []string{p.Path(project.Manifest), p.Path(autoload.Lockfile), installedJSON}
	for _, name := range generated {
		out = append(out, filepath.Join(filepath.Dir(installedJSON), name))
	}
	return out, err
}
