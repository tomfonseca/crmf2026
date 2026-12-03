//go:build integration

package integration

import (
	"context"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/crmf/crmf/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Runs only against the disposable integration database; all DDL is rolled back.
func testPlanPolicyMigration(t *testing.T, ctx context.Context, conn *pgx.Conn) {
	t.Helper()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `ALTER TABLE core.plans
		DROP CONSTRAINT plans_sync_interval_bounds,
		DROP CONSTRAINT plans_history_months_bounds,
		DROP CONSTRAINT plans_realtime_interval`); err != nil {
		t.Fatal(err)
	}
	legacy := uuid.New()
	if _, err := tx.Exec(ctx, "INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,history_months) VALUES($1,$2,'Synthetic legacy',0,9,13)", legacy, legacy.String()); err != nil {
		t.Fatal(err)
	}
	sql, err := fs.ReadFile(migrations.Files, "control/00035_plan_policy_bounds.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, strings.Split(string(sql), "-- +goose Down")[0]); err != nil {
		t.Fatal("NOT VALID must preserve legacy rows", err)
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM pg_constraint WHERE conrelid='core.plans'::regclass AND conname IN ('plans_sync_interval_bounds','plans_history_months_bounds','plans_realtime_interval') AND NOT convalidated").Scan(&count); err != nil || count != 3 {
		t.Fatal("constraints must remain NOT VALID", count, err)
	}
	if _, err := tx.Exec(ctx, "SAVEPOINT probe"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE core.plans SET name='Still invalid' WHERE id=$1", legacy); err == nil {
		t.Fatal("invalid legacy edit accepted")
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT probe"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		sync, history   int
		realtime, valid bool
	}{
		{9, 1, true, false}, {10, 1, true, true}, {86400, 12, false, true}, {86401, 12, true, false},
		{60, 0, false, false}, {60, 1, false, true}, {60, 12, false, true}, {60, 13, false, false},
		{30, 1, false, false}, {30, 1, true, true}, {31, 1, false, true},
	} {
		id := uuid.New()
		modules := []string{"core"}
		if tc.realtime {
			modules = append(modules, "realtime")
		}
		_, queryErr := tx.Exec(ctx, "INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,history_months,modules) VALUES($1,$2,'Synthetic policy',0,$3,$4,$5)", id, id.String(), tc.sync, tc.history, modules)
		if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT probe"); err != nil {
			t.Fatal(err)
		}
		var pgErr *pgconn.PgError
		if (tc.valid && queryErr != nil) || (!tc.valid && (!errors.As(queryErr, &pgErr) || pgErr.Code != "23514")) {
			t.Fatalf("sync=%d history=%d realtime=%v: unexpected constraint result", tc.sync, tc.history, tc.realtime)
		}
	}
}
