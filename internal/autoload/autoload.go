package autoload

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/stubbedev/php-parser-go/composer"
	"github.com/stubbedev/php-parser-go/hostfs"
	"github.com/stubbedev/php-parser-go/lexer"
	"github.com/stubbedev/php-parser-go/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	FrameworkPackage = "laravel/framework"
	ConsolePackage   = "symfony/console"

	appNamespace = "App" + token.TextNamespaceSeparator

	composerDir   = "composer"
	installedName = "installed.json"
	Lockfile      = "composer.lock"
	Installed     = project.VendorDir + token.TextPathSeparator + composerDir + token.TextPathSeparator + installedName

	errLoad      = "loading composer autoload for %s: %w"
	errInstalled = "reading %s: %w"
)

type Autoload struct {
	projectDir string
	composer   *composer.Autoload
}

func Load(projectDir string) (*Autoload, error) {
	a, err := composer.Load(composer.Host{FS: hostfs.OS(), LookupEnv: os.LookupEnv}, projectDir)
	if errors.Is(err, fs.ErrNotExist) {
		return &Autoload{projectDir: projectDir}, nil
	}
	if err != nil {
		return nil, fmt.Errorf(errLoad, projectDir, err)
	}
	return &Autoload{projectDir: projectDir, composer: a}, nil
}

func (a *Autoload) Locate(fqn string) string {
	fqn = lexer.TrimLeadingSeparator(fqn)
	if a.composer == nil {
		rel, ok := strings.CutPrefix(fqn, appNamespace)
		if !ok {
			return token.TextNone
		}
		return filepath.Join(a.projectDir, project.AppDir, filepath.FromSlash(strings.ReplaceAll(rel, token.TextNamespaceSeparator, token.TextPathSeparator))+token.TextSourceExtension)
	}
	first := token.TextNone
	for candidate := range a.composer.Candidates(fqn) {
		if first == token.TextNone {
			first = candidate
		}
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	return first
}

func (a *Autoload) VendorDir() string {
	if a.composer == nil {
		return filepath.Join(a.projectDir, project.VendorDir)
	}
	return a.composer.VendorDir()
}

type Package struct {
	Name      string
	Dir       string
	Providers []string
	Requires  map[string]string
}

type installedFile struct {
	Packages []installedPackage `json:"packages"`
}

type installedPackage struct {
	Name        string            `json:"name"`
	InstallPath string            `json:"install-path"`
	Require     map[string]string `json:"require"`
	Extra       struct {
		Laravel struct {
			Providers []string `json:"providers"`
		} `json:"laravel"`
	} `json:"extra"`
}

func (a *Autoload) InstalledPath() string {
	return filepath.Join(a.VendorDir(), composerDir, installedName)
}

func (a *Autoload) Packages() ([]Package, error) {
	path := a.InstalledPath()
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
	base := filepath.Join(a.VendorDir(), composerDir)
	out := make([]Package, 0, len(file.Packages))
	for _, p := range file.Packages {
		dir := filepath.Join(a.VendorDir(), filepath.FromSlash(p.Name))
		if p.InstallPath != token.TextNone {
			dir = filepath.Clean(filepath.Join(base, filepath.FromSlash(p.InstallPath)))
		}
		out = append(out, Package{Name: p.Name, Dir: dir, Providers: p.Extra.Laravel.Providers, Requires: p.Require})
	}
	return out, nil
}
