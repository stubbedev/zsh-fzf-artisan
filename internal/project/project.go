package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	ArtisanFile   = "artisan"
	AppDir        = "app"
	Manifest      = "composer.json"
	ConsoleRoutes = "routes/console.php"
	VendorDir     = "vendor"
	phpExt        = ".php"
	nodeModules   = "node_modules"

	errResolve  = "resolving %s: %w"
	errManifest = "reading the autoload roots of %s: %w"
	errMissing  = "no %s file in %s or any parent directory"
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

type manifest struct {
	Autoload struct {
		PSR4 map[string]json.RawMessage `json:"psr-4"`
	} `json:"autoload"`
}

func (p Project) SourceRoots() ([]string, error) {
	roots := []string{p.Path(AppDir)}
	data, err := os.ReadFile(p.Path(Manifest))
	if errors.Is(err, fs.ErrNotExist) {
		return roots, nil
	}
	if err != nil {
		return roots, fmt.Errorf(errManifest, p.Path(Manifest), err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return roots, fmt.Errorf(errManifest, p.Path(Manifest), err)
	}
	for _, raw := range m.Autoload.PSR4 {
		var dirs []string
		var one string
		if json.Unmarshal(raw, &one) == nil {
			dirs = []string{one}
		} else if err := json.Unmarshal(raw, &dirs); err != nil {
			return roots, fmt.Errorf(errManifest, p.Path(Manifest), err)
		}
		for _, d := range dirs {
			root := p.Path(d)
			if inProject(p.Dir, root) {
				roots = append(roots, root)
			}
		}
	}
	slices.Sort(roots)
	return slices.Compact(roots), nil
}

func inProject(dir, root string) bool {
	rel, err := filepath.Rel(dir, root)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	first, _, _ := strings.Cut(rel, string(filepath.Separator))
	return first != VendorDir
}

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
