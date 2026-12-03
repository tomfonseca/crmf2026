package devicesigning

import (
	"os"
	"syscall"
)

func privateFile(i os.FileInfo, uid uint32) bool {
	s, ok := i.Sys().(*syscall.Stat_t)
	return ok && i.Mode() == 0400 && i.Size() > 0 && i.Size() <= 1024 && s.Uid == uid && s.Gid == uid && s.Nlink == 1
}
func privateDirectory(i os.FileInfo) bool {
	s, ok := i.Sys().(*syscall.Stat_t)
	return ok && i.IsDir() && i.Mode().Perm() == 0700 && s.Uid == 0 && s.Gid == 0
}
