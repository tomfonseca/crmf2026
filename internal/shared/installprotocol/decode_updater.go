package installprotocol

import (
	"encoding/json"

	"github.com/crmf/crmf/internal/shared/machineinfo"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

func DecodeHeartbeat(raw []byte) (Heartbeat, error) {
	var h Heartbeat
	if DecodeObject(raw, &h, 8192) != nil || !h.Valid() {
		return Heartbeat{}, ErrInvalid
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return Heartbeat{}, ErrInvalid
	}
	inventory, e := machineinfo.Decode(fields["inventory"])
	if e != nil {
		return Heartbeat{}, ErrInvalid
	}
	h.Inventory = inventory
	return h, nil
}

// MissingObservation is a positive, authenticated DB result. A generic router
// 404 is never evidence of absence and must not authorize a write replay.
type MissingObservation struct {
	Protocol      string    `json:"protocol"`
	Component     string    `json:"component"`
	ObservationID uuid.UUID `json:"observation_id"`
	rawprotocol.Identity
	Absent bool `json:"absent"`
}
