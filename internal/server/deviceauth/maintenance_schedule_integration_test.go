//go:build integration && linux

package deviceauth_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
)

type maintenanceLogs struct{ events chan slog.Record }

func (h *maintenanceLogs) Enabled(context.Context, slog.Level) bool { return true }
func (h *maintenanceLogs) Handle(_ context.Context, r slog.Record) error {
	h.events <- r.Clone()
	return nil
}
func (h *maintenanceLogs) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *maintenanceLogs) WithGroup(string) slog.Handler      { return h }
func maintenanceEvent(t *testing.T, h *maintenanceLogs) slog.Record {
	t.Helper()
	select {
	case e := <-h.events:
		return e
	case <-time.After(4 * time.Second):
		t.Fatal("scheduled pass missing")
		return slog.Record{}
	}
}
func TestDeviceMaintenanceScheduleIsExplicitSerialAndCancellable(t *testing.T) {
	f, p, m := cleanupFixture(t)
	seedExpiredState(t, f, p, 1)
	logs := &maintenanceLogs{events: make(chan slog.Record, 8)}
	logger := slog.New(logs)
	for _, s := range []deviceauth.MaintenanceSchedule{{}, {Interval: time.Millisecond, Timeout: time.Millisecond}, {Interval: time.Second, Timeout: 2 * time.Second}, {Interval: time.Hour, Timeout: time.Second}} {
		if m.Run(f.ctx, s, logger) == nil {
			t.Fatal("unsafe schedule accepted")
		}
	}
	schedule := deviceauth.DefaultMaintenanceSchedule()
	schedule.Interval = time.Second
	schedule.Timeout = 500 * time.Millisecond
	ctx, cancel := context.WithCancel(f.ctx)
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- m.Run(ctx, schedule, logger) }()
	first := maintenanceEvent(t, logs)
	if first.Level != slog.LevelInfo || first.Message != "device maintenance completed" {
		t.Fatal("first scheduled cleanup failed")
	}
	fields := 0
	first.Attrs(func(a slog.Attr) bool {
		if a.Key != "expired_challenges" && a.Key != "expired_sessions" && a.Key != "expired_attempts" {
			t.Fatal("unexpected identity/proof log field")
		}
		if a.Value.Kind() != slog.KindInt64 || a.Value.Int64() != 1 {
			t.Fatal("bad committed count")
		}
		fields++
		return true
	})
	if fields != 3 {
		t.Fatal("missing cleanup aggregates")
	}
	if m.Run(ctx, schedule, logger) == nil {
		t.Fatal("duplicate scheduler started")
	}
	seedExpiredState(t, f, p, 1)
	second := maintenanceEvent(t, logs)
	if second.Level != slog.LevelInfo {
		t.Fatal("subsequent scheduled cleanup failed")
	}
	cancel()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal("clean cancellation failed")
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler ignored cancellation")
	}
	if got, e := m.Prune(f.ctx); e != nil || got != (deviceauth.Pruned{}) {
		t.Fatal("scheduled pass not committed")
	}
}
func TestDeviceMaintenanceScheduleReportsFailureWithoutLeakingOrImmediateRetry(t *testing.T) {
	f, p, m := cleanupFixture(t)
	seedExpiredState(t, f, p, 1)
	logs := &maintenanceLogs{events: make(chan slog.Record, 8)}
	logger := slog.New(logs)
	f.exec(t, "REVOKE EXECUTE ON FUNCTION core.prune_device_state(integer) FROM crmf_core")
	ctx, cancel := context.WithCancel(f.ctx)
	t.Cleanup(cancel)
	done := make(chan error, 1)
	schedule := deviceauth.MaintenanceSchedule{Interval: time.Second, Timeout: 500 * time.Millisecond}
	go func() { done <- m.Run(ctx, schedule, logger) }()
	first := maintenanceEvent(t, logs)
	f.exec(t, "GRANT EXECUTE ON FUNCTION core.prune_device_state(integer) TO crmf_core")
	if first.Level != slog.LevelWarn || first.Message != "device maintenance unavailable" || first.NumAttrs() != 0 {
		t.Fatal("failure log leaks details or pretends success")
	}
	select {
	case <-logs.events:
		t.Fatal("failed sweep retried immediately")
	case <-time.After(100 * time.Millisecond):
	}
	if second := maintenanceEvent(t, logs); second.Level != slog.LevelInfo {
		t.Fatal("next scheduled pass did not recover")
	}
	cancel()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal("cancellation failed")
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler did not stop")
	}
}
