//go:build !linux

package rawbatch

import "os"

// Production raw storage is Linux-only; Windows ACL/spool needs its own adapter.
func private(_ os.FileInfo, _ os.FileMode) bool { return false }
