//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

const linxFixtureMarker = "CRMF synthetic Linx cursor fixture v1"

type linxItem struct {
	id    int64
	stamp string // Raw synthetic local civil DATETIME; no UTC conversion under test.
	state string
}

func linxFixture(t *testing.T) (*sql.DB, context.Context) {
	t.Helper()
	if os.Getenv("CRMF_LINX_CURSOR_FIXTURE") != "1" {
		t.Skip("explicit disposable Linx cursor fixture not requested")
	}
	marker, err := os.ReadFile("/run/mysqld/linx-cursor-fixture")
	if err != nil || strings.TrimSpace(string(marker)) != linxFixtureMarker || os.Getuid() != 999 {
		t.Fatal("disposable Linx cursor fixture marker/identity unavailable")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	cfg := mysql.NewConfig()
	cfg.User = "root"
	cfg.Net = "unix"
	cfg.Addr = "/run/mysqld/linx-cursor-fixture.sock"
	cfg.DBName = "crmf_linx_cursor_fixture"
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = time.Second, 2*time.Second, 2*time.Second
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(3)
	t.Cleanup(func() { _ = db.Close() })
	var got, version string
	if err := db.QueryRowContext(ctx, "SELECT marker, VERSION() FROM fixture_metadata WHERE id=1").Scan(&got, &version); err != nil || got != linxFixtureMarker || !strings.HasPrefix(version, "10.4.34-MariaDB") {
		t.Fatal("unexpected disposable fixture metadata/version")
	}
	// DML is allowed only AFTER the fixed local socket, process/file/database
	// markers and version agree. No DSN, host, port or credential is configurable.
	linxExec(t, ctx, db, "DELETE FROM cancelamento_movment")
	linxExec(t, ctx, db, "DELETE FROM movment")
	return db, ctx
}

type linxExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func linxExec(t *testing.T, ctx context.Context, db linxExecutor, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, query, args...); err != nil {
		t.Fatal(err)
	}
}

func linxSeed(t *testing.T, ctx context.Context, db *sql.DB) {
	t.Helper()
	linxExec(t, ctx, db, `INSERT INTO movment(filial_id,movment_id,data_hora,cancelado) VALUES
		(11,1,'2026-04-01 10:00:00','N'),
		(11,2,'2026-04-01 11:00:00','N'),
		(11,3,'2026-04-01 12:00:00','N')`)
}

type linxQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func linxPage(t *testing.T, ctx context.Context, db linxQuerier, cursor *linxItem) []linxItem {
	t.Helper()
	query := `SELECT movment_id,data_hora,cancelado FROM movment FORCE INDEX(filial_id)
		WHERE filial_id=? AND data_hora>=? AND data_hora<?`
	args := []any{11, "2026-04-01", "2026-04-02"}
	if cursor != nil {
		query += " AND (data_hora>? OR (data_hora=? AND movment_id>?))"
		args = append(args, cursor.stamp, cursor.stamp, cursor.id)
	}
	query += " ORDER BY data_hora,movment_id LIMIT 2"
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	items := []linxItem{}
	for rows.Next() {
		var item linxItem
		if err := rows.Scan(&item.id, &item.stamp, &item.state); err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return items
}

func linxIDs(items []linxItem) []int64 {
	ids := make([]int64, len(items))
	for i, item := range items {
		ids[i] = item.id
	}
	return ids
}

func TestLinxCursorStableSnapshot(t *testing.T) {
	db, ctx := linxFixture(t)
	linxSeed(t, ctx, db)
	// This experiment proves only a stable synthetic source view. It does not
	// choose a production isolation/transaction lifetime or authorize deletion.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	first := linxPage(t, ctx, tx, nil)
	if !reflect.DeepEqual(linxIDs(first), []int64{1, 2}) {
		t.Fatalf("first page = %v", linxIDs(first))
	}
	linxExec(t, ctx, db, "UPDATE movment SET data_hora='2026-04-01 09:00:00' WHERE filial_id=11 AND movment_id=3")
	next := linxPage(t, ctx, tx, &first[1])
	if got := linxIDs(append(first, next...)); !reflect.DeepEqual(got, []int64{1, 2, 3}) {
		t.Fatalf("source snapshot lost an unseen moved item: got %v, want [1 2 3]", got)
	}
}

func linxRest(t *testing.T, ctx context.Context, db linxQuerier, first []linxItem) []linxItem {
	t.Helper()
	all := append([]linxItem{}, first...)
	for range 4 {
		var cursor *linxItem
		if len(all) != 0 {
			cursor = &all[len(all)-1]
		}
		page := linxPage(t, ctx, db, cursor)
		if len(page) == 0 {
			return all
		}
		all = append(all, page...)
	}
	t.Fatal("synthetic page budget exceeded; not complete")
	return nil
}

func TestLinxCursorTiesZeroAndNegativeKeys(t *testing.T) {
	db, ctx := linxFixture(t)
	linxExec(t, ctx, db, `INSERT INTO movment VALUES
		(11,-2,'2026-04-01 10:00:00','N'),(11,0,'2026-04-01 10:00:00','N'),
		(11,1,'2026-04-01 10:00:00','N'),(11,2,'2026-04-01 10:00:00','S'),
		(11,3,'2026-04-01 11:00:00','N'),(22,99,'2026-04-01 10:00:00','N')`)
	got := linxRest(t, ctx, db, nil)
	if !reflect.DeepEqual(linxIDs(got), []int64{-2, 0, 1, 2, 3}) || got[3].state != "S" {
		t.Fatalf("ties/state/store scope lost: %v", got)
	}
}

func TestLinxCursorReadCommittedCounterexamples(t *testing.T) {
	cases := []struct {
		name      string
		mutations []string
		observed  []int64
		current   []int64
	}{
		{"unseen_moves_before_cursor", []string{"UPDATE movment SET data_hora='2026-04-01 09:00:00' WHERE filial_id=11 AND movment_id=3"}, []int64{1, 2}, []int64{3, 1, 2}},
		{"seen_moves_after_cursor_duplicate", []string{"UPDATE movment SET data_hora='2026-04-01 13:00:00' WHERE filial_id=11 AND movment_id=1"}, []int64{1, 2, 3, 1}, []int64{2, 3, 1}},
		{"physical_delete_already_read", []string{"DELETE FROM movment WHERE filial_id=11 AND movment_id=1"}, []int64{1, 2, 3}, []int64{2, 3}},
		// Before/after source counts and delivered row count are all THREE.
		// Yet IDs1 and4 never coexist in any committed state (writer is atomic).
		{"matching_counts_but_no_single_snapshot", []string{
			"UPDATE movment SET data_hora='2026-04-01 09:00:00' WHERE filial_id=11 AND movment_id=3",
			"DELETE FROM movment WHERE filial_id=11 AND movment_id=1",
			"INSERT INTO movment VALUES(11,4,'2026-04-01 13:00:00','N')",
		}, []int64{1, 2, 4}, []int64{3, 2, 4}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, ctx := linxFixture(t)
			linxSeed(t, ctx, db)
			tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tx.Rollback() })
			first := linxPage(t, ctx, tx, nil)
			writer, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = writer.Rollback() })
			for _, query := range tc.mutations {
				linxExec(t, ctx, writer, query)
			}
			if err := writer.Commit(); err != nil {
				t.Fatal(err)
			}
			got := linxRest(t, ctx, tx, first)
			if !reflect.DeepEqual(linxIDs(got), tc.observed) {
				t.Fatalf("observed = %v, want %v", linxIDs(got), tc.observed)
			}
			if !reflect.DeepEqual(linxIDs(linxRest(t, ctx, db, nil)), tc.current) {
				t.Fatal("unexpected final committed set")
			}
		})
	}
}

func TestLinxCursorSnapshotCannotResumeInNewTransaction(t *testing.T) {
	db, ctx := linxFixture(t)
	linxSeed(t, ctx, db)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	first := linxPage(t, ctx, tx, nil)
	if len(first) != 2 {
		t.Fatal("unexpected first page")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	linxExec(t, ctx, db, "UPDATE movment SET data_hora='2026-04-01 09:00:00' WHERE filial_id=11 AND movment_id=3")
	resumed, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resumed.Rollback() })
	if next := linxPage(t, ctx, resumed, &first[1]); len(next) != 0 {
		t.Fatal("expected counterexample: prior snapshot is not resumable in a new transaction")
	}
	if len(linxRest(t, ctx, db, nil)) != 3 {
		t.Fatal("source item was not physically lost")
	}
}

func TestLinxCursorReadOnlySnapshotRejectsMutation(t *testing.T) {
	db, ctx := linxFixture(t)
	linxSeed(t, ctx, db)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	_, err = tx.ExecContext(ctx, "DELETE FROM movment WHERE filial_id=11 AND movment_id=1")
	var mysqlErr *mysql.MySQLError
	if !errors.As(err, &mysqlErr) || mysqlErr.Number != 1792 {
		t.Fatalf("expected read-only transaction error1792, got %v", err)
	}
	if len(linxRest(t, ctx, db, nil)) != 3 {
		t.Fatal("fixture changed after rejected mutation")
	}
}

