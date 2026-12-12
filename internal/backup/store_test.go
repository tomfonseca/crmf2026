package backup

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"golang.org/x/crypto/ssh"
)

func testStore(t *testing.T) (*Store, string, age.Identity) {
	t.Helper()
	// The production store requires a canonical path; runner temp paths may
	// contain aliases or Windows short names.
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if os.Chmod(directory, 0700) != nil {
		t.Fatal("private fixture")
	}
	s, err := NewStore(directory, 4<<20)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	public, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := agessh.NewEd25519Identity(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s, string(ssh.MarshalAuthorizedKey(public)), identity
}
func TestEncryptedArtifactRoundTripAndCorruption(t *testing.T) {
	s, public, identity := testStore(t)
	ctx := context.Background()
	plain := []byte("PGDMP" + strings.Repeat("synthetic-only", 20000))
	m, err := s.Create(ctx, "control", public, func(_ context.Context, w io.Writer) error { _, err := w.Write(plain); return err })
	if err != nil {
		t.Fatal(err)
	}
	got, f, err := s.Open(ctx, m.ID)
	if err != nil || got.ID != m.ID {
		t.Fatal("committed artifact unreadable")
	}
	decrypted, err := age.Decrypt(f, identity)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := io.ReadAll(decrypted)
	_ = f.Close()
	if err != nil || !bytes.Equal(restored, plain) {
		t.Fatal("authenticated full round trip failed")
	}
	_, _, wrong := testStore(t)
	_, f, err = s.Open(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = age.Decrypt(f, wrong); err == nil {
		t.Fatal("foreign identity decrypted")
	}
	_ = f.Close()
	path := filepath.Join(s.directory, m.ID.String()+".age")
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Contains(raw, []byte("synthetic-only")) {
		t.Fatal("plaintext on disk")
	}
	raw[len(raw)-1] ^= 1
	if os.Chmod(path, 0600) != nil || os.WriteFile(path, raw, 0600) != nil {
		t.Fatal("corruption fixture")
	}
	if _, f, err = s.Open(ctx, m.ID); err == nil {
		_ = f.Close()
		t.Fatal("ciphertext corruption accepted")
	}
}
func TestFailedProducerEmptyInputAndBudgetNeverCommit(t *testing.T) {
	s, public, _ := testStore(t)
	for _, produce := range []Producer{func(_ context.Context, w io.Writer) error {
		_, _ = io.WriteString(w, "PGDMPpartial")
		return errors.New("synthetic producer failure")
	}, func(context.Context, io.Writer) error { return nil }, func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "not a custom database archive")
		return err
	}, func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "PGDMP"+strings.Repeat("x", 5<<20))
		return err
	}} {
		if _, err := s.Create(context.Background(), "control", public, produce); err == nil {
			t.Fatal("failed capture committed")
		}
	}
	entries, err := os.ReadDir(s.directory)
	if err != nil || len(entries) != 0 {
		t.Fatal("partial artifact appeared complete or temporary file leaked")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Create(ctx, "control", public, func(context.Context, io.Writer) error { t.Fatal("canceled producer called"); return nil }); err == nil {
		t.Fatal("cancellation ignored")
	}
}
func TestManifestAndFilesystemGuards(t *testing.T) {
	s, public, _ := testStore(t)
	ctx := context.Background()
	m, err := s.Create(ctx, "recovery-probe", public, func(_ context.Context, w io.Writer) error { _, err := io.WriteString(w, ProbePayload); return err })
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.directory, m.ID.String()+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{string(data) + "{}", strings.Replace(string(data), `"version":1`, `"version":1,"version":1`, 1), strings.Replace(string(data), `"version":1`, `"unknown":0,"version":1`, 1)} {
		if os.Chmod(path, 0600) != nil || os.WriteFile(path, []byte(bad), 0600) != nil {
			t.Fatal("manifest fixture")
		}
		if _, f, err := s.Open(ctx, m.ID); err == nil {
			_ = f.Close()
			t.Fatal("ambiguous manifest accepted")
		}
	}
	if os.WriteFile(path, data, 0600) != nil {
		t.Fatal("restore fixture")
	}
	if runtime.GOOS != "windows" {
		if os.Chmod(path, 0644) != nil {
			t.Fatal("chmod")
		}
		if _, f, err := s.Open(ctx, m.ID); err == nil {
			_ = f.Close()
			t.Fatal("public metadata accepted")
		}
		if os.Remove(path) != nil || os.Symlink(filepath.Join(s.directory, m.ID.String()+".age"), path) != nil {
			t.Fatal("symlink fixture")
		}
		if _, f, err := s.Open(ctx, m.ID); err == nil {
			_ = f.Close()
			t.Fatal("symlink accepted")
		}
	}
	if _, err = s.Create(ctx, "../escape", public, func(context.Context, io.Writer) error { return nil }); err == nil {
		t.Fatal("kind traversal accepted")
	}
	if _, err = s.Create(ctx, "control", "not-public-key", func(context.Context, io.Writer) error { return nil }); err == nil {
		t.Fatal("invalid recipient accepted")
	}
}
