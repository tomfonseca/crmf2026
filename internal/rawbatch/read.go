package rawbatch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"path/filepath"
)

// ReadVerified returns a bounded copy of the original sealed bytes, checked
// against their immutable receipt. It neither renames nor modifies the archive.
// The reference must have been resolved by the authenticated server registry.
func (s *Store) ReadVerified(ctx context.Context, ref Reference) ([]byte, error) {
	receipt, e := s.Inspect(ctx, ref)
	if e != nil {
		return nil, e
	}
	dir, e := s.location(ref, false)
	if e != nil {
		return nil, e
	}
	f, e := openPrivate(filepath.Join(dir, ref.BatchID.String()+".parquet"), s.limit)
	if e != nil {
		return nil, e
	}
	data, e := io.ReadAll(io.LimitReader(checkedReader{ctx, f}, receipt.Data.Size+1))
	closeErr := f.Close()
	hash := sha256.Sum256(data)
	if e != nil || closeErr != nil || ctx.Err() != nil || int64(len(data)) != receipt.Data.Size || hex.EncodeToString(hash[:]) != receipt.Data.SHA256 || s.check() != nil {
		return nil, ErrUncertain
	}
	return data, nil
}
