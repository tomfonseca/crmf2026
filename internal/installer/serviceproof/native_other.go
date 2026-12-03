//go:build !windows

package serviceproof

import "context"

type nativeBackend struct{}

func (nativeBackend) Open(Service) (reader, error)                       { return nil, ErrUnsupported }
func (nativeBackend) HashBinary(context.Context, string) (string, error) { return "", ErrUnsupported }
