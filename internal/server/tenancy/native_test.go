package tenancy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func nativeFixture(t *testing.T) (*NativeFiles, string, uuid.UUID) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("production native custody requires Linux; tested in isolated Linux container")
	}
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	directory := filepath.Join(parent, "custody")
	namespace, err := InitializeNativeCustody(context.Background(), directory)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewNativeFiles(directory, namespace)
	if err != nil {
		t.Fatal(err)
	}
	return store, directory, namespace
}
func TestNativeCustodyDurableExclusiveAndPinned(t *testing.T) {
	s, directory, namespace := nativeFixture(t)
	ctx := context.Background()
	id := uuid.New()
	slug := "native_synthetic"
	if _, err := InitializeNativeCustody(ctx, directory); !errors.Is(err, ErrConflict) {
		t.Fatal("existing namespace replaced")
	}
	if _, err := NewNativeFiles(directory, uuid.New()); err == nil {
		t.Fatal("namespace mismatch accepted")
	}
	if _, err := s.Get(ctx, id, slug, ""); !errors.Is(err, ErrCredentialMissing) {
		t.Fatal("missing credential state")
	}
	var wg sync.WaitGroup
	var mutex sync.Mutex
	created, conflicts := 0, 0
	var winner Credential
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			c, err := s.Create(ctx, id, slug)
			mutex.Lock()
			defer mutex.Unlock()
			switch {
			case err == nil:
				created++
				winner = c
			case errors.Is(err, ErrConflict):
				conflicts++
			default:
				t.Error("exclusive publication failed")
			}
		})
	}
	wg.Wait()
	if created != 1 || conflicts != 7 {
		t.Fatal("no-replace publication failed")
	}
	reopened, err := NewNativeFiles(directory, namespace)
	if err != nil {
		t.Fatal(err)
	}
	c, err := reopened.Get(ctx, id, slug, winner.Version)
	if err != nil || !validCredential(c, id) || c.Password != winner.Password {
		t.Fatal("durable pinned material changed")
	}
	if _, err := s.Get(ctx, uuid.New(), slug, c.Version); err == nil {
		t.Fatal("foreign tenant read")
	}
	if _, err := s.Get(ctx, id, slug, "wrong-version"); err == nil {
		t.Fatal("wrong version read")
	}
	for _, bad := range []string{"../escape", "UPPER", "x/y", "aa"} {
		if _, err := s.Create(ctx, id, bad); !errors.Is(err, ErrInvalid) {
			t.Fatal("unsafe name accepted")
		}
	}
	// An envelope copied under a different slug is not adopted.
	raw, err := os.ReadFile(filepath.Join(directory, secretName(slug)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	defer clear(raw)
	if err = os.WriteFile(filepath.Join(directory, secretName("another_slug")+".json"), raw, 0400); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Get(ctx, id, "another_slug", c.Version); err == nil {
		t.Fatal("foreign slug envelope adopted")
	}
	matches, _ := filepath.Glob(filepath.Join(directory, ".native-pending-*"))
	if len(matches) != 0 {
		t.Fatal("pending material leaked")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = s.Create(canceled, uuid.New(), "canceled_slug"); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}
func TestNativeCustodyCorruptionAndFilesystemGuards(t *testing.T) {
	s, directory, _ := nativeFixture(t)
	ctx := context.Background()
	id := uuid.New()
	slug := "native_synthetic"
	c, err := s.Create(ctx, id, slug)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, secretName(slug)+".json")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(original)
	replace := func(data []byte) {
		t.Helper()
		if os.Chmod(path, 0600) != nil || os.WriteFile(path, data, 0600) != nil {
			t.Fatal("synthetic corruption failed")
		}
	}
	for _, body := range []string{"{partial", string(original) + "{}", strings.Replace(string(original), "crmf-tenant-role-v1", "wrong", 1), strings.Replace(string(original), `"purpose":`, `"purpose":"duplicate","purpose":`, 1), strings.Repeat("x", 2049)} {
		replace([]byte(body))
		if _, err = s.Get(ctx, id, slug, c.Version); !errors.Is(err, ErrUnavailable) {
			t.Fatal("corruption became missing/success")
		}
		if _, err = s.Create(ctx, id, slug); !errors.Is(err, ErrConflict) {
			t.Fatal("corrupt credential replaced")
		}
	}
	replace(original)
	if os.Chmod(path, 0644) != nil {
		t.Fatal("chmod")
	}
	if _, err = s.Get(ctx, id, slug, c.Version); err == nil {
		t.Fatal("broad permissions accepted")
	}
	if os.Remove(path) != nil || os.Symlink(filepath.Join(directory, ".namespace"), path) != nil {
		t.Fatal("symlink fixture")
	}
	if _, err = s.Get(ctx, id, slug, c.Version); err == nil {
		t.Fatal("symlink read")
	}
	if _, err = s.Create(ctx, id, slug); !errors.Is(err, ErrConflict) {
		t.Fatal("symlink overwritten")
	}
	if os.Chmod(directory, 0755) != nil {
		t.Fatal("chmod directory")
	}
	if _, err = s.Create(ctx, uuid.New(), "another_slug"); err == nil {
		t.Fatal("broad directory accepted")
	}
	if os.Chmod(directory, 0700) != nil {
		t.Fatal("restore directory mode")
	}
	marker := filepath.Join(directory, ".namespace")
	if os.Chmod(marker, 0600) != nil || os.WriteFile(marker, []byte("wrong"), 0600) != nil {
		t.Fatal("marker fixture")
	}
	if _, err = s.Get(ctx, id, slug, c.Version); err == nil {
		t.Fatal("marker changed after construction")
	}
}
func TestNativeCustodyNoAdoptionAndEnvironment(t *testing.T) {
	_, directory, namespace := nativeFixture(t)
	parent := t.TempDir()
	if err := os.Chmod(parent, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := InitializeNativeCustody(context.Background(), filepath.Join(parent, "unsafe")); err == nil {
		t.Fatal("broad parent accepted")
	}
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(parent, "existing")
	if os.Mkdir(empty, 0700) != nil {
		t.Fatal("mkdir")
	}
	if _, err := InitializeNativeCustody(context.Background(), empty); !errors.Is(err, ErrConflict) {
		t.Fatal("adopted existing directory")
	}
	if _, err := NewNativeFiles(empty, namespace); err == nil {
		t.Fatal("adopted unmarked directory")
	}
	values := map[string]string{"APP_ENV": "production", "TENANT_VPS_CUSTODY_DIR": directory, "TENANT_VPS_CUSTODY_ID": namespace.String()}
	load := func() (Credentials, error) {
		return CredentialsFromEnvironment(func(k string) string { return values[k] })
	}
	if _, err := load(); err != nil {
		t.Fatal("explicit production source rejected")
	}
	for _, change := range []struct{ key, value string }{{"APP_ENV", "development"}, {"APP_ENV", ""}, {"TENANT_VPS_CUSTODY_ID", ""}, {"TENANT_VPS_CUSTODY_ID", uuid.NewString()}, {"TENANT_CREDENTIALS_DIR", directory}, {"TENANT_KEYVAULT_URL", "https://testvault.vault.azure.net"}} {
		old := values[change.key]
		values[change.key] = change.value
		if _, err := load(); err == nil {
			t.Fatal("unsafe source selection accepted")
		}
		values[change.key] = old
	}
}
