package pilotbootstrap

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"github.com/crmf/crmf/internal/backup"
	"golang.org/x/crypto/ssh"
)

func fixture(t *testing.T) (string, string, string, age.Identity) {
	t.Helper()
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		t.Skip("isolated Linux root + CHOWN fixture required")
	}
	parent := t.TempDir()
	if os.Chmod(parent, 0700) != nil {
		t.Fatal("private parent")
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal("synthetic key")
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal("synthetic public")
	}
	path := filepath.Join(parent, "recipient.pub")
	if os.WriteFile(path, ssh.MarshalAuthorizedKey(key), 0600) != nil {
		t.Fatal("synthetic recipient")
	}
	identity, err := agessh.NewEd25519Identity(priv)
	if err != nil {
		t.Fatal("synthetic identity")
	}
	return parent, path, ssh.FingerprintSHA256(key), identity
}
func cleanable(t *testing.T, path string) {
	t.Helper()
	t.Cleanup(func() { _ = os.Chown(filepath.Join(path, "pgroot"), 0, 0) })
}
func view(t *testing.T, path string, uid uint32) []byte {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Perm() != 0400 || !owned(info, uid) {
		t.Fatal("wrong private view mode/identity")
	}
	// Fixture-only access with CHOWN, not an added DAC/FOWNER production capability.
	if os.Chown(path, 0, 0) != nil {
		t.Fatal("fixture view access")
	}
	defer func() {
		if os.Chown(path, int(uid), int(uid)) != nil {
			t.Error("fixture restore ownership")
		}
	}()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("private fixture read")
	}
	return data
}

// Opt-in seed consumed only by the external disposable PostgreSQL fixture.
func TestPreparedPostgresFixture(t *testing.T) {
	if os.Getenv("CRMF_PREPARE_FIXTURE") != "new-empty-volume" {
		t.Skip("opt-in empty fixture volume only")
	}
	_, public, fingerprint, _ := fixture(t)
	entries, err := os.ReadDir("/fixture")
	if err != nil || len(entries) != 0 {
		t.Fatal("fixture volume must be empty")
	}
	if os.Chmod("/fixture", 0700) != nil {
		t.Fatal("private fixture volume")
	}
	result, err := Prepare(context.Background(), "/fixture/new", public, fingerprint)
	if err != nil {
		t.Fatal("fixture preparation")
	}
	if os.WriteFile("/fixture/namespace", []byte(result.Namespace.String()), 0400) != nil {
		t.Fatal("public namespace")
	}
}

