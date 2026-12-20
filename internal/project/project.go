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

	"github.com/stubbedev/php-parser-go/token"
)

const (
	ArtisanFile        = "artisan"
	AppDir             = "app"
	Manifest           = "composer.json"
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
	AppConfig          = "config/app.php"
	ConsoleKernel      = "app/Console/Kernel.php"
	EnvPrefix          = ".env."
	phpunitXML         = "phpunit.xml"
	phpunitXMLDist     = "phpunit.xml.dist"
	phpunitDistXML     = "phpunit.dist.xml"
	nodeModules        = "node_modules"
	hiddenPrefix       = string(rune(token.CharDot))

	errResolve   = "resolving %s: %w"
	errManifest  = "reading the autoload roots of %s: %w"
	errNamespace = "reading the application namespace from %s: %w"
	errVendor    = "reading the vendor directory of %s: %w"
	EnvVendorDir = "COMPOSER_VENDOR_DIR"
	errMissing   = "no %s file in %s or any parent directory: %w"
	errNotFound  = ArtisanFile + " not found"
)

var PhpunitConfigs = []string{phpunitXML, phpunitXMLDist, phpunitDistXML}

var ErrNotFound = errors.New(errNotFound)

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
			return Project{}, fmt.Errorf(errMissing, ArtisanFile, cwd, ErrNotFound)
		}
		dir = parent
	}
}

func (p Project) Path(rel string) string { return filepath.Join(p.Dir, filepath.FromSlash(rel)) }

type manifest struct {
	Autoload struct {
		PSR4 map[string]json.RawMessage `json:"psr-4"`
	} `json:"autoload"`
	Config struct {
		VendorDir string `json:"vendor-dir"`
	} `json:"config"`
}

func (p Project) manifest() (manifest, error) {
	var m manifest
	data, err := os.ReadFile(p.Path(Manifest))
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &m)
	}
	return m, err
}

func (p Project) Vendor(lookupEnv func(string) (string, bool)) (string, error) {
	if dir, ok := lookupEnv(EnvVendorDir); ok && dir != token.TextNone {
		return p.Path(dir), nil
	}
	m, err := p.manifest()
	if err != nil {
		return p.Path(VendorDir), fmt.Errorf(errVendor, p.Path(Manifest), err)
	}
	if m.Config.VendorDir != token.TextNone {
		return p.Path(m.Config.VendorDir), nil
	}
	return p.Path(VendorDir), nil
}

func (p Project) psr4() (map[string][]string, error) {
	m, err := p.manifest()
	if err != nil {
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

func (p Project) Namespace() (string, bool, error) {
	psr4, err := p.psr4()
	if err != nil {
		return token.TextNone, false, fmt.Errorf(errNamespace, p.Path(Manifest), err)
	}
	app := p.Path(AppDir)
	for _, namespace := range slices.Sorted(maps.Keys(psr4)) {
		if slices.ContainsFunc(psr4[namespace], func(dir string) bool { return p.Path(dir) == app }) {
			return namespace, true, nil
		}
	}
	return token.TextNone, false, nil
}

func (p Project) SourceRoots() ([]string, error) {
	roots := []string{p.Path(AppDir)}
	psr4, err := p.psr4()
	if err != nil {
		return roots, fmt.Errorf(errManifest, p.Path(Manifest), err)
	}
	for _, dirs := range psr4 {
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
	if err != nil || rel == token.TextParentDir || strings.HasPrefix(rel, token.TextParentDir+string(filepath.Separator)) {
		return false
	}
	first, _, _ := strings.Cut(rel, string(filepath.Separator))
	return first != VendorDir
}

func Ignored(name string) bool {
	return strings.HasPrefix(name, hiddenPrefix) || name == VendorDir || name == nodeModules
}

func IsPHP(name string) bool { return strings.HasSuffix(name, token.TextSourceExtension) }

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
