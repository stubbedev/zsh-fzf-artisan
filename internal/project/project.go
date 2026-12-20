package project

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/phpkit/composer"
	"github.com/stubbedev/phpkit/hostfs"
	"github.com/stubbedev/phpkit/token"
)

const (
	ArtisanFile        = "artisan"
	AppDir             = "app"
	Manifest           = "composer.json"
	EnvManifest        = "COMPOSER"
	defaultLock        = "composer.lock"
	ConsoleRoutes      = "routes/console.php"
	VendorDir          = "vendor"
	ConfigDir          = "config"
	TestsDir           = "tests"
	RoutesDir          = "routes"
	MigrationsDir      = "database/migrations"
	SeedersDir         = "database/seeders"
	ModelsDir          = "app/Models"
	ProvidersDir       = "app/Providers"
	EventsDir          = "app/Events"
	BootstrapApp       = "bootstrap/app.php"
	BootstrapProviders = "bootstrap/providers.php"
	ConsoleKernel      = "app/Console/Kernel.php"
	EnvPrefix          = ".env."
	phpunitXML         = "phpunit.xml"
	phpunitXMLDist     = "phpunit.xml.dist"
	phpunitDistXML     = "phpunit.dist.xml"
	nodeModules        = "node_modules"
	hiddenPrefix       = string(rune(token.CharDot))

	errResolve  = "resolving %s: %w"
	errManifest = "reading the autoload roots of %s: %w"
	errLocate   = "locating the Composer manifest and vendor directory of %s: %w"
	errMissing  = "no %s file in %s or any parent directory: %w"
	errNotFound = ArtisanFile + " not found"
)

var PhpunitConfigs = []string{phpunitXML, phpunitXMLDist, phpunitDistXML}

var ErrNotFound = errors.New(errNotFound)

type Project struct {
	Dir     string
	Artisan string
}

func Resolve(cwd string) (string, error) {
	dir, err := filepath.Abs(cwd)
	if err == nil {
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		return token.TextNone, fmt.Errorf(errResolve, cwd, err)
	}
	return dir, nil
}

func Find(cwd string) (Project, error) {
	dir, err := Resolve(cwd)
	if err != nil {
		return Project{}, err
	}
	for {
		candidate := filepath.Join(dir, ArtisanFile)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return Project{Dir: dir, Artisan: candidate}, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return Project{}, fmt.Errorf(errMissing, ArtisanFile, cwd, ErrNotFound)
		}
		dir = parent
	}
}

func (p Project) Path(rel string) string { return filepath.Join(p.Dir, filepath.FromSlash(rel)) }

func (p Project) RootRelative(dir, word string, exists func(string) bool) string {
	if dir == p.Dir || filepath.IsAbs(word) || !strings.ContainsRune(word, filepath.Separator) && filepath.Ext(word) == token.TextNone {
		return word
	}
	path := filepath.Join(dir, word)
	if !exists(path) {
		return word
	}
	rel, err := filepath.Rel(p.Dir, path)
	if err != nil {
		return word
	}
	return rel
}

type Composer struct {
	Dir      string
	Manifest string
	Lock     string
	Vendor   string
	Inputs   []string
	psr4     map[string][]string
}

func (p Project) Composer(lookupEnv func(string) (string, bool)) (Composer, error) {
	layout, err := composer.Locate(composer.Host{FS: hostfs.OS(), LookupEnv: lookupEnv}, p.Dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return p.withoutManifest(), nil
	case err != nil:
		return p.withoutManifest(), fmt.Errorf(errLocate, p.Dir, err)
	}
	c := Composer{Dir: layout.Dir, Manifest: layout.Manifest, Lock: layout.Lock(), Vendor: layout.VendorDir, Inputs: layout.Inputs()}
	c.psr4, err = readPSR4(c.Manifest)
	if err != nil {
		return c, fmt.Errorf(errManifest, c.Manifest, err)
	}
	return c, nil
}

func (p Project) withoutManifest() Composer {
	manifest := p.Path(Manifest)
	return Composer{Dir: p.Dir, Manifest: manifest, Lock: p.Path(defaultLock), Vendor: p.Path(VendorDir), Inputs: []string{manifest}}
}

type manifestPSR4 struct {
	Autoload struct {
		PSR4 map[string]json.RawMessage `json:"psr-4"`
	} `json:"autoload"`
}

func readPSR4(path string) (map[string][]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m manifestPSR4
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(m.Autoload.PSR4))
	for namespace, raw := range m.Autoload.PSR4 {
		var one string
		if json.Unmarshal(raw, &one) == nil {
			out[namespace] = []string{one}
			continue
		}
		var dirs []string
		if err := json.Unmarshal(raw, &dirs); err != nil {
			return nil, err
		}
		out[namespace] = dirs
	}
	return out, nil
}

func (p Project) Namespace(c Composer) (string, bool) {
	app := p.Path(AppDir)
	for _, namespace := range slices.Sorted(maps.Keys(c.psr4)) {
		if slices.ContainsFunc(c.psr4[namespace], func(dir string) bool { return filepath.Join(c.Dir, dir) == app }) {
			return namespace, true
		}
	}
	return token.TextNone, false
}

func (p Project) SourceRoots(c Composer) []string {
	roots := []string{p.Path(AppDir)}
	for _, dirs := range c.psr4 {
		for _, d := range dirs {
			root := filepath.Join(c.Dir, d)
			if inProject(p.Dir, root) {
				roots = append(roots, root)
			}
		}
	}
	slices.Sort(roots)
	return slices.Compact(roots)
}

func inProject(dir, root string) bool {
	rel, err := filepath.Rel(dir, root)
	if err != nil || rel == token.TextParentDir || strings.HasPrefix(rel, token.TextParentDir+string(filepath.Separator)) {
		return false
	}
	first, _, _ := strings.Cut(rel, string(filepath.Separator))
	return first != VendorDir
}

func (p Project) Owns(dir string) bool {
	rel, err := filepath.Rel(p.Dir, dir)
	return err == nil && !slices.ContainsFunc(strings.Split(rel, string(filepath.Separator)), Ignored)
}

func Ignored(name string) bool {
	return strings.HasPrefix(name, hiddenPrefix) || name == VendorDir || name == nodeModules
}

func IsPHP(name string) bool { return strings.HasSuffix(name, token.TextSourceExtension) }

const ConsoleDir = "Console"
