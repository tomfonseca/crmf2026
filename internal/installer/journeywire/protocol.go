// Package journeywire defines the closed GUI/privileged-worker contract. It has
// no process, filesystem, service, network, credential or readiness authority.
package journeywire

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"github.com/crmf/crmf/internal/agent/setupinput"
	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/google/uuid"
)

const Protocol = "installer-journey/v1"

var ErrWire = errors.New("installer worker response unconfirmed; preserve original operation")

type Operation string

const (
	Inspect            Operation = "Inspect"
	Prevalidate        Operation = "Prevalidate"
	ConfirmDestination Operation = "ConfirmDestination"
	PrepareIdentities  Operation = "PrepareIdentities"
	InstallUpdater     Operation = "InstallUpdater"
	Pair               Operation = "Pair"
	StartUpdater       Operation = "StartUpdater"
	ObserveUpdater     Operation = "ObserveUpdater"
	TestDatabase       Operation = "TestDatabase"
	ProtectAgent       Operation = "ProtectAgent"
	RegisterAgent      Operation = "RegisterAgent"
	StartAgent         Operation = "StartAgent"
	Verify             Operation = "Verify"
	Pause              Operation = "Pause"
	Resume             Operation = "Resume"
)

func (o Operation) Valid() bool {
	switch o {
	case Inspect, Prevalidate, ConfirmDestination, PrepareIdentities, InstallUpdater, Pair, StartUpdater, ObserveUpdater, TestDatabase, ProtectAgent, RegisterAgent, StartAgent, Verify, Pause, Resume:
		return true
	}
	return false
}
func (o Operation) SecretPurpose() byte {
	switch o {
	case Prevalidate, Pair:
		return setupinput.PairCode
	case TestDatabase, ProtectAgent:
		return setupinput.Password
	}
	return 0
}

type Database struct {
	Server   string `json:"server"`
	Port     string `json:"port"`
	Database string `json:"database"`
	User     string `json:"user"`
}

// Public context is returned ONLY by an admitted worker and retained by the
// admitted GUI. Prepare still validates destination; Pair independently binds
// the original key to the exact expected central identity.
type Request struct {
	Protocol    string                       `json:"protocol"`
	Operation   Operation                    `json:"operation"`
	Destination *installprotocol.Destination `json:"destination,omitempty"`
	Database    *Database                    `json:"database,omitempty"`
}

func (r Request) Valid() bool {
	if r.Protocol != Protocol || !r.Operation.Valid() {
		return false
	}
	if r.Destination != nil && !r.Destination.Valid() {
		return false
	}
	if r.Operation == PrepareIdentities && r.Destination == nil {
		return false
	}
	needsDB := r.Operation == TestDatabase || r.Operation == ProtectAgent
	if needsDB != (r.Database != nil) {
		return false
	}
	if r.Database != nil {
		for _, v := range []string{r.Database.Server, r.Database.Port, r.Database.Database, r.Database.User} {
			if len(v) == 0 || len(v) > 128 {
				return false
			}
		}
	}
	return true
}

// One bounded public frame followed by ONE CRMFSEC1 secret frame+EOF, or EOF.
// No strings/loggable JSON ever contain the secret. Reader never retries.
func Read(r io.Reader) (Request, []byte, error) {
	var h [10]byte
	if _, e := io.ReadFull(r, h[:]); e != nil || string(h[:8]) != "CRMFJNY1" {
		return Request{}, nil, ErrWire
	}
	n := int(binary.BigEndian.Uint16(h[8:]))
	if n < 1 || n > 8192 {
		return Request{}, nil, ErrWire
	}
	b := make([]byte, n)
	defer clear(b)
	if _, e := io.ReadFull(r, b); e != nil {
		return Request{}, nil, ErrWire
	}
	var req Request
	if json.Unmarshal(b, &req) != nil || !req.Valid() {
		return Request{}, nil, ErrWire
	}
	canonical, e := json.Marshal(req)
	var compact bytes.Buffer
	if e != nil || json.Compact(&compact, b) != nil || !bytes.Equal(canonical, compact.Bytes()) {
		return Request{}, nil, ErrWire
	}
	// Canonical typed roundtrip rejects duplicate/unknown/aliased/null fields at
	// every depth, including the original central destination.
	purpose := req.Operation.SecretPurpose()
	if purpose != 0 {
		secret, e := setupinput.Read(r, purpose)
		if e != nil {
			return Request{}, nil, ErrWire
		}
		return req, secret, nil
	}
	var tail [1]byte
	if n, e := r.Read(tail[:]); n != 0 || e != io.EOF {
		return Request{}, nil, ErrWire
	}
	return req, nil, nil
}

type Snapshot struct {
	Protocol                string                       `json:"protocol"`
	Phase                   string                       `json:"phase"`
	Next                    Operation                    `json:"next"`
	Device                  uuid.UUID                    `json:"device"`
	Tenant                  uuid.UUID                    `json:"tenant"`
	Store                   uuid.UUID                    `json:"store"`
	SourceStore             int32                        `json:"source_store"`
	TenantLabel             string                       `json:"tenant_label"`
	StoreLabel              string                       `json:"store_label"`
	UpdaterReceipt          bool                         `json:"updater_receipt"`
	DatabaseReachable       bool                         `json:"database_reachable"`
	ActualAccountVerified   bool                         `json:"actual_account_verified"`
	AgentPresenceConfirmed  bool                         `json:"agent_presence_confirmed"`
	OriginalActorsQuiescent bool                         `json:"original_actors_quiescent"`
	Destination             *installprotocol.Destination `json:"destination,omitempty"`
}

func Write(w io.Writer, s Snapshot) error {
	if s.Protocol != Protocol || !s.Next.Valid() {
		return ErrWire
	}
	if e := json.NewEncoder(w).Encode(s); e != nil {
		return ErrWire
	}
	return nil
}
