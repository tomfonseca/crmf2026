package batchmeta

import (
	"bytes"
	"encoding/json"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestColdV3ExactAndLegacy(t *testing.T) {
	id, _ := uuid.NewV7()
	a := Announcement{Version: 3, Stream: "sales_items", Track: "cold", Mode: "snapshot", WindowFrom: "2026-04-01", WindowTo: "2026-04-01", Generation: id.String(), Part: 1, Parts: 1, ConnectorVersion: "linxbig-sold-map-v1", SHA256: strings.Repeat("0", 64), Size: 100}
	b, _ := json.Marshal(a)
	got, e := Decode(bytes.NewReader(b))
	if e != nil || got != a {
		t.Fatal(got, e)
	}
	for _, edit := range []func(string) string{
		func(s string) string { return strings.Replace(s, `"part":1`, `"part":0`, 1) },
		func(s string) string { return strings.Replace(s, `"schema_version":3`, `"schema_version":2`, 1) },
		func(s string) string { return strings.Replace(s, `"track":"cold"`, `"track":"hot"`, 1) },
		func(s string) string { return strings.Replace(s, `"count":0`, `"count":0,"count":0`, 1) },
		func(s string) string { return strings.Replace(s, `"count":0`, `"count":null`, 1) },
		func(s string) string { return strings.Replace(s, `"count":0`, `"count":0,"unknown":0`, 1) },
		func(s string) string { return strings.Replace(s, `"day_rows":0`, `"day_rows":1`, 1) },
	} {
		if _, e := Decode(strings.NewReader(edit(string(b)))); e == nil {
			t.Fatal("invalid cold accepted")
		}
	}
}
