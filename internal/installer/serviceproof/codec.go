package serviceproof

import (
	"bytes"
	"encoding/json"
)

// DecodePlan is a bounded internal contract, not an end-user JSON workflow.
// Requiring the canonical flat object rejects unknown/duplicate/aliased/missing
// fields and nulls; no arbitrary command, credential or URI selector is accepted.
func DecodePlan(raw []byte) (Plan, error) {
	var p Plan
	if len(raw) < 1 || len(raw) > 4096 || json.Unmarshal(raw, &p) != nil || !p.Valid() {
		return Plan{}, ErrPlan
	}
	encoded, e := json.Marshal(p)
	var compact bytes.Buffer
	if e != nil || json.Compact(&compact, raw) != nil || !bytes.Equal(encoded, compact.Bytes()) {
		return Plan{}, ErrPlan
	}
	return p, nil
}
