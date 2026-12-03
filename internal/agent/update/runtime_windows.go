//go:build windows

package update

import (
	"context"
	"github.com/google/uuid"
)

func newRuntimeController(ctx context.Context, root string, id uuid.UUID, images []AdmittedImage) (runtimeController, error) {
	return NewWindowsController(ctx, root, id, images)
}
