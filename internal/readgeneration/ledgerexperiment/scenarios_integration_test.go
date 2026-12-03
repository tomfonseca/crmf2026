//go:build integration

package ledgerexperiment_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/readgeneration/ledgerexperiment"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRollbackDiscardsRecordFenceAndSyntheticWork(t *testing.T) {
	l, admin, m, o := scenario(t)
	ctx := context.Background()
	if _, err := l.Execute(ctx, m.Binding, m, o, effect(m, "baseline")); err != nil {
		t.Fatal(err)
	}
	failed, parts := successor(m, 3)
	got, err := l.Execute(ctx, failed.Binding, failed, parts, func(ctx context.Context, tx ledgerexperiment.WorkTx) error {
		if err := effect(failed, "uncommitted")(ctx, tx); err != nil {
			return err
		}
		return errors.New("synthetic private failure text must not escape")
	})
	if !errors.Is(err, ledgerexperiment.ErrWork) || got != (ledgerexperiment.Result{}) {
		t.Fatalf("partial success: %+v %v", got, err)
	}
	if r, e := l.Inspect(ctx, failed.Binding, failed.ID); !errors.Is(e, ledgerexperiment.ErrUnconfirmed) || r != (ledgerexperiment.Result{}) {
		t.Fatal("rolled back record became confirmed")
	}
	middle, p := successor(m, 2)
	if _, e := l.Execute(ctx, middle.Binding, middle, p, effect(middle, "middle")); e != nil {
		t.Fatalf("rolled back fence blocked sequence2: %v", e)
	}
	var value string
	if e := admin.QueryRow(ctx, "SELECT value FROM generation_lab.synthetic_effects WHERE tenant_id=$1 AND store_id=$2", m.Binding.TenantID, m.Binding.StoreID).Scan(&value); e != nil || value != "middle" {
		t.Fatal("consumer state not atomic", value, e)
	}
	calls := 0
	oldReplay, e := l.Execute(ctx, m.Binding, m, o, func(context.Context, ledgerexperiment.WorkTx) error { calls++; return nil })
	if e != nil || !oldReplay.Replay || calls != 0 {
		t.Fatal("historical replay re-executed after newer commit", oldReplay, e)
	}
}

func TestImmutableIdentityAndCounter(t *testing.T) {
	l, _, m, o := scenario(t)
	ctx := context.Background()
	if _, err := l.Execute(ctx, m.Binding, m, o, effect(m, "original")); err != nil {
		t.Fatal(err)
	}
	mutated := m
	mutated.Timezone = "UTC"
	if r, e := l.Execute(ctx, m.Binding, mutated, o, effect(m, "bad")); !errors.Is(e, ledgerexperiment.ErrConflict) || r != (ledgerexperiment.Result{}) {
		t.Fatal("changed digest accepted", r, e)
	}
	other, parts := successor(m, 1)
	if r, e := l.Execute(ctx, m.Binding, other, parts, effect(m, "bad")); !errors.Is(e, ledgerexperiment.ErrConflict) || r != (ledgerexperiment.Result{}) {
		t.Fatal("counter reused for another generation", r, e)
	}
}

func TestBindingAndMissingAuthorityNeverAdopt(t *testing.T) {
	l, _, m, o := scenario(t)
	ctx := context.Background()
	for _, field := range []string{"tenant", "store", "device"} {
		t.Run(field, func(t *testing.T) {
			caller := m.Binding
			switch field {
			case "tenant":
				caller.TenantID = uuid.New()
			case "store":
				caller.StoreID = uuid.New()
			case "device":
				caller.DeviceID = uuid.New()
			}
			calls := 0
			r, e := l.Execute(ctx, caller, m, o, func(context.Context, ledgerexperiment.WorkTx) error { calls++; return nil })
			if !errors.Is(e, ledgerexperiment.ErrDenied) || r != (ledgerexperiment.Result{}) || calls != 0 {
				t.Fatal("foreign binding accepted", r, e)
			}
		})
	}
	m.Binding.StoreID = uuid.New()
	o[0].Binding = m.Binding
	if r, e := l.Execute(ctx, m.Binding, m, o, effect(m, "bad")); !errors.Is(e, ledgerexperiment.ErrDenied) || r != (ledgerexperiment.Result{}) {
		t.Fatal("missing authority adopted", r, e)
	}
	if r, e := l.Inspect(ctx, m.Binding, m.ID); !errors.Is(e, ledgerexperiment.ErrUnconfirmed) || r != (ledgerexperiment.Result{}) {
		t.Fatal("negative inspection was success", r, e)
	}
	if r, e := l.Execute(ctx, m.Binding, m, nil, effect(m, "bad")); !errors.Is(e, ledgerexperiment.ErrInvalid) || r != (ledgerexperiment.Result{}) {
		t.Fatal("incomplete descriptors admitted", r, e)
	}
}

