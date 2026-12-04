//go:build integration && linux

package deviceauth_test

import (
	"database/sql"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/crmf/crmf/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pressly/goose/v3"
)

func TestSourceBindingForwardMigration(t *testing.T) {
	f := setup(t) // Verifies nonce-owned, network-disabled disposable PostgreSQL.
	for _, kind := range []string{"empty", "history", "conflict", "same_store_history"} {
		t.Run(kind, func(t *testing.T) {
			ctx := f.ctx
			root, err := pgx.Connect(ctx, "host="+os.Getenv("PGHOST")+" port=55432 user=postgres dbname=postgres sslmode=disable")
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close(ctx)
			name := "binding_" + strings.ReplaceAll(uuid.NewString(), "-", "")
			if _, err = root.Exec(ctx, `CREATE DATABASE `+name+` OWNER crmf_migrator`); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, e := root.Exec(ctx, `DROP DATABASE `+name); e != nil {
					t.Error(e)
				}
			}()
			dsn := "host=" + os.Getenv("PGHOST") + " port=55432 user=crmf_migrator dbname=" + name + " sslmode=disable"
			db, err := sql.Open("pgx", dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			files, err := fs.Sub(migrations.Files, "control")
			if err != nil {
				t.Fatal(err)
			}
			provider, err := goose.NewProvider(goose.DialectPostgres, db, files)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = provider.UpTo(ctx, 37); err != nil {
				t.Fatal(err)
			}
			conn, err := pgx.Connect(ctx, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close(ctx)
			execSQL := func(q string, args ...any) {
				t.Helper()
				if _, e := conn.Exec(ctx, q, args...); e != nil {
					t.Fatal(e)
				}
			}
			tenant, store, user := uuid.New(), uuid.New(), uuid.New()
			if kind != "empty" {
				execSQL(`INSERT INTO core.tenants(id,slug,legal_name,status,schema_name,db_role) VALUES($1,'synthetic','Synthetic','active','t_synthetic','r_synthetic')`, tenant)
				execSQL(`INSERT INTO core.stores(id,tenant_id,code,name,status,cnpj) VALUES($1,$2,'one','Synthetic','active','00000000000191')`, store, tenant)
				execSQL(`INSERT INTO auth.users(id,email,name,status) VALUES($1,'migration@example.invalid','Synthetic','active')`, user)
				for i, state := range []string{"cancelled", "paired", "pending"} {
					pair, device := uuid.New(), uuid.New()
					execSQL(`INSERT INTO core.pairing_codes(id,code_hash,store_id,expires_at) VALUES($1,$2,$3,clock_timestamp()+interval '1 hour')`, pair, []byte(strings.Repeat(string(rune('a'+i)), 32)), store)
					execSQL(`INSERT INTO core.device_enrollments(id,tenant_id,store_id,pairing_id,name,status,created_by,source_store,created_at) VALUES($1,$2,$3,$4,'Synthetic',$5,$6,$7,'2026-01-01Z')`, device, tenant, store, pair, state, user, i+1)
				}
				if kind == "conflict" || kind == "same_store_history" {
					execSQL(`DROP INDEX core.device_source_binding_unique`)
					other := store
					if kind == "conflict" {
						other = uuid.New()
						execSQL(`INSERT INTO core.stores(id,tenant_id,code,name,status,cnpj) VALUES($1,$2,'two','Synthetic other','active','00000000000272')`, other, tenant)
					}
					pair := uuid.New()
					execSQL(`INSERT INTO core.pairing_codes(id,code_hash,store_id,expires_at) VALUES($1,$2,$3,clock_timestamp()+interval '1 hour')`, pair, []byte(strings.Repeat("z", 32)), other)
					execSQL(`INSERT INTO core.device_enrollments(id,tenant_id,store_id,pairing_id,name,status,created_by,source_store) VALUES($1,$2,$3,$4,'Synthetic','cancelled',$5,1)`, uuid.New(), tenant, other, pair, user)
					// Same-store duplicate history is legal for the new model; recreate a
					// nonunique historical lookup to model a previously relaxed deployment.
					execSQL(`CREATE INDEX device_source_binding_unique ON core.device_enrollments(tenant_id,source_store)`)
				}
			}
			_, err = provider.UpTo(ctx, 38)
			if kind == "conflict" {
				if err == nil || !strings.Contains(err.Error(), "conflicting device source bindings") {
					t.Fatal("ambiguous backfill did not fail clearly", err)
				}
				var absent bool
				if e := conn.QueryRow(ctx, `SELECT to_regclass('core.device_source_bindings') IS NULL`).Scan(&absent); e != nil || !absent {
					t.Fatal("failed migration partially applied", e)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = provider.UpTo(ctx, 38); err != nil {
				t.Fatal("repeat migration", err)
			}
			var count int
			if err = conn.QueryRow(ctx, `SELECT count(*) FROM core.device_source_bindings`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			want := 3
			if kind == "empty" {
				want = 0
			}
			if count != want {
				t.Fatalf("backfill count=%d want=%d", count, want)
			}
			if kind != "empty" {
				var preserved bool
				if err = conn.QueryRow(ctx, `SELECT bool_and(store_id=$1 AND created_at='2026-01-01Z') FROM core.device_source_bindings`, store).Scan(&preserved); err != nil || !preserved {
					t.Fatal("backfill changed owner or timestamp", err)
				}
			}
			if _, err = provider.Down(ctx); err == nil || !strings.Contains(err.Error(), "preserve original device source bindings") {
				t.Fatal("unsafe rollback accepted", err)
			}
		})
	}
}
