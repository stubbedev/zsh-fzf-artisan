//go:build darwin || ios || freebsd || netbsd

package freshness

import "syscall"

func changed(path string) (int64, error) {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return 0, err
	}
	return max(st.Mtimespec.Nano(), st.Ctimespec.Nano()), nil
}
