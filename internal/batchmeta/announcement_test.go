package batchmeta_test

import (
	"encoding/json"
	"errors"
	"github.com/crmf/crmf/internal/batchmeta"
	"strings"
	"testing"
)

const valid = `{"schema_version":1,"stream":"sales_items","track":"cold","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","size_bytes":128,"row_count":0,"window_from":"2026-01-01","window_to":"2026-01-02","connector_version":"synthetic-1"}`

func FuzzAnnouncementRoundTrip(f *testing.F) {
	for _, s := range []string{valid, `{}`, `null`, valid + valid, `{"tenant_id":"synthetic"}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		a, err := batchmeta.Decode(strings.NewReader(input))
		if err != nil {
			return
		}
		data, err := json.Marshal(a)
		if err != nil {
			t.Fatal(err)
		}
		b, err := batchmeta.Decode(strings.NewReader(string(data)))
		if err != nil || a != b {
			t.Fatal("accepted metadata cannot be encoded/decoded", err)
		}
	})
}
func TestAnnouncementStrictContract(t *testing.T) {
	got, err := batchmeta.Decode(strings.NewReader(valid))
	if err != nil || got.RowCount != 0 || got.Stream != "sales_items" || got.Version != 1 {
		t.Fatalf("valid bounded metadata: %+v %v", got, err)
	}
	for name, body := range map[string]string{
		"tenant selector": strings.TrimSuffix(valid, "}") + `,"tenant_id":"not-allowed"}`,
		"duplicate":       strings.TrimSuffix(valid, "}") + `,"row_count":1}`,
		"unknown stream":  strings.Replace(valid, "sales_items", "customers", 1),
		"missing":         strings.Replace(valid, `,"row_count":0`, "", 1),
		"null":            strings.Replace(valid, `"row_count":0`, `"row_count":null`, 1),
		"floating count":  strings.Replace(valid, `"row_count":0`, `"row_count":0.5`, 1),
		"large upload":    strings.Replace(valid, `"size_bytes":128`, `"size_bytes":268435457`, 1),
		"trailing":        valid + ` {}`,
		"too large":       strings.Repeat(" ", 4097) + valid,
		"reversed window": strings.Replace(valid, `"window_to":"2026-01-02"`, `"window_to":"2025-12-31"`, 1),
		"wide window":     strings.Replace(valid, `"window_to":"2026-01-02"`, `"window_to":"2026-02-01"`, 1),
		"version path":    strings.Replace(valid, "synthetic-1", "../../private", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := batchmeta.Decode(strings.NewReader(body)); !errors.Is(err, batchmeta.ErrInvalid) {
				t.Fatalf("contract accepted invalid or leaked error: %v", err)
			}
		})
	}
}
