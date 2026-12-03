package setupstage

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/crmf/crmf/internal/setupbundle"
)

func TestCancelDuringHandoffIntentDoesNotStart(t *testing.T) {
	s := fake()
	l := ready(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.onEvidence = func(name string) {
		if name == "handoff-intent.json" {
			cancel()
		}
	}
	if l.Run(ctx) == nil || s.starts != 0 || l.Run(context.Background()) == nil {
		t.Fatal("cancelled intent started/replayed")
	}
	if s.files["handoff-intent.json"] == nil || l.Close() != nil {
		t.Fatal("intent not preserved")
	}
}

func TestChildReturnedWithStartErrorIsStillObserved(t *testing.T) {
	s := fake()
	process := exited()
	s.process = process
	s.startError = ErrStage
	l := ready(t, s)
	if l.Run(context.Background()) != ErrStage {
		t.Fatal("uncertain start treated as success")
	}
	select {
	case <-l.done:
	case <-time.After(3 * time.Second):
		t.Fatal("returned child lost")
	}
	if l.Wait(context.Background()) != ErrStage {
		t.Fatal("later exit cleared original start uncertainty")
	}
	var result struct {
		Unconfirmed bool `json:"handoff_unconfirmed"`
		Operational bool `json:"operational_confirmed"`
	}
	if json.Unmarshal(s.files["handoff-result.json"], &result) != nil || !result.Unconfirmed || result.Operational {
		t.Fatal("durable result cleared uncertainty/claimed operation")
	}
	if !process.closed || s.files["handoff-result.json"] == nil || l.Close() != nil || l.Run(context.Background()) == nil {
		t.Fatal("lost child/evidence or permitted replay")
	}
}

func TestDurableAdmissionRemainsIndependentOfLeaseClose(t *testing.T) {
	// In-memory projection of native CREATE_NEW admission, not a host lock edit.
	source, pins := payloadFixture()
	s := fake()
	consumed := false
	begin := func(setupbundle.Report) (store, error) {
		if consumed {
			return nil, ErrStage
		}
		consumed = true
		return s, nil
	}
	lease, err := prepare(context.Background(), source, pins, begin)
	if err != nil || lease.Close() != nil {
		t.Fatal("initial admission")
	}
	if next, err := prepare(context.Background(), source, pins, begin); err == nil || next != nil {
		t.Fatal("close authorized fresh admission")
	}
}

func TestCopiedLeaseSharesSingleUseState(t *testing.T) {
	s := fake()
	s.process = exited()
	lease := ready(t, s)
	copied := *lease
	if copied.Run(context.Background()) != nil || lease.Run(context.Background()) == nil || s.starts != 1 {
		t.Fatal("copied lease duplicated handoff")
	}
	if copied.Wait(context.Background()) != nil || lease.Close() != nil || s.closes != 1 {
		t.Fatal("copied handle lost shared lifetime")
	}
}

func FuzzSingleUseState(f *testing.F) {
	f.Add(uint32(0))
	f.Add(uint32(13))
	f.Add(uint32(17))
	f.Fuzz(func(t *testing.T, input uint32) {
		source, pins := payloadFixture()
		s := fake()
		mode := input % 16
		switch {
		case mode == 0:
			s.fail = "stage-intent.json"
		case mode <= 8:
			s.fail = fmt.Sprintf("write-%d", mode-1)
		case mode == 9:
			s.fail = "seal"
		case mode == 10:
			s.fail = "stage-sealed.json"
		}
		lease, err := prepare(context.Background(), source, pins, func(setupbundle.Report) (store, error) { return s, nil })
		if err != nil {
			if lease != nil || s.starts != 0 || s.closes != 1 {
				t.Fatal("prepare failure admitted process/lost cleanup")
			}
			return
		}
		s.process = exited()
		if mode == 11 {
			s.fail = "handoff-intent.json"
		}
		if mode == 12 {
			s.process = nil
			s.startError = ErrStage
		}
		if mode == 13 {
			s.fail = "handoff-result.json"
		}
		if mode == 15 {
			s.startError = ErrStage
		}
		_ = lease.Run(context.Background())
		if mode == 15 && lease.Wait(context.Background()) != ErrStage {
			t.Fatal("start error lost after exit")
		}
		starts := s.starts
		if lease.Run(context.Background()) == nil || s.starts != starts || s.starts > 1 {
			t.Fatal("replayed handoff")
		}
		if lease.Close() != nil {
			t.Fatal("known exit not closable")
		}
	})
}
