package deviceauth

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/crmf/crmf/internal/server/db/control"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const MaintenanceBatchSize = 200
const maintenanceTimeout = 2 * time.Second

// Pruned reports only committed aggregate counts, never identities or proofs.
type Pruned struct{ Challenges, Sessions, Attempts int64 }
type Maintenance struct {
	pool    *pgxpool.Pool
	running atomic.Bool
}

// NewMaintenance validates an existing capability. It never migrates, loads a
// signer, opens a tenant pool or enables a scheduler/server implicitly.
func NewMaintenance(ctx context.Context, pool *pgxpool.Pool) (*Maintenance, error) {
	if pool == nil || ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	bounded, cancel := context.WithTimeout(ctx, maintenanceTimeout)
	defer cancel()
	var allowed bool
	const check = "SELECT session_user='crmf_core' AND current_user='crmf_core' AND NOT(rolsuper OR rolcreatedb OR rolcreaterole OR rolinherit OR rolbypassrls) AND NOT EXISTS(SELECT 1 FROM pg_auth_members WHERE member=pg_roles.oid) AND has_function_privilege(current_user,'core.prune_device_state(integer)','EXECUTE') FROM pg_roles WHERE rolname=current_user"
	if pool.QueryRow(bounded, check).Scan(&allowed) != nil || !allowed {
		return nil, ErrUnavailable
	}
	return &Maintenance{pool: pool}, nil
}

// Prune executes ONE bounded atomic pass. Empty success is distinct from error;
// failed/canceled/uncertain commits return zero counts and are never retried here.
func (m *Maintenance) Prune(ctx context.Context) (Pruned, error) {
	zero := Pruned{}
	if m == nil || m.pool == nil || ctx.Err() != nil {
		return zero, ErrUnavailable
	}
	bounded, cancel := context.WithTimeout(ctx, maintenanceTimeout)
	defer cancel()
	tx, e := m.pool.BeginTx(bounded, pgx.TxOptions{})
	if e != nil {
		return zero, ErrUnavailable
	}
	defer func() {
		closeCtx, stop := context.WithTimeout(context.Background(), time.Second)
		defer stop()
		_ = tx.Rollback(closeCtx)
	}()
	if _, e = tx.Exec(bounded, "SET LOCAL statement_timeout='1500ms'; SET LOCAL lock_timeout='100ms'"); e != nil {
		return zero, ErrUnavailable
	}
	row, e := control.New(tx).PruneExpiredDeviceState(bounded, MaintenanceBatchSize)
	if e != nil {
		return zero, ErrUnavailable
	}
	counts := Pruned{row.Challenges, row.Sessions, row.Attempts}
	for _, n := range []int64{counts.Challenges, counts.Sessions, counts.Attempts} {
		if n < 0 || n > MaintenanceBatchSize {
			return zero, ErrUnavailable
		}
	}
	if tx.Commit(bounded) != nil {
		return zero, ErrUnavailable
	}
	return counts, nil
}

// MaintenanceSchedule is explicit process-local scheduling, not persisted work.
type MaintenanceSchedule struct{ Interval, Timeout time.Duration }

func DefaultMaintenanceSchedule() MaintenanceSchedule {
	return MaintenanceSchedule{Interval: time.Minute, Timeout: maintenanceTimeout}
}

// Run performs an immediate bounded pass, then waits after completion; no
// overlapping/catch-up passes or in-pass automatic retries. Caller owns startup.
func (m *Maintenance) Run(ctx context.Context, s MaintenanceSchedule, logger *slog.Logger) error {
	if m == nil || m.pool == nil || logger == nil || s.Interval < time.Second || s.Interval > 5*time.Minute || s.Timeout < 100*time.Millisecond || s.Timeout > maintenanceTimeout || s.Timeout > s.Interval {
		return ErrUnavailable
	}
	if !m.running.CompareAndSwap(false, true) {
		return ErrUnavailable
	}
	defer m.running.Store(false)
	for {
		if ctx.Err() != nil {
			return nil
		}
		bounded, cancel := context.WithTimeout(ctx, s.Timeout)
		counts, e := m.Prune(bounded)
		cancel()
		if ctx.Err() != nil {
			return nil
		}
		if e != nil {
			logger.WarnContext(ctx, "device maintenance unavailable")
		} else {
			logger.InfoContext(ctx, "device maintenance completed", "expired_challenges", counts.Challenges, "expired_sessions", counts.Sessions, "expired_attempts", counts.Attempts)
		}
		timer := time.NewTimer(s.Interval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return nil
		case <-timer.C:
		}
	}
}
