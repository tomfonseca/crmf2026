package batchmeta_test

import (
	"encoding/json"
	"errors"
	"github.com/crmf/crmf/internal/batchmeta"
	"strings"
	"testing"
)

const valid = `{"schema_version":1,"stream":"sales_items","track":"cold","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","size_bytes":128,"row_count":0,"window_from":"2026-01-01","window_to":"2026-01-02","connector_version":"synthetic-1"}`

const snapshotFields = `,"mode":"snapshot","watermark_from":0,"watermark_to":0`
const deltaFields = `,"mode":"delta","watermark_from":7,"watermark_to":8`

func announcementV2(fields string) string {
	return strings.TrimSuffix(strings.Replace(valid, `"schema_version":1`, `"schema_version":2`, 1), "}") + fields + "}"
}

func TestAnnouncementVersionedContract(t *testing.T) {
	snapshot := announcementV2(snapshotFields)
	delta := announcementV2(deltaFields)
	for name, body := range map[string]string{
		"v1 canonical":      valid,
		"snapshot":          snapshot,
		"delta":             delta,
		"nonempty delta":    strings.Replace(delta, `"row_count":0`, `"row_count":1`, 1),
		"nonempty snapshot": strings.Replace(snapshot, `"row_count":0`, `"row_count":1`, 1),
		"empty equal delta": announcementV2(`,"mode":"delta","watermark_from":7,"watermark_to":7`),
		"empty zero delta":  announcementV2(`,"mode":"delta","watermark_from":0,"watermark_to":0`),
		"int64 maximum":     announcementV2(`,"mode":"delta","watermark_from":9223372036854775806,"watermark_to":9223372036854775807`),
	} {
		t.Run(name, func(t *testing.T) {
			a, err := batchmeta.Decode(strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(a)
			if err != nil || string(encoded) != body {
				t.Fatalf("canonical bytes changed: %s, %v", encoded, err)
			}
			b, err := batchmeta.Decode(strings.NewReader(string(encoded)))
			if err != nil || a != b {
				t.Fatalf("value comparison changed after round-trip: %v", err)
			}
		})
	}
	for name, body := range map[string]string{
		"v1 mode":               strings.TrimSuffix(valid, "}") + `,"mode":"snapshot"}`,
		"v1 watermark from":     strings.TrimSuffix(valid, "}") + `,"watermark_from":0}`,
		"v1 watermark to":       strings.TrimSuffix(valid, "}") + `,"watermark_to":0}`,
		"v1 all v2 fields":      strings.TrimSuffix(valid, "}") + snapshotFields + "}",
		"v1 replaced required":  strings.Replace(strings.TrimSuffix(valid, "}")+`,"mode":"snapshot"}`, `,"row_count":0`, "", 1),
		"version 3":             strings.Replace(delta, `"schema_version":2`, `"schema_version":3`, 1),
		"unknown mode":          strings.Replace(snapshot, `"snapshot"`, `"other"`, 1),
		"negative from":         strings.Replace(delta, `"watermark_from":7`, `"watermark_from":-1`, 1),
		"negative to":           strings.Replace(delta, `"watermark_to":8`, `"watermark_to":-1`, 1),
		"reversed":              strings.Replace(delta, `"watermark_from":7`, `"watermark_from":9`, 1),
		"from overflow":         strings.Replace(delta, `"watermark_from":7`, `"watermark_from":9223372036854775808`, 1),
		"to overflow":           strings.Replace(delta, `"watermark_to":8`, `"watermark_to":9223372036854775808`, 1),
		"fractional watermark":  strings.Replace(delta, `"watermark_to":8`, `"watermark_to":8.5`, 1),
		"string watermark":      strings.Replace(delta, `"watermark_to":8`, `"watermark_to":"8"`, 1),
		"snapshot nonzero from": strings.Replace(snapshot, `"watermark_from":0`, `"watermark_from":1`, 1),
		"snapshot nonzero to":   strings.Replace(snapshot, `"watermark_to":0`, `"watermark_to":1`, 1),
		"snapshot nonzero both": announcementV2(`,"mode":"snapshot","watermark_from":1,"watermark_to":1`),
		"nonempty equal delta":  strings.Replace(announcementV2(`,"mode":"delta","watermark_from":7,"watermark_to":7`), `"row_count":0`, `"row_count":1`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := batchmeta.Decode(strings.NewReader(body)); !errors.Is(err, batchmeta.ErrInvalid) {
				t.Fatalf("invalid versioned metadata accepted: %v", err)
			}
		})
	}
	// Every field is mandatory, non-null and unique, even when its zero value
	// would otherwise satisfy validation. Exercise both wire versions.
	for version, body := range map[string]string{"v1": valid, "v2 snapshot": snapshot, "v2 delta": delta} {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &fields); err != nil {
			t.Fatal(err)
		}
		for key, value := range fields {
			field := `"` + key + `":` + string(value)
			for name, invalid := range map[string]string{
				"missing":   strings.Replace(strings.Replace(body, field+",", "", 1), ","+field, "", 1),
				"null":      strings.Replace(body, field, `"`+key+`":null`, 1),
				"duplicate": strings.TrimSuffix(body, "}") + "," + field + "}",
			} {
				t.Run(version+"/"+key+"/"+name, func(t *testing.T) {
					if _, err := batchmeta.Decode(strings.NewReader(invalid)); !errors.Is(err, batchmeta.ErrInvalid) {
						t.Fatalf("invalid field accepted: %v", err)
					}
				})
			}
		}
		for name, invalid := range map[string]string{
			"extra document":  body + `{}`,
			"4097 bytes":      body + strings.Repeat(" ", 4097-len(body)),
			"unknown field":   strings.TrimSuffix(body, "}") + `,"tenant_id":"synthetic"}`,
			"size zero":       strings.Replace(body, `"size_bytes":128`, `"size_bytes":0`, 1),
			"size limit":      strings.Replace(body, `"size_bytes":128`, `"size_bytes":268435457`, 1),
			"negative rows":   strings.Replace(body, `"row_count":0`, `"row_count":-1`, 1),
			"row limit":       strings.Replace(body, `"row_count":0`, `"row_count":1000001`, 1),
			"sha256":          strings.Replace(body, strings.Repeat("a", 64), strings.Repeat("A", 64), 1),
			"pre-2000":        strings.Replace(body, "2026-01-01", "1999-12-31", 1),
			"post-2100":       strings.Replace(body, "2026-01-02", "2101-01-01", 1),
			"reversed window": strings.Replace(body, "2026-01-02", "2025-12-31", 1),
			"wide window":     strings.Replace(body, "2026-01-02", "2026-02-01", 1),
		} {
			t.Run(version+"/"+name, func(t *testing.T) {
				if _, err := batchmeta.Decode(strings.NewReader(invalid)); !errors.Is(err, batchmeta.ErrInvalid) {
					t.Fatalf("invalid metadata accepted: %v", err)
				}
			})
		}
		if _, err := batchmeta.Decode(strings.NewReader(body + strings.Repeat(" ", 4096-len(body)))); err != nil {
			t.Fatal("4096-byte metadata rejected", err)
		}
	}
}

func FuzzAnnouncementRoundTrip(f *testing.F) {
	for _, s := range []string{valid, announcementV2(snapshotFields), announcementV2(deltaFields), `{}`, `null`, valid + valid, `{"tenant_id":"synthetic"}`} {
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
