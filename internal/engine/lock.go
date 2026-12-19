//go:build unix

package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const (
	lockMode = 0o600
	errLock  = "locking %s: %w"
)

type acquire func(path string) (release func() error, held bool, err error)

func waitLock(path string) (func() error, bool, error) { return flock(path, syscall.LOCK_EX) }

func tryLock(path string) (func() error, bool, error) {
	release, held, err := flock(path, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return nil, false, nil
	}
	return release, held, err
}

func flock(path string, how int) (func() error, bool, error) {
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, lockMode)
	if err != nil {
		return nil, false, fmt.Errorf(errLock, path, err)
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		if closeErr := f.Close(); closeErr != nil {
			return nil, false, fmt.Errorf(errLock, path, errors.Join(err, closeErr))
		}
		return nil, false, fmt.Errorf(errLock, path, err)
	}
	return f.Close, true, nil
}
