//go:build windows

package privatefs

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
)

// Machine custody/spools are local fixed NTFS only. No UNC/SMB, ADS, removable
// media or reparse-parent adoption. NTFS does not by itself prove durability.
func localPath(path string) bool {
	p, e := filepath.Abs(path)
	if e != nil {
		return false
	}
	volume := filepath.VolumeName(p)
	if len(volume) != 2 || volume[1] != ':' || strings.Contains(p[2:], ":") {
		return false
	}
	name, e := windows.UTF16PtrFromString(volume + `\`)
	if e != nil || windows.GetDriveType(name) != windows.DRIVE_FIXED {
		return false
	}
	var fs [64]uint16
	if windows.GetVolumeInformation(name, nil, 0, nil, nil, nil, &fs[0], uint32(len(fs))) != nil || windows.UTF16ToString(fs[:]) != "NTFS" {
		return false
	}
	// Inspect each reparse point itself before descending; EvalSymlinks could
	// otherwise contact an SMB target before rejecting the resolved destination.
	current := volume + `\`
	for _, part := range strings.Split(strings.TrimPrefix(p, current), `\`) {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		name, e = windows.UTF16PtrFromString(current)
		if e != nil {
			return false
		}
		attributes, err := windows.GetFileAttributes(name)
		if err != nil || attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return false
		}
	}
	return true
}
