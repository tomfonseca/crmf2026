//go:build integration && linux

package integration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/migrate"
	"github.com/crmf/crmf/internal/server/tenancy"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestNativeTenantProjectionIsolated(t *testing.T) {
	if os.Getenv("CRMF_ISOLATED_PG_PROJECTIONS") != "1" || os.Geteuid() != 65532 {
		t.Skip("explicit isolated PostgreSQL/runtime UID fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for _, m := range []struct{ dsn, scope string }{{tenancyControl, "control"}, {tenancyAnalytics, "platform"}} {
		if err := migrate.Up(ctx, m.dsn, m.scope); err != nil {
			t.Fatal(err)
		}
	}
	admin, err := pgx.Connect(ctx, tenancyControl)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close(ctx) }()
	parent := t.TempDir()
	if os.Chmod(parent, 0700) != nil {
		t.Fatal("private fixture")
	}
	ns, err := tenancy.InitializeNativeCustody(ctx, filepath.Join(parent, "master-tenants"))
	if err != nil {
		t.Fatal(err)
	}
	source, err := tenancy.NewNativeFiles(filepath.Join(parent, "master-tenants"), ns)
	if err != nil {
		t.Fatal(err)
	}
	provisioner, err := tenancy.OpenProvisioner(ctx, tenancyControl, tenancyAnalytics, source)
	if err != nil {
		t.Fatal(err)
	}
	defer provisioner.Close()
	plan := uuid.New()
	_, err = admin.Exec(ctx, "INSERT INTO core.plans(id,code,name,price_cents,sync_interval_seconds,max_stores,max_users,history_months) VALUES($1,$2,'Synthetic projection plan',0,180,3,5,12)", plan, "p_"+strings.ReplaceAll(plan.String(), "-", ""))
	if err != nil {
		t.Fatal(err)
	}
	// This whole cluster is discarded by the harness, never a partner schema/role.
	var tenants []tenancy.ProvisionResult
	for range 2 {
		token := strings.ReplaceAll(uuid.NewString(), "-", "")
		result, err := provisioner.Provision(ctx, tenancy.ProvisionInput{Slug: "px_" + token, LegalName: "Synthetic only", CNPJ: strings.ToUpper(token[:12]) + "00", PlanID: plan})
		if err != nil {
			t.Fatal(err)
		}
		tenants = append(tenants, result)
	}
	chosen, other := tenants[0], tenants[1]
	original, err := source.Get(ctx, chosen.ID, chosen.Slug, "")
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(parent, "api-projection")
	descriptor, err := tenancy.ProjectNativeCredentials(ctx, tenancyControl, source, []uuid.UUID{chosen.ID}, output)
	if err != nil {
		t.Fatal("native projection failed")
	}
	projected, err := tenancy.NewProjectedCredentials(descriptor.File)
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := projected.Get(ctx, chosen.ID, chosen.Slug, original.Version)
	if err != nil || recovered.Password != original.Password {
		t.Fatal("projection did not preserve original binding/password")
	}
	otherSecret, err := source.Get(ctx, other.ID, other.Slug, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := projected.Get(ctx, other.ID, other.Slug, otherSecret.Version); err == nil {
		t.Fatal("unselected tenant exposed")
	}
	if _, err := projected.Create(ctx, chosen.ID, chosen.Slug); err == nil {
		t.Fatal("runtime projection writable")
	}
	if _, err := tenancy.ProjectNativeCredentials(ctx, tenancyControl, source, []uuid.UUID{chosen.ID}, output); err == nil {
		t.Fatal("existing projection replaced")
	}
	for _, ids := range [][]uuid.UUID{nil, {uuid.Nil}, {chosen.ID, chosen.ID}, {uuid.New()}} {
		if _, err := tenancy.ProjectNativeCredentials(ctx, tenancyControl, source, ids, filepath.Join(parent, uuid.NewString())); err == nil {
			t.Fatal("unknown/invalid selection accepted")
		}
	}
	if _, err := tenancy.ProjectNativeCredentials(ctx, tenancyCore, source, []uuid.UUID{chosen.ID}, filepath.Join(parent, "ordinary-role")); err == nil {
		t.Fatal("runtime role exported global custody")
	}
	if _, err := admin.Exec(ctx, "UPDATE core.tenants SET status='suspended' WHERE id=$1", chosen.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := tenancy.ProjectNativeCredentials(ctx, tenancyControl, source, []uuid.UUID{chosen.ID}, filepath.Join(parent, "suspended")); err == nil {
		t.Fatal("suspended tenant projected")
	}
	var audits int
	if admin.QueryRow(ctx, "SELECT count(*) FROM core.audit_log WHERE action='tenant.credentials_projected' AND tenant_id=$1", chosen.ID).Scan(&audits) != nil || audits != 1 {
		t.Fatal("missing/duplicate projection audit")
	}
	// Reopen the original namespace, as after restoring exact custody files.
	reopened, err := tenancy.NewNativeFiles(filepath.Join(parent, "master-tenants"), ns)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "UPDATE core.tenants SET status='active' WHERE id=$1", chosen.ID); err != nil {
		t.Fatal(err)
	}
	rebuilt, err := tenancy.ProjectNativeCredentials(ctx, tenancyControl, reopened, []uuid.UUID{chosen.ID}, filepath.Join(parent, "rebuilt-runtime"))
	if err != nil {
		t.Fatal("reprojection from original custody failed")
	}
	again, err := tenancy.NewProjectedCredentials(rebuilt.File)
	if err != nil {
		t.Fatal(err)
	}
	credential, err := again.Get(ctx, chosen.ID, chosen.Slug, original.Version)
	if err != nil || credential.Password != original.Password {
		t.Fatal("original credential regenerated/changed")
	}
}
