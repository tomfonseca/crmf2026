//go:build integration && linux

package deviceauth_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
)

func cleanupFixture(t *testing.T) (*fixture, deviceauth.Principal, *deviceauth.Maintenance) {
	t.Helper()
	f := setup(t)
	f.exec(t, "TRUNCATE core.device_challenges,core.device_sessions")
	p := f.pair(t)
	m, e := deviceauth.NewMaintenance(f.ctx, f.core)
	if e != nil {
		t.Fatal(e)
	}
	return f, p, m
}

// Direct generated rows are synthetic GC-load fixtures, NOT protocol enrollment.
func seedExpiredState(t *testing.T, f *fixture, p deviceauth.Principal, n int) {
	t.Helper()
	f.exec(t, "INSERT INTO core.device_challenges(id,device_id,nonce_hash,issued_at,expires_at) SELECT gen_random_uuid(),$1,decode(repeat('00',16)||lpad(to_hex(s),32,'0'),'hex'),statement_timestamp()-interval '2 minutes',statement_timestamp()-interval '1 minute' FROM generate_series(1,$2::integer)s", p.DeviceID(), n)
	f.exec(t, "INSERT INTO core.device_sessions(id,device_id,token_hash,issued_at,expires_at) SELECT gen_random_uuid(),$1,decode(repeat('00',16)||lpad(to_hex(s),32,'0'),'hex'),statement_timestamp()-interval '2 minutes',statement_timestamp()-interval '1 minute' FROM generate_series(1,$2::integer)s", p.DeviceID(), n)
	f.exec(t, "INSERT INTO core.device_attempts(purpose,kind,slot,window_start,attempts) SELECT 'challenge','ip',s,statement_timestamp()-interval '2 minutes',1 FROM generate_series(0,$1::integer-1)s", n)
}
func TestDeviceMaintenanceBoundedConcurrentAndAudited(t *testing.T) {
	f, p, m := cleanupFixture(t)
	seedExpiredState(t, f, p, 401)
	var before int64
	if f.admin.QueryRow(f.ctx, "SELECT coalesce(max(id),0) FROM core.audit_log").Scan(&before) != nil {
		t.Fatal("audit fixture")
	}
	var wg sync.WaitGroup
	results := make(chan deviceauth.Pruned, 4)
	failures := make(chan error, 4)
	for range 4 {
		wg.Go(func() {
			r, e := m.Prune(f.ctx)
			if e != nil {
				failures <- e
			} else {
				results <- r
			}
		})
	}
	wg.Wait()
	close(results)
	close(failures)
	for e := range failures {
		t.Fatal("concurrent cleanup failed", e)
	}
	total := deviceauth.Pruned{}
	for r := range results {
		if r.Challenges > 200 || r.Sessions > 200 || r.Attempts > 200 {
			t.Fatal("unbounded batch")
		}
		total.Challenges += r.Challenges
		total.Sessions += r.Sessions
		total.Attempts += r.Attempts
	}
	if total != (deviceauth.Pruned{Challenges: 401, Sessions: 401, Attempts: 401}) {
		t.Fatal("expired rows lost or counted twice")
	}
	var audited deviceauth.Pruned
	if f.admin.QueryRow(f.ctx, "SELECT coalesce(sum((detail->>'expired_challenges')::bigint),0)::bigint,coalesce(sum((detail->>'expired_sessions')::bigint),0)::bigint,coalesce(sum((detail->>'expired_attempts')::bigint),0)::bigint FROM core.audit_log WHERE action='device.maintenance_pruned' AND id>$1", before).Scan(&audited.Challenges, &audited.Sessions, &audited.Attempts) != nil || audited != total {
		t.Fatal("committed aggregates not audited")
	}
	for _, bound := range []any{nil, 0, -1, 201} {
		if _, e := f.core.Exec(f.ctx, "SELECT * FROM core.prune_device_state($1::integer)", bound); e == nil {
			t.Fatal("invalid SQL bound accepted")
		}
	}
	var deleted bool
	if f.core.QueryRow(f.ctx, "SELECT has_table_privilege(current_user,'core.device_attempts','DELETE')").Scan(&deleted) != nil || deleted {
		t.Fatal("general throttle DELETE granted")
	}
	if _, e := deviceauth.NewMaintenance(f.ctx, f.admin); e == nil {
		t.Fatal("migrator accepted as runtime")
	}
	var humanAllowed bool
	if f.admin.QueryRow(f.ctx, "SELECT has_function_privilege('crmf_auth','core.prune_device_state(integer)','EXECUTE')").Scan(&humanAllowed) != nil || humanAllowed {
		t.Fatal("human authentication role received cleanup capability")
	}
}
func TestDeviceMaintenanceSkipsLockedAndPreservesRenewedRateWindow(t *testing.T) {
	f, p, m := cleanupFixture(t)
	seedExpiredState(t, f, p, 1)
	tx, e := f.admin.Begin(f.ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	for _, q := range []string{"SELECT id FROM core.device_challenges FOR UPDATE", "SELECT id FROM core.device_sessions FOR UPDATE", "UPDATE core.device_attempts SET window_start=statement_timestamp(),attempts=1000 WHERE purpose='challenge' AND kind='ip'"} {
		if _, e = tx.Exec(f.ctx, q); e != nil {
			t.Fatal(e)
		}
	}
	start := time.Now()
	got, e := m.Prune(f.ctx)
	if e != nil || got != (deviceauth.Pruned{}) || time.Since(start) > time.Second {
		t.Fatal("cleanup waited on active rows or removed locked state")
	}
	if tx.Commit(f.ctx) != nil {
		t.Fatal("renewed-window fixture")
	}
	got, e = m.Prune(f.ctx)
	if e != nil || got != (deviceauth.Pruned{Challenges: 1, Sessions: 1}) {
		t.Fatal("renewed throttle window cleared")
	}
	var attempts int
	if f.core.QueryRow(f.ctx, "SELECT attempts FROM core.device_attempts WHERE purpose='challenge' AND kind='ip' AND slot=0").Scan(&attempts) != nil || attempts != 1000 {
		t.Fatal("active budget reset")
	}
	f.exec(t, "UPDATE core.device_attempts SET attempts=1000,window_start=statement_timestamp() WHERE purpose='pair' AND kind='global' AND slot=0")
	if _, e = m.Prune(f.ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = f.service.Pair(f.ctx, f.ip, f.code, f.public, nil); !errors.Is(e, deviceauth.ErrRate) {
		t.Fatal("cleanup bypassed live durable rate limit")
	}
}
func TestDeviceMaintenanceAuditFailureRollsBackAndRoleFailureIsNotEmpty(t *testing.T) {
	f, p, m := cleanupFixture(t)
	seedExpiredState(t, f, p, 1)
	f.exec(t, "REVOKE INSERT ON core.audit_log FROM crmf_migrator")
	got, e := m.Prune(f.ctx)
	// Restore explicit fixture ACL before asserting, even if the operation fails.
	f.exec(t, "GRANT INSERT ON core.audit_log TO crmf_migrator")
	if !errors.Is(e, deviceauth.ErrUnavailable) || got != (deviceauth.Pruned{}) {
		t.Fatal("audit failure hidden as empty success")
	}
	got, e = m.Prune(f.ctx)
	if e != nil || got != (deviceauth.Pruned{Challenges: 1, Sessions: 1, Attempts: 1}) {
		t.Fatal("partial deletion escaped rollback")
	}
	f.exec(t, "REVOKE EXECUTE ON FUNCTION core.prune_device_state(integer) FROM crmf_core")
	got, e = m.Prune(f.ctx)
	_, constructErr := deviceauth.NewMaintenance(f.ctx, f.core)
	f.exec(t, "GRANT EXECUTE ON FUNCTION core.prune_device_state(integer) TO crmf_core")
	if e == nil || constructErr == nil || got != (deviceauth.Pruned{}) {
		t.Fatal("missing capability reported as success")
	}
	ctx, cancel := context.WithCancel(f.ctx)
	cancel()
	if got, e = m.Prune(ctx); e == nil || got != (deviceauth.Pruned{}) {
		t.Fatal("canceled pass executed")
	}
	// Empty success after restoration still preserves the immutable device row.
	var retained bool
	if f.admin.QueryRow(f.ctx, "SELECT EXISTS(SELECT 1 FROM core.devices WHERE id=$1)", p.DeviceID()).Scan(&retained) != nil || !retained {
		t.Fatal("identity removed")
	}
}
func TestDeviceMaintenanceCancellationRollsBackPartialWork(t *testing.T) {
	f, p, m := cleanupFixture(t)
	seedExpiredState(t, f, p, 1)
	holder, e := f.admin.Begin(f.ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	if _, e = holder.Exec(f.ctx, "LOCK TABLE core.device_sessions IN ACCESS EXCLUSIVE MODE"); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(f.ctx, 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	got, e := m.Prune(ctx)
	if holder.Rollback(f.ctx) != nil {
		t.Fatal("fixture lock release")
	}
	if e == nil || !errors.Is(ctx.Err(), context.DeadlineExceeded) || got != (deviceauth.Pruned{}) || time.Since(start) > time.Second {
		t.Fatal("canceled blocked pass not bounded")
	}
	got, e = m.Prune(f.ctx)
	if e != nil || got != (deviceauth.Pruned{Challenges: 1, Sessions: 1, Attempts: 1}) {
		t.Fatal("partial work escaped canceled transaction")
	}
}
