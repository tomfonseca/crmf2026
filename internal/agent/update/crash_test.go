package update

import (
	"os"
	"os/exec"
	"testing"
)

func TestIntentSurvivesAbruptProcessExit(t *testing.T) {
	const flag = "CRMF_UPDATE_CRASH_FIXTURE"
	if root := os.Getenv(flag); root != "" {
		s, e := Open(ctx, root)
		if e != nil {
			os.Exit(81)
		}
		p, e := s.Status(ctx)
		if e != nil {
			os.Exit(82)
		}
		c := &fixtureController{observation: Observation{Binding: p.Binding, Selected: p.Before, Running: true}, fail: "stop", beforeEffect: true}
		if s.Apply(ctx, c) == nil {
			os.Exit(83)
		}
		os.Exit(73) // no Close, no normal defer/finalizer path
	}
	s, c, root := fixture(t)
	p, e := s.Prepare(ctx, c, image("1.1.0", "2"))
	if e != nil {
		t.Fatal(e)
	}
	if s.Close() != nil {
		t.Fatal("close")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestIntentSurvivesAbruptProcessExit$")
	cmd.Env = append(os.Environ(), flag+"="+root)
	e = cmd.Run()
	exit, ok := e.(*exec.ExitError)
	if !ok || exit.ExitCode() != 73 {
		t.Fatal("fixture exit", e)
	}
	again, e := Open(ctx, root)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = again.Close() }()
	got := status(t, again, "stop_attempted")
	if got.ID != p.ID || got.Target != p.Target || got.Before != p.Before {
		t.Fatal("original intent lost")
	}
	if again.Apply(ctx, c) == nil || len(c.calls) != 0 {
		t.Fatal("restart replayed Stop")
	}
	if again.Reconcile(ctx, c) == nil || len(c.calls) != 0 {
		t.Fatal("absence acknowledged")
	}
}
