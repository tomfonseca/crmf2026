//go:build !windows

package privatefs

import (
	"os"
	"path/filepath"
)

func NewFile(path string) (*os.File, error) {
	if Check(filepath.Dir(path)) != nil {
		return nil, ErrPrivate
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if e != nil {
		return nil, ErrPrivate
	}
	return f, nil
}
