package rawprotocol

import (
	"bytes"
	"encoding/json"
	"io"
)

// Processing is separate from byte conservation. Neither receipt authorizes
// deletion, asserts coverage, or claims validated CMV/seller attribution.
type Processing struct {
	Receipt            Status `json:"receipt"`
	Processed          bool   `json:"processed"`
	DeletionAuthorized bool   `json:"deletion_authorized"`
}

func DecodeProcessing(data []byte) (Processing, error) {
	var zero Processing
	if len(data) > 12288 {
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
		k, ok := t.(string)
		if e != nil || !ok || (k != "receipt" && k != "processed" && k != "deletion_authorized") {
			return zero, ErrInvalid
		}
		if _, ok = fields[k]; ok {
			return zero, ErrInvalid
		}
		var v json.RawMessage
		if d.Decode(&v) != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return zero, ErrInvalid
		}
		fields[k] = v
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') || len(fields) != 3 {
		return zero, ErrInvalid
	}
	if _, e = d.Token(); e != io.EOF {
		return zero, ErrInvalid
	}
	var p Processing
	if json.Unmarshal(data, &p) != nil || p.DeletionAuthorized {
		return zero, ErrInvalid
	}
	p.Receipt, e = Decode(fields["receipt"])
	if e != nil || p.Receipt.State != "raw_received" || !p.Receipt.RawVerified {
		return zero, ErrInvalid
	}
	return p, nil
}
