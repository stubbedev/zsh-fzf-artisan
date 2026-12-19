package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	ArtisanFile   = "artisan"
	ConsoleRoutes = "routes/console.php"
	VendorDir     = "vendor"
	phpExt        = ".php"
	nodeModules   = "node_modules"

	errResolve = "resolving %s: %w"
	errMissing = "no %s file in %s or any parent directory"
)

var ErrNotFound = errors.New("artisan not found")

type Project struct {
	Dir     string
	Artisan string
}

func Find(cwd string) (Project, error) {
	dir, err := filepath.Abs(cwd)
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return Project{}, fmt.Errorf(errResolve, cwd, err)
	}
	for {
		candidate := filepath.Join(dir, ArtisanFile)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return Project{Dir: dir, Artisan: candidate}, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Project{}, fmt.Errorf(errMissing+": %w", ArtisanFile, cwd, ErrNotFound)
		}
		dir = parent
	}
}

func (p Project) Path(rel string) string { return filepath.Join(p.Dir, filepath.FromSlash(rel)) }

func Ignored(name string) bool {
	return strings.HasPrefix(name, ".") || name == VendorDir || name == nodeModules
}

func IsPHP(name string) bool { return strings.HasSuffix(name, phpExt) }

func WalkPHP(dir string, visit func(path string)) {
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		switch {
		case e.IsDir():
			if !Ignored(name) {
				WalkPHP(filepath.Join(dir, name), visit)
			}
		case e.Type().IsRegular() && IsPHP(name):
			visit(filepath.Join(dir, name))
		}
	}
}

func WalkConsolePHP(dir string, visit func(path string)) {
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || Ignored(name) {
			continue
		}
		if name == ConsoleDir {
			WalkPHP(filepath.Join(dir, name), visit)
			continue
		}
		WalkConsolePHP(filepath.Join(dir, name), visit)
	}
}

const ConsoleDir = "Console"
