//go:build linux

package rawbatch_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/google/uuid"
)

func reference() rawbatch.Reference {
	return rawbatch.Reference{TenantID: uuid.New(), StoreID: uuid.New(), DeviceID: uuid.New(), BatchID: uuid.New()}
}
func descriptor(b []byte) rawbatch.Descriptor {
	h := sha256.Sum256(b)
	return rawbatch.Descriptor{Size: int64(len(b)), SHA256: hex.EncodeToString(h[:])}
}
func privateDir(t *testing.T) string {
	t.Helper()
	path := t.TempDir() // testing creates its numbered child with 0777 before umask.
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestImmutableRawRoundTripAndConflictingReplay(t *testing.T) {
	root := privateDir(t)
	store, err := rawbatch.NewStore(root, 1024)
	if err != nil {
		t.Fatal(err)
	}
	ref := reference()
	body := []byte("synthetic opaque bytes, not a Parquet validation fixture")
	got, err := store.Put(context.Background(), ref, descriptor(body), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	again, err := store.Put(context.Background(), ref, descriptor(body), bytes.NewReader(body))
	if err != nil || got != again {
		t.Fatalf("idempotent replay: %+v %v", again, err)
	}
	inspected, err := store.Inspect(context.Background(), ref)
	if err != nil || inspected != got {
		t.Fatalf("committed receipt: %+v %v", inspected, err)
	}
	different := []byte("synthetic conflicting content")
	if _, err = store.Put(context.Background(), ref, descriptor(different), bytes.NewReader(different)); !errors.Is(err, rawbatch.ErrConflict) {
		t.Fatalf("overwrite allowed: %v", err)
	}
	path := filepath.Join(root, ref.TenantID.String(), ref.StoreID.String(), ref.BatchID.String()+".parquet")
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, body) {
		t.Fatal("original raw changed", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0400 {
		t.Fatal("raw file not sealed", err)
	}
	ref.DeviceID = uuid.New()
	if _, err = store.Inspect(context.Background(), ref); !errors.Is(err, rawbatch.ErrConflict) {
		t.Fatalf("another device adopted the raw: %v", err)
	}
	ref.TenantID = uuid.New()
	if _, err = store.Inspect(context.Background(), ref); !errors.Is(err, rawbatch.ErrNotFound) {
		t.Fatalf("foreign namespace disclosed: %v", err)
	}
}
func TestIntegritySizeCancellationAndNoFalseReceipt(t *testing.T) {
	for _, mode := range []string{"short", "long", "hash", "reader", "cancelled"} {
		t.Run(mode, func(t *testing.T) {
			root := privateDir(t)
			s, err := rawbatch.NewStore(root, 64)
			if err != nil {
				t.Fatal(err)
			}
			ref := reference()
			body := []byte("synthetic raw")
			d := descriptor(body)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var reader interface{ Read([]byte) (int, error) } = bytes.NewReader(body)
			switch mode {
			case "short":
				d.Size++
			case "long":
				d.Size--
			case "hash":
				d.SHA256 = descriptor([]byte("different")).SHA256
			case "reader":
				reader = failedReader{}
			case "cancelled":
				cancel()
			}
			if _, err = s.Put(ctx, ref, d, reader); err == nil {
				t.Fatal("bad raw committed")
			}
			if _, err = s.Inspect(context.Background(), ref); !errors.Is(err, rawbatch.ErrNotFound) {
				t.Fatalf("failed upload appeared committed: %v", err)
			}
		})
	}
}

type failedReader struct{}

func (failedReader) Read([]byte) (int, error) {
	return 0, errors.New("private producer failure must not escape")
}
func TestNoAdoptionOfOrphanOrUnsafePaths(t *testing.T) {
	root := privateDir(t)
	s, err := rawbatch.NewStore(root, 64)
	if err != nil {
		t.Fatal(err)
	}
	ref := reference()
	dir := filepath.Join(root, ref.TenantID.String(), ref.StoreID.String())
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(dir, ref.BatchID.String()+".parquet")
	if err = os.WriteFile(orphan, []byte("orphan"), 0400); err != nil {
		t.Fatal(err)
	}
	body := []byte("synthetic raw")
	if _, err = s.Put(context.Background(), ref, descriptor(body), bytes.NewReader(body)); !errors.Is(err, rawbatch.ErrUncertain) {
		t.Fatalf("orphan adopted: %v", err)
	}
	if _, err = s.Inspect(context.Background(), ref); !errors.Is(err, rawbatch.ErrUncertain) {
		t.Fatalf("orphan state hidden: %v", err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err = os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if _, err = rawbatch.NewStore(link, 64); !errors.Is(err, rawbatch.ErrUnavailable) {
		t.Fatalf("symlink accepted: %v", err)
	}
	unsafe := t.TempDir()
	if err = os.Chmod(unsafe, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err = rawbatch.NewStore(unsafe, 64); !errors.Is(err, rawbatch.ErrUnavailable) {
		t.Fatalf("public directory accepted: %v", err)
	}
}
func TestConcurrentPublicationAndPostCommitCorruption(t *testing.T) {
	root := privateDir(t)
	s, err := rawbatch.NewStore(root, 1024)
	if err != nil {
		t.Fatal(err)
	}
	ref := reference()
	body := []byte("synthetic raw concurrent bytes")
	d := descriptor(body)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() { _, e := s.Put(context.Background(), ref, d, bytes.NewReader(body)); errs <- e })
	}
	wg.Wait()
	close(errs)
	success := 0
	for err := range errs {
		if err == nil {
			success++
		} else if !errors.Is(err, rawbatch.ErrUncertain) {
			t.Fatal(err)
		}
	}
	if success < 1 {
		t.Fatal("no successful publisher")
	}
	if _, err = s.Inspect(context.Background(), ref); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ref.TenantID.String(), ref.StoreID.String(), ref.BatchID.String()+".parquet")
	if err = os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, bytes.Repeat([]byte("x"), len(body)), 0400); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Inspect(context.Background(), ref); !errors.Is(err, rawbatch.ErrUncertain) {
		t.Fatalf("corruption accepted: %v", err)
	}
}
