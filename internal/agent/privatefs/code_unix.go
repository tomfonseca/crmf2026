//go:build !windows

package privatefs

import (
	"os"
	"syscall"
)

func CheckCode(path string) error {
	st, e := os.Lstat(path)
	if e != nil || (!st.Mode().IsRegular() && !st.IsDir()) || st.Mode().Perm()&0022 != 0 {
		return ErrPrivate
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || sys.Uid != uint32(os.Geteuid()) {
		return ErrPrivate
	}
	return nil
}
