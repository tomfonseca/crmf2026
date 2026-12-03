package deviceauth

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/crmf/crmf/internal/shared/installprotocol"
	"github.com/crmf/crmf/internal/shared/rawprotocol"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func identity(p Principal) rawprotocol.Identity {
	return rawprotocol.Identity{DeviceID: p.DeviceID(), TenantID: p.TenantID(), StoreID: p.StoreID()}
}

// InstallationHeartbeat acknowledges only a committed updater observation. It
// deliberately never changes devices.agent_version/last_heartbeat_at or agent
// observations, authorizes capture, or asserts independent Windows/ERP health.
func (s *Service) InstallationHeartbeat(ctx context.Context, token string, h installprotocol.Heartbeat) (installprotocol.Receipt, error) {
	var receipt installprotocol.Receipt
	if !h.Valid() {
		return receipt, installprotocol.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, e := s.WithSession(ctx, token, func(tx pgx.Tx, p Principal) error {
		if h.Identity != identity(p) {
			return ErrDenied
		}
		var saved []byte
		e := tx.QueryRow(ctx, `SELECT receipt FROM core.device_installation_receipts WHERE device_id=$1 AND observation_id=$2`, p.DeviceID(), h.ObservationID).Scan(&saved)
		if e == nil {
			if installprotocol.DecodeObject(saved, &receipt, 4096) != nil || !receipt.Matches(h) {
				return ErrDenied
			}
			return nil
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return ErrUnavailable
		}
		var installation uuid.UUID
		var sequence, revision int64
		var previousStage installprotocol.Stage
		var now, minute time.Time
		var count int
		e = tx.QueryRow(ctx, `SELECT installation_id,sequence,revision,stage,minute_start,samples_in_minute FROM core.device_installations WHERE device_id=$1`, p.DeviceID()).Scan(&installation, &sequence, &revision, &previousStage, &minute, &count)
		fresh := errors.Is(e, pgx.ErrNoRows)
		if e != nil && !fresh {
			return ErrUnavailable
		}
		if fresh && h.Stage != installprotocol.AwaitingDatabase {
			return ErrDenied
		}
		if !fresh && (installation != h.InstallationID || h.Sequence <= sequence || h.Revision < revision || installationStage(h.Stage) < installationStage(previousStage)) {
			return ErrDenied
		}
		if tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&now) != nil {
			return ErrUnavailable
		}
		now = now.UTC()
		if fresh || !now.Before(minute.Add(time.Minute)) {
			minute = now
			count = 0
		}
		if count >= 12 {
			return ErrRate
		}
		count++
		receipt = installprotocol.Receipt{Protocol: h.Protocol, Component: "updater", ObservationID: h.ObservationID, InstallationID: h.InstallationID, Identity: h.Identity, Sequence: h.Sequence, HeartbeatSHA256: h.Digest(), ServerTime: now}
		encoded, e := json.Marshal(receipt)
		if e != nil {
			return ErrUnavailable
		}
		inventory, e := json.Marshal(h.Inventory)
		if e != nil {
			return ErrUnavailable
		}
		_, e = tx.Exec(ctx, `INSERT INTO core.device_installations(device_id,installation_id,observation_id,sequence,revision,stage,state,updater_version,inventory,received_at,minute_start,samples_in_minute)
   VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9::jsonb,$10,$11,$12)
   ON CONFLICT(device_id) DO UPDATE SET observation_id=excluded.observation_id,sequence=excluded.sequence,revision=excluded.revision,stage=excluded.stage,state=excluded.state,updater_version=excluded.updater_version,inventory=excluded.inventory,received_at=excluded.received_at,minute_start=excluded.minute_start,samples_in_minute=excluded.samples_in_minute`, p.DeviceID(), h.InstallationID, h.ObservationID, h.Sequence, h.Revision, h.Stage, h.State, h.UpdaterVersion, string(inventory), now, minute, count)
		if e != nil {
			return ErrUnavailable
		}
		_, e = tx.Exec(ctx, `INSERT INTO core.device_installation_receipts(device_id,observation_id,installation_id,sequence,heartbeat_sha256,received_at,receipt) VALUES($1,$2,$3,$4,$5,$6,$7::jsonb)`, p.DeviceID(), h.ObservationID, h.InstallationID, h.Sequence, receipt.HeartbeatSHA256, now, string(encoded))
		if e != nil {
			return ErrUnavailable
		}
		return nil
	})
	if e != nil {
		return installprotocol.Receipt{}, e
	}
	return receipt, nil
}
func installationStage(stage installprotocol.Stage) int {
	switch stage {
	case installprotocol.AwaitingDatabase:
		return 1
	case installprotocol.DatabaseVerified:
		return 2
	case installprotocol.AgentRegistered:
		return 3
	case installprotocol.Complete:
		return 4
	}
	return 0
}

// InstallationReceipt's negative answer is returned only after the same live,
// authenticated binding and a successful database transaction. Receipts are not
// deleted, so absence means never recorded, not "outside a retention window".
func (s *Service) InstallationReceipt(ctx context.Context, token string, observation uuid.UUID) (installprotocol.Receipt, *installprotocol.MissingObservation, error) {
	var receipt installprotocol.Receipt
	var missing *installprotocol.MissingObservation
	if observation == uuid.Nil {
		return receipt, nil, installprotocol.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_, e := s.WithSession(ctx, token, func(tx pgx.Tx, p Principal) error {
		var saved []byte
		e := tx.QueryRow(ctx, `SELECT receipt FROM core.device_installation_receipts WHERE device_id=$1 AND observation_id=$2`, p.DeviceID(), observation).Scan(&saved)
		if errors.Is(e, pgx.ErrNoRows) {
			missing = &installprotocol.MissingObservation{Protocol: "updater-heartbeat/v1", Component: "updater", ObservationID: observation, Identity: identity(p), Absent: true}
			return nil
		}
		if e != nil || installprotocol.DecodeObject(saved, &receipt, 4096) != nil || receipt.Identity != identity(p) || receipt.ObservationID != observation {
			return ErrUnavailable
		}
		return nil
	})
	if e != nil {
		return installprotocol.Receipt{}, nil, e
	}
	return receipt, missing, nil
}
