//go:build integration && linux

package deviceauth_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"testing"

	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/deviceproof"
	"github.com/crmf/crmf/internal/shared/machineinfo"
	"github.com/google/uuid"
)

func (f *fixture) reserveDevice(t *testing.T, state string) uuid.UUID {
	t.Helper()
	device, user := uuid.New(), uuid.New()
	hash := sha256.Sum256([]byte(f.code))
	f.exec(t, `INSERT INTO auth.users(id,email,name,status) VALUES($1,$2,'Synthetic installer administrator','active')`, user, user.String()+"@synthetic.invalid")
	f.exec(t, `INSERT INTO core.device_enrollments(id,store_id,tenant_id,name,pairing_id,status,created_by) SELECT $1,$2,$3,'Synthetic server',id,$5,$4 FROM core.pairing_codes WHERE code_hash=$6`, device, f.store, f.tenant, user, state, hash[:])
	return device
}
func TestEnrollmentBindsTheReservedDeviceAndReportsInventory(t *testing.T) {
	f := setup(t)
	reserved := f.reserveDevice(t, "pending")
	p := f.pair(t)
	if p.DeviceID() != reserved {
		t.Fatal("pairing substituted the reserved device identity")
	}
	var state string
	if f.core.QueryRow(f.ctx, `SELECT status FROM core.device_enrollments WHERE id=$1`, reserved).Scan(&state) != nil || state != "paired" {
		t.Fatal("reservation and pairing not committed together")
	}
	token := f.access(t, p).Token
	ram := int64(8 << 30)
	cores := 4
	model := "Synthetic CPU"
	inventory := machineinfo.Report{Schema: 1, OS: &machineinfo.OperatingSystem{Name: "Windows synthetic", Version: "10.0.12345", Architecture: "amd64"}, Processor: &machineinfo.Processor{Model: &model, PhysicalCores: &cores, LogicalProcessors: 8}, MemoryBytes: &ram, Volumes: []machineinfo.Volume{{Unit: "C:", Total: 1000, Used: 400, Free: 600}}}
	if _, e := f.service.Heartbeat(f.ctx, token, agentcontrol.Heartbeat{Schema: 3, AgentVersion: "0.1.0", Arch: "amd64", Telemetry: &agentcontrol.Telemetry{Inventory: &inventory}}); e != nil {
		t.Fatal(e)
	}
	var raw []byte
	var schema int
	if e := f.core.QueryRow(f.ctx, `SELECT schema_version,telemetry->'inventory' FROM core.device_observations WHERE device_id=$1`, reserved).Scan(&schema, &raw); e != nil || schema != 3 {
		t.Fatal("inventory not stored under authenticated identity")
	}
	var stored machineinfo.Report
	if json.Unmarshal(raw, &stored) != nil || !stored.Valid() || stored.Volumes[0].Used != 400 {
		t.Fatal("inventory changed")
	}
}
func TestLegacyCodeCannotBypassPendingDeviceIdentity(t *testing.T) {
	f := setup(t)
	f.reserveDevice(t, "pending")
	legacy := "ZXCV2345"
	f.issue(t, legacy)
	_, e := f.service.Pair(f.ctx, f.ip, legacy, f.public, ed25519.Sign(f.private, deviceproof.PairMessage(legacy, f.public)))
	if e == nil {
		t.Fatal("legacy code bypassed the reserved device")
	}
	var count int
	if f.core.QueryRow(f.ctx, `SELECT count(*) FROM core.devices WHERE store_id=$1`, f.store).Scan(&count) != nil || count != 0 {
		t.Fatal("legacy request changed device identity")
	}
}
func TestCancelledEnrollmentCannotFallBackToLegacyPairing(t *testing.T) {
	f := setup(t)
	reserved := f.reserveDevice(t, "cancelled")
	_, e := f.service.Pair(f.ctx, f.ip, f.code, f.public, ed25519.Sign(f.private, deviceproof.PairMessage(f.code, f.public)))
	if e == nil {
		t.Fatal("cancelled reservation fell through to legacy creation")
	}
	var n int
	if f.core.QueryRow(f.ctx, `SELECT count(*) FROM core.devices WHERE store_id=$1 OR id=$2`, f.store, reserved).Scan(&n) != nil || n != 0 {
		t.Fatal("cancelled enrollment created a device")
	}
	var used bool
	hash := sha256.Sum256([]byte(f.code))
	if f.core.QueryRow(f.ctx, `SELECT used_at IS NOT NULL FROM core.pairing_codes WHERE code_hash=$1`, hash[:]).Scan(&used) != nil || used {
		t.Fatal("denied enrollment consumed code outside rollback")
	}
}
