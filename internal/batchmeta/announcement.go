// Package batchmeta defines bounded sales announcement metadata, not device
// authentication or approval of any ERP connector/version/window/coverage.
package batchmeta

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"time"
)

const MaxBytes int64 = 256 << 20
const MaxRows int64 = 1000000 // Defensive metadata ceiling; not a capacity claim.
const MaxMetadataBytes = 4096

var ErrInvalid = errors.New("batch announcement invalid")
var connectorPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

type Announcement struct {
	Version          int    `json:"schema_version"`
	Stream           string `json:"stream"`
	Track            string `json:"track"`
	SHA256           string `json:"sha256"`
	Size             int64  `json:"size_bytes"`
	RowCount         int64  `json:"row_count"`
	WindowFrom       string `json:"window_from"`
	WindowTo         string `json:"window_to"`
	ConnectorVersion string `json:"connector_version"`
	Mode             string `json:"mode,omitempty"`
	WatermarkFrom    int64  `json:"watermark_from,omitempty"`
	WatermarkTo      int64  `json:"watermark_to,omitempty"`
}

// MarshalJSON preserves the v1 canonical bytes used by sealed local batches.
// Value fields keep Announcement comparable; v2 must encode even zero watermarks.
func (a Announcement) MarshalJSON() ([]byte, error) {
	type v1 struct {
		Version          int    `json:"schema_version"`
		Stream           string `json:"stream"`
		Track            string `json:"track"`
		SHA256           string `json:"sha256"`
		Size             int64  `json:"size_bytes"`
		RowCount         int64  `json:"row_count"`
		WindowFrom       string `json:"window_from"`
		WindowTo         string `json:"window_to"`
		ConnectorVersion string `json:"connector_version"`
	}
	base := v1{a.Version, a.Stream, a.Track, a.SHA256, a.Size, a.RowCount, a.WindowFrom, a.WindowTo, a.ConnectorVersion}
	if a.Version == 2 {
		return json.Marshal(struct {
			v1
			Mode          string `json:"mode"`
			WatermarkFrom int64  `json:"watermark_from"`
			WatermarkTo   int64  `json:"watermark_to"`
		}{base, a.Mode, a.WatermarkFrom, a.WatermarkTo})
	}
	return json.Marshal(base)
}

// Decode requires exactly the versioned fields, rejects duplicates/unknown keys,
// selectors, nulls and trailing documents, and never includes payload in errors.
// A valid announcement proves neither received bytes nor complete/zero coverage.
func Decode(input io.Reader) (Announcement, error) {
	zero := Announcement{}
	if input == nil {
		return zero, ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(input, MaxMetadataBytes+1))
	if err != nil || len(raw) > MaxMetadataBytes {
		return zero, ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return zero, ErrInvalid
	}
	fields := make(map[string]json.RawMessage, 12)
	for decoder.More() {
		token, err = decoder.Token()
		name, ok := token.(string)
		if err != nil || !ok {
			return zero, ErrInvalid
		}
		if _, duplicate := fields[name]; duplicate {
			return zero, ErrInvalid
		}
		switch name {
		case "schema_version", "stream", "track", "sha256", "size_bytes", "row_count", "window_from", "window_to", "connector_version", "mode", "watermark_from", "watermark_to":
		default:
			return zero, ErrInvalid
		}
		var field json.RawMessage
		if decoder.Decode(&field) != nil || bytes.Equal(bytes.TrimSpace(field), []byte("null")) {
			return zero, ErrInvalid
		}
		fields[name] = field
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim('}') {
		return zero, ErrInvalid
	}
	if _, err = decoder.Token(); err != io.EOF {
		return zero, ErrInvalid
	}
	var a Announcement
	if json.Unmarshal(raw, &a) != nil {
		return zero, ErrInvalid
	}
	required := []string{"schema_version", "stream", "track", "sha256", "size_bytes", "row_count", "window_from", "window_to", "connector_version"}
	switch a.Version {
	case 1:
	case 2:
		required = append(required, "mode", "watermark_from", "watermark_to")
		if a.WatermarkFrom < 0 || a.WatermarkTo < a.WatermarkFrom {
			return zero, ErrInvalid
		}
		switch a.Mode {
		case "snapshot":
			if a.WatermarkFrom != 0 || a.WatermarkTo != 0 {
				return zero, ErrInvalid
			}
		case "delta":
			if a.WatermarkTo == a.WatermarkFrom && a.RowCount != 0 {
				return zero, ErrInvalid
			}
		default:
			return zero, ErrInvalid
		}
	default:
		return zero, ErrInvalid
	}
	if len(fields) != len(required) {
		return zero, ErrInvalid
	}
	for _, name := range required {
		if _, present := fields[name]; !present {
			return zero, ErrInvalid
		}
	}
	if a.Stream != "sales_items" || (a.Track != "hot" && a.Track != "cold") || a.Size < 1 || a.Size > MaxBytes || a.RowCount < 0 || a.RowCount > MaxRows || len(a.SHA256) != 64 || strings.ToLower(a.SHA256) != a.SHA256 || !connectorPattern.MatchString(a.ConnectorVersion) {
		return zero, ErrInvalid
	}
	if _, err = hex.DecodeString(a.SHA256); err != nil {
		return zero, ErrInvalid
	}
	from, err := time.Parse("2006-01-02", a.WindowFrom)
	if err != nil || len(a.WindowFrom) != 10 || from.Year() < 2000 {
		return zero, ErrInvalid
	}
	to, err := time.Parse("2006-01-02", a.WindowTo)
	if err != nil || len(a.WindowTo) != 10 || to.Year() > 2100 || to.Before(from) || to.Sub(from) > 30*24*time.Hour {
		return zero, ErrInvalid
	}
	return a, nil
}
