//go:build !windows

package spool

import (
	"github.com/crmf/crmf/internal/agent/privatefs"
	"os"
)

func lockFile(f *os.File) error {
	if privatefs.Lock(f) != nil {
		return ErrState
	}
	return nil
}
func makePrivateDirectory(path string) error {
	if privatefs.Create(path) != nil {
		return ErrPrivate
	}
	return nil
}
func checkPrivate(path string) error {
	if privatefs.Check(path) != nil {
		return ErrPrivate
	}
	return nil
}
