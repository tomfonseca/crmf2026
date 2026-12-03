package installprotocol

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func fixture() Destination {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	return Destination{Protocol: PreflightProtocol, Identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}, NetworkName: "Rede sintética", StoreName: "Loja sintética", DeviceName: "Instalação sintética", ERP: "linx_big", Timezone: "America/Sao_Paulo", SourceStore: 4, HotInterval: 5400, ServerTime: now, ExpiresAt: now.Add(time.Hour)}
}
func TestDestinationRequiresReservedIdentityAndExplicitSource(t *testing.T) {
	good := fixture()
	data, _ := json.Marshal(good)
	decoded, e := DecodeDestination(data)
	if e != nil || decoded != good {
		t.Fatal("valid destination refused")
	}
	for _, change := range []func(*Destination){func(d *Destination) { d.DeviceID = uuid.Nil }, func(d *Destination) { d.SourceStore = 0 }, func(d *Destination) { d.ExpiresAt = d.ServerTime }, func(d *Destination) { d.Protocol = "agent-heartbeat/v1" }, func(d *Destination) { d.Timezone = "UTC" }, func(d *Destination) { d.DeviceName = "hidden\nvalue" }} {
		bad := good
		change(&bad)
		if bad.Valid() {
			t.Fatal("unsafe destination accepted")
		}
	}
}
func TestDestinationIntervalBounds(t *testing.T) {
	for _, interval := range []int32{9, 10, 30, 60, 86400, 86401} {
		d := fixture()
		d.HotInterval = interval
		raw, _ := json.Marshal(d)
		_, e := DecodeDestination(raw)
		want := interval >= 10 && interval <= 86400
		if d.Valid() != want || (e == nil) != want {
			t.Fatalf("interval %d: valid=%v, decode error=%v", interval, d.Valid(), e)
		}
	}
}

func TestDestinationRejectsAmbiguousJSON(t *testing.T) {
	raw, _ := json.Marshal(fixture())
	s := string(raw)
	for _, bad := range []string{strings.Replace(s, `"protocol":`, `"Protocol":`, 1), strings.Replace(s, `"protocol":`, `"extra":true,"protocol":`, 1), strings.Replace(s, `"protocol":`, `"protocol":"wrong","protocol":`, 1), s + `{}`, strings.Replace(s, `"source_store":4`, `"source_store":null`, 1), strings.Repeat(" ", 4097) + s} {
		if _, e := DecodeDestination([]byte(bad)); e == nil {
			t.Fatal("ambiguous destination accepted")
		}
	}
}
