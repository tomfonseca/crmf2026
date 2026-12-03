package managed

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/crmf/crmf/internal/agent/privatefs"
	"github.com/crmf/crmf/internal/shared/agentcontrol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
)

// StartupConfirmation is a public, protected local assertion of a successful
// startup RO diagnostic AND actual service-process HTTPS heartbeat response.
// It is not a central signed receipt or capture/ERP authorization.
type StartupConfirmation struct {
	InstallationID uuid.UUID `json:"installation_id"`
	Trial          uuid.UUID `json:"trial"`
	rawprotocol.Identity
	Version              string    `json:"version"`
	PID                  uint32    `json:"pid"`
	ProcessStamp         string    `json:"process_stamp"`
	ConfigurationVersion string    `json:"configuration_version"`
	ServerTime           time.Time `json:"server_time"`
}

func (c StartupConfirmation) Valid() bool {
	hash, e := hex.DecodeString(c.ConfigurationVersion)
	return e == nil && len(hash) == 32 && c.InstallationID != uuid.Nil && c.Trial != uuid.Nil && c.Identity.Valid() && startupVersion(c.Version) && c.PID > 0 && c.ProcessStamp != "" && len(c.ProcessStamp) < 128 && !c.ServerTime.IsZero() && c.ServerTime.Location() == time.UTC
}

// ConfirmStartupPresence is called by the service ONLY after its first
// authenticated heartbeat succeeds. It checks the existing fresh RO-probe row;
// no helper can manufacture health merely from SCM Running or an exit code.
func (s *Store) ConfirmStartupPresence(ctx context.Context, trial uuid.UUID, version string, c agentcontrol.Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, e := s.status(ctx)
	if e != nil || state.Phase != "paired" || !c.Valid() || c.Identity != state.Identity || trial == uuid.Nil || !startupVersion(version) {
		return ErrState
	}
	pid := uint32(os.Getpid())
	stamp, e := ProcessStamp(pid)
	if e != nil {
		return ErrState
	}
	var installation, storedTrial, storedVersion, storedStamp string
	var storedPID uint32
	if s.db.QueryRowContext(ctx, `SELECT installation,trial,version,pid,process_stamp FROM startup_health WHERE singleton=1`).Scan(&installation, &storedTrial, &storedVersion, &storedPID, &storedStamp) != nil || installation != state.InstallationID.String() || storedTrial != trial.String() || storedVersion != version || storedPID != pid || storedStamp != stamp {
		return ErrState
	}
	confirmation := StartupConfirmation{InstallationID: state.InstallationID, Trial: trial, Identity: state.Identity, Version: version, PID: pid, ProcessStamp: stamp, ConfigurationVersion: c.Version, ServerTime: c.ServerTime}
	if !confirmation.Valid() {
		return ErrState
	}
	raw, _ := json.Marshal(confirmation)
	s.uncertain = true
	if _, e = s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS startup_confirmation(singleton INTEGER PRIMARY KEY CHECK(singleton=1),body BLOB NOT NULL); INSERT INTO startup_confirmation VALUES(1,?) ON CONFLICT(singleton) DO UPDATE SET body=excluded.body`, raw); e != nil || ctx.Err() != nil {
		return ErrState
	}
	s.uncertain = false
	return nil
}

// StartupConfirmed reads ONLY the existing database in read-only mode. The
// caller must independently verify SCM, selected binary, live PID/stamp and its
// actual account token. Any missing row/error is unconfirmed, never ready.
func StartupConfirmed(ctx context.Context, root string, installation, trial uuid.UUID, version string, pid uint32, stamp string, identity rawprotocol.Identity) (result StartupConfirmation, err error) {
	if !filepath.IsAbs(root) || privatefs.Check(root) != nil || installation == uuid.Nil || trial == uuid.Nil || !identity.Valid() || !startupVersion(version) || pid == 0 || stamp == "" {
		return result, ErrState
	}
	db, e := readOnlyState(root)
	if e != nil {
		return result, ErrState
	}
	db.SetMaxOpenConns(1)
	defer func() {
		if db.Close() != nil {
			result = StartupConfirmation{}
			err = ErrState
		}
	}()
	if _, e = db.ExecContext(ctx, `PRAGMA busy_timeout=1000`); e != nil {
		return result, ErrState
	}
	var raw []byte
	if db.QueryRowContext(ctx, `SELECT body FROM startup_confirmation WHERE singleton=1`).Scan(&raw) != nil || len(raw) < 1 || len(raw) > 4096 || json.Unmarshal(raw, &result) != nil || !result.Valid() {
		return StartupConfirmation{}, ErrState
	}
	canonical, e := json.Marshal(result)
	if e != nil || string(canonical) != string(raw) || result.InstallationID != installation || result.Trial != trial || result.Version != version || result.PID != pid || result.ProcessStamp != stamp || result.Identity != identity {
		return StartupConfirmation{}, ErrState
	}
	return result, nil
}
