package pilotbootstrap

import (
	"os"
	"syscall"
)

func owned(info os.FileInfo, uid uint32) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == uid && stat.Gid == uid
}
