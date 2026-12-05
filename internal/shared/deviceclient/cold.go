package deviceclient

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/crmf/crmf/internal/shared/rawsales"
	"github.com/google/uuid"
)

type ColdReceipt struct {
	State      string                    `json:"state"`
	Reason     string                    `json:"reason,omitempty"`
	Validation *rawsales.ValidationIssue `json:"validation,omitempty"`
}
type ColdPartReceipt struct {
	Day        string `json:"day"`
	Generation string `json:"generation"`
	Part       int    `json:"part"`
	State      string `json:"state"`
}

func coldDay(day string) bool {
	d, e := time.Parse(time.DateOnly, day)
	return e == nil && d.Format(time.DateOnly) == day && d.Year() >= 2000 && d.Year() <= 2100
}
func coldGeneration(s string) bool {
	id, e := uuid.Parse(s)
	return e == nil && id.Version() == 7 && id.String() == s
}
func coldRoute(method, path string) bool {
	if path == "/v1/batches/cold" {
		return method == "POST"
	}
	parts := strings.Split(strings.TrimPrefix(path, "/v1/batches/cold/"), "/")
	return strings.HasPrefix(path, "/v1/batches/cold/") && method == "GET" && len(parts) == 2 && coldDay(parts[0]) && coldGeneration(parts[1])
}
func validColdHeader(value string) bool {
	if len(value) > base64.RawURLEncoding.EncodedLen(batchmeta.MaxMetadataBytes) {
		return false
	}
	data, e := base64.RawURLEncoding.Strict().DecodeString(value)
	if e != nil {
		return false
	}
	a, e := batchmeta.Decode(bytes.NewReader(data))
	canonical, _ := json.Marshal(a)
	return e == nil && a.Version == 3 && bytes.Equal(data, canonical)
}
func decodeCold(data []byte, part bool) bool {
	// Reuse the project's exact/duplicate-key validation for bounded JSON.
	if part {
		var p ColdPartReceipt
		return exactFields(data, "day", "generation", "part", "state") && json.Unmarshal(data, &p) == nil && coldDay(p.Day) && coldGeneration(p.Generation) && p.Part >= 1 && p.State == "received"
	}
	var p ColdReceipt
	if json.Unmarshal(data, &p) != nil {
		return false
	}
	if p.State == "pending" || p.State == "applied" {
		return exactFields(data, "state")
	}
	fields := []string{"state", "reason"}
	if p.Validation != nil {
		var raw map[string]json.RawMessage
		if json.Unmarshal(data, &raw) != nil || !exactFields(raw["validation"], "code", "field", "row", "part") {
			return false
		}
		if p.Reason != "invalid" || !p.Validation.Valid() {
			return false
		}
		fields = append(fields, "validation")
	}
	if p.State != "rejected" || !exactFields(data, fields...) {
		return false
	}
	switch p.Reason {
	case "checksum_mismatch", "day_still_hot", "superseded", "invalid":
		return true
	}
	return false
}
func exactFields(data []byte, keys ...string) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		t, e = d.Token()
		k, ok := t.(string)
		if e != nil || !ok || seen[k] {
			return false
		}
		seen[k] = true
		found := false
		for _, key := range keys {
			if k == key {
				found = true
			}
		}
		if !found {
			return false
		}
		var v json.RawMessage
		if d.Decode(&v) != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return false
		}
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') || len(seen) != len(keys) {
		return false
	}
	_, e = d.Token()
	return e == io.EOF
}
func (c *RawClient) ColdPart(ctx context.Context, token string, key uuid.UUID, a batchmeta.Announcement, body []byte) error {
	data, e := json.Marshal(a)
	hash := sha256.Sum256(body)
	header := base64.RawURLEncoding.EncodeToString(data)
	if c == nil || e != nil || !rawToken(token) || key == uuid.Nil || !validColdHeader(header) || len(body) > MaxInlineBytes || int64(len(body)) != a.Size || hex.EncodeToString(hash[:]) != a.SHA256 {
		return ErrInlineRejected
	}
	req, e := http.NewRequestWithContext(ctx, "POST", c.Origin()+"/v1/batches/cold", bytes.NewReader(body))
	if e != nil {
		return ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", key.String())
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-CRMF-Announcement", header)
	response, e := c.wire.Do(req)
	if e != nil {
		return e
	}
	defer response.Body.Close()
	if response.StatusCode != 202 {
		return httpFailure{response.StatusCode, ErrInlineRejected}
	}
	data, e = io.ReadAll(response.Body)
	var p ColdPartReceipt
	if e != nil || json.Unmarshal(data, &p) != nil || p.Day != a.WindowFrom || p.Generation != a.Generation || p.Part != a.Part {
		return ErrInlineRejected
	}
	return nil
}
func (c *RawClient) ColdStatus(ctx context.Context, token, day, generation string) (ColdReceipt, error) {
	var p ColdReceipt
	if c == nil || !rawToken(token) || !coldDay(day) || !coldGeneration(generation) {
		return p, ErrInlineRejected
	}
	req, e := http.NewRequestWithContext(ctx, "GET", c.Origin()+"/v1/batches/cold/"+day+"/"+generation, nil)
	if e != nil {
		return p, ErrUnavailable
	}
	req.Header.Set("Authorization", "Bearer "+token)
	response, e := c.wire.Do(req)
	if e != nil {
		return p, e
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return p, httpFailure{response.StatusCode, ErrInlineRejected}
	}
	data, e := io.ReadAll(response.Body)
	if e != nil || json.Unmarshal(data, &p) != nil {
		return p, ErrUnavailable
	}
	return p, nil
}
