//go:build !windows

package runlog

import (
	"os"
	"syscall"
)

func singleLink(f *os.File) bool {
	info, e := f.Stat()
	if e != nil {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink == 1
}
