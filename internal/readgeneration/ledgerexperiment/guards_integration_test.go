//go:build integration

package ledgerexperiment_test

import (
	"context"
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/readgeneration/ledgerexperiment"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRuntimeCannotCreateOrRotateFixtureAuthority(t *testing.T) {
	_, _, m, _ := scenario(t)
	p := connect(t, "crmf_generation_lab_runtime")
	ctx := context.Background()
	probes := []string{
		"INSERT INTO generation_lab.authorities(tenant_id,store_id,device_id) VALUES($1,$2,$3)",
		"UPDATE generation_lab.authorities SET device_id=$3 WHERE tenant_id=$1 AND store_id=$2",
	}
	for _, sql := range probes {
		_, err := p.Exec(ctx, sql, m.Binding.TenantID, m.Binding.StoreID, m.Binding.DeviceID)
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatalf("runtime authority mutation not denied: %v", err)
		}
	}
}

func TestRoleMembershipInvalidatesExistingLedger(t *testing.T) {
	l, admin, m, o := scenario(t)
	ctx := context.Background()
	if _, e := l.Execute(ctx, m.Binding, m, o, effect(m, "before-membership")); e != nil {
		t.Fatal(e)
	}
	// Unique to this disposable cluster/test, no real identities or roles.
	const name = "crmf_generation_lab_extra_membership"
	if _, e := admin.Exec(ctx, "CREATE ROLE "+name+" NOLOGIN"); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, e := admin.Exec(ctx, "REVOKE "+name+" FROM crmf_generation_lab_runtime; DROP ROLE "+name); e != nil {
			t.Error(e)
		}
	}()
	if _, e := admin.Exec(ctx, "GRANT "+name+" TO crmf_generation_lab_runtime"); e != nil {
		t.Fatal(e)
	}
	if _, e := ledgerexperiment.New(ctx, connect(t, "crmf_generation_lab_runtime")); !errors.Is(e, ledgerexperiment.ErrUnavailable) {
		t.Fatal("membership accepted by constructor", e)
	}
	if r, e := l.Execute(ctx, m.Binding, m, o, effect(m, "bad")); !errors.Is(e, ledgerexperiment.ErrUnavailable) || r != (ledgerexperiment.Result{}) {
		t.Fatal("existing ledger ignored role membership", r, e)
	}
	if r, e := l.Inspect(ctx, m.Binding, m.ID); !errors.Is(e, ledgerexperiment.ErrUnconfirmed) || r != (ledgerexperiment.Result{}) {
		t.Fatal("inspection ignored changed role membership", r, e)
	}
}
