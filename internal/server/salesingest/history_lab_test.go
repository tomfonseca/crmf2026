//go:build lab

package salesingest

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/history"
	"github.com/crmf/crmf/internal/agent/source"
	"github.com/crmf/crmf/internal/agent/spool"
	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
)

type labValidator struct {
	rows  int64
	issue *rawsales.ValidationIssue
}

func (v *labValidator) ColdPart(ctx context.Context, _ string, _ uuid.UUID, a batchmeta.Announcement, data []byte) error {
	_, e := Decode(ctx, 4, a, data)
	if e != nil {
		v.issue = validationIssue(e, a.Part, 0)
		return e
	}
	v.rows += a.RowCount
	return nil
}
func (*labValidator) ColdStatus(context.Context, string, string, string) (deviceclient.ColdReceipt, error) {
	// Pure validation peer only: NEVER a central application/coverage claim.
	return deviceclient.ColdReceipt{State: "applied"}, nil
}

// Owner-only opt-in; no DSN, raw payload, credential or movement ID is printed.
// Verify the native MariaDB service points to D: before enabling this test.
func TestLabAugust03ReaderToCentralValidation(t *testing.T) {
	if os.Getenv("H1_LAB_ON_D") != "1" {
		t.Skip("owner must verify native MariaDB on D: and explicitly enable lab replay")
	}
	password := []byte(os.Getenv("H1_LAB_PASSWORD"))
	defer clear(password)
	if len(password) == 0 {
		t.Fatal("H1_LAB_PASSWORD required; do not pass credentials in argv")
	}
	config := source.Config{Host: "127.0.0.1", Port: 3306, Database: "gerente", User: "crmf_leitura", SourceStore: 4, Timezone: "America/Sao_Paulo"}
	local, e := spool.Create(t.Context(), filepath.Join(t.TempDir(), "validation-only"), 4)
	if e != nil {
		t.Fatal(e)
	}
	defer local.Close()
	peer := &labValidator{}
	runner := history.Runner{Local: local, Sender: peer, Target: spool.TransferTarget{Origin: "https://validation.invalid", Identity: rawprotocol.Identity{TenantID: uuid.New(), StoreID: uuid.New(), DeviceID: uuid.New()}}}
	runner.Capture = func(ctx context.Context, day string, consume func([]rawsales.Row) error) (bool, error) {
		if day != "2026-08-03" {
			t.Fatal("unexpected replay window")
		}
		e := source.ReadDaySnapshot(ctx, config, password, day, consume)
		return e == nil, e
	}
	done, e := runner.Step(t.Context(), "2026-08-05", "2026-08-01")
	if peer.issue != nil {
		t.Fatalf("central validation: code=%s field=%s part=%d row=%d", peer.issue.Code, peer.issue.Field, peer.issue.Part, peer.issue.Row)
	}
	if e != nil || !done {
		t.Fatal("read/validation incomplete", e)
	}
	t.Logf("pure validation passed: day=2026-08-03 rows=%d; no upload/application", peer.rows)
}
