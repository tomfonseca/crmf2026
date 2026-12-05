//go:build integration && linux

package deviceauth_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/server/httpapi"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/machineinfo"
	"github.com/crmf/crmf/internal/testlegacyconfig"
)

func TestOperationalNegotiationPreservesInstalledDecoderAndBytes(t *testing.T) {
	f := setup(t)
	p := f.pair(t)
	access := f.access(t, p)
	ingress, e := httpapi.NewDeviceOperationalHandler(f.service, nil)
	if e != nil {
		t.Fatal(e)
	}
	origin, client := boundedDeviceTLS(t, ingress)
	// Opt-in must not stick: test legacy immediately after every valid opt-in.
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, heartbeat := range [][]string{nil, {agentcontrol.HeartbeatSyncV5Capability}, nil, {agentcontrol.HeartbeatSyncV5Capability, agentcontrol.HeartbeatSyncV5Capability}} {
			for _, headers := range [][]string{
				nil, {agentcontrol.EffectivePolicyCapability}, nil,
				{""}, {"unknown"}, {"effective-policy-v1,other"},
				{agentcontrol.EffectivePolicyCapability, agentcontrol.EffectivePolicyCapability},
			} {
				path, body := "/v1/devices/config", ""
				if method == http.MethodPost {
					path, body = "/v1/devices/heartbeat", `{"schema_version":1,"agent_version":"dev","arch":"amd64"}`
					f.exec(t, `UPDATE core.devices SET last_heartbeat_at=NULL WHERE id=$1`, p.DeviceID())
				}
				req, err := http.NewRequestWithContext(f.ctx, method, origin+path, strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Authorization", "Bearer "+access.Token)
				if body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				for _, v := range headers {
					req.Header.Add(agentcontrol.ConfigCapabilitiesHeader, v)
				}
				for _, v := range heartbeat {
					req.Header.Add(agentcontrol.HeartbeatCapabilitiesHeader, v)
				}
				response, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := io.ReadAll(response.Body)
				_ = response.Body.Close()
				if err != nil || response.StatusCode != 200 {
					t.Fatalf("%s headers=%q: status=%d err=%v", method, headers, response.StatusCode, err)
				}
				if strings.Contains(response.Header.Get(agentcontrol.ConfigCapabilitiesHeader), agentcontrol.HeartbeatSyncV5Capability) != (len(heartbeat) == 1) {
					t.Fatal("v5 leaked to strict installed capability parser")
				}
				if response.Header.Get("Cache-Control") != "no-store" {
					t.Fatal("negotiated response can be cached")
				}
				config, err := agentcontrol.DecodeConfig(raw)
				if err != nil {
					t.Fatal("updated agent rejected response", err)
				}
				extended := len(headers) == 1 && headers[0] == agentcontrol.EffectivePolicyCapability
				installed, legacyErr := testlegacyconfig.DecodeConfig(raw)
				if extended {
					if config.HistoryFrom == nil || config.Realtime == nil || *config.Realtime || legacyErr == nil {
						t.Fatal("extended policy not confined to opted-in decoder")
					}
					continue
				}
				if legacyErr != nil || config.HistoryFrom != nil || config.Realtime != nil || config.Version != installed.Digest() {
					t.Fatal("installed decoder/digest changed without declaration", legacyErr)
				}
				// Frozen struct preserves field order, omission and original digest.
				// Same DB clock/session samples: only volatile values differ across requests.
				want, err := json.Marshal(installed)
				if err != nil || !bytes.Equal(raw, append(want, '\n')) {
					t.Fatalf("legacy JSON bytes differ: %s != %s", raw, want)
				}
			}
		}
	}
	for _, tc := range []struct{ schema, size, status int }{{5, 8192, 200}, {5, 8193, 400}, {4, 4097, 400}} {
		f.exec(t, `UPDATE core.devices SET last_heartbeat_at=NULL WHERE id=$1`, p.DeviceID())
		h := agentcontrol.Heartbeat{Schema: tc.schema, AgentVersion: "dev", Arch: "386", Telemetry: &agentcontrol.Telemetry{Inventory: &machineinfo.Report{Schema: 1}, Sync: &agentcontrol.SyncTelemetry{IntervalSeconds: 30, Mode: "idle", Cycles: ""}}}
		raw, e := json.Marshal(h)
		if e != nil {
			t.Fatal(e)
		}
		raw = append(raw, []byte(strings.Repeat(" ", tc.size-len(raw)))...)
		req, e := http.NewRequestWithContext(f.ctx, http.MethodPost, origin+"/v1/devices/heartbeat", bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Authorization", "Bearer "+access.Token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(agentcontrol.HeartbeatCapabilitiesHeader, agentcontrol.HeartbeatSyncV5Capability)
		response, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if response.StatusCode != tc.status {
			t.Fatalf("schema=%d size=%d status=%d want=%d", tc.schema, tc.size, response.StatusCode, tc.status)
		}
	}
}
