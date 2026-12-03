//go:build !windows

package update

import (
	"context"
	"github.com/google/uuid"
)

func newRuntimeController(context.Context, string, uuid.UUID, []AdmittedImage) (runtimeController, error) {
	return nil, ErrUncertain
}
