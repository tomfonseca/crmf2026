//go:build !windows

package privatefs

import "os"

// Unix fixture implementation; privileged Windows SCM remains Windows-only.
func CreateSystem(path string) error              { return Create(path) }
func CheckSystem(path string) error               { return Check(path) }
func NewSystemFile(path string) (*os.File, error) { return NewFile(path) }
