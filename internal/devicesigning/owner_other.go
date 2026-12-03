//go:build !linux

package devicesigning

import "os"

func privateFile(os.FileInfo, uint32) bool { return false }
func privateDirectory(os.FileInfo) bool    { return false }
