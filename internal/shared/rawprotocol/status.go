// Package rawprotocol describes raw conservation, never analytical admission.
package rawprotocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/crmf/crmf/internal/batchmeta"
	"github.com/google/uuid"
)

var ErrInvalid = errors.New("raw receipt invalid; preserve sealed local batch")

type Identity struct {
	DeviceID uuid.UUID `json:"device_id"`
	TenantID uuid.UUID `json:"tenant_id"`
	StoreID  uuid.UUID `json:"store_id"`
}

func (i Identity) Valid() bool {
	return i.DeviceID != uuid.Nil && i.TenantID != uuid.Nil && i.StoreID != uuid.Nil
}

type Status struct {
	Identity
	BatchID            uuid.UUID              `json:"batch_id"`
	RequestID          uuid.UUID              `json:"request_id"`
	State              string                 `json:"state"`
	Announcement       batchmeta.Announcement `json:"announcement"`
	RawVerified        bool                   `json:"raw_verified"`
	RawOnly            bool                   `json:"raw_only"`
	DeletionAuthorized bool                   `json:"deletion_authorized"`
}

// Decode rejects duplicate/case-variant/extra/null keys at BOTH object levels.
// Identity is server-resolved and must additionally match protected client state.
func Decode(data []byte) (Status, error) {
	var zero Status
	if len(data) > 8192 {
		return zero, ErrInvalid
	}
	d := json.NewDecoder(bytes.NewReader(data))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return zero, ErrInvalid
	}
	fields := map[string]json.RawMessage{}
	for d.More() {
		t, e = d.Token()
		key, ok := t.(string)
		if e != nil || !ok {
			return zero, ErrInvalid
		}
		switch key {
		case "device_id", "tenant_id", "store_id", "batch_id", "request_id", "state", "announcement", "raw_verified", "raw_only", "deletion_authorized":
		default:
			return zero, ErrInvalid
		}
		if _, ok = fields[key]; ok {
			return zero, ErrInvalid
		}
		var v json.RawMessage
		if d.Decode(&v) != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return zero, ErrInvalid
		}
		fields[key] = v
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') || len(fields) != 10 {
		return zero, ErrInvalid
	}
	if _, e = d.Token(); e != io.EOF {
		return zero, ErrInvalid
	}
	for _, key := range []string{"device_id", "tenant_id", "store_id", "batch_id", "request_id"} {
		var v string
		if json.Unmarshal(fields[key], &v) != nil {
			return zero, ErrInvalid
		}
		id, e := uuid.Parse(v)
		if e != nil || id == uuid.Nil || id.String() != v {
			return zero, ErrInvalid
		}
	}
	var s Status
	if json.Unmarshal(data, &s) != nil || !s.Valid() || !s.RawOnly || s.DeletionAuthorized {
		return zero, ErrInvalid
	}
	s.Announcement, e = batchmeta.Decode(bytes.NewReader(fields["announcement"]))
	if e != nil {
		return zero, ErrInvalid
	}
	if s.State != "reserved" && s.State != "uploading" && s.State != "raw_received" || s.State == "reserved" && s.RawVerified || s.State == "raw_received" && !s.RawVerified {
		return zero, ErrInvalid
	}
	return s, nil
}
