package autoload

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/stubbedev/phpkit/composer"
	"github.com/stubbedev/phpkit/hostfs"
	"github.com/stubbedev/phpkit/lexer"
	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/cache"
	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	FrameworkPackage = "laravel/framework"
	ConsolePackage   = "symfony/console"

	appNamespace = "App" + token.TextNamespaceSeparator

	composerDir   = "composer"
	installedName = "installed.json"

	autoloadPSR4     = "autoload_psr4.php"
	autoloadPSR0     = "autoload_namespaces.php"
	autoloadClassMap = "autoload_classmap.php"
	autoloadStatic   = "autoload_static.php"
	autoloadReal     = "autoload_real.php"
	Lockfile         = "composer.lock"

	envManifest     = "COMPOSER"
	envComposerHome = "COMPOSER_HOME"
	envUserHome     = "HOME"
	envXDGConfig    = "XDG_CONFIG_HOME"

	errLoad      = "loading composer autoload for %s: %w"
	errInstalled = "reading %s: %w"
	errPackages  = "decoding the memoized packages of %s: %w"
)

const (
	memoVendor cache.MemoTable = iota
	memoPackages
	memoLocations
)

var present = cache.Stamp{Size: 1}

var composerEnv = []string{envManifest, project.EnvVendorDir, envComposerHome, envUserHome, envXDGConfig}

func Environment(lookupEnv func(string) (string, bool)) []cache.Setting {
	out := make([]cache.Setting, len(composerEnv))
	for i, name := range composerEnv {
		value, _ := lookupEnv(name)
		out[i] = cache.Setting{Name: name, Value: value}
	}
	return out
}

type Autoload struct {
	projectDir string
	lookupEnv  func(string) (string, bool)
	mu         sync.Mutex
	memo       *cache.Memo
	located    map[string]location
	changed    bool
	loaded     bool
	composer   *composer.Autoload
	err        error
}

func New(projectDir string, lookupEnv func(string) (string, bool), memo *cache.Memo) *Autoload {
	return &Autoload{projectDir: projectDir, lookupEnv: lookupEnv, memo: memo, located: map[string]location{}}
}

func (a *Autoload) load() (*composer.Autoload, error) {
	if a.loaded {
		return a.composer, a.err
	}
	a.loaded = true
	c, err := composer.Load(composer.Host{FS: hostfs.OS(), LookupEnv: a.lookupEnv}, a.projectDir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		a.err = fmt.Errorf(errLoad, a.projectDir, err)
	default:
		a.composer = c
	}
	return a.composer, a.err
}

func (a *Autoload) Err() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.err
}

type location struct {
	path     string
	examined []string
}

func (a *Autoload) Locate(fqn string) string {
	path, _ := a.Resolve(fqn)
	return path
}

func (a *Autoload) Resolve(fqn string) (string, []string) {
	fqn = lexer.TrimLeadingSeparator(fqn)
	a.mu.Lock()
	defer a.mu.Unlock()
	if l, ok := a.located[fqn]; ok {
		return l.path, l.examined
	}
	path, deps, err := a.lookup(fqn)
	if err != nil {
		return token.TextNone, nil
	}
	l := location{path: path, examined: make([]string, len(deps))}
	for i, d := range deps {
		l.examined[i] = d.Path
	}
	a.located[fqn] = l
	return l.path, l.examined
}

func (a *Autoload) lookup(fqn string) (string, []cache.Dep, error) {
	if e, ok := a.memo.Lookup(memoLocations, fqn); ok && e.Fresh(presence) {
		a.memo.Add(memoLocations, fqn, e.Deps(), e.Data())
		return e.Data(), e.Deps(), nil
	}
	path, examined, err := a.locate(fqn)
	if err != nil {
		return token.TextNone, nil, err
	}
	a.remember(memoLocations, fqn, examined, path)
	return path, examined, nil
}

func (a *Autoload) locate(fqn string) (string, []cache.Dep, error) {
	c, err := a.load()
	if err != nil {
		return token.TextNone, nil, err
	}
	if c == nil {
		rel, ok := strings.CutPrefix(fqn, appNamespace)
		if !ok {
			return token.TextNone, nil, nil
		}
		return filepath.Join(a.projectDir, project.AppDir, filepath.FromSlash(strings.ReplaceAll(rel, token.TextNamespaceSeparator, token.TextPathSeparator))+token.TextSourceExtension), nil, nil
	}
	var examined []cache.Dep
	for candidate := range c.Candidates(fqn) {
		stamp := presence(candidate)
		examined = append(examined, cache.Dep{Path: candidate, Stamp: stamp})
		if stamp == present {
			return candidate, examined, nil
		}
	}
	if len(examined) == 0 {
		return token.TextNone, nil, nil
	}
	return examined[0].Path, examined, nil
}

