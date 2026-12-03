//go:build integration

package ledgerexperiment_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/readgeneration"
	"github.com/crmf/crmf/internal/readgeneration/ledgerexperiment"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func connect(t *testing.T, role string) *pgxpool.Pool {
	t.Helper()
	if os.Getenv("CRMF_GENERATION_LEDGER_FIXTURE") != "1" {
		t.Skip("disposable generation ledger fixture not requested")
	}
	host := os.Getenv("PGHOST")
	if !strings.HasPrefix(host, "/tmp/crmf-generation-ledger-") || !strings.HasSuffix(host, "/socket") || os.Getenv("PGDATABASE") != "crmf_generation_ledger_fixture" {
		t.Fatal("scratch socket fixture required")
	}
	// Explicit fields: no inherited URL, password, service, SSL or application roles.
	cfg, err := pgxpool.ParseConfig("host=/tmp port=55432 dbname=crmf_generation_ledger_fixture user=" + role + " sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Host = host
	cfg.ConnConfig.Password = ""
	cfg.MaxConns = 4
	cfg.MinConns = 0
	p, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func scenario(t *testing.T) (*ledgerexperiment.Ledger, *pgxpool.Pool, readgeneration.Manifest, []readgeneration.ObservedPart) {
	t.Helper()
	admin := connect(t, "postgres")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var marker string
	if err := admin.QueryRow(ctx, "SHOW cluster_name").Scan(&marker); err != nil || marker != "crmf-generation-ledger-fixture-v1" {
		t.Fatal("fixture marker missing")
	}
	b := readgeneration.Binding{TenantID: uuid.New(), StoreID: uuid.New(), DeviceID: uuid.New()}
	if _, err := admin.Exec(ctx, "INSERT INTO generation_lab.authorities(tenant_id,store_id,device_id) VALUES($1,$2,$3)", b.TenantID, b.StoreID, b.DeviceID); err != nil {
		t.Fatal(err)
	}
	l, err := ledgerexperiment.New(ctx, connect(t, "crmf_generation_lab_runtime"))
	if err != nil {
		t.Fatal(err)
	}
	part := readgeneration.Part{Index: 1, ID: uuid.New(), Rows: 1, Bytes: 3, SHA256: [32]byte{1}}
	m := readgeneration.Manifest{Version: 1, Binding: b, ID: uuid.New(), Sequence: 1, From: "2026-04-01", To: "2026-04-01", Timezone: "America/Sao_Paulo", Connector: "synthetic-v1", Stream: "sales_items", Track: "cold", Rows: 1, Bytes: 3, Parts: []readgeneration.Part{part}}
	o := []readgeneration.ObservedPart{{Binding: b, GenerationID: m.ID, Part: part}}
	return l, admin, m, o
}

func effect(m readgeneration.Manifest, value string) ledgerexperiment.Work {
	return func(ctx context.Context, tx ledgerexperiment.WorkTx) error {
		_, err := tx.Exec(ctx, "INSERT INTO generation_lab.synthetic_effects(tenant_id,store_id,value) VALUES($1,$2,$3) ON CONFLICT(tenant_id,store_id) DO UPDATE SET value=excluded.value", m.Binding.TenantID, m.Binding.StoreID, value)
		return err
	}
}

func successor(m readgeneration.Manifest, sequence uint64) (readgeneration.Manifest, []readgeneration.ObservedPart) {
	m.ID = uuid.New()
	m.Sequence = sequence
	m.Parts = append([]readgeneration.Part(nil), m.Parts...)
	m.Parts[0].ID = uuid.New()
	return m, []readgeneration.ObservedPart{{Binding: m.Binding, GenerationID: m.ID, Part: m.Parts[0]}}
}

func TestLateGenerationCannotRegressSyntheticEffect(t *testing.T) {
	l, admin, old, oldParts := scenario(t)
	newer, parts := successor(old, 2)
	// Different windows still share the conservative STORE fence.
	newer.From = "2026-03-01"
	newer.To = "2026-03-01"
	if _, err := l.Execute(context.Background(), newer.Binding, newer, parts, effect(newer, "newer")); err != nil {
		t.Fatal(err)
	}
	calls := 0
	got, err := l.Execute(context.Background(), old.Binding, old, oldParts, func(context.Context, ledgerexperiment.WorkTx) error { calls++; return nil })
	if !errors.Is(err, ledgerexperiment.ErrStale) || got != (ledgerexperiment.Result{}) || calls != 0 {
		t.Fatalf("late generation admitted: %+v calls=%d err=%v", got, calls, err)
	}
	var value string
	if err := admin.QueryRow(context.Background(), "SELECT value FROM generation_lab.synthetic_effects WHERE tenant_id=$1 AND store_id=$2", old.Binding.TenantID, old.Binding.StoreID).Scan(&value); err != nil || value != "newer" {
		t.Fatalf("synthetic consumer state regressed: %q %v", value, err)
	}
}

func TestCommittedReplaySurvivesNewPool(t *testing.T) {
	l, _, m, o := scenario(t)
	ctx := context.Background()
	first, err := l.Execute(ctx, m.Binding, m, o, effect(m, "first"))
	if err != nil || first.Replay || first.ID != m.ID {
		t.Fatalf("first commit: %+v %v", first, err)
	}
	reopened, err := ledgerexperiment.New(ctx, connect(t, "crmf_generation_lab_runtime"))
	if err != nil {
		t.Fatal(err)
	}
	status, err := reopened.Inspect(ctx, m.Binding, m.ID)
	if err != nil || status.ID != m.ID || status.Digest != first.Digest {
		t.Fatalf("durable positive inspection: %+v %v", status, err)
	}
	calls := 0
	replay, err := reopened.Execute(ctx, m.Binding, m, o, func(context.Context, ledgerexperiment.WorkTx) error { calls++; return nil })
	if err != nil || !replay.Replay || calls != 0 {
		t.Fatalf("replay repeated work: %+v calls=%d err=%v", replay, calls, err)
	}
}
