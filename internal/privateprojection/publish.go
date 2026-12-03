// Package privateprojection publishes operator-selected runtime secret files.
// It never reads global custody, replaces an existing projection or mounts files.
package privateprojection

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/google/uuid"
)

var ErrUnavailable = errors.New("private projection unavailable; preserve existing material")

// RuntimeUID/GID match the nonroot Go runtime image, NOT the web edge identity.
const RuntimeUID = 65532
const RuntimeGID = 65532

// Publish creates a NEW private directory and a complete, private file owned by
// the runtime UID. The directory stays operator-owned. Mount ONLY the file,
// read-only: mode 0400 alone does not stop an owner from chmod'ing its own file.
// All errors are uncertain writes; never delete/overwrite a published file.
func Publish(ctx context.Context, directory, name string, data []byte) error {
	if runtime.GOOS != "linux" || ctx.Err() != nil || !filepath.IsAbs(directory) || len(data) == 0 || len(data) > 65536 || (name != "auth-key.json" && name != "tenant-credentials.json" && name != "device-signing.json") {
		return ErrUnavailable
	}
	parent := filepath.Dir(directory)
	info, err := os.Lstat(parent)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return ErrUnavailable
	}
	resolved, err := filepath.EvalSymlinks(parent)
	if err != nil || resolved != filepath.Clean(parent) {
		return ErrUnavailable
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return ErrUnavailable
	}
	defer func() { _ = root.Close() }()
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		return ErrUnavailable
	}
	leaf := filepath.Base(directory)
	if ctx.Err() != nil || root.Mkdir(leaf, 0700) != nil {
		return ErrUnavailable
	}
	dir, err := root.OpenRoot(leaf)
	if err != nil {
		return ErrUnavailable
	}
	defer func() { _ = dir.Close() }()
	token, err := uuid.NewRandom()
	if err != nil {
		return ErrUnavailable
	}
	temporary := ".projection-pending-" + token.String()
	f, err := dir.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0400)
	if err != nil {
		return ErrUnavailable
	}
	defer func() { _ = f.Close(); _ = dir.Remove(temporary) }()
	if f.Chmod(0400) != nil {
		return ErrUnavailable
	}
	if _, err = f.Write(data); err != nil {
		return ErrUnavailable
	}
	if f.Sync() != nil || ctx.Err() != nil {
		return ErrUnavailable
	}
	// Link the complete inode while it is still operator-owned. Chmod/link
	// AFTER chown would need FOWNER (including protected_hardlinks bypass).
	// The new directory stays operator-private; no runtime mount exists yet.
	if dir.Link(temporary, name) != nil {
		return ErrUnavailable
	}
	if f.Chown(RuntimeUID, RuntimeGID) != nil || f.Sync() != nil || f.Close() != nil || dir.Remove(temporary) != nil {
		return ErrUnavailable
	}
	for _, r := range []*os.Root{dir, root} {
		fd, err := r.Open(".")
		if err != nil {
			return ErrUnavailable
		}
		err = fd.Sync()
		_ = fd.Close()
		if err != nil {
			return ErrUnavailable
		}
	}
	if ctx.Err() != nil {
		return ErrUnavailable
	}
	return nil
}
