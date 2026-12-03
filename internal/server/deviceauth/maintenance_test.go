package deviceauth_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/server/deviceauth"
)

func TestDeviceMaintenanceRequiresExplicitExistingCapability(t *testing.T) {
	if _, e := deviceauth.NewMaintenance(context.Background(), nil); e == nil {
		t.Fatal("nil pool accepted")
	}
	var m deviceauth.Maintenance
	if counts, e := m.Prune(context.Background()); e == nil || counts != (deviceauth.Pruned{}) {
		t.Fatal("missing capability reported as empty success")
	}
	if m.Run(context.Background(), deviceauth.DefaultMaintenanceSchedule(), slog.New(slog.NewTextHandler(io.Discard, nil))) == nil {
		t.Fatal("zero value started scheduler")
	}
	s := deviceauth.DefaultMaintenanceSchedule()
	if s.Interval != time.Minute || s.Timeout != 2*time.Second || deviceauth.MaintenanceBatchSize != 200 {
		t.Fatal("unexpected conservative maintenance profile")
	}
}