func TestLinxCursorLateCancellationRefreshIsStoreBound(t *testing.T) {
	db, ctx := linxFixture(t)
	linxExec(t, ctx, db, `INSERT INTO movment VALUES
		(11,10,'2026-01-02 10:00:00','N'),(22,90,'2026-01-02 10:00:00','S')`)
	// Both mutations and the dependency become visible in one synthetic commit.
	writer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Rollback() })
	linxExec(t, ctx, writer, "UPDATE movment SET cancelado='S' WHERE filial_id=11 AND movment_id=10")
	linxExec(t, ctx, writer, "INSERT INTO movment VALUES(11,11,'2026-04-01 10:00:00','S')")
	linxExec(t, ctx, writer, "INSERT INTO cancelamento_movment VALUES(11,10,11,11,'N'),(22,90,11,11,'N')")
	if err := writer.Commit(); err != nil {
		t.Fatal(err)
	}
	hot := linxRest(t, ctx, db, nil)
	if !reflect.DeepEqual(linxIDs(hot), []int64{11}) {
		t.Fatal("unexpected hot scope")
	}
	rows, err := db.QueryContext(ctx, `SELECT x.filial_id,o.movment_id,o.cancelado
		FROM cancelamento_movment x FORCE INDEX(filial_movment_canc)
		LEFT JOIN movment o FORCE INDEX(PRIMARY) ON o.filial_id=x.filial_id AND o.movment_id=x.movment_id AND x.filial_id=?
		WHERE x.filial_id_canc=? AND x.movment_id_canc=? AND x.apagado='N'
		ORDER BY x.filial_id,x.movment_id LIMIT 2`, 11, 11, 11)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	origins, unresolved := 0, 0
	for rows.Next() {
		var store int
		var id sql.NullInt64
		var state sql.NullString
		if err := rows.Scan(&store, &id, &state); err != nil {
			t.Fatal(err)
		}
		if store == 11 {
			if !id.Valid || id.Int64 != 10 || state.String != "S" {
				t.Fatal("old original was not refreshed")
			}
			origins++
		} else {
			if id.Valid || state.Valid {
				t.Fatal("cross-store state leaked through dependency")
			}
			unresolved++ // NOT silently certified complete or inferred deleted.
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if origins != 1 || unresolved != 1 {
		t.Fatal("dependency coverage did not preserve unresolved cross-store relation")
	}
}

func TestLinxCursorSnapshotRetainsDeletedRowAndExcludesNewRow(t *testing.T) {
	db, ctx := linxFixture(t)
	linxSeed(t, ctx, db)
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	first := linxPage(t, ctx, tx, nil)
	writer, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Rollback() })
	linxExec(t, ctx, writer, "DELETE FROM movment WHERE filial_id=11 AND movment_id=1")
	linxExec(t, ctx, writer, "INSERT INTO movment VALUES(11,4,'2026-04-01 13:00:00','N')")
	if err := writer.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := linxIDs(linxRest(t, ctx, tx, first)); !reflect.DeepEqual(got, []int64{1, 2, 3}) {
		t.Fatalf("unstable snapshot: %v", got)
	}
	if got := linxIDs(linxRest(t, ctx, db, nil)); !reflect.DeepEqual(got, []int64{2, 3, 4}) {
		t.Fatalf("unexpected live state: %v", got)
	}
}

func TestLinxCursorOldFlagChangeHasNoHotSignal(t *testing.T) {
	db, ctx := linxFixture(t)
	linxExec(t, ctx, db, "INSERT INTO movment VALUES(11,10,'2026-01-02 10:00:00','N'),(11,20,'2026-04-01 10:00:00','N')")
	before := linxRest(t, ctx, db, nil)
	linxExec(t, ctx, db, "UPDATE movment SET cancelado='S' WHERE filial_id=11 AND movment_id=10")
	after := linxRest(t, ctx, db, nil)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("unexpected new hot signal in fixture")
	}
	var state string
	if err := db.QueryRowContext(ctx, "SELECT cancelado FROM movment WHERE filial_id=11 AND movment_id=10").Scan(&state); err != nil || state != "S" {
		t.Fatal("old-key change not applied")
	}
	var links int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM cancelamento_movment").Scan(&links); err != nil || links != 0 {
		t.Fatal("unexpected dependency signal")
	}
}

func TestLinxCursorWindowAbsenceDoesNotIdentifyDeletion(t *testing.T) {
	for _, deleted := range []bool{false, true} {
		name := "date_moved_outside_window"
		if deleted {
			name = "physically_deleted"
		}
		t.Run(name, func(t *testing.T) {
			db, ctx := linxFixture(t)
			linxExec(t, ctx, db, "INSERT INTO movment VALUES(11,30,'2026-04-01 10:00:00','N')")
			if deleted {
				linxExec(t, ctx, db, "DELETE FROM movment WHERE filial_id=11 AND movment_id=30")
			} else {
				linxExec(t, ctx, db, "UPDATE movment SET data_hora='2026-04-02 10:00:00' WHERE filial_id=11 AND movment_id=30")
			}
			if len(linxPage(t, ctx, db, nil)) != 0 {
				t.Fatal("expected identical empty window observations")
			}
			var stamp string
			err := db.QueryRowContext(ctx, "SELECT data_hora FROM movment WHERE filial_id=11 AND movment_id=30").Scan(&stamp)
			if deleted {
				if !errors.Is(err, sql.ErrNoRows) {
					t.Fatal("physical deletion not reproduced")
				}
			} else if err != nil || stamp != "2026-04-02 10:00:00" {
				t.Fatal("moved row identity was lost")
			}
		})
	}
}
