//go:build linux || android || openbsd || dragonfly || solaris || illumos

package cache

import "syscall"

func ChangeOf(path string) (Change, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return Change{}, err
	}
	return Change{ModTime: st.Mtim.Nano(), Changed: st.Ctim.Nano(), Size: st.Size, Inode: st.Ino}, nil
}