func presence(path string) cache.Stamp {
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return present
	}
	return cache.Stamp{}
}

func (a *Autoload) remember(t cache.MemoTable, key string, deps []cache.Dep, data string) {
	a.memo.Add(t, key, deps, data)
	a.changed = true
}

func (a *Autoload) Encode() ([]byte, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.changed || a.err != nil {
		return nil, false
	}
	a.memo.KeepUnvisited(memoLocations, presence)
	return a.memo.Encode(), true
}

func (a *Autoload) vendorDir() (string, error) {
	if e, ok := a.memo.Lookup(memoVendor, a.projectDir); ok {
		a.memo.Add(memoVendor, a.projectDir, nil, e.Data())
		return e.Data(), nil
	}
	c, err := a.load()
	if err != nil {
		return token.TextNone, err
	}
	dir := filepath.Join(a.projectDir, project.VendorDir)
	if c != nil {
		dir = c.VendorDir()
	}
	a.remember(memoVendor, a.projectDir, nil, dir)
	return dir, nil
}

type Package struct {
	Name      string
	Dir       string
	Providers []string
}

type installedFile struct {
	Packages []installedPackage `json:"packages"`
}

type installedPackage struct {
	Name        string `json:"name"`
	InstallPath string `json:"install-path"`
	Extra       struct {
		Laravel struct {
			Providers []string `json:"providers"`
		} `json:"laravel"`
	} `json:"extra"`
}

func (a *Autoload) Packages() ([]Package, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	vendor, err := a.vendorDir()
	if err != nil {
		return nil, err
	}
	path := InstalledPath(vendor)
	stamp := cache.StampOf(path)
	var stale error
	if e, ok := a.memo.Lookup(memoPackages, path); ok && e.Fresh(func(string) cache.Stamp { return stamp }) {
		packages, err := decodePackages(e.Data())
		if err == nil {
			a.memo.Add(memoPackages, path, e.Deps(), e.Data())
			return packages, nil
		}
		stale = fmt.Errorf(errPackages, path, err)
	}
	packages, err := readPackages(vendor, path)
	if err != nil {
		return nil, errors.Join(stale, err)
	}
	a.remember(memoPackages, path, []cache.Dep{{Path: path, Stamp: stamp}}, encodePackages(packages))
	return packages, stale
}

func readPackages(vendor, path string) ([]Package, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf(errInstalled, path, err)
	}
	var file installedFile
	if err := json.Unmarshal(data, &file); err != nil {
		var legacy []installedPackage
		if json.Unmarshal(data, &legacy) != nil {
			return nil, fmt.Errorf(errInstalled, path, err)
		}
		file.Packages = legacy
	}
	base := filepath.Join(vendor, composerDir)
	out := make([]Package, 0, len(file.Packages))
	for _, p := range file.Packages {
		dir := filepath.Join(vendor, filepath.FromSlash(p.Name))
		if p.InstallPath != token.TextNone {
			dir = filepath.Clean(filepath.Join(base, filepath.FromSlash(p.InstallPath)))
		}
		out = append(out, Package{Name: p.Name, Dir: dir, Providers: p.Extra.Laravel.Providers})
	}
	return out, nil
}

func encodePackages(packages []Package) string {
	var enc cache.Encoder
	enc.Int(len(packages))
	for _, p := range packages {
		enc.String(p.Name)
		enc.String(p.Dir)
		enc.Strings(p.Providers)
	}
	return string(enc.Bytes())
}

func decodePackages(data string) ([]Package, error) {
	dec := cache.NewDecoder(data)
	out := make([]Package, dec.Len())
	for i := range out {
		out[i] = Package{Name: dec.String(), Dir: dec.String(), Providers: dec.Strings()}
	}
	return out, dec.End()
}

func InstalledPath(vendorDir string) string {
	return filepath.Join(vendorDir, composerDir, installedName)
}

var generated = []string{installedName, autoloadPSR4, autoloadPSR0, autoloadClassMap, autoloadStatic, autoloadReal}

func GeneratedPaths(vendorDir string) []string {
	out := make([]string, len(generated))
	for i, name := range generated {
		out[i] = filepath.Join(vendorDir, composerDir, name)
	}
	return out
}
