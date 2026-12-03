//go:build integration && linux

package deviceauth_test

import (
	"context"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDeviceMaintenanceRejectsPrivilegedCredentialBehindSetRole(t *testing.T) {
	f := setup(t)
	// Deliberately misconfigured pool, exclusively inside the owned synthetic
	// trust-auth fixture. A privileged login must not masquerade as core runtime.
	cfg := f.core.Config().Copy()
	cfg.ConnConfig.User = "postgres"
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error { _, e := c.Exec(ctx, "SET ROLE crmf_core"); return e }
	pool, e := pgxpool.NewWithConfig(f.ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	if _, e = deviceauth.NewMaintenance(f.ctx, pool); e == nil {
		t.Fatal("privileged login hidden behind SET ROLE accepted")
	}
}
