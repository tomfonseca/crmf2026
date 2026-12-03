//go:build windows

package setupelevation

import (
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"golang.org/x/sys/windows"
)

const maxSourceSize = 192 * 1024 * 1024

type nativeSource struct {
	path     string
	file     *os.File
	parents  []windows.Handle
	closed   bool
	closeErr error
}

func sourcePath(path string) bool {
	if len(path) < 4 || len(path) >= 240 || !unicode.IsLetter(rune(path[0])) || path[0] > 127 || path[1:3] != `:\` || filepath.Clean(path) != path || strings.ContainsAny(path[2:], ":/\x00\r\n\"<>|?*") {
		return false
	}
	for _, part := range strings.Split(path[3:], `\`) {
		if part == "" || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
		for _, c := range part {
			if c < 32 {
				return false
			}
		}
	}
	return true
}
func openSelf() (string, sourceFile, error) {
	path, err := os.Executable()
	if err != nil {
		return "", nil, ErrElevation
	}
	f, err := openSource(path)
	if err != nil {
		return "", nil, ErrElevation
	}
	return path, f, nil
}
func openSource(path string) (result *nativeSource, err error) {
	if !sourcePath(path) || windows.RtlGetVersion().MajorVersion < 10 {
		return nil, ErrElevation
	}
	drive, _ := windows.UTF16PtrFromString(path[:3])
	if windows.GetDriveType(drive) != windows.DRIVE_FIXED {
		return nil, ErrElevation
	}
	var fs [32]uint16
	if windows.GetVolumeInformation(drive, nil, 0, nil, nil, nil, &fs[0], uint32(len(fs))) != nil || windows.UTF16ToString(fs[:]) != "NTFS" {
		return nil, ErrElevation
	}
	source := &nativeSource{path: path}
	ok := false
	defer func() {
		if !ok && source.close() != nil {
			uncertain.Store(source, source)
		}
	}()
	// Pin each ancestor without following reparses or sharing write/delete. No ACL
	// retrofit, symlink fallback, drive/network selector, adjacent CLR or shell.
	parent := path[:3]
	parts := strings.Split(path[3:], `\`)
	for i := 0; i < len(parts); i++ {
		name, _ := windows.UTF16PtrFromString(parent)
		h, e := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES|windows.READ_CONTROL, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if e != nil {
			return nil, ErrElevation
		}
		source.parents = append(source.parents, h)
		var info windows.ByHandleFileInformation
		if windows.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || !samePath(h, parent) {
			return nil, ErrElevation
		}
		if i+1 < len(parts) {
			parent = filepath.Join(parent, parts[i])
		}
	}
	name, _ := windows.UTF16PtrFromString(path)
	h, e := windows.CreateFile(name, windows.GENERIC_READ|windows.READ_CONTROL, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if e != nil {
		return nil, ErrElevation
	}
	source.file = os.NewFile(uintptr(h), path)
	if source.file == nil {
		if windows.CloseHandle(h) != nil {
			uncertain.Store(h, h)
		}
		return nil, ErrElevation
	}
	if _, err = source.facts(); err != nil {
		return nil, ErrElevation
	}
	ok = true
	return source, nil
}
func samePath(handle windows.Handle, path string) bool {
	var b [512]uint16
	n, err := windows.GetFinalPathNameByHandle(handle, &b[0], uint32(len(b)), 0)
	return err == nil && n > 0 && n < uint32(len(b)) && strings.EqualFold(strings.TrimPrefix(windows.UTF16ToString(b[:n]), `\\?\`), path)
}
func (s *nativeSource) facts() (facts, error) {
	var f facts
	if s == nil || s.closed || s.file == nil {
		return f, ErrElevation
	}
	h := windows.Handle(s.file.Fd())
	var info windows.ByHandleFileInformation
	kind, err := windows.GetFileType(h)
	if err != nil || kind != windows.FILE_TYPE_DISK || windows.GetFileInformationByHandle(h, &info) != nil || info.NumberOfLinks != 1 || info.FileSizeHigh != 0 || info.FileSizeLow == 0 || info.FileSizeLow > maxSourceSize || info.FileAttributes&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 || !samePath(h, s.path) {
		return f, ErrElevation
	}
	digest := sha256.New()
	n, err := io.Copy(digest, io.NewSectionReader(s.file, 0, maxSourceSize+1))
	if err != nil || n != int64(info.FileSizeLow) {
		return f, ErrElevation
	}
	f.Volume = info.VolumeSerialNumber
	f.Index = uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow)
	copy(f.SHA256[:], digest.Sum(nil))
	if !f.valid() {
		return facts{}, ErrElevation
	}
	return f, nil
}
func (s *nativeSource) close() error {
	if s.closed {
		return s.closeErr
	}
	s.closed = true
	if s.file != nil && s.file.Close() != nil {
		s.closeErr = ErrElevation
		uncertain.Store(s, s)
		return s.closeErr
	}
	for i := len(s.parents) - 1; i >= 0; i-- {
		if windows.CloseHandle(s.parents[i]) != nil {
			s.closeErr = ErrElevation
			uncertain.Store(s, s)
			return s.closeErr
		}
	}
	return nil
}
