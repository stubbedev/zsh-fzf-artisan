//go:build darwin || ios || freebsd || netbsd

package cache

import "syscall"

func ChangeOf(path string) (Change, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return Change{}, err
	}
	return Change{ModTime: st.Mtimespec.Nano(), Changed: st.Ctimespec.Nano(), Size: st.Size, Inode: st.Ino}, nil
}
