//go:build !linux

package walk

import (
	"os"
	"syscall"

	"github.com/stubbedev/zsh-fzf-artisan/internal/project"
)

func readDir(dir string) ([]Entry, error) {
	fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: opOpen, Path: dir, Err: err}
	}
	f := os.NewFile(uintptr(fd), dir)
	defer f.Close()
	listed, err := f.ReadDir(-1)
	out := make([]Entry, 0, len(listed))
	for _, e := range listed {
		name := e.Name()
		switch {
		case e.IsDir():
			if !project.Ignored(name) {
				out = append(out, Entry{Name: name, Dir: true})
			}
		case e.Type().IsRegular() && project.IsPHP(name):
			out = append(out, Entry{Name: name})
		}
	}
	return sortEntries(out), err
}
