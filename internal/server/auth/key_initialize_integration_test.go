//go:build integration && linux

package auth

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/config"
	"github.com/crmf/crmf/internal/server/migrate"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Deliberately separate from newSessionFixture: NEVER migrate the developer's
// persistent control database just to test the forward-only production pin.
func TestProductionKeyIsolatedPostgres(t *testing.T) {
	if _, err := exec.LookPath("initdb"); err != nil {
		t.Skip("requires disposable PostgreSQL image")
	}
	if os.Geteuid() == 0 {
		t.Fatal("run as unprivileged user")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	base, err := os.MkdirTemp("", "pki-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(base) }()
	socket := filepath.Join(base, "socket")
	if os.Mkdir(socket, 0700) != nil {
		t.Fatal("socket fixture")
	}
	data := filepath.Join(base, "data")
	command := func(name string, args ...string) *exec.Cmd {
		c := exec.CommandContext(ctx, name, args...)
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "LANG=C.UTF-8"}
		c.Stderr = io.Discard
		return c
	}
	if command("initdb", "-D", data, "--auth-local=trust", "--auth-host=reject", "--no-locale", "-U", "fixture").Run() != nil {
		t.Fatal("isolated initdb failed")
	}
	if command("pg_ctl", "-D", data, "-l", filepath.Join(base, "server.log"), "-o", "-p 5432 -k "+socket+" -c listen_addresses='' -c max_connections=20 -c shared_buffers=16MB", "-w", "-t", "20", "start").Run() != nil {
		t.Fatal("isolated pg start failed")
	}
	defer func() {
		c := exec.Command("pg_ctl", "-D", data, "-m", "immediate", "-w", "-t", "10", "stop")
		c.Stdout = io.Discard
		c.Stderr = io.Discard
		_ = c.Run()
	}()
	connection := func(role, db string) string {
		u := url.URL{Scheme: "postgres", User: url.User(role), Host: "localhost:5432", Path: "/" + db}
		u.RawQuery = url.Values{"host": {socket}, "sslmode": {"disable"}}.Encode()
		return u.String()
	}
	admin, err := pgx.Connect(ctx, connection("fixture", "postgres"))
	if err != nil {
		t.Fatal("isolated admin")
	}
	defer func() { _ = admin.Close(ctx) }()
	if _, err = admin.Exec(ctx, "CREATE ROLE crmf_migrator LOGIN; CREATE ROLE crmf_auth LOGIN NOINHERIT; CREATE ROLE crmf_core LOGIN NOINHERIT"); err != nil {
		t.Fatal(err)
	}
	fresh := func(t *testing.T) (string, string) {
		t.Helper()
		name := "probe_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()+" OWNER crmf_migrator"); err != nil {
			t.Fatal(err)
		}
		dsn := connection("crmf_migrator", name)
		if err := migrate.Up(ctx, dsn, "control"); err != nil {
			t.Fatal(err)
		}
		return dsn, connection("crmf_auth", name)
	}
	private := func(t *testing.T) string {
		t.Helper()
		p := t.TempDir()
		if os.Chmod(p, 0700) != nil {
			t.Fatal("private fixture")
		}
		return p
	}
	t.Run("generation-pin-and-no-runtime-writes", func(t *testing.T) {
		dsn, authDSN := fresh(t)
		parent := private(t)
		directory := filepath.Join(parent, "custody")
		descriptor, err := InitializeProductionKey(ctx, dsn, directory)
		if err != nil {
			t.Fatal("fresh initialization failed")
		}
		cfg := config.Auth{KeyProjectionFile: descriptor.KeyFile, KeyVersion: descriptor.Version, KeySHA256: descriptor.SHA256}
		key, err := LoadMFAKey(ctx, cfg)
		if err != nil || len(key) != 32 {
			t.Fatal("generated envelope not readable by strict reader")
		}
		clear(key)
		original, err := os.ReadFile(descriptor.KeyFile)
		if err != nil {
			t.Fatal("synthetic key file")
		}
		defer clear(original)
		t.Run("project-original-key-only", func(t *testing.T) {
			if os.Geteuid() != 65532 {
				t.Skip("requires runtime UID projection fixture")
			}
			projected, err := ProjectProductionKey(ctx, dsn, descriptor.KeyFile, filepath.Join(parent, "api-runtime"))
			if err != nil {
				t.Fatal("native projection failed")
			}
			projectedCfg := cfg
			projectedCfg.KeyProjectionFile = projected.KeyFile
			fromProjection, err := LoadMFAKey(ctx, projectedCfg)
			if err != nil {
				t.Fatal("strict reader rejected projection")
			}
			defer clear(fromProjection)
			fromMaster, err := LoadMFAKey(ctx, cfg)
			if err != nil {
				t.Fatal("synthetic master read")
			}
			defer clear(fromMaster)
			if !bytes.Equal(fromProjection, fromMaster) || projected.Version != descriptor.Version || projected.SHA256 != descriptor.SHA256 {
				t.Fatal("projection changed original key/pins")
			}
			if _, err := ProjectProductionKey(ctx, dsn, descriptor.KeyFile, filepath.Dir(projected.KeyFile)); err == nil {
				t.Fatal("projection overwritten")
			}
			if _, err := ProjectProductionKey(ctx, authDSN, descriptor.KeyFile, filepath.Join(parent, "runtime-role")); err == nil {
				t.Fatal("auth runtime allowed to export")
			}
			otherDSN, _ := fresh(t)
			other, err := InitializeProductionKey(ctx, otherDSN, filepath.Join(parent, "foreign-master"))
			if err != nil {
				t.Fatal("foreign fixture")
			}
			if _, err := ProjectProductionKey(ctx, dsn, other.KeyFile, filepath.Join(parent, "wrong-key")); err == nil {
				t.Fatal("foreign master adopted")
			}
			// Reproject from a restored synthetic original; never generate a replacement.
			recovered := filepath.Join(parent, "recovered-original.json")
			if os.WriteFile(recovered, original, 0400) != nil {
				t.Fatal("recovery fixture")
			}
			restored, err := ProjectProductionKey(ctx, dsn, recovered, filepath.Join(parent, "recovered-runtime"))
			if err != nil || restored.SHA256 != descriptor.SHA256 {
				t.Fatal("original reprojection failed")
			}
		})
		service, err := Open(ctx, authDSN)
		if err != nil {
			t.Fatal(err)
		}
		defer service.Close()
		if service.VerifyProductionKey(ctx, descriptor.Version, descriptor.SHA256) != nil {
			t.Fatal("native DB pin rejected")
		}
		if service.VerifyProductionKey(ctx, uuid.NewString(), descriptor.SHA256) == nil || service.VerifyProductionKey(ctx, descriptor.Version, strings.Repeat("0", 64)) == nil {
			t.Fatal("wrong native DB pin accepted")
		}
		for _, path := range []string{directory, filepath.Join(parent, "replacement")} {
			if _, err := InitializeProductionKey(ctx, dsn, path); err == nil {
				t.Fatal("key regenerated")
			}
		}
		unchanged, err := os.ReadFile(descriptor.KeyFile)
		if err != nil || !bytes.Equal(original, unchanged) {
			t.Fatal("key changed")
		}
		clear(unchanged)
		if _, err := os.Lstat(filepath.Join(parent, "replacement")); !os.IsNotExist(err) {
			t.Fatal("refusal created output")
		}
		for _, sql := range []string{
			"SELECT auth.initialize_production_key('11111111-1111-4111-8111-111111111111',repeat('1',64))",
			"INSERT INTO auth.production_key_custody(key_version,key_sha256) VALUES('11111111-1111-4111-8111-111111111111',repeat('1',64))",
			"UPDATE auth.production_key_custody SET key_sha256=repeat('1',64)",
			"DELETE FROM auth.production_key_custody", "TRUNCATE auth.production_key_custody",
		} {
			_, err := service.pool.Exec(ctx, sql)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
				t.Fatalf("runtime custody write not denied: %v", err)
			}
		}
		owner, err := pgx.Connect(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = owner.Close(ctx) }()
		for _, sql := range []string{"UPDATE auth.production_key_custody SET key_sha256=repeat('1',64)", "DELETE FROM auth.production_key_custody", "TRUNCATE auth.production_key_custody"} {
			if _, err := owner.Exec(ctx, sql); err == nil {
				t.Fatal("immutable owner pin changed")
			}
		}
		var audits int
		if owner.QueryRow(ctx, "SELECT count(*) FROM core.audit_log WHERE action='auth.production_key_initialized'").Scan(&audits) != nil || audits != 1 {
			t.Fatal("missing initialization audit")
		}
	})
	for _, source := range []string{"identity", "bootstrap-marker", "future-auth-state", "unprivileged-role"} {
		t.Run(source, func(t *testing.T) {
			dsn, authDSN := fresh(t)
			owner, err := pgx.Connect(ctx, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = owner.Close(ctx) }()
			switch source {
			case "identity":
				_, err = owner.Exec(ctx, "INSERT INTO auth.users(id,email,name,status) VALUES($1,'synthetic@example.invalid','Synthetic','active')", uuid.New())
			case "bootstrap-marker":
				_, err = owner.Exec(ctx, "INSERT INTO auth.platform_bootstrap(admin_user_id) VALUES($1)", uuid.New())
			case "future-auth-state":
				_, err = owner.Exec(ctx, "CREATE TABLE auth.future_encrypted_state(payload text); INSERT INTO auth.future_encrypted_state VALUES ('synthetic only')")
			case "unprivileged-role":
				dsn = authDSN
			}
			if err != nil {
				t.Fatal(err)
			}
			directory := filepath.Join(private(t), "must-not-exist")
			if _, err := InitializeProductionKey(ctx, dsn, directory); err == nil {
				t.Fatal("nonfresh/runtime init accepted")
			}
			if _, err := os.Lstat(directory); !os.IsNotExist(err) {
				t.Fatal("refused init created material")
			}
		})
	}
	t.Run("filesystem-failure-rolls-back-pin", func(t *testing.T) {
		dsn, _ := fresh(t)
		parent := private(t)
		if os.Chmod(parent, 0500) != nil {
			t.Fatal("read-only parent")
		}
		defer func() { _ = os.Chmod(parent, 0700) }()
		if _, err := InitializeProductionKey(ctx, dsn, filepath.Join(parent, "custody")); err == nil {
			t.Fatal("filesystem failure confirmed initialization")
		}
		owner, err := pgx.Connect(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = owner.Close(ctx) }()
		var pins, audits int
		if owner.QueryRow(ctx, "SELECT count(*) FROM auth.production_key_custody").Scan(&pins) != nil || pins != 0 {
			t.Fatal("failed write committed a pin")
		}
		if owner.QueryRow(ctx, "SELECT count(*) FROM core.audit_log WHERE action='auth.production_key_initialized'").Scan(&audits) != nil || audits != 0 {
			t.Fatal("failed write committed successful audit")
		}
	})
	t.Run("concurrent-exclusive-creation", func(t *testing.T) {
		dsn, _ := fresh(t)
		parent := private(t)
		results := make(chan error, 8)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, err := InitializeProductionKey(ctx, dsn, filepath.Join(parent, uuid.NewString()))
				results <- err
			}()
		}
		close(start)
		wg.Wait()
		close(results)
		success := 0
		for err := range results {
			if err == nil {
				success++
			}
		}
		if success != 1 {
			t.Fatalf("want one initialized key, got %d", success)
		}
		entries, err := os.ReadDir(parent)
		if err != nil || len(entries) != 1 {
			t.Fatal("losing initialization left key files")
		}
	})
}
