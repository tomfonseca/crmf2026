//go:build !linux

package pilotbootstrap

import "os"

func owned(os.FileInfo, uint32) bool { return false }
