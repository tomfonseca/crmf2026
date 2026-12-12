package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/backup"
	"golang.org/x/crypto/ssh"
)

func TestProbeUsesOnlyPinnedPublicRecipient(t *testing.T) {
	// Match the production requirement for a canonical backup directory.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if os.Chmod(dir, 0700) != nil {
		t.Fatal("mode")
	}
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	recipient := filepath.Join(t.TempDir(), "recipient.pub")
	if os.WriteFile(recipient, ssh.MarshalAuthorizedKey(key), 0600) != nil {
		t.Fatal("public fixture")
	}
	args := []string{"probe", "--directory", dir, "--recipient-file", recipient, "--recipient-fingerprint", ssh.FingerprintSHA256(key)}
	var out strings.Builder
	if err = run(context.Background(), args, &out); err != nil {
		t.Fatal(err)
	}
	var m backup.Manifest
	if json.Unmarshal([]byte(out.String()), &m) != nil || m.Kind != "recovery-probe" {
		t.Fatal("probe receipt")
	}
	args[len(args)-1] = "SHA256:wrong"
	if err = run(context.Background(), args, &out); err == nil {
		t.Fatal("unpinned recipient accepted")
	}
	for _, args := range [][]string{nil, {"create", "--password", "secret-invalid"}, {"restore"}} {
		if err = run(context.Background(), args, &out); err == nil {
			t.Fatal("unknown command/secret flag accepted")
		}
	}
	if strings.Contains(out.String(), "PRIVATE KEY") || strings.Contains(out.String(), backup.ProbePayload) {
		t.Fatal("receipt leaked contents")
	}
}
func TestDumpEnvironmentFiltersSecretsAndUnsafeOptions(t *testing.T) {
	values := map[string]string{"PGPASSWORD": "secret-password", "PGOPTIONS": "secret-option", "PATH": os.Getenv("PATH")}
	if runtime.GOOS != "linux" {
		if _, err := dumpEnvironment(func(k string) string { return values[k] }); err == nil {
			t.Fatal("capture outside Linux accepted")
		}
		return
	}
	for _, name := range []string{"PGSERVICEFILE", "PGPASSFILE"} {
		path := filepath.Join(t.TempDir(), name)
		if os.WriteFile(path, []byte("synthetic"), 0600) != nil {
			t.Fatal("fixture")
		}
		values[name] = path
	}
	env, err := dumpEnvironment(func(k string) string { return values[k] })
	if err != nil || strings.Contains(strings.Join(env, "\n"), "secret-") {
		t.Fatal("child environment contains ambient secrets/options")
	}
	if os.Chmod(values["PGPASSFILE"], 0644) != nil {
		t.Fatal("mode")
	}
	if _, err = dumpEnvironment(func(k string) string { return values[k] }); err == nil {
		t.Fatal("public credential file accepted")
	}
}
