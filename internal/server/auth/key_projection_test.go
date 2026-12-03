package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/config"
)

func TestProjectedProductionMFAKey(t *testing.T) {
	cfg := config.Auth{KeyProjectionFile: filepath.Join(t.TempDir(), "auth.json"), KeyVersion: "018f0000-0000-7000-8000-000000000001"}
	raw := bytes.Repeat([]byte{17}, 32)
	sum := sha256.Sum256(raw)
	cfg.KeySHA256 = hex.EncodeToString(sum[:])
	body, err := json.Marshal(map[string]string{"purpose": "crmf-auth-mfa-v1", "version": cfg.KeyVersion, "key": base64.StdEncoding.EncodeToString(raw)})
	if err != nil {
		t.Fatal(err)
	}
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(cfg.KeyProjectionFile, data, 0600); err != nil {
			t.Fatal("synthetic fixture write")
		}
	}
	if _, err := LoadMFAKey(context.Background(), cfg); err == nil {
		t.Fatal("missing production key accepted")
	}
	if _, err := os.Stat(cfg.KeyProjectionFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("reader created missing material")
	}
	write(body)
	if runtime.GOOS != "linux" {
		if _, err := LoadMFAKey(context.Background(), cfg); err == nil {
			t.Fatal("POSIX production custody accepted on unsupported OS")
		}
		t.Skip("positive/perms/symlink assertions run in Linux test container")
	}
	key, err := LoadMFAKey(context.Background(), cfg)
	if err != nil || !bytes.Equal(key, raw) {
		t.Fatal("pinned Linux projection failed")
	}
	clear(key)
	for _, mutate := range []func(*config.Auth){func(c *config.Auth) { c.KeyVersion = "018f0000-0000-7000-8000-000000000002" }, func(c *config.Auth) { c.KeySHA256 = strings.Repeat("a", 64) }, func(c *config.Auth) { c.Development = true }, func(c *config.Auth) { c.KeyFile = cfg.KeyProjectionFile }, func(c *config.Auth) {
		c.KeyVaultSecretURL = "https://testvault.vault.azure.net/secrets/mfa/0123456789abcdef0123456789abcdef"
	}} {
		copy := cfg
		mutate(&copy)
		if key, err := LoadMFAKey(context.Background(), copy); err == nil || len(key) != 0 {
			t.Fatal("mismatched/mixed source accepted")
		}
	}
	for _, bad := range []string{"{partial", string(body) + "{}", strings.Replace(string(body), "crmf-auth-mfa-v1", "wrong-purpose", 1), `{"purpose":"wrong","purpose":"crmf-auth-mfa-v1","version":"` + cfg.KeyVersion + `","key":"` + base64.StdEncoding.EncodeToString(raw) + `"}`, strings.Replace(string(body), `"purpose":`, `"unexpected":"secret-invalid-input","purpose":`, 1), strings.Replace(string(body), base64.StdEncoding.EncodeToString(raw), strings.Repeat("A", 44), 1), strings.Repeat("x", 1025), "null", "[]"} {
		write([]byte(bad))
		key, err := LoadMFAKey(context.Background(), cfg)
		if err == nil || len(key) != 0 || strings.Contains(err.Error(), "secret-invalid-input") || strings.Contains(err.Error(), cfg.KeyProjectionFile) {
			t.Fatal("malformed key accepted or error leaked input")
		}
	}
	write(body)
	if err := os.Chmod(cfg.KeyProjectionFile, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadMFAKey(context.Background(), cfg); err == nil {
		t.Fatal("broad permissions accepted")
	}
	if err := os.Chmod(cfg.KeyProjectionFile, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(filepath.Dir(cfg.KeyProjectionFile), "link.json")
	if err := os.Symlink(cfg.KeyProjectionFile, link); err != nil {
		t.Fatal(err)
	}
	copy := cfg
	copy.KeyProjectionFile = link
	if _, err := LoadMFAKey(context.Background(), copy); err == nil {
		t.Fatal("symlink accepted")
	}
	copy.KeyProjectionFile = filepath.Dir(cfg.KeyProjectionFile)
	if _, err := LoadMFAKey(context.Background(), copy); err == nil {
		t.Fatal("directory accepted")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := LoadMFAKey(canceled, cfg); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
	unchanged, err := os.ReadFile(cfg.KeyProjectionFile)
	if err != nil || !bytes.Equal(unchanged, body) {
		t.Fatal("reader mutated source")
	}
}
