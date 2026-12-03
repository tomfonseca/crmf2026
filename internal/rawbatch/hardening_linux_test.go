//go:build linux

package rawbatch_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/rawbatch"
)

func TestInvalidDescriptorsAndBoundedInput(t *testing.T) {
	s, err := rawbatch.NewStore(privateDir(t), 64)
	if err != nil {
		t.Fatal(err)
	}
	ref := reference()
	body := []byte("synthetic")
	valid := descriptor(body)
	for name, d := range map[string]rawbatch.Descriptor{
		"zero":             {Size: 0, SHA256: valid.SHA256},
		"over limit":       {Size: 65, SHA256: valid.SHA256},
		"uppercase digest": {Size: valid.Size, SHA256: strings.Repeat("A", 64)},
		"invalid digest":   {Size: valid.Size, SHA256: strings.Repeat("z", 64)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := s.Put(context.Background(), ref, d, bytes.NewReader(body)); !errors.Is(err, rawbatch.ErrInvalid) {
				t.Fatalf("invalid descriptor accepted: %v", err)
			}
		})
	}
	if _, err = s.Put(context.Background(), rawbatch.Reference{}, valid, bytes.NewReader(body)); !errors.Is(err, rawbatch.ErrInvalid) {
		t.Fatal("nil binding accepted")
	}
	input := &endless{}
	d := descriptor(bytes.Repeat([]byte("x"), 10))
	if _, err = s.Put(context.Background(), ref, d, input); !errors.Is(err, rawbatch.ErrInvalid) || input.read != 11 {
		t.Fatalf("input was not bounded to announced size+1: read=%d err=%v", input.read, err)
	}
	if _, err = s.Inspect(context.Background(), ref); !errors.Is(err, rawbatch.ErrNotFound) {
		t.Fatal("oversized input produced a receipt", err)
	}
}

type endless struct{ read int }

func (r *endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	r.read += len(p)
	return len(p), nil
}
func TestNestedSymlinkAndRootReplacementRefused(t *testing.T) {
	root, outside := privateDir(t), privateDir(t)
	s, err := rawbatch.NewStore(root, 64)
	if err != nil {
		t.Fatal(err)
	}
	ref := reference()
	body := []byte("synthetic")
	if err = os.Symlink(outside, filepath.Join(root, ref.TenantID.String())); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Put(context.Background(), ref, descriptor(body), bytes.NewReader(body)); !errors.Is(err, rawbatch.ErrUnavailable) {
		t.Fatalf("nested symlink accepted: %v", err)
	}
	files, err := os.ReadDir(outside)
	if err != nil || len(files) != 0 {
		t.Fatal("storage escaped root", err)
	}
	root = privateDir(t)
	s, err = rawbatch.NewStore(root, 64)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(root, root+"-preserved"); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Put(context.Background(), ref, descriptor(body), bytes.NewReader(body)); !errors.Is(err, rawbatch.ErrUnavailable) {
		t.Fatalf("root inode replacement accepted: %v", err)
	}
}
func TestReceiptTamperingAndReadOnlyModeChecks(t *testing.T) {
	for _, mode := range []string{"duplicate field", "extra field", "writable metadata", "metadata symlink", "missing receipt", "metadata only"} {
		t.Run(mode, func(t *testing.T) {
			root := privateDir(t)
			s, err := rawbatch.NewStore(root, 128)
			if err != nil {
				t.Fatal(err)
			}
			ref := reference()
			body := []byte("synthetic")
			if _, err = s.Put(context.Background(), ref, descriptor(body), bytes.NewReader(body)); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, ref.TenantID.String(), ref.StoreID.String())
			meta := filepath.Join(dir, ref.BatchID.String()+".receipt.json")
			raw := filepath.Join(dir, ref.BatchID.String()+".parquet")
			data, err := os.ReadFile(meta)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "duplicate field", "extra field":
				extra := `,"version":1}`
				if mode == "extra field" {
					extra = `,"adopt":true}`
				}
				data = append(bytes.TrimSuffix(bytes.TrimSpace(data), []byte("}")), []byte(extra)...)
				if err = os.Chmod(meta, 0600); err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(meta, data, 0400); err != nil {
					t.Fatal(err)
				}
				if err = os.Chmod(meta, 0400); err != nil {
					t.Fatal(err)
				}
			case "writable metadata":
				if err = os.Chmod(meta, 0600); err != nil {
					t.Fatal(err)
				}
			case "metadata symlink":
				if err = os.Rename(meta, meta+"-preserved"); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(meta+"-preserved", meta); err != nil {
					t.Fatal(err)
				}
			case "missing receipt":
				if err = os.Remove(meta); err != nil {
					t.Fatal(err)
				}
			case "metadata only":
				if err = os.Remove(raw); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = s.Inspect(context.Background(), ref); !errors.Is(err, rawbatch.ErrUncertain) {
				t.Fatalf("tampering/orphan accepted: %v", err)
			}
			if _, err = s.Put(context.Background(), ref, descriptor(body), bytes.NewReader(body)); !errors.Is(err, rawbatch.ErrUncertain) {
				t.Fatalf("tampering/orphan repaired/adopted: %v", err)
			}
		})
	}
}
