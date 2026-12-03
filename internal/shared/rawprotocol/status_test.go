package rawprotocol_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func TestRawStatusExactShapeAndNoDeletionAuthority(t *testing.T) {
	s := rawprotocol.Status{Identity: rawprotocol.Identity{DeviceID: uuid.New(), TenantID: uuid.New(), StoreID: uuid.New()}, BatchID: uuid.New(), RequestID: uuid.New(), State: "reserved", RawOnly: true, Announcement: batchmeta.Announcement{Version: 1, Stream: "sales_items", Track: "hot", Size: 1, SHA256: strings.Repeat("0", 64), WindowFrom: "2026-04-01", WindowTo: "2026-04-01", ConnectorVersion: "synthetic-1"}}
	b, _ := json.Marshal(s)
	valid := string(b)
	if got, e := rawprotocol.Decode(b); e != nil || got != s {
		t.Fatal("valid exact status refused", e)
	}
	for _, raw := range []string{
		valid + "{}", strings.Replace(valid, `"raw_only":true`, `"raw_only":true,"raw_only":true`, 1), strings.Replace(valid, `"raw_only":true`, `"Raw_Only":true`, 1), strings.Replace(valid, `"raw_only":true`, `"raw_only":null`, 1), strings.Replace(valid, `"raw_only":true`, `"raw_only":false`, 1), strings.Replace(valid, `"deletion_authorized":false`, `"deletion_authorized":true`, 1), strings.Replace(valid, `"state":"reserved"`, `"state":"processed"`, 1), strings.Replace(valid, `"state":"reserved"`, `"state":"raw_received"`, 1), strings.Replace(valid, `"raw_verified":false`, `"raw_verified":true`, 1), strings.Replace(valid, `"schema_version":1`, `"schema_version":1,"schema_version":1`, 1), strings.Replace(valid, s.DeviceID.String(), uuid.Nil.String(), 1), strings.Replace(valid, `"raw_only":true`, `"raw_only":true,"extra":1`, 1), strings.Repeat(" ", 8193),
	} {
		if got, e := rawprotocol.Decode([]byte(raw)); e == nil || got.BatchID != uuid.Nil {
			t.Fatal("ambiguous/untrusted receipt accepted")
		}
	}
}
