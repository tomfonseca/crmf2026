package update

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/crmf/crmf/internal/agent/privatefs"
)

func TestStagingSlotBudgetIncludesEveryFailedVersion(t *testing.T) {
	s, key := stagingFixture(t)
	body := minimalStagePE(t)
	for i := 1; i <= MaxStagedImages; i++ {
		if _, e := s.Stage(ctx, stageDescriptor(t, key, fmt.Sprintf("1.%d.0", i), body, 0), bytes.NewReader(nil), "1.0.0"); e == nil {
			t.Fatal("empty body accepted")
		}
	}
	probe := &unreadBody{}
	if _, e := s.Stage(ctx, stageDescriptor(t, key, "2.0.0", body, 0), probe, "1.0.0"); e == nil || probe.calls != 0 {
		t.Fatal("slot quota bypassed")
	}
	rows, e := s.Inspect(ctx)
	if e != nil || len(rows) != MaxStagedImages {
		t.Fatal("failed reservations lost", e)
	}
}
func TestStagingTamperAndMissingAcknowledgedArtifactsRefuse(t *testing.T) {
	for _, failure := range []string{"tamper", "missing", "orphan"} {
		t.Run(failure, func(t *testing.T) {
			s, key := stagingFixture(t)
			record := stageOne(t, s, key, "1.1.0")
			artifact := filepath.Join(s.config.CodeRoot, "1.1.0", "agent.exe")
			switch failure {
			case "tamper":
				f, e := os.OpenFile(artifact, os.O_WRONLY|os.O_APPEND, 0)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = f.Write([]byte{42}); e != nil {
					t.Fatal(e)
				}
				if f.Close() != nil {
					t.Fatal("close")
				}
			case "missing":
				if os.Remove(artifact) != nil {
					t.Fatal("owned file remove")
				}
			case "orphan":
				if privatefs.CreateSystem(filepath.Join(s.config.CodeRoot, "9.0.0")) != nil {
					t.Fatal("owned orphan")
				}
			}
			if _, e := s.Publish(ctx, record.ID); e == nil {
				t.Fatal("tamper/missing/orphan adopted")
			}
			var phase string
			if s.db.QueryRow("SELECT phase FROM images WHERE id=?", record.ID.String()).Scan(&phase) != nil || phase != "sealed" {
				t.Fatal("failed preflight attempted publication")
			}
		})
	}
}

type cancelStageBody struct {
	body   *bytes.Reader
	cancel context.CancelFunc
	read   bool
}

func (r *cancelStageBody) Read(p []byte) (int, error) {
	if !r.read {
		r.read = true
		n, e := r.body.Read(p[:1])
		r.cancel()
		return n, e
	}
	return r.body.Read(p)
}
func TestStagingMidBodyCancellationPreservesPartialPrivateBytes(t *testing.T) {
	s, key := stagingFixture(t)
	body := minimalStagePE(t)
	c, cancel := context.WithCancel(ctx)
	defer cancel()
	input := &cancelStageBody{body: bytes.NewReader(body), cancel: cancel}
	if _, e := s.Stage(c, stageDescriptor(t, key, "1.1.0", body, 0), input, "1.0.0"); e == nil {
		t.Fatal("mid-read cancellation accepted")
	}
	rows, e := s.Inspect(ctx)
	if e != nil || len(rows) != 1 || rows[0].Phase != "receiving" {
		t.Fatal(e)
	}
	path := filepath.Join(s.config.CodeRoot, "1.1.0", "agent.exe")
	info, e := os.Stat(path)
	if e != nil || info.Size() != 1 || privatefs.CheckSystem(path) != nil {
		t.Fatal("partial bytes lost/exposed", e)
	}
}
