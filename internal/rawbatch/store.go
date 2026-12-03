// Package rawbatch conserves opaque batch bytes without replacement. It is NOT
// a device authenticator, Parquet validator, queue, backup, or public HTTP handler.
package rawbatch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

const MaxBytes int64 = 256 << 20

var (
	ErrInvalid     = errors.New("raw batch descriptor or bytes invalid")
	ErrUnavailable = errors.New("private raw batch storage unavailable")
	ErrNotFound    = errors.New("raw batch not found")
	ErrConflict    = errors.New("raw batch binding or content conflict")
	ErrUncertain   = errors.New("raw batch state uncertain; preserve files and inspect before retry")
)

// Reference MUST come from server-resolved device binding and batch reservation,
// not from tenant/store/device selectors supplied by the uploading caller.
type Reference struct {
	TenantID uuid.UUID `json:"tenant_id"`
	StoreID  uuid.UUID `json:"store_id"`
	DeviceID uuid.UUID `json:"device_id"`
	BatchID  uuid.UUID `json:"batch_id"`
}
type Descriptor struct {
	Size   int64  `json:"size_bytes"`
	SHA256 string `json:"sha256"`
}
type Receipt struct {
	Version   int        `json:"version"`
	Reference Reference  `json:"reference"`
	Data      Descriptor `json:"data"`
}
type Store struct {
	directory string
	limit     int64
	identity  os.FileInfo
}

func validReference(r Reference) bool {
	return r.TenantID != uuid.Nil && r.StoreID != uuid.Nil && r.DeviceID != uuid.Nil && r.BatchID != uuid.Nil
}
func (s *Store) validDescriptor(d Descriptor) bool {
	if d.Size < 1 || d.Size > s.limit || len(d.SHA256) != 64 || strings.ToLower(d.SHA256) != d.SHA256 {
		return false
	}
	_, err := hex.DecodeString(d.SHA256)
	return err == nil
}
func directory(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || !private(info, 0700) {
		return nil, ErrUnavailable
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != filepath.Clean(path) {
		return nil, ErrUnavailable
	}
	return info, nil
}

// NewStore requires an explicitly configured, pre-existing private Linux root.
// No migration/custody credentials, fallback paths, or directory repair are used.
func NewStore(path string, limit int64) (*Store, error) {
	if !filepath.IsAbs(path) || limit < 1 || limit > MaxBytes {
		return nil, ErrUnavailable
	}
	info, err := directory(path)
	if err != nil {
		return nil, err
	}
	return &Store{path, limit, info}, nil
}
func (s *Store) check() error {
	info, err := directory(s.directory)
	if err != nil || !os.SameFile(info, s.identity) {
		return ErrUnavailable
	}
	return nil
}
func syncDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return f.Sync()
}
func (s *Store) location(ref Reference, create bool) (string, error) {
	if !validReference(ref) {
		return "", ErrInvalid
	}
	if err := s.check(); err != nil {
		return "", err
	}
	path := s.directory
	for _, part := range []string{ref.TenantID.String(), ref.StoreID.String()} {
		next := filepath.Join(path, part)
		if create {
			if err := os.Mkdir(next, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return "", ErrUnavailable
			} else if err == nil {
				if syncDirectory(path) != nil {
					return "", ErrUnavailable
				}
			}
		}
		if _, err := os.Lstat(next); errors.Is(err, os.ErrNotExist) {
			return "", ErrNotFound
		}
		if _, err := directory(next); err != nil {
			return "", err
		}
		path = next
	}
	if s.check() != nil {
		return "", ErrUnavailable
	}
	return path, nil
}
func openPrivate(path string, limit int64) (*os.File, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !private(info, 0400) || info.Size() < 1 || info.Size() > limit {
		return nil, ErrUncertain
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, ErrUncertain
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) || !private(actual, 0400) || !actual.Mode().IsRegular() {
		_ = f.Close()
		return nil, ErrUncertain
	}
	return f, nil
}

type checkedReader struct {
	ctx context.Context
	r   io.Reader
}

func (r checkedReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}
func canonical(r Receipt) ([]byte, error) { b, err := json.Marshal(r); return append(b, '\n'), err }

