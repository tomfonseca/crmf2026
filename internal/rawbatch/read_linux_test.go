//go:build linux

package rawbatch_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/rawbatch"
	"github.com/google/uuid"
)

func TestReadVerifiedConservedBytesWithoutChangingReceipt(t *testing.T) {
	root := privateDir(t)
	s, e := rawbatch.NewStore(root, 1024)
	if e != nil {
		t.Fatal(e)
	}
	ref := reference()
	original := []byte("opaque source bytes, not Parquet approval")
	if _, e = s.Put(context.Background(), ref, descriptor(original), bytes.NewReader(original)); e != nil {
		t.Fatal(e)
	}
	data, e := s.ReadVerified(context.Background(), ref)
	if e != nil || !bytes.Equal(data, original) {
		t.Fatal("original unavailable", e)
	}
	data[0] = 'X'
	data, e = s.ReadVerified(context.Background(), ref)
	if e != nil || !bytes.Equal(data, original) {
		t.Fatal("returned bytes changed archive", e)
	}
	wrong := ref
	wrong.DeviceID = uuid.New()
	if data, e = s.ReadVerified(context.Background(), wrong); e == nil || data != nil {
		t.Fatal("binding conflict returned bytes")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if data, e = s.ReadVerified(ctx, ref); e == nil || data != nil {
		t.Fatal("cancelled read returned bytes")
	}
	path := filepath.Join(root, ref.TenantID.String(), ref.StoreID.String(), ref.BatchID.String()+".parquet")
	if e = os.Chmod(path, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(path, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Chmod(path, 0400); e != nil {
		t.Fatal(e)
	}
	if data, e = s.ReadVerified(context.Background(), ref); e == nil || data != nil {
		t.Fatal("corrupt archive returned bytes")
	}
}
