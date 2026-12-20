//go:build unix

package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"syscall"
)

const (
	errMap = "mapping %s: %w"
	opOpen = "open"
)

func noRelease() error { return nil }

func mapFile(path string) (data []byte, release func() error, err error) {
	fd, err := openRetry(path)
	if err != nil {
		return nil, noRelease, &fs.PathError{Op: opOpen, Path: path, Err: err}
	}
	defer func() { err = errors.Join(err, syscall.Close(fd)) }()
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return nil, noRelease, fmt.Errorf(errMap, path, err)
	}
	if st.Size == 0 {
		return nil, noRelease, nil
	}
	data, err = syscall.Mmap(fd, 0, int(st.Size), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		return nil, noRelease, fmt.Errorf(errMap, path, err)
	}
	return data, func() error { return syscall.Munmap(data) }, nil
}

func openRetry(path string) (int, error) {
	for {
		fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
		if !errors.Is(err, syscall.EINTR) {
			return fd, err
		}
	}
}
