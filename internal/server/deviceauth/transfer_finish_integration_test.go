//go:build integration && linux

package deviceauth_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/agent/transfer"
	"github.com/google/uuid"
)

func TestDeviceDurableTransferExplicitCompleteAfterSealedDatabaseFailure(t *testing.T) {
	r := rawSetup(t)
	s, _, sealed := transferLocal(t, r)
	c, reserves, uploads := transferHTTPS(t, r, false, false)
	if _, e := transfer.Prepare(r.f.ctx, s, sealed.ID, c, "hot", "synthetic-raw-1"); e != nil {
		t.Fatal(e)
	}
	name := "synthetic_transfer_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	r.f.exec(t, fmt.Sprintf(`CREATE FUNCTION core.%s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.tenant_id='%s'::uuid AND NEW.state='raw_received' THEN RAISE EXCEPTION 'synthetic finish failure'; END IF; RETURN NEW; END $$`, name, r.f.tenant))
	r.f.exec(t, fmt.Sprintf(`CREATE TRIGGER %s BEFORE UPDATE ON core.raw_receptions FOR EACH ROW EXECUTE FUNCTION core.%s()`, name, name))
	t.Cleanup(func() {
		r.f.exec(t, fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON core.raw_receptions; DROP FUNCTION IF EXISTS core.%s()`, name, name))
	})
	if _, e := transfer.Send(r.f.ctx, s, sealed.ID, c, r.token); e != transfer.ErrUnconfirmed {
		t.Fatal("unconfirmed SQL finish became success", e)
	}
	if _, e := transfer.Reconcile(r.f.ctx, s, sealed.ID, c, r.token); e != transfer.ErrUnconfirmed {
		t.Fatal("read implicitly completed transaction", e)
	}
	records, e := s.Transfers(r.f.ctx)
	if e != nil || len(records) != 1 || records[0].State != "upload_attempted" {
		t.Fatal("local intent reset", e)
	}
	r.f.exec(t, fmt.Sprintf(`DROP TRIGGER %s ON core.raw_receptions`, name))
	got, e := transfer.Complete(r.f.ctx, s, sealed.ID, c, r.token)
	if e != nil || got.State != "raw_received" || reserves.Load() != 1 || uploads.Load() != 1 {
		t.Fatal("explicit reconciliation re-uploaded or failed", e)
	}
	kept, _, e := s.ReadReady(r.f.ctx, sealed.ID)
	if e != nil || kept != sealed {
		t.Fatal("local evidence changed", e)
	}
}
