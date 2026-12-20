//go:build unix

package cache

import (
	"io/fs"
	"os"
	"syscall"
)

type Stamp struct {
	ModTime int64
	Size    int64
	Inode   uint64
}

func StampOf(path string) Stamp {
	info, err := os.Stat(path)
	if err != nil {
		return Stamp{}
	}
	return InfoStamp(info)
}

func InfoStamp(info fs.FileInfo) Stamp {
	s := Stamp{ModTime: info.ModTime().UnixNano(), Size: info.Size()}
	if sys, ok := info.Sys().(*syscall.Stat_t); ok {
		s.Inode = sys.Ino
	}
	return s
}

type Stamps map[string]Stamp

func (s Stamps) Of(path string) Stamp {
	if stamp, ok := s[path]; ok {
		return stamp
	}
	stamp := StampOf(path)
	s[path] = stamp
	return stamp
}

type Change struct {
	ModTime int64
	Changed int64
	Size    int64
	Inode   uint64
}

func (c Change) Newest() int64 { return max(c.ModTime, c.Changed) }

func (c Change) ChangeStamp() Stamp { return Stamp{ModTime: c.Changed, Size: c.Size, Inode: c.Inode} }
