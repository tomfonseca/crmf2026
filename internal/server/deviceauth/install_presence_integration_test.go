//go:build integration && linux

package deviceauth_test

import (
	"errors"
	"testing"

	"github.com/crmf/crmf/internal/server/deviceauth"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/machineinfo"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func updaterSample(p deviceauth.Principal) installprotocol.Heartbeat {
	return installprotocol.Heartbeat{Protocol: "updater-heartbeat/v1", Component: "updater", ObservationID: uuid.New(), InstallationID: uuid.New(), Identity: rawprotocol.Identity{DeviceID: p.DeviceID(), TenantID: p.TenantID(), StoreID: p.StoreID()}, Sequence: 1, Revision: 1, UpdaterVersion: "0.2.0", Stage: installprotocol.AwaitingDatabase, State: "installing", Inventory: machineinfo.Report{Schema: 1}}
}
func TestUpdaterReceiptSurvivesUnknownOutcomeWithoutAgentPresence(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	token := f.access(t, p).Token
	h := updaterSample(p)
	absent := uuid.New()
	_, missing, e := f.service.InstallationReceipt(f.ctx, token, absent)
	if e != nil || missing == nil || !missing.Absent || missing.DeviceID != p.DeviceID() || missing.ObservationID != absent {
		t.Fatal("absence was not positively scoped", e)
	}
	r, e := f.service.InstallationHeartbeat(f.ctx, token, h)
	if e != nil || !r.Matches(h) {
		t.Fatal("updater receipt unconfirmed", e)
	}
	saved, missing, e := f.service.InstallationReceipt(f.ctx, token, h.ObservationID)
	if e != nil || missing != nil || saved != r {
		t.Fatal("lost-response lookup did not return original receipt", e)
	}
	replay, e := f.service.InstallationHeartbeat(f.ctx, token, h)
	if e != nil || replay != r {
		t.Fatal("duplicate observation created another effect", e)
	}
	var count int
	var agentAbsent bool
	if f.core.QueryRow(f.ctx, `SELECT count(*) FROM core.device_installation_receipts WHERE device_id=$1`, p.DeviceID()).Scan(&count) != nil || count != 1 {
		t.Fatal("receipt duplicated")
	}
	if f.core.QueryRow(f.ctx, `SELECT last_heartbeat_at IS NULL AND agent_version IS NULL FROM core.devices WHERE id=$1`, p.DeviceID()).Scan(&agentAbsent) != nil || !agentAbsent {
		t.Fatal("updater marked nonexistent agent online")
	}
	if _, e = f.core.Exec(f.ctx, `UPDATE core.device_installation_receipts SET receipt='{}' WHERE device_id=$1`, p.DeviceID()); e == nil {
		t.Fatal("application role can rewrite receipts")
	}
	conflicting := h
	conflicting.Revision++
	if _, e = f.service.InstallationHeartbeat(f.ctx, token, conflicting); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("same observation ID accepted different body", e)
	}
	next := h
	next.ObservationID = uuid.New()
	next.Sequence++
	next.Revision++
	next.Stage = installprotocol.DatabaseVerified
	if _, e = f.service.InstallationHeartbeat(f.ctx, token, next); e != nil {
		t.Fatal("ordered stage not recorded", e)
	}
	next.ObservationID = uuid.New()
	next.Sequence++
	next.Revision++
	next.Stage = installprotocol.AwaitingDatabase
	if _, e = f.service.InstallationHeartbeat(f.ctx, token, next); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("stage regressed", e)
	}
}
func TestUpdaterCannotChangeInstallationOrPrincipal(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	token := f.access(t, p).Token
	h := updaterSample(p)
	if _, e := f.service.InstallationHeartbeat(f.ctx, token, h); e != nil {
		t.Fatal(e)
	}
	h.ObservationID = uuid.New()
	h.Sequence++
	h.InstallationID = uuid.New()
	if _, e := f.service.InstallationHeartbeat(f.ctx, token, h); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("installation silently replaced", e)
	}
	h.Identity.StoreID = uuid.New()
	if _, e := f.service.InstallationHeartbeat(f.ctx, token, h); !errors.Is(e, deviceauth.ErrDenied) {
		t.Fatal("foreign binding accepted", e)
	}
	if _, _, e := f.service.InstallationReceipt(f.ctx, "invalid", h.ObservationID); e == nil {
		t.Fatal("unauthenticated lookup returned absence")
	}
}
func TestUpdaterObservationBurstIsBounded(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	token := f.access(t, p).Token
	h := updaterSample(p)
	for i := 1; i <= 13; i++ {
		h.ObservationID = uuid.New()
		h.Sequence = int64(i)
		_, e := f.service.InstallationHeartbeat(f.ctx, token, h)
		if i <= 12 && e != nil {
			t.Fatal("bounded installation burst refused", e)
		}
		if i == 13 && !errors.Is(e, deviceauth.ErrRate) {
			t.Fatal("unbounded updater receipt growth", e)
		}
	}
}
