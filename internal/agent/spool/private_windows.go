//go:build windows

package spool

import (
	"github.com/crmf/crmf/internal/agent/privatefs"
	"os"
)

func lockFile(f *os.File) error {
	if e := privatefs.Lock(f); e != nil {
		return privatefs.Diagnose("spool_abrir", ErrState, e)
	}
	return nil
}
func makePrivateDirectory(path string) error {
	if e := privatefs.Create(path); e != nil {
		return privatefs.Diagnose("spool_criar", ErrPrivate, e)
	}
	return nil
}
func checkPrivate(path string) error {
	if e := privatefs.Check(path); e != nil {
		return privatefs.Diagnose("spool_verificar", ErrPrivate, e)
	}
	return nil
}
