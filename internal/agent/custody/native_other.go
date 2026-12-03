//go:build !windows

package custody

import "github.com/google/uuid"

func nativeSeal(uuid.UUID, []byte) ([]byte, error) { return nil, ErrUnavailable }
func nativeOpen(uuid.UUID, []byte) ([]byte, error) { return nil, ErrUnavailable }
