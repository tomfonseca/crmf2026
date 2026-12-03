//go:build !windows

package setupelevation

import "context"

func Requirements() error { return ErrRequirements }
func nativeCoordinator(context.Context, *Source) (*Coordinator, bool, error) {
	return nil, false, ErrElevation
}

func nativeEnter(context.Context, *Admission, session) error { return ErrElevation }
func openSelf() (string, sourceFile, error)                  { return "", nil, ErrElevation }