func TestPrepareOriginalEncryptedAndBoundedViews(t *testing.T) {
	parent, public, fingerprint, identity := fixture(t)
	directory := filepath.Join(parent, "new")
	cleanable(t, directory)
	descriptor, err := Prepare(context.Background(), directory, public, fingerprint)
	if err != nil {
		t.Fatal("preparation failed")
	}
	raw, err := os.ReadFile(filepath.Join(directory, "credentials.json"))
	if err != nil {
		t.Fatal("original absent")
	}
	var source credentials
	if json.Unmarshal(raw, &source) != nil || source.Purpose != "crmf-postgres-credentials-v1" || source.Namespace != descriptor.Namespace || len(source.Passwords) != 6 {
		t.Fatal("invalid original")
	}
	seen := map[string]bool{}
	for _, password := range source.Passwords {
		if len(password) != 43 || seen[password] || strings.ContainsAny(password, ":'\\\n") {
			t.Fatal("weak/unsafe generated credential")
		}
		seen[password] = true
	}
	api := view(t, filepath.Join(directory, "api.pgpass"), 65532)
	if len(bytes.Split(bytes.TrimSpace(api), []byte("\n"))) != 3 || bytes.Contains(api, []byte("crmf_migrator")) || bytes.Contains(api, []byte(source.Passwords["postgres"])) || bytes.Contains(api, []byte(source.Passwords["crmf_platform_writer"])) {
		t.Fatal("API credential scope exceeded")
	}
	admin := view(t, filepath.Join(directory, "admin.pgpass"), 65532)
	if string(admin) != pass("crmf_control", "crmf_auth", source.Passwords) {
		t.Fatal("admin scope")
	}
	operator := view(t, filepath.Join(directory, "operator.pgpass"), 65532)
	if string(operator) != pass("crmf_control", "crmf_migrator", source.Passwords)+pass("crmf_analytics", "crmf_migrator", source.Passwords) {
		t.Fatal("operator scope")
	}
	_ = view(t, filepath.Join(directory, "root-operator.pgpass"), 0)
	sql := view(t, filepath.Join(directory, "postgres-init.sql"), 999)
	if !bytes.HasPrefix(sql, []byte("-- crmf-pilot-bootstrap-v1:"+descriptor.Namespace.String()+"\n")) || len(sql) > 32768 || bytes.Contains(sql, []byte("IF NOT EXISTS")) {
		t.Fatal("bootstrap must not adopt roles")
	}
	pginfo, err := os.Stat(filepath.Join(directory, "pgroot"))
	if err != nil || pginfo.Mode().Perm() != 0700 || !owned(pginfo, 999) {
		t.Fatal("PGROOT ownership")
	}
	store, err := backup.NewStore(filepath.Join(directory, "backups"), 1<<20)
	if err != nil {
		t.Fatal("backup store")
	}
	manifest, file, err := store.Open(context.Background(), descriptor.Backup.ID)
	if err != nil || manifest.Kind != "postgres-credentials" {
		t.Fatal("encrypted original absent")
	}
	defer func() { _ = file.Close() }()
	decoded, err := age.Decrypt(file, identity)
	if err != nil {
		t.Fatal("synthetic decryption")
	}
	plain, err := io.ReadAll(decoded)
	if err != nil || !bytes.Equal(plain, raw) {
		t.Fatal("encrypted original mismatch")
	}
	metadata, err := json.Marshal(descriptor)
	if err != nil {
		t.Fatal("descriptor")
	}
	for _, password := range source.Passwords {
		if bytes.Contains(metadata, []byte(password)) {
			t.Fatal("public descriptor leaked password")
		}
	}
	if _, err := Prepare(context.Background(), directory, public, fingerprint); err == nil {
		t.Fatal("existing custody replaced")
	}
	after, err := os.ReadFile(filepath.Join(directory, "credentials.json"))
	if err != nil || !bytes.Equal(raw, after) {
		t.Fatal("original mutated")
	}
}
func TestPrepareRejectsUnsafeAndConcurrentDestinations(t *testing.T) {
	parent, public, fingerprint, _ := fixture(t)
	if _, err := Prepare(context.Background(), filepath.Join(parent, "wrong"), public, "SHA256:foreign"); err == nil {
		t.Fatal("foreign recipient")
	}
	if _, err := os.Stat(filepath.Join(parent, "wrong")); !os.IsNotExist(err) {
		t.Fatal("created before recipient verification")
	}
	existing := filepath.Join(parent, "existing")
	if os.Mkdir(existing, 0700) != nil {
		t.Fatal("fixture")
	}
	if _, err := Prepare(context.Background(), existing, public, fingerprint); err == nil {
		t.Fatal("empty path adopted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Prepare(ctx, filepath.Join(parent, "canceled"), public, fingerprint); err == nil {
		t.Fatal("canceled")
	}
	broad := filepath.Join(parent, "broad")
	if os.Mkdir(broad, 0755) != nil || os.Chmod(broad, 0755) != nil {
		t.Fatal("fixture")
	}
	if _, err := Prepare(context.Background(), filepath.Join(broad, "new"), public, fingerprint); err == nil {
		t.Fatal("broad parent")
	}
	link := filepath.Join(parent, "alias")
	if os.Symlink(parent, link) != nil {
		t.Fatal("fixture")
	}
	if _, err := Prepare(context.Background(), filepath.Join(link, "new"), public, fingerprint); err == nil {
		t.Fatal("symlink parent")
	}
	directory := filepath.Join(parent, "race")
	cleanable(t, directory)
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		wg.Go(func() { _, err := Prepare(context.Background(), directory, public, fingerprint); results <- err })
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		if err == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatal("expected one exclusive initializer")
	}
}
