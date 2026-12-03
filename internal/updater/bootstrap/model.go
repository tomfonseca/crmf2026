// Package bootstrap owns the updater's installation identity and resumable
// progress, independently of agent state, MariaDB, MSI and service control.
package bootstrap

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/crmf/crmf/internal/shared/deviceclient"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

var (
	ErrState       = errors.New("updater bootstrap state unavailable; preserve original identity and journal")
	ErrBusy        = errors.New("updater bootstrap is owned by another operation; no effect attempted")
	ErrUncertain   = errors.New("updater effect unconfirmed; reconcile original operation before continuing")
	ErrUnsupported = errors.New("central updater-heartbeat/v1 contract unavailable; no agent-heartbeat fallback")
	ErrNotReceived = errors.New("central positively confirmed this updater observation was not received")
)

type Stage = installprotocol.Stage

const (
	AwaitingDatabase = installprotocol.AwaitingDatabase
	DatabaseVerified = installprotocol.DatabaseVerified
	AgentRegistered  = installprotocol.AgentRegistered
	Complete         = installprotocol.Complete
)

func stageIndex(s Stage) int {
	switch s {
	case AwaitingDatabase:
		return 1
	case DatabaseVerified:
		return 2
	case AgentRegistered:
		return 3
	case Complete:
		return 4
	}
	return 0
}
func follows(before, after Stage) bool {
	return before == AwaitingDatabase && after == DatabaseVerified || before == DatabaseVerified && after == AgentRegistered || before == AgentRegistered && after == Complete
}

// Profile is supplied by the privileged installer after code prevalidation.
// The updater never guesses origin/tenant/store, receives MariaDB secrets or
// takes a pairing code on its command line. Expected identity is immutable.
type Profile struct {
	Origin string `json:"origin"`
	rawprotocol.Identity
	Destination *installprotocol.Destination `json:"destination,omitempty"`
}

func (p Profile) Valid() bool {
	if !p.Identity.Valid() || p.Destination != nil && (!p.Destination.Valid() || p.Destination.Identity != p.Identity) {
		return false
	}
	c, e := deviceclient.New(deviceclient.Config{Origin: p.Origin})
	if e != nil {
		return false
	}
	c.Close()
	return true
}

// Canonical structs, with optional whitespace only, reject duplicate, unknown,
// case-aliased and null fields. This is an internal installer contract, not UI.
func decode(data []byte, v any, maximum int) error {
	if len(data) == 0 || len(data) > maximum || json.Unmarshal(data, v) != nil {
		return ErrState
	}
	b, e := json.Marshal(v)
	var compact bytes.Buffer
	if e != nil || json.Compact(&compact, data) != nil || !bytes.Equal(b, compact.Bytes()) {
		return ErrState
	}
	return nil
}
func DecodeProfile(data []byte) (Profile, error) {
	var p Profile
	if decode(data, &p, 4096) != nil || !p.Valid() {
		return Profile{}, ErrState
	}
	return p, nil
}

type Status struct {
	InstallationID uuid.UUID `json:"installation_id"`
	rawprotocol.Identity
	Phase                   string `json:"phase"`
	Stage                   Stage  `json:"stage"`
	Revision                int64  `json:"revision"`
	Interrupted             bool   `json:"interrupted"`
	FirstHeartbeatConfirmed bool   `json:"first_heartbeat_confirmed"`
	AcknowledgedStage       Stage  `json:"acknowledged_stage"`
	Sequence                int64  `json:"sequence"`
}

func (s Status) valid() bool {
	return s.InstallationID != uuid.Nil && s.Identity.Valid() && (s.Phase == "initialized" || s.Phase == "pair_attempted" || s.Phase == "paired") && s.Stage.Valid() && s.Revision >= 0 && s.Revision < 1<<53 && s.Sequence >= 0 && s.Sequence < 1<<53 && (s.Stage == AwaitingDatabase || s.FirstHeartbeatConfirmed) && (!s.Interrupted || s.Stage != Complete) && stageIndex(s.AcknowledgedStage) <= stageIndex(s.Stage) && (!s.FirstHeartbeatConfirmed && s.AcknowledgedStage == "" || s.FirstHeartbeatConfirmed && s.AcknowledgedStage.Valid()) && (s.Phase == "paired" || s.Stage == AwaitingDatabase && !s.Interrupted && !s.FirstHeartbeatConfirmed && s.Sequence == 0)
}
func installationState(s Status) string {
	if s.Interrupted {
		return "interrupted"
	}
	if s.Stage == Complete {
		return "complete"
	}
	return "installing"
}

// Shared contracts carry no filesystem or service authority.
type Heartbeat = installprotocol.Heartbeat
type Receipt = installprotocol.Receipt

func buildVersion(v string) bool { return installprotocol.ValidVersion(v) }
