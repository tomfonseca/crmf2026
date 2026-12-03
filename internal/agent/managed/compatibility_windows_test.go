//go:build windows

package managed

import (
	"context"
	"database/sql"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"path/filepath"
	"testing"
)

func TestUpdateCompatibilityIsReadOnlyAndRefusesFutureSpool(t *testing.T) {
	s, root := newStore(t)
	ctx := context.Background()
	if CheckUpdateCompatibility(ctx, root, s.config.InstallationID) == nil {
		t.Fatal("unpaired installation")
	}
	identity := rawprotocol.Identity{DeviceID: uuid.New(), TenantID: s.config.ExpectedTenantID, StoreID: s.config.ExpectedStoreID}
	if s.phase(ctx, "initialized", "pair_attempted", rawprotocol.Identity{}) != nil || s.phase(ctx, "pair_attempted", "paired", identity) != nil {
		t.Fatal("fixture phase")
	}
	if e := CheckUpdateCompatibility(ctx, root, s.config.InstallationID); e != nil {
		t.Fatal(e)
	}
	if e := CheckUpdateCompatibility(ctx, root, uuid.New()); e == nil {
		t.Fatal("foreign installation")
	}
	db, e := sql.Open("sqlite", filepath.Join(root, "spool", "state.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = db.Close() }()
	if _, e = db.Exec("UPDATE identity SET version=4"); e != nil {
		t.Fatal(e)
	}
	if CheckUpdateCompatibility(ctx, root, s.config.InstallationID) == nil {
		t.Fatal("future spool accepted for rollback")
	}
	var version int
	if db.QueryRow("SELECT version FROM identity").Scan(&version) != nil || version != 4 {
		t.Fatal("inspection repaired/downgraded future schema")
	}
}
