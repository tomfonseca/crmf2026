package rawreceive

import (
	"github.com/crmf/crmf/internal/batchmeta"
	"testing"
)

func TestDeltaWindowPlanBoundaries(t *testing.T) {
	for _, history := range []string{"2026-03-01", "2025-10-01", "2025-04-01"} {
		a := batchmeta.Announcement{Version: 2, Mode: "delta", WindowFrom: history, WindowTo: history}
		if !deltaWindow(a, history, "2026-04-30") {
			t.Fatal("history boundary refused", history)
		}
		a.WindowFrom = "2025-03-31"
		if deltaWindow(a, history, "2026-04-30") {
			t.Fatal("before history accepted")
		}
		a.WindowFrom = "2026-04-30"
		a.WindowTo = "2026-04-30"
		if !deltaWindow(a, history, "2026-04-30") {
			t.Fatal("today refused")
		}
		a.WindowTo = "2026-05-01"
		if deltaWindow(a, history, "2026-04-30") {
			t.Fatal("tomorrow accepted")
		}
		a.WindowTo = "2026-04-30"
		a.Mode = "snapshot"
		if deltaWindow(a, history, "2026-04-30") {
			t.Fatal("snapshot accepted")
		}
	}
}
