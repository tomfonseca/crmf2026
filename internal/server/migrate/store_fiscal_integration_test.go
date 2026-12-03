//go:build integration && linux

package migrate

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/crmf/crmf/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"
)

// Never upgrades persistent DEV/production databases. Creates its own Unix-only
// cluster and starts at 00022 to exercise preservation of incomplete legacy rows.
func TestStoreFiscalForwardMigrationIsolated(t *testing.T) {
	if _, err := exec.LookPath("initdb"); err != nil {
		t.Skip("requires disposable PostgreSQL image")
	}
	if os.Geteuid() == 0 {
		t.Fatal("run fixture as unprivileged user")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	base := t.TempDir()
	socket := filepath.Join(base, "socket")
	data := filepath.Join(base, "data")
	if os.Mkdir(socket, 0700) != nil {
		t.Fatal("fixture socket")
	}
	run := func(name string, args ...string) error {
		c := exec.CommandContext(ctx, name, args...)
		c.Env = []string{"PATH=" + os.Getenv("PATH"), "LANG=C.UTF-8"}
		c.Stderr = io.Discard
		return c.Run()
	}
	if run("initdb", "-D", data, "--auth-local=trust", "--auth-host=reject", "--no-locale", "-U", "fixture") != nil {
		t.Fatal("fixture initdb")
	}
	if run("pg_ctl", "-D", data, "-l", filepath.Join(base, "server.log"), "-o", "-p 5432 -k "+socket+" -c listen_addresses='' -c shared_buffers=16MB -c max_connections=20", "-w", "-t", "20", "start") != nil {
		t.Fatal("fixture start")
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
		t.Fatal("fixture admin")
	}
	defer admin.Close(ctx)
	for _, q := range []string{"CREATE ROLE crmf_migrator LOGIN; CREATE ROLE crmf_auth NOINHERIT; CREATE ROLE crmf_core NOINHERIT", "CREATE DATABASE fiscal OWNER crmf_migrator"} {
		if _, err := admin.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	dsn := connection("crmf_migrator", "fiscal")
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	files, err := fs.Sub(migrations.Files, "control")
	if err != nil {
		t.Fatal(err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.UpTo(ctx, 22); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	execSQL := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	execSQL(`INSERT INTO core.tenants(id,slug,legal_name,cnpj,status,schema_name,db_role) VALUES('00000000-0000-7000-8000-000000000001','legacy','Synthetic legacy network','legacy-document','active','t_legacy','r_legacy'); INSERT INTO core.stores(id,tenant_id,code,name,status) VALUES('00000000-0000-7000-8000-000000000002','00000000-0000-7000-8000-000000000001','old','Synthetic legacy store','active')`)
	if _, err = provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = provider.Up(ctx); err != nil {
		t.Fatal("repeat migration", err)
	}
	var networkDocument string
	var legacyMissing bool
	if conn.QueryRow(ctx, `SELECT t.cnpj,s.cnpj IS NULL FROM core.tenants t JOIN core.stores s ON s.tenant_id=t.id WHERE t.slug='legacy'`).Scan(&networkDocument, &legacyMissing) != nil || networkDocument != "legacy-document" || !legacyMissing {
		t.Fatal("legacy identity/document changed")
	}
	for _, slug := range []string{"new_a", "new_b"} {
		execSQL(`INSERT INTO core.tenants(id,slug,legal_name,status,schema_name,db_role) VALUES(gen_random_uuid(),$1,'Synthetic documentless network','active','t_'||$1,'r_'||$1)`, slug)
	}
	for _, document := range []any{nil, "", "123", "0000000000019x"} {
		_, err = conn.Exec(ctx, `INSERT INTO core.stores(id,tenant_id,code,name,status,cnpj) VALUES(gen_random_uuid(),'00000000-0000-7000-8000-000000000001','invalid','Synthetic invalid','active',$1)`, document)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Fatal("new store accepted missing/malformed fiscal identity", err)
		}
	}
	_, err = conn.Exec(ctx, `UPDATE core.stores SET name='Synthetic changed' WHERE code='old'`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
		t.Fatal("legacy update bypassed required document", err)
	}
	execSQL(`UPDATE core.stores SET cnpj='00000000000191',name='Synthetic corrected' WHERE code='old'`)
	execSQL(`INSERT INTO core.stores(id,tenant_id,code,name,status,cnpj) VALUES(gen_random_uuid(),'00000000-0000-7000-8000-000000000001','new','Synthetic new','active','ABCDEFGHIJKL00')`)
	var count int
	if conn.QueryRow(ctx, "SELECT count(*) FROM core.stores").Scan(&count) != nil || count != 2 {
		t.Fatal("store preservation/canonical insertion")
	}
}
