package walk

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

const (
	direntBuffer = 8 << 10
	direntReclen = 16
	direntType   = 18
	direntName   = 19

	errDirent = "reading %s: malformed directory entry at offset %d"
)

var nul = []byte{0}

func readDir(dir string) ([]Entry, error) {
	fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: opOpen, Path: dir, Err: err}
	}
	out, err := readEntries(fd, dir)
	if closeErr := syscall.Close(fd); closeErr != nil {
		err = errors.Join(err, &os.PathError{Op: opClose, Path: dir, Err: closeErr})
	}
	return sortEntries(out), err
}

func readEntries(fd int, dir string) ([]Entry, error) {
	var buf [direntBuffer]byte
	var out []Entry
	for {
		n, err := syscall.ReadDirent(fd, buf[:])
		switch {
		case errors.Is(err, syscall.EINTR):
			continue
		case err != nil:
			return out, &os.PathError{Op: opReadDirent, Path: dir, Err: err}
		case n == 0:
			return out, nil
		}
		if out, err = appendEntries(out, dir, buf[:n]); err != nil {
			return out, err
		}
	}
}

func appendEntries(out []Entry, dir string, buf []byte) ([]Entry, error) {
	for off := 0; off < len(buf); {
		if len(buf)-off < direntName {
			return out, fmt.Errorf(errDirent, dir, off)
		}
		reclen := int(binary.NativeEndian.Uint16(buf[off+direntReclen:]))
		if reclen < direntName || off+reclen > len(buf) {
			return out, fmt.Errorf(errDirent, dir, off)
		}
		record := buf[off : off+reclen]
		off += reclen
		if binary.NativeEndian.Uint64(record) == 0 {
			continue
		}
		name, _, _ := bytes.Cut(record[direntName:], nul)
		typ := record[direntType]
		if typ == syscall.DT_UNKNOWN {
			typ = lstatType(dir, string(name))
		}
		switch typ {
		case syscall.DT_DIR:
			if !project.Ignored(string(name)) {
				out = append(out, Entry{Name: string(name), Dir: true})
			}
		case syscall.DT_REG:
			if project.IsPHP(string(name)) {
				out = append(out, Entry{Name: string(name)})
			}
		}
	}
	return out, nil
}

func lstatType(dir, name string) uint8 {
	info, err := os.Lstat(join(dir, name))
	switch {
	case err != nil:
		return syscall.DT_UNKNOWN
	case info.IsDir():
		return syscall.DT_DIR
	case info.Mode().IsRegular():
		return syscall.DT_REG
	}
	return syscall.DT_UNKNOWN
}
