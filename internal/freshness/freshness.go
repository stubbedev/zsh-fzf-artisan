package freshness

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	gitDir       = ".git"
	gitHead      = "HEAD"
	gitdirPrefix = "gitdir:"
	envPrefix    = ".env."
)

var (
	commandFiles = []string{
		project.Manifest, "composer.lock", "vendor/composer/installed.json", project.ConsoleRoutes, "bootstrap/app.php",
		"bootstrap/providers.php", "config/app.php", "app/Console/Kernel.php",
	}
	catalogDirs = []string{
		"config", "tests", "database/migrations", "database/seeders", "app/Models", "app/Providers", "app/Events", "routes",
	}
	catalogFiles = []string{"phpunit.xml", "phpunit.xml.dist", "phpunit.dist.xml", "vendor/composer/installed.json"}
)

type newest struct{ t time.Time }

func (n *newest) offer(t time.Time, ok bool) {
	if ok && t.After(n.t) {
		n.t = t
	}
}

func (n *newest) file(path string) { n.offer(modTime(path)) }

func modTime(path string) (time.Time, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

func CommandSources(p project.Project) (time.Time, error) {
	var n newest
	n.file(p.Artisan)
	for _, rel := range commandFiles {
		n.file(p.Path(rel))
	}
	roots, err := p.SourceRoots()
	for _, root := range roots {
		consolePHP(root, &n)
	}
	n.offer(gitHeadTime(p.Dir))
	return n.t, err
}

func CatalogSources(p project.Project) time.Time {
	var n newest
	for _, rel := range catalogDirs {
		phpTree(p.Path(rel), &n)
	}
	for _, rel := range catalogFiles {
		n.file(p.Path(rel))
	}
	if entries, err := os.ReadDir(p.Dir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), envPrefix) {
				if info, err := e.Info(); err == nil {
					n.offer(info.ModTime(), true)
				}
			}
		}
	}
	n.offer(gitHeadTime(p.Dir))
	return n.t
}

func readDir(dir string) []os.DirEntry {
	f, err := os.Open(dir)
	if err != nil {
		return nil
	}
	defer f.Close()
	entries, _ := f.ReadDir(-1)
	return entries
}

func consolePHP(dir string, n *newest) {
	for _, e := range readDir(dir) {
		if !e.IsDir() || project.Ignored(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if e.Name() == project.ConsoleDir {
			phpTree(path, n)
			continue
		}
		consolePHP(path, n)
	}
}

func phpTree(dir string, n *newest) {
	n.file(dir)
	for _, e := range readDir(dir) {
		name := e.Name()
		switch {
		case e.IsDir():
			if !project.Ignored(name) {
				phpTree(filepath.Join(dir, name), n)
			}
		case e.Type().IsRegular() && project.IsPHP(name):
			if info, err := e.Info(); err == nil {
				n.offer(info.ModTime(), true)
			}
		}
	}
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

func Stamp(paths []string) []byte {
	var b []byte
	for _, p := range paths {
		var stamp int64
		if t, ok := modTime(p); ok {
			stamp = t.UnixNano()
		}
		b = strconv.AppendInt(b, stamp, 10)
		b = append(b, '\t')
		b = append(b, p...)
		b = append(b, '\n')
	}
	return b
}

func Changed(stamps []byte) bool {
	for len(stamps) > 0 {
		line, rest, _ := bytes.Cut(stamps, []byte{'\n'})
		stamps = rest
		num, path, ok := bytes.Cut(line, []byte{'\t'})
		if !ok {
			return true
		}
		want, err := strconv.ParseInt(string(num), 10, 64)
		if err != nil {
			return true
		}
		var have int64
		if t, ok := modTime(string(path)); ok {
			have = t.UnixNano()
		}
		if have != want {
			return true
		}
	}
	return false
}