func TestFixtureEpochReplacementDoesNotCompareDifferentDevices(t *testing.T) {
	l, admin, m, o := scenario(t)
	ctx := context.Background()
	if _, e := l.Execute(ctx, m.Binding, m, o, effect(m, "old-epoch")); e != nil {
		t.Fatal(e)
	}
	device := uuid.New()
	// Privileged FIXTURE setup, NOT actual device registration/revocation.
	if _, e := admin.Exec(ctx, "UPDATE generation_lab.authorities SET device_id=$3 WHERE tenant_id=$1 AND store_id=$2", m.Binding.TenantID, m.Binding.StoreID, device); e != nil {
		t.Fatal(e)
	}
	if r, e := l.Execute(ctx, m.Binding, m, o, effect(m, "bad")); !errors.Is(e, ledgerexperiment.ErrDenied) || r != (ledgerexperiment.Result{}) {
		t.Fatal("old epoch replay admitted", r, e)
	}
	if r, e := l.Inspect(ctx, m.Binding, m.ID); !errors.Is(e, ledgerexperiment.ErrUnconfirmed) || r != (ledgerexperiment.Result{}) {
		t.Fatal("old epoch reported as current binding", r, e)
	}
	newer, parts := successor(m, 1)
	newer.Binding.DeviceID = device
	parts[0].Binding = newer.Binding
	if r, e := l.Execute(ctx, newer.Binding, newer, parts, effect(newer, "new-epoch")); e != nil || r.Replay {
		t.Fatal("new fixture epoch could not start sequence1", r, e)
	}
}

func TestConcurrentIdenticalRequestsCommitWorkOnce(t *testing.T) {
	l, _, m, o := scenario(t)
	var calls, fresh, replays atomic.Int32
	start := make(chan struct{})
	errs := make(chan error, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			r, e := l.Execute(context.Background(), m.Binding, m, o, func(ctx context.Context, tx ledgerexperiment.WorkTx) error {
				calls.Add(1)
				return effect(m, "once")(ctx, tx)
			})
			if e == nil {
				if r.Replay {
					replays.Add(1)
				} else {
					fresh.Add(1)
				}
			}
			errs <- e
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	if calls.Load() != 1 || fresh.Load() != 1 || replays.Load() != 7 {
		t.Fatalf("duplicate work: calls=%d fresh=%d replays=%d", calls.Load(), fresh.Load(), replays.Load())
	}
}

func TestStoreContentionIsBoundedAndOtherStoreCanProgress(t *testing.T) {
	l, admin, m, o := scenario(t)
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	var releaseOnce sync.Once
	releaseWriter := func() { releaseOnce.Do(func() { close(release) }) }
	go func() {
		_, e := l.Execute(context.Background(), m.Binding, m, o, func(ctx context.Context, tx ledgerexperiment.WorkTx) error {
			close(started)
			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
			return effect(m, "first")(ctx, tx)
		})
		done <- e
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("writer did not start")
	}
	defer releaseWriter()
	calls := 0
	r, e := l.Execute(context.Background(), m.Binding, m, o, func(context.Context, ledgerexperiment.WorkTx) error { calls++; return nil })
	if !errors.Is(e, ledgerexperiment.ErrUnavailable) || r != (ledgerexperiment.Result{}) || calls != 0 {
		t.Fatal("contender did not fail closed", r, e)
	}
	other, parts := successor(m, 1)
	other.Binding.StoreID = uuid.New()
	parts[0].Binding = other.Binding
	if _, e := admin.Exec(context.Background(), "INSERT INTO generation_lab.authorities(tenant_id,store_id,device_id) VALUES($1,$2,$3)", other.Binding.TenantID, other.Binding.StoreID, other.Binding.DeviceID); e != nil {
		t.Fatal(e)
	}
	if _, e := l.Execute(context.Background(), other.Binding, other, parts, effect(other, "other-store")); e != nil {
		t.Fatal("unrelated store blocked", e)
	}
	// Release exactly once before observing the writer.
	releaseWriter()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("writer did not finish")
	}
}

func TestCommitErrorReturnsZeroAndRequiresExplicitInspection(t *testing.T) {
	l, _, m, o := scenario(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	// Cancel immediately before COMMIT. This exercises the uncertain/error path;
	// it does NOT claim to reproduce a committed DB response lost on the wire.
	r, e := l.Execute(ctx, m.Binding, m, o, func(ctx context.Context, tx ledgerexperiment.WorkTx) error {
		calls++
		if e := effect(m, "uncertain")(ctx, tx); e != nil {
			return e
		}
		cancel()
		return nil
	})
	if !errors.Is(e, ledgerexperiment.ErrUncertain) || r != (ledgerexperiment.Result{}) || calls != 1 {
		t.Fatal("commit error leaked a success or retried", r, e, calls)
	}
	status, e := l.Inspect(context.Background(), m.Binding, m.ID)
	if e != nil && !errors.Is(e, ledgerexperiment.ErrUnconfirmed) {
		t.Fatal(e)
	}
	if e != nil && status != (ledgerexperiment.Result{}) {
		t.Fatal("negative inspection returned partial record")
	}
}

func TestRoleGuardRejectsPrivilegedLoginHiddenBySetRole(t *testing.T) {
	_, admin, _, _ := scenario(t)
	ctx := context.Background()
	if _, e := ledgerexperiment.New(ctx, admin); !errors.Is(e, ledgerexperiment.ErrUnavailable) {
		t.Fatal("privileged login accepted", e)
	}
	cfg := admin.Config()
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		_, e := conn.Exec(ctx, "SET ROLE crmf_generation_lab_runtime")
		return e
	}
	disguised, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer disguised.Close()
	if _, e := ledgerexperiment.New(ctx, disguised); !errors.Is(e, ledgerexperiment.ErrUnavailable) {
		t.Fatal("SET ROLE hid privileged session_user", e)
	}
}
