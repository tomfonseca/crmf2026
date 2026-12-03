//go:build !windows

package journey

import (
	"context"
	"github.com/crmf/crmf/internal/installer/journeywire"
)

func CheckPackageFile(string) error                    { return ErrJourney }
func (Config) ValidateNative() error                   { return ErrJourney }
func (*Executor) Fresh() (journeywire.Snapshot, error) { return journeywire.Snapshot{}, ErrJourney }
func (*Executor) installPackage(context.Context) error { return ErrJourney }
