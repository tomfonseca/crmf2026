package installprotocol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/crmf/crmf/internal/shared/machineinfo"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

type Stage string

const (
	AwaitingDatabase Stage = "awaiting_database"
	DatabaseVerified Stage = "database_verified"
	AgentRegistered  Stage = "agent_registered"
	Complete         Stage = "complete"
)

func (s Stage) Valid() bool {
	return s == AwaitingDatabase || s == DatabaseVerified || s == AgentRegistered || s == Complete
}

// Heartbeat is deliberately NOT agentcontrol.Heartbeat. Its own contract must
// be implemented by the central; it must never make a nonexistent agent online.
type Heartbeat struct {
	Protocol       string    `json:"protocol"`
	Component      string    `json:"component"`
	ObservationID  uuid.UUID `json:"observation_id"`
	InstallationID uuid.UUID `json:"installation_id"`
	rawprotocol.Identity
	Sequence       int64              `json:"sequence"`
	Revision       int64              `json:"revision"`
	UpdaterVersion string             `json:"updater_version"`
	Stage          Stage              `json:"stage"`
	State          string             `json:"state"`
	Inventory      machineinfo.Report `json:"inventory"`
}

var buildPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

func ValidVersion(v string) bool {
	if v == "dev" {
		return true
	}
	if !buildPattern.MatchString(v) {
		return false
	}
	for _, p := range strings.Split(v, ".") {
		n, e := strconv.Atoi(p)
		if e != nil || n > 65535 {
			return false
		}
	}
	return true
}
func (h Heartbeat) Valid() bool {
	return h.Protocol == "updater-heartbeat/v1" && h.Component == "updater" && h.ObservationID != uuid.Nil && h.InstallationID != uuid.Nil && h.Identity.Valid() && h.Sequence > 0 && h.Sequence < 1<<53 && h.Revision >= 0 && h.Revision < 1<<53 && ValidVersion(h.UpdaterVersion) && h.Stage.Valid() && (h.State == "installing" && h.Stage != Complete || h.State == "complete" && h.Stage == Complete || h.State == "interrupted" && h.Stage != Complete) && h.Inventory.Valid()
}
func (h Heartbeat) Digest() string {
	b, _ := json.Marshal(h)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type Receipt struct {
	Protocol       string    `json:"protocol"`
	Component      string    `json:"component"`
	ObservationID  uuid.UUID `json:"observation_id"`
	InstallationID uuid.UUID `json:"installation_id"`
	rawprotocol.Identity
	Sequence        int64     `json:"sequence"`
	HeartbeatSHA256 string    `json:"heartbeat_sha256"`
	ServerTime      time.Time `json:"server_time"`
}

func (r Receipt) Matches(h Heartbeat) bool {
	return r.Protocol == h.Protocol && r.Component == "updater" && r.ObservationID == h.ObservationID && r.InstallationID == h.InstallationID && r.Identity == h.Identity && r.Sequence == h.Sequence && r.HeartbeatSHA256 == h.Digest() && !r.ServerTime.IsZero() && r.ServerTime.Location() == time.UTC
}
