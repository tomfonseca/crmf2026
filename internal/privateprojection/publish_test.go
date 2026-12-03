package privateprojection

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"testing"
)

func TestPrivateProjectionPublication(t *testing.T) {
	if runtime.GOOS != "linux" || (os.Geteuid() != RuntimeUID && os.Geteuid() != 0) {
		t.Skip("Linux runtime UID/root fixture")
	}
	parent := t.TempDir()
	if os.Chmod(parent, 0700) != nil {
		t.Fatal("private parent")
	}
	ctx := context.Background()
	directory := filepath.Join(parent, "runtime")
	data := []byte("synthetic-runtime-projection")
	if err := Publish(ctx, directory, "auth-key.json", data); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "auth-key.json")
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("projection incomplete")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0400 {
		t.Fatal("projection not private/read-only")
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		t.Fatal("pending or extra projection content")
	}
	if Publish(ctx, directory, "auth-key.json", []byte("replacement")) == nil {
		t.Fatal("existing projection replaced")
	}
	for _, name := range []string{"../escape", "other.json", "/auth-key.json"} {
		if Publish(ctx, filepath.Join(parent, "invalid"), name, data) == nil {
			t.Fatal("unbounded filename")
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if Publish(canceled, filepath.Join(parent, "cancelled"), "auth-key.json", data) == nil {
		t.Fatal("cancelled publication")
	}
	link := filepath.Join(parent, "linked-parent")
	if os.Symlink(parent, link) != nil {
		t.Fatal("symlink fixture")
	}
	if Publish(ctx, filepath.Join(link, "new"), "auth-key.json", data) == nil {
		t.Fatal("symlink parent accepted")
	}
	if os.Chmod(parent, 0755) != nil {
		t.Fatal("broad parent fixture")
	}
	if Publish(ctx, filepath.Join(parent, "broad"), "auth-key.json", data) == nil {
		t.Fatal("broad parent accepted")
	}
	_ = os.Chmod(parent, 0700)
	concurrent := filepath.Join(parent, "concurrent")
	results := make(chan error, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- Publish(ctx, concurrent, "tenant-credentials.json", data) }()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatal("projection publication not exclusive")
	}
}

// Explicit local Docker fixture only: caller creates a NEW labelled test volume.
// No actual custody material, database or operator identity is involved.
func TestProjectionReadOnlyMount(t *testing.T) {
	switch os.Getenv("CRMF_PROJECTION_MOUNT_TEST") {
	case "create":
		if runtime.GOOS != "linux" || os.Geteuid() != 0 {
			t.Fatal("fixture setup requires isolated root with CHOWN")
		}
		if os.Chmod("/projection", 0700) != nil {
			t.Fatal("private fixture volume")
		}
		if Publish(context.Background(), "/projection/runtime", "auth-key.json", []byte("synthetic-runtime-projection")) != nil {
			t.Fatal("fixture publish")
		}
	case "read":
		if os.Geteuid() != RuntimeUID {
			t.Fatal("wrong runtime identity")
		}
		data, err := os.ReadFile("/run/projection.json")
		if err != nil || string(data) != "synthetic-runtime-projection" {
			t.Fatal("runtime cannot read selected projection")
		}
		if err := os.Chmod("/run/projection.json", 0600); !errors.Is(err, syscall.EROFS) {
			t.Fatal("chmod must fail specifically on the read-only mount, not just permissions")
		}
		if f, err := os.OpenFile("/run/projection.json", os.O_WRONLY, 0); err == nil {
			_ = f.Close()
			t.Fatal("runtime could write projection")
		}
		if _, err := os.Stat("/projection"); !os.IsNotExist(err) {
			t.Fatal("global parent exposed to runtime")
		}
	default:
		t.Skip("explicit local mount test only")
	}
}
