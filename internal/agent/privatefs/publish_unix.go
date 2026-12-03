//go:build !windows

package privatefs

import "os"

// Portable fixture policy; Windows SCM/Authenticode remains Windows-only.
func PublishCode(path string) error {
	if CheckSystem(path) != nil {
		return ErrPrivate
	}
	if os.Chmod(path, 0755) != nil {
		return ErrPrivate
	}
	return CheckPublicCode(path)
}
func CreateCodeDirectory(path string) error {
	if CreateSystem(path) != nil {
		return ErrPrivate
	}
	return PublishCode(path)
}
func CheckPublicCode(path string) error {
	if CheckCode(path) != nil {
		return ErrPrivate
	}
	s, e := os.Stat(path)
	if e != nil || s.Mode().Perm()&0055 != 0055 {
		return ErrPrivate
	}
	return nil
}
