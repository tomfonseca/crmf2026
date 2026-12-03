// Package serviceproof observes bootstrap service facts without installation,
// control, credentials, protected-state access, or readiness authority.
package serviceproof

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

var (
	ErrPlan        = errors.New("invalid public service observation plan")
	ErrUnconfirmed = errors.New("service observation unconfirmed; preserve original intent")
	ErrUnsupported = errors.New("native service observation requires Windows")
	errAbsent      = errors.New("SCM positively reports service does not exist")
)

type Service string

const (
	Agent   Service = "CRMFAgent"
	Updater Service = "CRMFUpdater"
)

// Plan describes only public bootstrap configuration. The installer builds it
// from its verified package and immutable destination, never a command/profile URL.
// Initial services must be own-process, demand-start, normal error control, with
// no dependencies or recovery actions. Final delayed-auto/recovery is separate.
type Plan struct {
	Service          Service    `json:"service"`
	Executable       string     `json:"executable"`
	StateRoot        string     `json:"state_root"`
	ExecutableSHA256 string     `json:"executable_sha256"`
	ServiceSIDType   uint32     `json:"service_sid_type"`
	StartupTrial     *uuid.UUID `json:"startup_trial,omitempty"`
}

func localPath(s string) bool {
	if len(s) < 4 || len(s) > 240 || s[0] < 'A' || s[0] > 'Z' || s[1:3] != `:\` || strings.ContainsAny(s[3:], `/:"<>|?*%`) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	for _, part := range strings.Split(s[3:], `\`) {
		if part == "" || part == "." || part == ".." || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
		base := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9' {
			return false
		}
	}
	return true
}
func hexDigest(s string) bool {
	if len(s) != 64 || s != strings.ToLower(s) {
		return false
	}
	_, e := hex.DecodeString(s)
	return e == nil
}
func (p Plan) Valid() bool {
	executableName := "agent.exe"
	if p.Service == Updater {
		executableName = "updater.exe"
	}
	return (p.Service == Agent || p.Service == Updater) && localPath(p.Executable) && localPath(p.StateRoot) && strings.HasSuffix(strings.ToLower(p.Executable), `\`+executableName) && !strings.EqualFold(p.Executable, p.StateRoot) && hexDigest(p.ExecutableSHA256) && (p.ServiceSIDType == 0 || p.ServiceSIDType == 1) && (p.Service != Agent || p.ServiceSIDType == 1) && (p.StartupTrial == nil || p.Service == Agent && *p.StartupTrial != uuid.Nil)
}
func (p Plan) command() string {
	flag := "--state"
	if p.Service == Updater {
		flag = "--bootstrap-state"
	}
	command := `"` + p.Executable + `" service ` + flag + ` "` + p.StateRoot + `"`
	if p.StartupTrial != nil {
		command += ` --update-trial ` + p.StartupTrial.String()
	}
	return command
}

// CommandLine/Account contain only the closed catalog's exact public values.
func (p Plan) CommandLine() (string, error) {
	if !p.Valid() {
		return "", ErrPlan
	}
	return p.command(), nil
}
func (p Plan) Account() (string, error) {
	if !p.Valid() {
		return "", ErrPlan
	}
	return p.account(), nil
}
func (p Plan) account() string {
	if p.Service == Updater {
		return "LocalSystem"
	}
	return `NT SERVICE\CRMFAgent`
}
func (p Plan) Digest() (string, error) {
	if !p.Valid() {
		return "", ErrPlan
	}
	b, _ := json.Marshal(p)
	return digest(b), nil
}
func digest(b []byte) string { x := sha256.Sum256(b); return hex.EncodeToString(x[:]) }

type Observation struct {
	Schema               int       `json:"schema_version"`
	ObservationID        uuid.UUID `json:"observation_id"`
	EffectID             uuid.UUID `json:"effect_id"`
	PlanSHA256           string    `json:"plan_sha256"`
	ObservedAt           time.Time `json:"observed_at"`
	Service              Service   `json:"service"`
	Presence             string    `json:"presence"`
	ConfigurationMatches bool      `json:"configuration_matches"`
	BinaryMatches        bool      `json:"binary_matches"`
	State                uint32    `json:"scm_state"`
	PID                  uint32    `json:"pid"`
	Win32ExitCode        uint32    `json:"win32_exit_code"`
	ServiceExitCode      uint32    `json:"service_exit_code"`
	// Deliberately false: administrative/SCM observation proves none of these.
	PublisherVerified           bool `json:"publisher_verified"`
	ActualAccountAccessVerified bool `json:"actual_account_access_verified"`
	AgentReadinessVerified      bool `json:"agent_readiness_verified"`
}

func (o Observation) Digest() (string, error) {
	if o.Schema != 1 || o.ObservationID == uuid.Nil || o.EffectID == uuid.Nil || !hexDigest(o.PlanSHA256) || o.ObservedAt.IsZero() || o.ObservedAt.Location() != time.UTC || (o.Service != Agent && o.Service != Updater) || o.PublisherVerified || o.ActualAccountAccessVerified || o.AgentReadinessVerified {
		return "", ErrUnconfirmed
	}
	switch o.Presence {
	case "absent_now":
		if o.ConfigurationMatches || o.BinaryMatches || o.State != 0 || o.PID != 0 || o.Win32ExitCode != 0 || o.ServiceExitCode != 0 {
			return "", ErrUnconfirmed
		}
	case "present":
		if !validState(o.State, o.PID) || o.BinaryMatches && !o.ConfigurationMatches {
			return "", ErrUnconfirmed
		}
	default:
		return "", ErrUnconfirmed
	}
	b, _ := json.Marshal(o)
	return digest(b), nil
}

// DigestFor binds evidence to the original intent UUID and exact public plan.
// The controller must additionally compare that plan digest with the durable
// intent's TargetSHA256. Neither digest is a signature or readiness authority.
func (o Observation) DigestFor(effectID uuid.UUID, p Plan) (string, error) {
	target, e := p.Digest()
	if e != nil || effectID == uuid.Nil || o.EffectID != effectID || o.PlanSHA256 != target || o.Service != p.Service {
		return "", ErrUnconfirmed
	}
	return o.Digest()
}

// Snapshot is private: raw SCM strings (potentially containing third-party data)
// must never leave the observer or be hashed/logged as arbitrary output.
type snapshot struct {
	Command, Account                                string
	Type, RuntimeType, Start, ErrorControl, SIDType uint32
	Delayed, Dependencies, RecoveryActions          bool
	State, PID, Win32Exit, ServiceExit              uint32
}
type reader interface {
	Snapshot() (snapshot, error)
	Close() error
}
type backend interface {
	Open(Service) (reader, error)
	HashBinary(context.Context, string) (string, error)
}

func validState(state, pid uint32) bool {
	return state >= 1 && state <= 7 && (state != 1 || pid == 0) && (state != 4 || pid > 0)
}
func matches(p Plan, s snapshot) bool {
	return s.Command == p.command() && strings.EqualFold(s.Account, p.account()) && s.Type == 16 && s.RuntimeType == 16 && s.Start == 3 && s.ErrorControl == 1 && s.SIDType == p.ServiceSIDType && !s.Delayed && !s.Dependencies && !s.RecoveryActions
}

// Observe is one read-only snapshot, NOT an authorization to install/start/retry.
// absent_now does not establish that an uncertain earlier write never happened
// or cannot finish later. Reconciliation also needs the original actor quiescent.
func Observe(ctx context.Context, effectID uuid.UUID, p Plan) (Observation, error) {
	if !p.Valid() || effectID == uuid.Nil {
		return Observation{}, ErrPlan
	}
	return observeBound(ctx, effectID, p, nativeBackend{})
}
func observeBound(ctx context.Context, effectID uuid.UUID, p Plan, b backend) (result Observation, err error) {
	if !p.Valid() || effectID == uuid.Nil {
		return result, ErrPlan
	}
	if ctx.Err() != nil {
		return result, ErrUnconfirmed
	}
	h, e := b.Open(p.Service)
	if errors.Is(e, errAbsent) {
		if ctx.Err() != nil {
			return result, ErrUnconfirmed
		}
		id, e := uuid.NewRandom()
		if e != nil {
			return result, ErrUnconfirmed
		}
		plan, _ := p.Digest()
		return Observation{Schema: 1, ObservationID: id, EffectID: effectID, PlanSHA256: plan, ObservedAt: time.Now().UTC(), Service: p.Service, Presence: "absent_now"}, nil
	}
	if e != nil || h == nil {
		if errors.Is(e, ErrUnsupported) {
			return result, ErrUnsupported
		}
		return result, ErrUnconfirmed
	}
	defer func() {
		if h.Close() != nil {
			result = Observation{}
			err = ErrUnconfirmed
		}
	}()
	first, e := h.Snapshot()
	if e != nil || !validState(first.State, first.PID) || ctx.Err() != nil {
		return result, ErrUnconfirmed
	}
	same := matches(p, first)
	binaryMatches := false
	if same {
		hash, e := b.HashBinary(ctx, p.Executable)
		if e != nil || !hexDigest(hash) {
			return result, ErrUnconfirmed
		}
		binaryMatches = hash == p.ExecutableSHA256
	}
	second, e := h.Snapshot()
	if e != nil || first != second || ctx.Err() != nil {
		return result, ErrUnconfirmed
	}
	id, e := uuid.NewRandom()
	if e != nil {
		return result, ErrUnconfirmed
	}
	plan, _ := p.Digest()
	result = Observation{Schema: 1, ObservationID: id, EffectID: effectID, PlanSHA256: plan, ObservedAt: time.Now().UTC(), Service: p.Service, Presence: "present", ConfigurationMatches: same, BinaryMatches: binaryMatches, State: first.State, PID: first.PID, Win32ExitCode: first.Win32Exit, ServiceExitCode: first.ServiceExit}
	return result, nil
}
