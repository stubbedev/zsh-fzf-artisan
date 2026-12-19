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
)

const (
	EnvDir     = "ARTISAN_CACHE_DIR"
	envXDG     = "XDG_CACHE_HOME"
	envHome    = "HOME"
	appDir     = "artisan"
	homeSubdir = ".cache"

	SuffixSnapshot = ".snapshot"
	SuffixSources  = ".sources"
	SuffixDeps     = ".deps"
	SuffixNative   = ".native"
	SuffixRefresh  = ".refresh"
	SuffixLock     = ".lock"

	nativeSeparator = "_"
	tempPrefix      = "."
	tempSuffix      = ".tmp"
	dirMode         = 0o700
	fileMode        = 0o600

	MaxAge = 30 * 24 * time.Hour

	errNoHome = "cannot place the cache: none of %s, %s or %s is set"
	errWrite  = "writing %s: %w"
	errMkdir  = "creating cache dir %s: %w"
	errPrune  = "pruning %s: %w"
)

type Dir string

func Resolve(lookup func(string) (string, bool)) (Dir, error) {
	if v, ok := lookup(EnvDir); ok && v != "" {
		return Dir(v), nil
	}
	if v, ok := lookup(envXDG); ok && v != "" {
		return Dir(filepath.Join(v, appDir)), nil
	}
	if v, ok := lookup(envHome); ok && v != "" {
		return Dir(filepath.Join(v, homeSubdir, appDir)), nil
	}
	return "", fmt.Errorf(errNoHome, EnvDir, envXDG, envHome)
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
	return Project{dir: d, Key: Hash(projectDir + "\x00" + version)}
}

func (p Project) Dir() Dir { return p.dir }

func (p Project) Path(suffix string) string {
	return filepath.Join(string(p.dir), p.Key+suffix)
}

func (p Project) NativePath(command, key string) string {
	return filepath.Join(string(p.dir), p.Key+nativeSeparator+Hash(command+"\x00"+key)+SuffixNative)
}

func Hash(s string) string {
	h := uint64(0xcbf29ce484222325)
	for i := range len(s) {
		h ^= uint64(s[i])
		h *= 0x100000001b3
	}
	out := strconv.FormatUint(h, 16)
	return strings.Repeat("0", 16-len(out)) + out
}

func WriteAtomic(path string, data []byte) error {
	tmp := filepath.Join(filepath.Dir(path), tempPrefix+filepath.Base(path)+"."+strconv.Itoa(os.Getpid())+tempSuffix)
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
		if err == nil && now.Sub(info.ModTime()) > MaxAge {
			errs = append(errs, os.Remove(filepath.Join(string(d), e.Name())))
		}
	}
	return errors.Join(errs...)
}
