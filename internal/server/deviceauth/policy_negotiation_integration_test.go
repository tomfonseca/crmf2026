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
			response, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := io.ReadAll(response.Body)
			_ = response.Body.Close()
			if err != nil || response.StatusCode != 200 {
				t.Fatalf("%s headers=%q: status=%d err=%v", method, headers, response.StatusCode, err)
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
