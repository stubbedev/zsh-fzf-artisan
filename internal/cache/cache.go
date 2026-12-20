package cache

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/phpkit/token"

	"github.com/stubbedev/zsh-fzf-artisan/internal/hostenv"
)

const (
	envDir     = "ARTISAN_CACHE_DIR"
	envXDG     = hostenv.XDGPrefix + "CACHE_HOME"
	appDir     = "artisan"
	homeSubdir = ".cache"

	SuffixSnapshot     = ".snapshot"
	SuffixSources      = ".sources"
	SuffixCatalogMemo  = ".catalog-memo"
	SuffixCommandsMemo = ".commands-memo"
	SuffixValuesMemo   = ".values-memo"
	SuffixAutoloadMemo = ".autoload-memo"
	SuffixWalkMemo     = ".walk-memo"
	suffixNative       = ".native"
	SuffixRefresh      = ".refresh"
	SuffixLock         = ".lock"

	nativeSeparator = "_"
	tempPrefix      = "."
	tempSuffix      = ".tmp"
	tempPidMark     = string(rune(token.CharDot))
	keySeparator    = "\x00"
	hashPad         = "0"
	dirMode         = 0o700
	fileMode        = 0o600

	maxAge = 30 * 24 * time.Hour

	errNoHome = "cannot place the cache: none of %s, %s or %s is set"
	errWrite  = "writing %s: %w"
	errMkdir  = "creating cache dir %s: %w"
	errPrune  = "pruning %s: %w"
)

type Dir string

func Resolve(lookup func(string) (string, bool)) (Dir, error) {
	if v, ok := lookup(envDir); ok && v != token.TextNone {
		return Dir(v), nil
	}
	if v, ok := lookup(envXDG); ok && v != token.TextNone {
		return Dir(filepath.Join(v, appDir)), nil
	}
	if v, ok := lookup(hostenv.Home); ok && v != token.TextNone {
		return Dir(filepath.Join(v, homeSubdir, appDir)), nil
	}
	return token.TextNone, fmt.Errorf(errNoHome, envDir, envXDG, hostenv.Home)
}

func (d Dir) Ensure() error {
	if err := os.MkdirAll(string(d), dirMode); err != nil {
		return fmt.Errorf(errMkdir, d, err)
	}
	return nil
}

type Project struct {
	dir Dir
	Key string
}

func (d Dir) Project(projectDir, version string) Project {
	return Project{dir: d, Key: hash(projectDir + keySeparator + version)}
}

func (p Project) Dir() Dir { return p.dir }

func (p Project) Path(suffix string) string {
	return filepath.Join(string(p.dir), p.Key+suffix)
}

func (p Project) NativePath(words []string, current int) string {
	key := strconv.Itoa(current) + keySeparator + strings.Join(words, keySeparator)
	return filepath.Join(string(p.dir), p.Key+nativeSeparator+hash(key)+suffixNative)
}

func hash(s string) string {
	h := uint64(0xcbf29ce484222325)
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= 0x100000001b3
	}
	out := strconv.FormatUint(h, 16)
	return strings.Repeat(hashPad, 16-len(out)) + out
}

func WriteAtomic(path string, data []byte) error {
	tmp := filepath.Join(filepath.Dir(path), tempPrefix+filepath.Base(path)+tempPidMark+strconv.Itoa(os.Getpid())+tempSuffix)
	if err := os.WriteFile(tmp, data, fileMode); err != nil {
		return fmt.Errorf(errWrite, path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf(errWrite, path, errors.Join(err, os.Remove(tmp)))
	}
	return nil
}

func ModTime(path string) (time.Time, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

func Touch(path string, now time.Time) error {
	err := os.Chtimes(path, now, now)
	if errors.Is(err, fs.ErrNotExist) {
		return os.WriteFile(path, nil, fileMode)
	}
	return err
}

func (d Dir) Prune(now time.Time) error {
	entries, err := os.ReadDir(string(d))
	if err != nil {
		return fmt.Errorf(errPrune, d, err)
	}
	var errs []error
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err == nil && now.Sub(info.ModTime()) > maxAge {
			errs = append(errs, os.Remove(filepath.Join(string(d), e.Name())))
		}
	}
	return errors.Join(errs...)
}
