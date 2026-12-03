//go:build integration

package backup

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
)

// Runs as an unprivileged user in a --network=none disposable PostgreSQL image.
// No existing CRMF database/volume or operator key is read or modified.
func TestPostgresCustomDumpEncryptedRestore(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("isolated Linux/PostgreSQL harness")
	}
	if _, err := exec.LookPath("initdb"); err != nil {
		t.Skip("requires dedicated PostgreSQL test image")
	}
	if os.Geteuid() == 0 {
		t.Fatal("run disposable PostgreSQL test as unprivileged user")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	base, err := os.MkdirTemp("", "pgr-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(base) }()
	data := filepath.Join(base, "data")
	socket := filepath.Join(base, "socket")
	if os.Mkdir(socket, 0700) != nil {
		t.Fatal("socket fixture")
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "LANG=C.UTF-8", "PGHOST=" + socket, "PGUSER=fixture", "PGDATABASE=postgres"}
	command := func(name string, args ...string) *exec.Cmd {
		c := exec.CommandContext(ctx, name, args...)
		c.Env = env
		c.Stderr = io.Discard
		return c
	}
	if command("initdb", "-D", data, "--auth-local=trust", "--auth-host=reject", "--no-locale", "-U", "fixture").Run() != nil {
		t.Fatal("disposable initdb failed")
	}
	if command("pg_ctl", "-D", data, "-l", filepath.Join(base, "server.log"), "-o", "-k "+socket+" -c listen_addresses='' -c max_connections=8 -c shared_buffers=16MB", "-w", "-t", "20", "start").Run() != nil {
		t.Fatal("disposable pg startup failed")
	}
	defer func() {
		c := exec.Command("pg_ctl", "-D", data, "-m", "immediate", "-w", "-t", "10", "stop")
		c.Stdout = io.Discard
		c.Stderr = io.Discard
		_ = c.Run()
	}()
	sql := command("psql", "-X", "--no-password", "-v", "ON_ERROR_STOP=1")
	sql.Stdin = strings.NewReader("CREATE TABLE proof(id integer PRIMARY KEY, amount numeric(14,4), cost numeric(14,4)); INSERT INTO proof VALUES (1,-1.2345,NULL),(2,0.0000,0.0000); CREATE DATABASE restore_fixture;")
	if sql.Run() != nil {
		t.Fatal("synthetic source fixture failed")
	}
	s, public, identity := testStore(t)
	manifest, err := s.Create(ctx, "control", public, func(_ context.Context, w io.Writer) error {
		dump := command("pg_dump", "--format=custom", "--no-password")
		dump.Stdout = w
		return dump.Run()
	})
	if err != nil {
		t.Fatal("real custom dump encryption failed")
	}
	_, encrypted, err := s.Open(ctx, manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	decrypted, err := age.Decrypt(encrypted, identity)
	if err != nil {
		t.Fatal("decryption failed")
	}
	plain, err := io.ReadAll(decrypted)
	_ = encrypted.Close()
	if err != nil {
		t.Fatal("full authenticated decryption failed")
	}
	restore := command("pg_restore", "--no-owner", "--no-privileges", "--exit-on-error", "--dbname=restore_fixture")
	restore.Stdin = bytes.NewReader(plain)
	if restore.Run() != nil {
		t.Fatal("real pg_restore failed")
	}
	clear(plain)
	verify := command("psql", "-X", "--no-password", "-At", "--dbname=restore_fixture", "-c", "SELECT id::text||'|'||amount::text||'|'||COALESCE(cost::text,'NULL') FROM proof ORDER BY id")
	got, err := verify.Output()
	if err != nil || string(got) != "1|-1.2345|NULL\n2|0.0000|0.0000\n" {
		t.Fatal("restoration lost exact decimals/NULL/known zero")
	}
	t.Log("real pg_dump -> streaming age -> verified artifact -> authenticated decryption -> pg_restore: exact synthetic values preserved")
}