// Inspect verifies both immutable files, descriptor, binding and full SHA-256.
// Missing BOTH files means not found. Any orphan/corruption remains uncertain;
// it is never adopted, repaired, overwritten or presented as a completed upload.
func (s *Store) Inspect(ctx context.Context, ref Reference) (Receipt, error) {
	zero := Receipt{}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	path, err := s.location(ref, false)
	if err != nil {
		return zero, err
	}
	raw := filepath.Join(path, ref.BatchID.String()+".parquet")
	meta := filepath.Join(path, ref.BatchID.String()+".receipt.json")
	_, a := os.Lstat(raw)
	_, b := os.Lstat(meta)
	if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return zero, ErrNotFound
	}
	if a != nil || b != nil {
		return zero, ErrUncertain
	}
	f, err := openPrivate(meta, 2048)
	if err != nil {
		return zero, err
	}
	data, readErr := io.ReadAll(io.LimitReader(f, 2049))
	closeErr := f.Close()
	var receipt Receipt
	if readErr != nil || closeErr != nil || len(data) > 2048 || json.Unmarshal(data, &receipt) != nil {
		return zero, ErrUncertain
	}
	encoded, err := canonical(receipt)
	if err != nil || !bytes.Equal(data, encoded) || receipt.Version != 1 || !s.validDescriptor(receipt.Data) {
		return zero, ErrUncertain
	}
	if receipt.Reference != ref {
		return zero, ErrConflict
	}
	f, err = openPrivate(raw, s.limit)
	if err != nil {
		return zero, err
	}
	h := sha256.New()
	n, readErr := io.Copy(h, io.LimitReader(checkedReader{ctx, f}, receipt.Data.Size+1))
	closeErr = f.Close()
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	if readErr != nil || closeErr != nil || n != receipt.Data.Size || hex.EncodeToString(h.Sum(nil)) != receipt.Data.SHA256 {
		return zero, ErrUncertain
	}
	// A previous Put may have failed its final directory fsync. Re-verify
	// durability before reporting a complete receipt; never finalize an orphan.
	if s.check() != nil || syncDirectory(path) != nil {
		return zero, ErrUncertain
	}
	return receipt, nil
}
func (s *Store) existing(ctx context.Context, ref Reference, d Descriptor) (Receipt, error) {
	r, err := s.Inspect(ctx, ref)
	if err != nil {
		return Receipt{}, err
	}
	if r.Data != d {
		return Receipt{}, ErrConflict
	}
	return r, nil
}

// Put streams at most announced size+1 bytes and publishes a sealed receipt only
// after size/hash checks, data fsync and an exclusive hard-link publication.
// A matching existing receipt is returned without reading/replacing the body.
// The caller must impose input I/O deadlines and global/device disk/rate budgets.
// On ErrUncertain preserve originals and call Inspect; never blindly retry writes.
func (s *Store) Put(ctx context.Context, ref Reference, d Descriptor, input io.Reader) (Receipt, error) {
	zero := Receipt{}
	if !validReference(ref) || !s.validDescriptor(d) || input == nil {
		return zero, ErrInvalid
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	if r, err := s.existing(ctx, ref, d); !errors.Is(err, ErrNotFound) {
		return r, err
	}
	path, err := s.location(ref, true)
	if err != nil {
		return zero, err
	}
	f, err := os.CreateTemp(path, ".pending-raw-*")
	if err != nil {
		return zero, ErrUnavailable
	}
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()
	if f.Chmod(0400) != nil {
		return zero, ErrUnavailable
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(checkedReader{ctx, input}, d.Size+1))
	if ctx.Err() != nil {
		return zero, ctx.Err()
	}
	if err != nil || n != d.Size || hex.EncodeToString(h.Sum(nil)) != d.SHA256 {
		return zero, ErrInvalid
	}
	if f.Sync() != nil || f.Close() != nil || s.check() != nil {
		return zero, ErrUnavailable
	}
	raw := filepath.Join(path, ref.BatchID.String()+".parquet")
	if err = os.Link(f.Name(), raw); err != nil {
		if errors.Is(err, os.ErrExist) {
			return s.existing(ctx, ref, d)
		}
		return zero, ErrUnavailable
	}
	if syncDirectory(path) != nil {
		return zero, ErrUncertain
	}
	receipt := Receipt{1, ref, d}
	encoded, err := canonical(receipt)
	if err != nil {
		return zero, ErrUncertain
	}
	mf, err := os.CreateTemp(path, ".pending-receipt-*")
	if err != nil {
		return zero, ErrUncertain
	}
	defer func() { _ = mf.Close(); _ = os.Remove(mf.Name()) }()
	if mf.Chmod(0400) != nil {
		return zero, ErrUncertain
	}
	if _, err = mf.Write(encoded); err != nil {
		return zero, ErrUncertain
	}
	if mf.Sync() != nil || mf.Close() != nil || ctx.Err() != nil || s.check() != nil {
		return zero, ErrUncertain
	}
	if os.Link(mf.Name(), filepath.Join(path, ref.BatchID.String()+".receipt.json")) != nil {
		return zero, ErrUncertain
	}
	if syncDirectory(path) != nil {
		return zero, ErrUncertain
	}
	return receipt, nil
}
