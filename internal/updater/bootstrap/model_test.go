package bootstrap

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/machineinfo"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func fixtureProfile() Profile {
	return Profile{Origin: "https://central.example", Identity: rawprotocol.Identity{DeviceID: uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"), TenantID: uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"), StoreID: uuid.MustParse("cccccccc-cccc-4ccc-8ccc-cccccccccccc")}}
}
func fixtureDestinationProfile() Profile {
	p := fixtureProfile()
	now := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	p.Destination = &installprotocol.Destination{Protocol: installprotocol.PreflightProtocol, Identity: p.Identity, NetworkName: "Synthetic network", StoreName: "Synthetic store", DeviceName: "Synthetic device", ERP: "linx_big", Timezone: "America/Sao_Paulo", SourceStore: 4, HotInterval: 5400, ServerTime: now, ExpiresAt: now.Add(time.Hour)}
	return p
}
func fixtureHeartbeat() Heartbeat {
	return Heartbeat{Protocol: "updater-heartbeat/v1", Component: "updater", ObservationID: uuid.MustParse("dddddddd-dddd-4ddd-8ddd-dddddddddddd"), InstallationID: uuid.MustParse("eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"), Identity: fixtureProfile().Identity, Sequence: 1, Revision: 2, UpdaterVersion: "0.1.7", Stage: AwaitingDatabase, State: "installing", Inventory: machineinfo.Report{Schema: 1}}
}
func fixtureReceipt(h Heartbeat) Receipt {
	return Receipt{Protocol: h.Protocol, Component: "updater", ObservationID: h.ObservationID, InstallationID: h.InstallationID, Identity: h.Identity, Sequence: h.Sequence, HeartbeatSHA256: h.Digest(), ServerTime: time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)}
}
func TestHeartbeatNeverClaimsAnAgentOrCaptureAuthority(t *testing.T) {
	h := fixtureHeartbeat()
	if !h.Valid() {
		t.Fatal("fixture invalid")
	}
	b, _ := json.Marshal(h)
	for _, forbidden := range []string{"agent_version", "password", "source_store", "capture_authorized", "commands", "private_key", "access_token"} {
		if bytes.Contains(b, []byte(forbidden)) {
			t.Fatalf("unexpected authority/secret: %s", forbidden)
		}
	}
	for _, mutate := range []func(*Heartbeat){func(h *Heartbeat) { h.Component = "agent" }, func(h *Heartbeat) { h.UpdaterVersion = "1.2.65536" }, func(h *Heartbeat) { h.State = "complete" }, func(h *Heartbeat) { h.Sequence = 0 }, func(h *Heartbeat) { h.Protocol = "agent-heartbeat/v1" }} {
		bad := h
		mutate(&bad)
		if bad.Valid() {
			t.Fatal("accepted invalid heartbeat")
		}
	}
	h.Stage = Complete
	h.State = "complete"
	if !h.Valid() {
		t.Fatal("completion observation invalid")
	}
}
func TestReceiptBindsExactOriginalObservation(t *testing.T) {
	h := fixtureHeartbeat()
	good := fixtureReceipt(h)
	if !good.Matches(h) {
		t.Fatal("receipt rejected")
	}
	for _, mutate := range []func(*Receipt){func(r *Receipt) { r.Component = "agent" }, func(r *Receipt) { r.ObservationID = uuid.New() }, func(r *Receipt) { r.InstallationID = uuid.New() }, func(r *Receipt) { r.StoreID = uuid.New() }, func(r *Receipt) { r.DeviceID = uuid.New() }, func(r *Receipt) { r.Sequence++ }, func(r *Receipt) { r.HeartbeatSHA256 = "" }, func(r *Receipt) { r.ServerTime = time.Time{} }} {
		bad := good
		mutate(&bad)
		if bad.Matches(h) {
			t.Fatal("accepted foreign/unconfirmed receipt")
		}
	}
	h.Revision++
	if good.Matches(h) {
		t.Fatal("receipt accepted changed progress")
	}
}
func TestProfileRequiresExactTrustedDestinationWithoutSecrets(t *testing.T) {
	p := fixtureProfile()
	b, _ := json.Marshal(p)
	if _, e := DecodeProfile(b); e != nil {
		t.Fatal(e)
	}
	for _, b := range [][]byte{bytes.Replace(b, []byte(`"origin"`), []byte(`"Origin"`), 1), append(append([]byte{}, b[:len(b)-1]...), []byte(`,"origin":"https://elsewhere.example"}`)...), bytes.Replace(b, []byte("https:"), []byte("http:"), 1), append(append([]byte{}, b[:len(b)-1]...), []byte(`,"password":"not-a-profile-field"}`)...)} {
		if _, e := DecodeProfile(b); e == nil {
			t.Fatal("unsafe profile accepted")
		}
	}
}
func TestOnlyOrderedInstallationStages(t *testing.T) {
	if follows(AwaitingDatabase, Complete) || follows(Complete, AgentRegistered) || follows(Stage("unknown"), AwaitingDatabase) {
		t.Fatal("skipped/reversed stage accepted")
	}
	if !follows(AwaitingDatabase, DatabaseVerified) || !follows(DatabaseVerified, AgentRegistered) || !follows(AgentRegistered, Complete) {
		t.Fatal("valid transition refused")
	}
}
