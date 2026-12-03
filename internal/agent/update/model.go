// Package update coordinates single-attempt service changes behind durable
// intent. It does not download, enroll devices, modify agent data or delete files.
package update

import (
	"context"
	"encoding/hex"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

var ErrUncertain = errors.New("update effect unconfirmed; preserve binaries, journal and agent data; inspect explicitly; no automatic retry")
var ErrHealth = errors.New("update health not confirmed; preserve current/previous images; explicit rollback remains available")

type Image struct {
	Version       string `json:"version"`
	SHA256        string `json:"sha256"`
	Bytes         int64  `json:"size_bytes"`
	Architecture  string `json:"architecture"`
	ManagedSchema int    `json:"managed_schema"`
	SpoolSchema   int    `json:"spool_schema"`
}

func digest(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && hex.EncodeToString(b) == s
}
func semver(s string) ([3]int, bool) {
	var v [3]int
	if !regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`).MatchString(s) {
		return v, false
	}
	for i, p := range strings.Split(s, ".") {
		v[i], _ = strconv.Atoi(p)
		if v[i] > 65535 {
			return v, false
		}
	}
	return v, true
}
func newer(a, b string) bool {
	x, ok := semver(a)
	if !ok {
		return false
	}
	y, ok := semver(b)
	if !ok {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}
func (i Image) valid() bool {
	_, ok := semver(i.Version)
	return ok && digest(i.SHA256) && i.Bytes > 0 && i.Bytes <= 192<<20 && (i.Architecture == "amd64" || i.Architecture == "386") && i.ManagedSchema == 1 && i.SpoolSchema == 3
}

type Selection struct {
	Image Image     `json:"image"`
	Trial uuid.UUID `json:"trial_id"`
}
type Observation struct {
	Binding  string
	Selected Selection
	Running  bool
}
type Plan struct {
	ID       uuid.UUID `json:"id"`
	Binding  string    `json:"binding_sha256"`
	Before   Selection `json:"before"`
	Target   Selection `json:"target"`
	Rollback Selection `json:"rollback"`
	Stage    string    `json:"stage"`
}

// Controller is the OS seam. Each mutation must compare the complete observed
// selection/binding, use bounded I/O and never retry internally. Check must verify
// signatures/hash/architecture AND reader/writer compatibility for both images.
// Observe/Healthy are read-only; absence is never positive evidence of an effect.
type Controller interface {
	Observe(context.Context) (Observation, error)
	Check(context.Context, Image) error
	Stop(context.Context, Selection) error
	Select(context.Context, Selection, Selection) error
	Start(context.Context, Selection) error
	Healthy(context.Context, Selection) (bool, error)
}

func (p Plan) valid() bool {
	return p.ID != uuid.Nil && digest(p.Binding) && p.Before.Image.valid() && p.Target.Image.valid() && p.Before.Image.Architecture == p.Target.Image.Architecture && newer(p.Target.Image.Version, p.Before.Image.Version) && p.Rollback.Image == p.Before.Image && p.Target.Trial != uuid.Nil && p.Rollback.Trial != uuid.Nil && p.Target.Trial != p.Rollback.Trial && p.Target.Trial != p.Before.Trial && p.Rollback.Trial != p.Before.Trial && validStage(p.Stage)
}
func validStage(s string) bool {
	switch s {
	case "prepared", "stop_attempted", "stopped", "select_attempted", "selected", "start_attempted", "started", "confirmed", "rollback_stop_attempted", "rollback_stopped", "rollback_select_attempted", "rollback_selected", "rollback_start_attempted", "rollback_started", "rolled_back":
		return true
	}
	return false
}
