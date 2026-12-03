//go:build !windows

package privatefs

import (
	"os"
	"syscall"
)

func Lock(f *os.File) error {
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return ErrPrivate
	}
	return nil
}
func Create(path string) error {
	if os.Mkdir(path, 0700) != nil {
		return ErrPrivate
	}
	return Check(path)
}
func Check(path string) error {
	st, e := os.Lstat(path)
	if e != nil || st.Mode()&os.ModeSymlink != 0 || st.Mode().Perm()&0077 != 0 {
		return ErrPrivate
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || sys.Uid != uint32(os.Geteuid()) {
		return ErrPrivate
	}
	return nil
}
